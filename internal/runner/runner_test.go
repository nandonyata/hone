package runner

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"hone/internal/catalog"
)

func fixtureRunner(t *testing.T) *Docker {
	t.Helper()
	runtime := os.Getenv("HONE_TEST_RUNTIME")
	if runtime == "" {
		t.Skip("set HONE_TEST_RUNTIME=runsc to verify with gVisor")
	}
	c, err := catalog.Load("../../tracks")
	if err != nil {
		t.Fatal(err)
	}
	if runtime != "runsc" && runtime != "runc" {
		t.Fatal("only runsc and runc are supported for trusted fixture tests")
	}
	judge, err := newDocker(t.Context(), c, runtime)
	if err != nil {
		t.Fatal(err)
	}
	return judge
}

func TestChallengeSolutions(t *testing.T) {
	judge := fixtureRunner(t)
	for _, track := range judge.Catalog.Tracks {
		for _, challenge := range track.Challenges {
			t.Run(track.ID+"/"+challenge.ID, func(t *testing.T) {
				key := track.ID + "/" + challenge.ID
				pair, ok := solutions[key]
				if !ok {
					pair, ok = advancedSolutions[key]
				}
				if !ok {
					t.Fatal("missing reference/wrong pair")
				}
				for _, tc := range []struct {
					name   string
					source string
					passed bool
				}{{"reference", pair[0], true}, {"wrong", pair[1], false}} {
					t.Run(tc.name, func(t *testing.T) {
						job := Job{Track: track.ID, Challenge: challenge.ID, Source: tc.source, Submit: true}
						result, err := judge.Grade(t.Context(), job)
						if err != nil || result.Passed != tc.passed {
							t.Fatalf("expected passed=%v, got %+v; error: %v", tc.passed, result, err)
						}
						if tc.passed && len(result.Checks) != len(challenge.Public)+len(challenge.Hidden) {
							t.Fatalf("expected to run every check, got %+v", result.Checks)
						}
						if !tc.passed {
							last := result.Checks[len(result.Checks)-1]
							if last.Message == "Time limit exceeded." || last.Message == "The solution could not complete." || result.Checks[0].Output == "" {
								t.Fatalf("wrong fixture should run and fail by assertion: %+v", result.Checks)
							}
						}
					})
				}
			})
		}
	}
}

func TestSandboxLifecycle(t *testing.T) {
	judge := fixtureRunner(t)
	check := func(code, want string) Check {
		t.Helper()
		result, err := judge.check(t.Context(), "hone-go:1", "", code, catalog.Case{Want: want})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := `package main
import ("fmt"; "os"; "net"; "time"; "strings"; "syscall")
func main() {
	if !os.IsPermission(os.WriteFile("/opt/probe", []byte("x"), 0600)) {
		if _, err := os.Stat("/opt/probe"); err == nil { panic("writable root") }
	}
	ifaces, err := net.Interfaces()
	if err != nil { panic(err) }
	for _, iface := range ifaces { if iface.Flags & net.FlagLoopback == 0 { panic("network interface") } }
	c, err := net.DialTimeout("tcp", "192.0.2.1:80", 200*time.Millisecond)
	if err == nil { c.Close(); panic("external network") }
	if err := os.WriteFile("/work/probe", []byte("x"), 0600); err != nil { panic(err) }
	var fs syscall.Statfs_t
	if err := syscall.Statfs("/work", &fs); err != nil || fs.Blocks*uint64(fs.Bsize) > 192*1024*1024 { panic("workspace size") }
	if strings.TrimSpace(os.Getenv("DATABASE_URL")) != "" { panic("database credentials") }
	fmt.Println("isolated")
}`
	if got := check(first, "isolated"); !got.Passed {
		t.Fatalf("%+v", got)
	}
	second := `package main
import ("fmt"; "os")
func main() { if _, err := os.Stat("/work/probe"); os.IsNotExist(err) { fmt.Println("fresh") } }`
	if got := check(second, "fresh"); !got.Passed {
		t.Fatalf("%+v", got)
	}
	if got := check(`package main; import ("fmt"; "strings"); func main(){fmt.Println(strings.Repeat("x",9000))}`, ""); got.Message != "Output limit exceeded." {
		t.Fatalf("%+v", got)
	}
	if got := check(`package main; func main(){for {}}`, ""); got.Message != "Time limit exceeded." {
		t.Fatalf("%+v", got)
	}
	names, err := exec.Command("docker", "ps", "-a", "--filter", "name=hone-job-", "--format", "{{.Names}}").Output()
	if err != nil || strings.TrimSpace(string(names)) != "" {
		t.Fatalf("sandbox cleanup: %s; %v", names, err)
	}
}

func TestPostgresGradingModes(t *testing.T) {
	judge := fixtureRunner(t)
	setup := `CREATE TABLE sample (value int);
		INSERT INTO sample VALUES (1);
		GRANT UPDATE ON sample TO learner;`

	t.Run("query stays read-only", func(t *testing.T) {
		result, err := judge.check(t.Context(), "hone-postgresql:1", "",
			"UPDATE sample SET value = 2 RETURNING value;", catalog.Case{Setup: setup, Want: "[[2]]"})
		if err != nil || result.Passed || !strings.Contains(result.Output, "read-only") {
			t.Fatalf("expected read-only rejection, got %+v, %v", result, err)
		}
	})

	t.Run("script must finish its transaction", func(t *testing.T) {
		result, err := judge.check(t.Context(), "hone-postgresql:1", "script",
			"BEGIN; UPDATE sample SET value = 2;", catalog.Case{Setup: setup, Check: "SELECT 1", Want: "[[1]]"})
		if err != nil || result.Passed || !strings.Contains(result.Output, "Finish the transaction") {
			t.Fatalf("expected unfinished transaction rejection, got %+v, %v", result, err)
		}
	})

	t.Run("state check runs as verifier", func(t *testing.T) {
		result, err := judge.check(t.Context(), "hone-postgresql:1", "write",
			"UPDATE sample SET value = 2;", catalog.Case{
				Setup: setup, Check: "SELECT current_user, current_setting('is_superuser')", Want: `[["verifier","off"]]`,
			})
		if err != nil || !result.Passed {
			t.Fatalf("expected a non-superuser verifier, got %+v, %v", result, err)
		}
	})
}

func goProgram(imports, body string) string {
	return "package main\nimport (" + imports + ")\nfunc main(){ " + body + " }\n"
}

var advancedSolutions = map[string][2]string{
	"go/cancel-forward": mutation(forwardSolution, `select {
				case out <- value:
				case <-ctx.Done(): return
				}`, `out <- value`),
	"go/reserve-stock": mutation(stockSolution, "units > s.remaining", "units >= s.remaining"),
	"go/map-jobs":      mutation(jobsSolution, "min(limit, len(jobs))", "min(limit+1, len(jobs))"),
	"go/fuzz-label": {
		`package main
import ("strings"; "testing")
func FuzzLabel(f *testing.F) {
	for _, seed := range []string{"  BAY-4  ", "gate-3", "@dock", ""} { f.Add(seed) }
	f.Fuzz(func(t *testing.T, input string) {
		s := strings.TrimSpace(input)
		valid := s != ""
		for i := 0; i < len(s); i++ {
			if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-", rune(s[i])) {
				valid = false
			}
		}
		expected := ""
		if valid { expected = strings.ToLower(s) }
		if got, ok := NormalizeLabel(input); got != expected || ok != valid {
			t.Errorf("got %q, %v; want %q, %v", got, ok, expected, valid)
		}
	})
}`,
		`package main
import "testing"
func FuzzLabel(f *testing.F) {
	f.Add("")
	f.Fuzz(func(t *testing.T, input string) {
		if got, valid := NormalizeLabel(input); input == "" && (got != "" || valid) {
			t.Error("accepted an empty label")
		}
	})
}`,
	},
	"go/request-id":    mutation(requestIDSolution, `if id == "" {`, `if true {`),
	"go/inventory-api": mutation(inventorySolution, "if _, exists := items[input.ID]; exists {", "if _, exists := items[input.ID]; !exists && input.ID == \"\" {"),
	"go/gin-check-in":  mutation(ginSolution, "group.Use(func(c *gin.Context) {", "router.Use(func(c *gin.Context) {"),
	"go/fetch-report":  mutation(reportSolution, "res.StatusCode != http.StatusServiceUnavailable", "res.StatusCode < http.StatusBadRequest"),
	"go/save-snapshot": {
		snapshotSolution,
		`package main
import ("io"; "os")
func SaveSnapshot(path string, source io.Reader) error {
	file, err := os.Create(path)
	if err != nil { return err }
	_, err = io.Copy(file, source)
	closeErr := file.Close()
	if err != nil { return err }
	return closeErr
}`,
	},
	"go/drain-server": mutation(shutdownSolution, "context.WithTimeout(context.Background(), grace)", "context.WithTimeout(stop, grace)"),
}

func mutation(source, original, replacement string) [2]string {
	if strings.Count(source, original) != 1 {
		panic("fixture mutation must match exactly once: " + original)
	}
	return [2]string{source, strings.Replace(source, original, replacement, 1)}
}

const forwardSolution = `package main
import "context"

func Forward(ctx context.Context, in <-chan int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case value, ok := <-in:
				if !ok { return }
				select {
				case out <- value:
				case <-ctx.Done(): return
				}
			}
		}
	}()
	return out
}`

const stockSolution = `package main
import "sync"

type Stock struct {
	mu sync.Mutex
	remaining int
}

func NewStock(units int) *Stock { return &Stock{remaining: units} }

func (s *Stock) Reserve(units int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if units <= 0 || units > s.remaining { return false }
	s.remaining -= units
	return true
}

func (s *Stock) Remaining() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.remaining
}`

const jobsSolution = `package main
import "sync"

func MapJobs(jobs []int, limit int, work func(int) int) []int {
	out := make([]int, len(jobs))
	indexes := make(chan int)
	var group sync.WaitGroup
	for range min(limit, len(jobs)) {
		group.Go(func() {
			for i := range indexes { out[i] = work(jobs[i]) }
		})
	}
	for i := range jobs { indexes <- i }
	close(indexes)
	group.Wait()
	return out
}`

const requestIDSolution = `package main
import "net/http"

func WithRequestID(next http.Handler, newID func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = newID()
			r = r.Clone(r.Context())
			r.Header.Set("X-Request-ID", id)
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}`

const inventorySolution = `package main
import ("encoding/json"; "net/http"; "io"; "strings"; "sync")

type item struct {
	ID string ` + "`json:\"id\"`" + `
	Quantity *int ` + "`json:\"quantity\"`" + `
}

func validID(id string) bool {
	if id == "" { return false }
	for _, ch := range id {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-", ch) { return false }
	}
	return true
}

func NewInventory() http.Handler {
	router := http.NewServeMux()
	items := make(map[string]item)
	var mu sync.Mutex
	write := func(w http.ResponseWriter, status int, value item) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(value)
	}
	router.HandleFunc("POST /items", func(w http.ResponseWriter, r *http.Request) {
		var input item
		decoder := json.NewDecoder(r.Body)
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || !validID(input.ID) ||
			input.Quantity == nil || *input.Quantity < 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		if _, exists := items[input.ID]; exists {
			mu.Unlock()
			w.WriteHeader(http.StatusConflict)
			return
		}
		items[input.ID] = input
		mu.Unlock()
		write(w, http.StatusCreated, input)
	})
	router.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		found, ok := items[r.PathValue("id")]
		mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		write(w, http.StatusOK, found)
	})
	return router
}`

const ginSolution = `package main
import ("net/http"; "strings"; "github.com/gin-gonic/gin")

type CheckIn struct {
	Badge string ` + "`json:\"badge\" binding:\"required,min=3,max=12\"`" + `
	Count int ` + "`json:\"count\" binding:\"required,min=1,max=5\"`" + `
}

func NewCheckInRouter() *gin.Engine {
	router := gin.New()
	group := router.Group("/v1")
	group.Use(func(c *gin.Context) {
		site := c.GetHeader("X-Site")
		if strings.TrimSpace(site) == "" {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		c.Header("X-Site", site)
		c.Next()
	})
	router.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	group.POST("/check-ins", func(c *gin.Context) {
		var input CheckIn
		if err := c.ShouldBindJSON(&input); err != nil {
			c.Status(http.StatusUnprocessableEntity)
			return
		}
		c.JSON(http.StatusCreated, input)
	})
	return router
}`

const reportSolution = `package main
import ("context"; "fmt"; "io"; "net/http")

func FetchReport(ctx context.Context, client *http.Client, url string, attempts int) (string, error) {
	for range attempts {
		if err := ctx.Err(); err != nil { return "", err }
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil { return "", err }
		res, err := client.Do(req)
		if err != nil { return "", err }
		if res.StatusCode == http.StatusOK {
			data, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil { return "", err }
			return string(data), nil
		}
		res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable {
			return "", fmt.Errorf("unexpected HTTP status %d", res.StatusCode)
		}
	}
	if err := ctx.Err(); err != nil { return "", err }
	return "", fmt.Errorf("retry budget exhausted")
}`

const snapshotSolution = `package main
import ("io"; "os"; "path/filepath")

func SaveSnapshot(path string, source io.Reader) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*")
	if err != nil { return err }
	defer os.Remove(temp.Name())
	_, err = io.Copy(temp, source)
	closeErr := temp.Close()
	if err != nil { return err }
	if closeErr != nil { return closeErr }
	return os.Rename(temp.Name(), path)
}`

const shutdownSolution = `package main
import ("context"; "errors"; "net/http"; "time")

func DrainServer(stop context.Context, serve func() error, shutdown func(context.Context) error, grace time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- serve() }()
	select {
	case err := <-done:
		return err
	case <-stop.Done():
	}
	ctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := shutdown(ctx); err != nil { return err }
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) { return nil }
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}`

var solutions = map[string][2]string{
	"go/weekly-totals": {
		`package main
func WeeklyTotals(entries []int) [7]int {
	var counts [7]int
	for _, day := range entries { counts[day]++ }
	return counts
}`,
		`package main
func WeeklyTotals(entries []int) [7]int {
	var counts [7]int
	for _, day := range entries { counts[day] = 1 }
	return counts
}`,
	},
	"go/ticket-action": {
		`package main
func TicketAction(code string) string {
	switch code {
	case "O": return "open"
	case "R": return "reopen"
	case "C": return "close"
	default: return "unknown"
	}
}`,
		`package main
import "strings"
func TicketAction(code string) string {
	switch strings.ToUpper(code) {
	case "O": return "open"
	case "R": return "reopen"
	case "C": return "close"
	default: return "unknown"
	}
}`,
	},
	"go/label-ends": {
		`package main
func LabelEnds(label string) (string, string) {
	runes := []rune(label)
	if len(runes) == 0 { return "", "" }
	return string(runes[0]), string(runes[len(runes)-1])
}`,
		`package main
func LabelEnds(label string) (string, string) {
	if len(label) == 0 { return "", "" }
	return label[:1], label[len(label)-1:]
}`,
	},
	"go/counter-method": {
		`package main
type Counter struct { Value int }
func (c *Counter) Add(delta int) { c.Value += delta }`,
		`package main
type Counter struct { Value int }
func (c Counter) Add(delta int) { c.Value += delta }`,
	},
	"go/operation-codes": {
		`package main
type Operation int
const (
	OperationHold Operation = iota
	OperationShip
	OperationCancel
)`,
		`package main
type Operation int
const (
	OperationHold = iota
	OperationShip
	OperationCancel
)`,
	},
	"go/display-config": {
		`package main
import ("encoding/json"; "errors"; "io")
type Display struct { Locale string; PageSize int }
func ParseDisplay(r io.Reader) (Display, error) {
	var raw *struct {
		Locale string ` + "`json:\"locale\"`" + `
		PageSize *int ` + "`json:\"page_size\"`" + `
	}
	data, err := io.ReadAll(r)
	if err != nil { return Display{}, err }
	if err := json.Unmarshal(data, &raw); err != nil { return Display{}, err }
	if raw == nil { return Display{}, errors.New("expected an object") }
	result := Display{Locale: raw.Locale, PageSize: 20}
	if result.Locale == "" { result.Locale = "en" }
	if raw.PageSize != nil { result.PageSize = *raw.PageSize }
	if result.PageSize < 1 || result.PageSize > 100 { return Display{}, errors.New("invalid page size") }
	return result, nil
}`,
		`package main
import ("encoding/json"; "io")
type Display struct {
	Locale string ` + "`json:\"locale\"`" + `
	PageSize int ` + "`json:\"page_size\"`" + `
}
func ParseDisplay(r io.Reader) (Display, error) {
	result := Display{Locale:"en", PageSize:20}
	err := json.NewDecoder(r).Decode(&result)
	return result, err
}`,
	},
	"go/write-summary": {
		`package main
import ("fmt"; "io")
func WriteSummary(w io.Writer, count int) error {
	_, err := fmt.Fprintf(w, "Processed: %d\n", count)
	return err
}`,
		`package main
import ("fmt"; "io")
func WriteSummary(w io.Writer, count int) error {
	fmt.Fprintf(w, "Processed: %d\n", count)
	return nil
}`,
	},
	"go/room-errors": {
		`package main
import ("errors"; "fmt")
var ErrRoomMissing = errors.New("room missing")
func FindRoom(rooms map[string]int, name string) (int, error) {
	if capacity, ok := rooms[name]; ok { return capacity, nil }
	return 0, fmt.Errorf("room %q: %w", name, ErrRoomMissing)
}`,
		`package main
import ("errors"; "fmt")
var ErrRoomMissing = errors.New("room missing")
func FindRoom(rooms map[string]int, name string) (int, error) {
	if capacity, ok := rooms[name]; ok { return capacity, nil }
	return 0, fmt.Errorf("room %q: %v", name, ErrRoomMissing)
}`,
	},
	"go/double-stream": {
		`package main
func DoubleReadings(in <-chan int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for value := range in { out <- value * 2 }
	}()
	return out
}`,
		`package main
func DoubleReadings(in <-chan int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for value := range in {
			if value < 0 { continue }
			out <- value * 2
		}
	}()
	return out
}`,
	},
	"go/unique-first": {
		`package main
func UniqueFirst[T comparable](values []T) []T {
	seen := make(map[T]bool)
	var out []T
	for _, value := range values {
		if !seen[value] { out = append(out, value); seen[value] = true }
	}
	return out
}`,
		`package main
import "slices"
func UniqueFirst[T comparable](values []T) []T {
	return slices.Compact(slices.Clone(values))
}`,
	},
	"go/hello": {
		goProgram(`"fmt"`, `var name string; fmt.Scan(&name); fmt.Printf("Hello, %s!\n", name)`),
		goProgram(`"fmt"`, `fmt.Println("Hello, Ada!")`),
	},
	"go/rectangle": {
		goProgram(`"fmt"`, `var w,h int; fmt.Scan(&w,&h); fmt.Println(w*h, 2*(w+h))`),
		goProgram(`"fmt"`, `var w,h int; fmt.Scan(&w,&h); fmt.Println(w*h, w+h)`),
	},
	"go/sign": {
		goProgram(`"fmt"`, `var n int; fmt.Scan(&n); if n<0 {fmt.Println("negative")} else if n>0 {fmt.Println("positive")} else {fmt.Println("zero")}`),
		goProgram(`"fmt"`, `var n int; fmt.Scan(&n); if n<0 {fmt.Println("negative")} else {fmt.Println("positive")}`),
	},
	"go/sum": {
		goProgram(`"fmt"`, `var n,sum int; fmt.Scan(&n); for i:=1; i<=n; i++ {sum+=i}; fmt.Println(sum)`),
		goProgram(`"fmt"`, `var n,sum int; fmt.Scan(&n); for i:=1; i<n; i++ {sum+=i}; fmt.Println(sum)`),
	},
	"go/reverse": {
		goProgram(`"fmt"`, `var n int; fmt.Scan(&n); values:=make([]int,n); for i:=range values {fmt.Scan(&values[i])}; for i:=n-1;i>=0;i-- {if i!=n-1 {fmt.Print(" ")};fmt.Print(values[i])}; fmt.Println()`),
		goProgram(`"fmt"`, `var n int; fmt.Scan(&n); for i:=0;i<n;i++ {var v int; fmt.Scan(&v); if i>0 {fmt.Print(" ")};fmt.Print(v)}`),
	},
	"go/frequency": {
		goProgram(`"fmt"`, `var n int; fmt.Scan(&n); counts:=map[string]int{}; for i:=0;i<n;i++ {var w string;fmt.Scan(&w);counts[w]++};var target string;fmt.Scan(&target);fmt.Println(counts[target])`),
		goProgram(`"fmt";"strings"`, `var n int; fmt.Scan(&n); counts:=map[string]int{}; for i:=0;i<n;i++ {var w string;fmt.Scan(&w);counts[strings.ToLower(w)]++};var target string;fmt.Scan(&target);fmt.Println(counts[strings.ToLower(target)])`),
	},
	"go/gcd": {
		goProgram(`"fmt"`, `var a,b int; fmt.Scan(&a,&b); fmt.Println(gcd(a,b))`) + `func gcd(a,b int) int {for b!=0 {a,b=b,a%b}; return a}`,
		goProgram(`"fmt"`, `var a,b int; fmt.Scan(&a,&b); fmt.Println(gcd(a,b))`) + `func gcd(a,b int) int {return a%b}`,
	},
	"go/minutes": {
		goProgram(`"fmt";"strconv"`, `var token string;fmt.Scan(&token); n,err:=strconv.Atoi(token); if err!=nil || n<0 || n>1440 {fmt.Println("invalid");return}; fmt.Println(60*n)`),
		goProgram(`"fmt";"strconv"`, `var token string;fmt.Scan(&token); n,_:=strconv.Atoi(token); fmt.Println(60*n)`),
	},
	"go/leader": {
		goProgram(`"fmt"`, `type entry struct{name string;score int}; var n int; fmt.Scan(&n);var best entry; for i:=0;i<n;i++ {var e entry;fmt.Scan(&e.name,&e.score); if i==0 || e.score>best.score {best=e}};fmt.Println(best.name,best.score)`),
		goProgram(`"fmt"`, `type entry struct{name string;score int}; var n int; fmt.Scan(&n);var best entry; for i:=0;i<n;i++ {var e entry;fmt.Scan(&e.name,&e.score); if i==0 || e.score>=best.score {best=e}};fmt.Println(best.name,best.score)`),
	},
	"go/clamp-tests": {
		`package main
import "testing"
func TestClamp(t *testing.T) {
	for _, tc := range []struct{n, want int}{{-3,0},{5,5},{25,10}} {
		if got:=Clamp(tc.n,0,10); got!=tc.want {t.Errorf("Clamp(%d): got %d, want %d", tc.n,got,tc.want)}
	}
}`,
		`package main
import "testing"
func TestClamp(t *testing.T) {
	for _, tc := range []struct{n, want int}{{5,5},{25,10}} {
		if got:=Clamp(tc.n,0,10); got!=tc.want {t.Errorf("got %d, want %d",got,tc.want)}
	}
}`,
	},
	"postgresql/select-columns":  {"SELECT title, year FROM books ORDER BY id;", "SELECT title, year FROM books ORDER BY id DESC;"},
	"postgresql/filter":          {"SELECT name FROM products WHERE price <= 25 AND stock > 0 ORDER BY id;", "SELECT name FROM products WHERE price < 25 AND stock > 0 ORDER BY id;"},
	"postgresql/top-scores":      {"SELECT player, points FROM scores ORDER BY points DESC, player LIMIT 3;", "SELECT player, points FROM scores ORDER BY points DESC, player DESC LIMIT 3;"},
	"postgresql/missing-emails":  {"SELECT name FROM contacts WHERE email IS NULL ORDER BY id;", "SELECT name FROM contacts WHERE email = '' ORDER BY id;"},
	"postgresql/distinct-cities": {"SELECT DISTINCT city FROM customers WHERE city IS NOT NULL ORDER BY city;", "SELECT city FROM customers WHERE city IS NOT NULL ORDER BY city;"},
	"postgresql/category-totals": {"SELECT category, SUM(amount) FROM sales GROUP BY category ORDER BY category;", "SELECT category, COUNT(amount) FROM sales GROUP BY category ORDER BY category;"},
	"postgresql/repeat-buyers":   {"SELECT customer, COUNT(*) FROM orders GROUP BY customer HAVING COUNT(*) >= 2 ORDER BY customer;", "SELECT customer, COUNT(*) FROM orders GROUP BY customer HAVING COUNT(*) >= 1 ORDER BY customer;"},
	"postgresql/order-names":     {"SELECT o.id, c.name FROM orders o JOIN customers c ON o.customer_id=c.id ORDER BY o.id;", "SELECT o.id, c.name FROM orders o LEFT JOIN customers c ON o.customer_id=c.id ORDER BY o.id;"},
	"postgresql/empty-teams":     {"SELECT t.name, COUNT(m.id) FROM teams t LEFT JOIN members m ON t.id=m.team_id GROUP BY t.id ORDER BY t.id;", "SELECT t.name, COUNT(*) FROM teams t LEFT JOIN members m ON t.id=m.team_id GROUP BY t.id ORDER BY t.id;"},
	"postgresql/create-accounts": {"CREATE TABLE accounts (id integer PRIMARY KEY, email text NOT NULL UNIQUE);", "CREATE TABLE accounts (id integer PRIMARY KEY, email text NOT NULL);"},
	"postgresql/quality-labels": {
		"SELECT code FROM labels WHERE code ILIKE 'QA!_%' ESCAPE '!' ORDER BY id;",
		"SELECT code FROM labels WHERE code ILIKE 'QA_%' ORDER BY id;",
	},
	"postgresql/ticket-priority": mutation(`SELECT id, CASE
		WHEN waiting_minutes IS NULL THEN 'untriaged'
		WHEN waiting_minutes >= 90 THEN 'urgent'
		WHEN waiting_minutes >= 30 THEN 'normal'
		ELSE 'low' END
		FROM tickets ORDER BY id;`, "waiting_minutes >= 90", "waiting_minutes > 90"),
	"postgresql/display-label": {
		"SELECT id, COALESCE(NULLIF(btrim(preferred_name), ''), NULLIF(btrim(handle), ''), 'guest') FROM profiles ORDER BY id;",
		"SELECT id, COALESCE(preferred_name, handle, 'guest') FROM profiles ORDER BY id;",
	},
	"postgresql/service-day": mutation(`SELECT id FROM events CROSS JOIN report_day
		WHERE recorded_at >= day AND recorded_at < day + 1 ORDER BY id;`, "recorded_at < day + 1", "recorded_at <= day + 1"),
	"postgresql/register-delivery": {
		"INSERT INTO deliveries (id, recipient) VALUES (8, 'Cedar Lab');",
		"INSERT INTO deliveries (id, recipient, status) VALUES (8, 'Cedar Lab', 'queued');",
	},
	"postgresql/inspection-gaps": {
		"SELECT a.id, a.name FROM assets a WHERE NOT EXISTS (SELECT 1 FROM inspections i WHERE i.asset_id = a.id AND i.passed) ORDER BY a.id;",
		"SELECT id, name FROM assets WHERE id NOT IN (SELECT asset_id FROM inspections WHERE passed) ORDER BY id;",
	},
	"postgresql/depot-balance": {
		`WITH inbound AS (SELECT depot, SUM(units) AS units FROM receipts GROUP BY depot),
		outbound AS (SELECT depot, SUM(units) AS units FROM shipments GROUP BY depot)
		SELECT depot, inbound.units - COALESCE(outbound.units, 0)
		FROM inbound LEFT JOIN outbound USING (depot)
		WHERE inbound.units - COALESCE(outbound.units, 0) > 5 ORDER BY depot;`,
		`SELECT r.depot, SUM(r.units) - COALESCE(SUM(s.units), 0)
		FROM receipts r LEFT JOIN shipments s USING (depot) GROUP BY r.depot
		HAVING SUM(r.units) - COALESCE(SUM(s.units), 0) > 5 ORDER BY r.depot;`,
	},
	"postgresql/combine-arrivals": mutation(`SELECT site, guests FROM kiosk_arrivals
		UNION ALL SELECT site, guests FROM desk_arrivals ORDER BY site, guests;`, "UNION ALL", "UNION"),
	"postgresql/desk-counts": mutation(`SELECT desk, COUNT(*), COUNT(*) FILTER (WHERE state = 'done'),
		COUNT(*) FILTER (WHERE state = 'open' OR state IS NULL)
		FROM requests GROUP BY desk ORDER BY desk;`, " OR state IS NULL", ""),
	"postgresql/close-old-tickets": mutation(`UPDATE tickets SET status = 'closed'
		WHERE status = 'open' AND resolved_on < DATE '2026-05-01';`, "status = 'open' AND ", ""),
	"postgresql/regional-ranks": mutation(`SELECT region, supplier,
		DENSE_RANK() OVER (PARTITION BY region ORDER BY score DESC) AS position
		FROM supplier_scores ORDER BY region, position, supplier;`, "DENSE_RANK()", "RANK()"),
	"postgresql/rolling-readings": mutation(`SELECT device, id,
		SUM(units) OVER (PARTITION BY device ORDER BY recorded_at, id ROWS BETWEEN 2 PRECEDING AND CURRENT ROW)
		FROM readings ORDER BY device, recorded_at, id;`, "2 PRECEDING", "UNBOUNDED PRECEDING"),
	"postgresql/reachable-stops": {
		`WITH RECURSIVE reachable(stop) AS (
			SELECT stop FROM origin
			UNION
			SELECT c.to_stop FROM reachable r JOIN connections c ON c.from_stop = r.stop
		)
		SELECT stop FROM reachable WHERE stop <> (SELECT stop FROM origin) ORDER BY stop;`,
		`WITH first_leg AS (
			SELECT c.to_stop AS stop FROM connections c JOIN origin o ON c.from_stop = o.stop
		), up_to_two_legs AS (
			SELECT stop FROM first_leg
			UNION
			SELECT c.to_stop FROM connections c JOIN first_leg f ON c.from_stop = f.stop
		)
		SELECT stop FROM up_to_two_legs WHERE stop <> (SELECT stop FROM origin) ORDER BY stop;`,
	},
	"postgresql/dispatch-items": mutation(`SELECT d.id, item ->> 'sku', (item ->> 'quantity')::int
		FROM dispatches d
		CROSS JOIN LATERAL jsonb_array_elements(
			CASE WHEN jsonb_typeof(d.payload -> 'items') = 'array'
			     THEN d.payload -> 'items' ELSE '[]'::jsonb END
		) WITH ORDINALITY AS lines(item, position)
		ORDER BY d.id, position;`, "ORDER BY d.id, position", "ORDER BY d.id, item ->> 'sku'"),
	"postgresql/booking-ranges": {
		"ALTER TABLE bookings ADD CONSTRAINT no_slot_overlap EXCLUDE USING gist (slot WITH &&);",
		"ALTER TABLE bookings ADD CONSTRAINT no_duplicate_slot UNIQUE (slot);",
	},
	"postgresql/ready-dispatch-index": mutation(`CREATE INDEX ready_dispatch_idx
		ON dispatch_jobs (queue, queued_at, id) WHERE state = 'ready';`, " WHERE state = 'ready'", ""),
	"postgresql/batch-savepoint": mutation(`BEGIN;
		INSERT INTO batch_log (label) VALUES ('intake');
		SAVEPOINT trial_step;
		INSERT INTO batch_log (label) VALUES ('trial');
		ROLLBACK TO SAVEPOINT trial_step;
		INSERT INTO batch_log (label) VALUES ('dispatch');
		COMMIT;`, "ROLLBACK TO SAVEPOINT trial_step", "RELEASE SAVEPOINT trial_step"),
	"postgresql/merge-device-readings": mutation(`INSERT INTO latest_readings (device, observed_at, value)
		SELECT device, observed_at, value FROM incoming_readings
		ON CONFLICT (device) DO UPDATE
			SET observed_at = EXCLUDED.observed_at, value = EXCLUDED.value
			WHERE EXCLUDED.observed_at > latest_readings.observed_at;`,
		"WHERE EXCLUDED.observed_at > latest_readings.observed_at", ""),
	"postgresql/zone-rollup": mutation(`CREATE MATERIALIZED VIEW zone_totals AS
		SELECT zone, SUM(units) AS shipped_units FROM deliveries
		WHERE status = 'shipped' GROUP BY zone WITH NO DATA;
		REFRESH MATERIALIZED VIEW zone_totals;`, "WHERE status = 'shipped' ", ""),
	"postgresql/team-report-access": mutation(`ALTER TABLE reports ENABLE ROW LEVEL SECURITY;
		CREATE POLICY team_reports ON reports FOR ALL TO dock_east, dock_west
			USING (team_role = current_user) WITH CHECK (team_role = current_user);`,
		"WITH CHECK (team_role = current_user)", "WITH CHECK (true)"),
}
