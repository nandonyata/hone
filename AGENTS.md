# Hone

Hone is a practice site for writing code and SQL by hand. Go has challenges from Basic through Beyond; PostgreSQL currently has Basic challenges. Review scheduling is out of scope for now.

## Repository map

| Path | Purpose |
| --- | --- |
| `web/src/` | React, Vite, and Tailwind UI. `Catalog.jsx` browses challenges; `Workspace.jsx` handles Run and Submit; `Editor.jsx` configures Monaco. |
| `cmd/hone/main.go` | Entry point for the `api` and `worker` processes. |
| `internal/web/` | HTTP API, rate limits, accounts, sessions, progress, and the app PostgreSQL schema. |
| `internal/catalog/` | Loads and validates versioned track manifests; defines the public catalog response. |
| `internal/runner/` | Authenticated API-to-worker transport, Docker sandbox lifecycle, and grading. Reference and incorrect solutions live in `runner_test.go`. |
| `tracks/<id>/` | A `track.json` manifest, a Dockerfile, grading fixtures, and an adapter for one language or database. |
| `compose.yaml`, `Dockerfile`, `.env.example` | Local Docker setup. The API serves the built frontend. |

## Invariants

- Run checks public examples and does not save progress. Submit requires login, runs hidden checks after the examples pass, and saves submission progress. A later failure does not unset a solved challenge.
- Keep manual mode as the default and AI hints disabled. Go Assist is opt-in and uses a local standard-library index. Keep grading fixtures and hidden results out of the public catalog; only sanitized pass/fail feedback is returned for hidden checks.
- Keep tracks data-driven. Add a track under `tracks/` without adding track-specific branches to the API or UI. Follow the [adapter contract](README.md#add-a-track), and verify each new or changed challenge with a passing solution and a plausible incorrect one.
- Code execution stays in the worker: a fresh gVisor (`runsc`) sandbox per check, no external network or app credentials, bounded resources, and a throwaway database for SQL checks. Preserve rate limits. Never fall back to `runc` for learner submissions.
- `runsc` is installed on the host running the Docker daemon, not in the worker image. Build track images on that daemon. Keep `.env` and real credentials out of Git.

## Verify changes

```sh
go test ./...
go vet ./...
(cd web && npm ci && npm run build)
```

- Grading or runner changes: `HONE_TEST_RUNTIME=runsc go test -count=1 ./internal/runner` after building the track images. `HONE_TEST_RUNTIME=runc` is only for checked-in fixtures; it does not verify gVisor isolation.
- Account or progress changes: `HONE_TEST_DATABASE='postgres://…' go test -count=1 ./internal/web` against a disposable PostgreSQL database.
- The default Go test run skips these integration suites unless their environment variables are set. See [local setup](README.md#start-locally) for Docker and gVisor commands.
