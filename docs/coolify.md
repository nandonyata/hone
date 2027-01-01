# Deploy Hone to Coolify

Run the web app and its PostgreSQL database on Coolify. Run the grading worker on a **separate Linux VM** with Docker and gVisor. Only the web app needs a public domain.

## 1. Start the worker

On the worker VM, clone this repository and check out the same revision you’ll deploy in Coolify. Follow the [gVisor setup](../README.md#1-install-gvisor-on-ubuntu-or-ubuntu-under-wsl) on that VM. Verify that `docker info --format '{{json .Runtimes}}'` lists `runsc`.

Generate a worker token with `openssl rand -hex 32`. Save it as `RUNNER_TOKEN=<value>` in `~/.hone-worker.env` on the VM, with permissions `600`. Use the same value in Coolify later.

```sh
docker build -t hone-go:1 tracks/go
docker build -t hone-postgresql:1 tracks/postgresql
docker build --target worker -t hone-worker .

docker run -d --name hone-worker --restart unless-stopped --stop-timeout 90 \
  --env-file "$HOME/.hone-worker.env" -e LISTEN_ADDR=:8081 \
  -p 127.0.0.1:8081:8081 \
  -v /var/run/docker.sock:/var/run/docker.sock \
  hone-worker
```

On the worker VM, put an HTTPS reverse proxy in front of `127.0.0.1:8081`. Use a hostname the Coolify app can resolve (for example, `runner.example.com`), a certificate it trusts, and a private network or firewall rule that allows only the Coolify server to reach that endpoint. Keep raw port `8081` and the Docker socket off the network. Set the proxy timeout for grading requests to at least 90 seconds.

## 2. Create the private database

In Coolify, add a [PostgreSQL resource](https://coolify.io/docs/databases/postgresql) on the **same destination** you’ll use for the app. Start it, leave public access disabled, and copy **Postgres URL (internal)**.

## 3. Deploy the web app

Create an application **from this Git repository** and select the [Dockerfile build pack](https://coolify.io/docs/applications/builds/dockerfile). Use these settings:

| Setting | Value |
| --- | --- |
| Branch | `main`, or the revision you intend to deploy |
| Base Directory | `/` |
| Dockerfile Location | `/Dockerfile` |
| Ports Exposes | `8080` |
| Domain | `https://hone.example.com` (point its DNS to Coolify) |

The Dockerfile’s default stage builds and serves both the frontend and API. Leave **Ports Mappings** empty; Coolify’s proxy handles public HTTPS.

In **Environment Variables**, set these as runtime values:

| Variable | Value |
| --- | --- |
| `DATABASE_URL` | The internal Postgres URL from step 2 |
| `RUNNER_URL` | The private HTTPS worker origin from step 1, such as `https://runner.example.com` (no `/grade` suffix) |
| `RUNNER_TOKEN` | The same token saved on the worker VM |
| `ALLOW_HTTP` | `0` |

Deploy. Open the public URL, sign up, then **Run** and **Submit** a challenge. If Run or Submit returns 503, check the Coolify application logs and `docker logs --tail=50 hone-worker` on the worker VM. Confirm that the app can reach the worker over HTTPS and that the image tags, Git revision, and token match.

Enable PostgreSQL backups in Coolify. Before opening the site publicly, configure per-client rate limits at the edge: the API sees the reverse proxy’s connection address, so its own IP limits may be shared by visitors.
