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
				pair, ok := solutions[track.ID+"/"+challenge.ID]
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

func goProgram(imports, body string) string {
	return "package main\nimport (" + imports + ")\nfunc main(){ " + body + " }\n"
}

var solutions = map[string][2]string{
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
}
