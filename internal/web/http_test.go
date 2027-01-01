package web

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"hone/internal/catalog"
	"hone/internal/runner"
)

type testJudge struct{}

func (testJudge) Grade(_ context.Context, job runner.Job) (runner.Result, error) {
	if job.Source == "unavailable" {
		return runner.Result{}, runner.ErrUnavailable
	}
	passed := job.Source == "valid" || (!job.Submit && job.Source == "example only")
	return runner.Result{Passed: passed, Checks: []runner.Check{{Label: "Example 1", Passed: passed}}}, nil
}

func TestAccountFlow(t *testing.T) {
	dsn := os.Getenv("HONE_TEST_DATABASE")
	if dsn == "" {
		t.Skip("set HONE_TEST_DATABASE to a disposable app PostgreSQL database")
	}
	c, err := catalog.Load("../../tracks")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := NewStore(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	worker := httptest.NewServer(runner.Worker(testJudge{}, "test-worker-token", c))
	defer worker.Close()
	static := t.TempDir()
	if err := os.WriteFile(filepath.Join(static, "index.html"), []byte("<title>Hone</title>"), 0600); err != nil {
		t.Fatal(err)
	}
	app := API{Catalog: c, Store: store, Static: static, Judge: runner.Client{
		URL: worker.URL, Token: "test-worker-token", HTTP: worker.Client(),
	}}
	server := httptest.NewServer(app.Handler())
	defer server.Close()
	client := server.Client()
	client.Jar, _ = cookiejar.New(nil)
	for _, path := range []string{"/", "/practice/go/hello"} {
		resp, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
	}

	request := func(method, path, source string, status int) []byte {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+"/api/"+path, strings.NewReader(source))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Fatalf("%s %s: status=%d body=%s err=%v", method, path, resp.StatusCode, body, err)
		}
		return body
	}
	checkJob := func(action, source string, status int) []byte {
		t.Helper()
		data, _ := json.Marshal(map[string]string{"track": "go", "challenge": "hello", "source": source})
		return request("POST", action, string(data), status)
	}
	progress := func() []Progress {
		t.Helper()
		var entries []Progress
		if err := json.Unmarshal(request("GET", "progress", "", 200), &entries); err != nil {
			t.Fatal(err)
		}
		return entries
	}

	email := "hone-" + time.Now().Format("20060102150405.000000000") + "@example.test"
	account, _ := json.Marshal(map[string]string{"email": email, "password": "test-password"})
	defer db.Exec("DELETE FROM users WHERE email=$1", email)
	checkJob("run", "example only", 200)
	checkJob("submit", "valid", 401)
	request("POST", "register", string(account), 201)
	checkJob("run", "valid", 200)
	checkJob("submit", "unavailable", 503)
	if entries := progress(); len(entries) != 0 {
		t.Fatalf("Run, or a failed worker, changed progress: %+v", entries)
	}
	checkJob("submit", "example only", 200)
	if entries := progress(); len(entries) != 1 || entries[0].Solved || entries[0].Attempts != 1 {
		t.Fatalf("failed submission progress: %+v", entries)
	}
	checkJob("submit", "valid", 200)
	checkJob("submit", "edited", 200)
	request("POST", "logout", "{}", 204)
	request("GET", "progress", "", 401)
	request("POST", "login", string(account), 200)
	if entries := progress(); len(entries) != 1 || !entries[0].Solved || entries[0].Attempts != 3 || entries[0].Source != "edited" {
		t.Fatalf("progress after logging back in: %+v", entries)
	}
	if body := request("GET", "me", "", 200); !bytes.Contains(body, []byte(email)) {
		t.Fatalf("wrong signed-in user: %s", body)
	}
}

func TestLimiter(t *testing.T) {
	limit := limiter{limit: 2, interval: time.Minute}
	if !limit.allow("first") || !limit.allow("first") || limit.allow("first") || !limit.allow("second") {
		t.Fatal("rate limit or key isolation failed")
	}
	limit.windows["first"] = window{count: 2, until: time.Now().Add(-time.Second)}
	if !limit.allow("first") {
		t.Fatal("expired rate limit did not reset")
	}
}
