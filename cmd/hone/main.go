package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"hone/internal/catalog"
	"hone/internal/runner"
	"hone/internal/web"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "api" && os.Args[1] != "worker") {
		return errors.New("usage: hone api | hone worker")
	}
	tracks, err := catalog.Load(env("TRACKS_DIR", "tracks"))
	if err != nil {
		return err
	}
	token := os.Getenv("RUNNER_TOKEN")
	if len(token) < 32 || strings.ContainsAny(token, "\r\n") {
		return errors.New("set RUNNER_TOKEN to a shared secret of at least 32 characters")
	}
	ctx, ready := context.WithTimeout(context.Background(), 20*time.Second)
	defer ready()

	var handler http.Handler
	addr := env("LISTEN_ADDR", ":8080")
	if os.Args[1] == "worker" {
		addr = env("LISTEN_ADDR", "127.0.0.1:8081")
		docker, err := runner.NewDocker(ctx, tracks)
		if err != nil {
			return err
		}
		handler = runner.Worker(docker, token, tracks)
	} else {
		if os.Getenv("DATABASE_URL") == "" {
			return errors.New("set DATABASE_URL for the application PostgreSQL connection")
		}
		db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
		if err != nil {
			return err
		}
		defer db.Close()
		db.SetMaxOpenConns(12)
		store, err := web.NewStore(ctx, db)
		if err != nil {
			return fmt.Errorf("initialize application database: %w", err)
		}
		client := runner.Client{
			URL:   strings.TrimRight(env("RUNNER_URL", "http://127.0.0.1:8081"), "/"),
			Token: token,
			HTTP: &http.Client{Timeout: runner.JobTimeout + 5*time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		}
		handler = web.API{Catalog: tracks, Store: store, Judge: client, Static: env("STATIC_DIR", "web/dist"),
			SecureCookie: os.Getenv("ALLOW_HTTP") != "1"}.Handler()
	}
	ready()
	server := &http.Server{
		Addr: addr, Handler: handler, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: runner.JobTimeout + 10*time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 * 1024,
	}
	stop, cancelSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelSignals()
	finished := make(chan error, 1)
	go func() { finished <- server.ListenAndServe() }()
	log.Printf("hone %s listening on %s", os.Args[1], addr)
	select {
	case err := <-finished:
		return err
	case <-stop.Done():
		grace, cancel := context.WithTimeout(context.Background(), runner.JobTimeout+8*time.Second)
		defer cancel()
		return server.Shutdown(grace)
	}
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
