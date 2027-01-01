# hone
Practice code and databases by hand, so your skills stay sharp.

Hone is a practice site for keeping your programming and database skills sharp. Write code and queries yourself in a browser editor, run them, and see right away whether they pass.

Work through challenges from basic syntax to advanced topics, build real things like REST APIs, and practice writing unit tests. Solved challenges come back for review, so what you've learned stays with you.

Manual practice is the default, with no AI hints. Enable **Go Assist** in the Go editor for standard-library member suggestions and automatic imports. Type `fmt.` and choose a member to add `import "fmt"` if needed.

## Current tracks

- Go: 15 Basic, five Intermediate, five Advanced, and five Beyond challenges. The advanced sets include concurrency, fuzz-test authoring, and REST APIs with the standard library and Gin.
- PostgreSQL: 15 Basic, five Intermediate, five Advanced, and five Beyond challenges, including window functions, JSONB, transactions, indexing, and row-level security.
- Run checks the examples. Submit checks examples and hidden cases, and saves the last submission, attempt count, and solved status for signed-in users. You can browse and run examples without an account.
- Spaced review is outside the current release.

## Start locally

You need Docker with Compose and [gVisor registered as the `runsc` Docker runtime](https://gvisor.dev/docs/user_guide/quick_start/docker/). The worker also requires Docker CPU, memory, swap, and process limits.

### 1. Install gVisor on Ubuntu or Ubuntu under WSL

The Hone worker runs in a container. It asks the Docker daemon, through the Docker socket, to create each submission sandbox. `runsc` is the runtime the daemon uses to start those sandboxes, so it must be installed and registered **where the daemon runs**. Installing it inside the worker container does not register it with Docker.

If Docker Engine runs directly inside your Ubuntu WSL distro, run the commands below in that distro. If your worker uses a Docker daemon on a separate Linux VM, install gVisor on that VM instead. The web app, API, database, and worker still run in containers.

```sh
sudo apt-get update
sudo apt-get install -y ca-certificates curl gnupg
curl -fsSL https://gvisor.dev/archive.key \
  | sudo gpg --dearmor -o /usr/share/keyrings/gvisor-archive-keyring.gpg
printf 'deb [arch=%s signed-by=/usr/share/keyrings/gvisor-archive-keyring.gpg] https://storage.googleapis.com/gvisor/releases release main\n' "$(dpkg --print-architecture)" \
  | sudo tee /etc/apt/sources.list.d/gvisor.list
sudo apt-get update
sudo apt-get install -y runsc
runsc --version
```

If `runsc --version` says `command not found`, the package did not install. Check `apt-cache policy runsc` for the `storage.googleapis.com/gvisor/releases` repository and resolve any errors from `apt-get update` or `apt-get install` before continuing.

Once `runsc --version` works, register the runtime and restart Docker:

```sh
sudo runsc install
sudo systemctl restart docker
docker info --format '{{json .Runtimes}}'
```

The last command should list `runsc`. Restarting Docker may briefly interrupt other containers. For other hosts, see the [official gVisor installation guide](https://gvisor.dev/docs/user_guide/install/).

### 2. Configure and run Hone

Copy `.env.example` to `.env`:

```sh
cp .env.example .env
```

Fill in `DB_PASSWORD` and `RUNNER_TOKEN` with two distinct random hex strings (`openssl rand -hex 32` for each).

Build the track images on the same daemon that runs the worker, then start Hone:

```sh
docker build -t hone-go:1 tracks/go
docker build -t hone-postgresql:1 tracks/postgresql
docker compose up --build -d
docker compose ps
```

Open [http://localhost:8080](http://localhost:8080). For UI development, run `npm ci` and `npm run dev` in `web/`; Vite forwards API requests to port 8080.

When the Go track toolchain changes, regenerate the editor’s standard-library index using `go run ./web/tools/go-completions > web/src/goStdlib.json` from the repo root with that same Go version on Linux.

### If Run or Submit returns 503

Check whether the worker stopped:

```sh
docker compose ps -a
docker compose logs --tail=30 worker
```

If the logs say `runsc` is missing, complete step 1 and run `docker compose up -d`. If a track image is missing, build it using the commands in step 2 and run `docker compose up -d` again. The existing application database stays in place.

## Runner and deployment

The worker accepts authenticated jobs from the API and spawns a fresh sandbox per check. Sandboxes run as an unprivileged user with no external network, a read-only image, capped temporary disks, no Docker socket or application credentials, and CPU, memory, process, output, and wall-clock limits. PostgreSQL starts inside its SQL sandbox and is discarded after the check. The API rate-limits by client IP and account; the worker caps simultaneous jobs. The Compose database and runner use distinct private networks.

Compose is for local development. For public hosting, keep the worker and its Docker daemon on a dedicated VM with one worker per daemon, separate from the app and its database. Keep the worker endpoint private and use HTTPS for cross-host traffic. Set `RUNNER_URL` and a matching `RUNNER_TOKEN`, serve the API over HTTPS with `ALLOW_HTTP=0`, and enforce client-IP throttling at the edge if you use a reverse proxy. The API uses the connection address for rate limits and does not trust forwarded headers.

See [Deploy Hone to Coolify](docs/coolify.md) for the Coolify settings and worker setup.

## Add a track

1. Create `tracks/<id>/track.json` using an existing track as a template. Pick a browser syntax ID, a filename, and a local runner image tag. Challenges have descriptions, starters, levels, examples, and server-only public and hidden checks. Use `setup_file` for a fixture stored relative to the track directory; only that check's setup is sent to its sandbox. Keep grading fixtures out of the sandbox image. PostgreSQL queries are read-only by default; use `write` for one statement with an explicit state check or `script` for a multi-statement exercise, granting only the fixture privileges the task needs.
2. Build a trusted image for the track and place it on the worker’s Docker daemon. Use `/work` for writes; the image must support UID/GID `10001` and must not declare any volumes. Preinstall compilers, runtimes, database tools, or framework dependencies in the image.
3. Implement the image entry point: read the learner’s source from stdin; take `settings`, `input`, `setup`, and `check` as four positional arguments. Print the result on stdout (exit `0`), report learner errors on stderr (exit `10`), or report adapter/setup errors on stderr (exit `11`). Hone trims outer whitespace and compares stdout against `want`, which stays outside the sandbox.
4. Restart the API and worker with the new manifest. Neither the API nor the UI needs a track-specific code change. Monaco uses plain text when no syntax definition is available.

## Verify

```sh
go test ./...
HONE_TEST_RUNTIME=runsc go test -count=1 ./internal/runner
HONE_TEST_DATABASE='postgres://…' go test -count=1 ./internal/web
cd web && npm ci && npm run build
```

The runner suite checks each challenge with a reference solution and an incorrect solution. It also checks workspace isolation, networking, timeouts, and output limits. `HONE_TEST_RUNTIME=runc` is available for running the checked-in fixtures only when gVisor is unavailable; the live worker still requires `runsc`. Use a disposable application PostgreSQL database for the account integration test.
