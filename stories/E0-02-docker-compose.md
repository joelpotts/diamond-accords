# E0.2 — Docker Compose stack

| Field | Value |
|---|---|
| **Epic** | E0 — Project Foundation |
| **Milestone** | M1 |
| **Points** | 1 |
| **Depends on** | E0.1 |
| **Blocks** | E14.3 |
| **Plan refs** | §3 (Infrastructure), §18 (Deploy), §19.2 (E0.2) |
| **Area** | infra |
| **Status** | Done |

## User story

As a developer, I want `docker compose up` to start the Go server and the Vue dev server in containers so that I can run a reproducible stack, and check the server image, without installing Go or Node locally.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **Runtime image:** `gcr.io/distroless/static-debian12:nonroot`. It holds `/app/server`, `/app/seed`, `config/` and `content/` (the server reads both at run time). `/data` is created in the image owned by the nonroot user (65532), so a new named volume starts out writable by it. The image is 22 MB.
- **Build:** `golang:1.23` with `GOTOOLCHAIN=local`. `go.mod` names toolchain go1.27.3 for local work; without this the build would download it. Building with 1.23 also checks the language pin in CI. BuildKit cache mounts keep module and build caches between builds.
- **`seed` is in the image** so the stack can be seeded without Go: `make compose-seed` runs it in a one-off container on the same volume.
- **`web` uses `node:22`**, not `node:20`: `web/package.json` requires Node ^22.18.
- **The Vite proxy target** was already configurable (`VITE_API_TARGET`, added for the mock server in E7.1), so `web/vite.config.ts` didn't change.
- **Settings:** the compose file passes `APP_ENV`, `LOG_LEVEL`, `LOG_FORMAT`, `ADMIN_TOKEN`, `DEMO_GAMES` and `DEMO_PACE` with defaults (`${VAR:-default}`), so `deploy/.env` is optional. Compose reads it from `deploy/` because the file sets `name: baseball-sim` and a `..` build context.
- **Added a `proxy` profile:** Caddy 2 with `deploy/Caddyfile` on https://localhost. E5.5's HTTP/2 check needed it, and it now passes.
- **Makefile:** `compose-up`, `compose-down` and `compose-seed`. CI's docker job now always builds the image.
- **Checked 2026-11-10 on macOS (Docker 29.9):**
  - build: 38 s cold, about 1 s warm with no change;
  - `/healthz` 200;
  - the app on :5173 proxying `/api` and the SSE streams to the server container;
  - demo games recovered after `down`/`up`;
  - 30 teams after `down`/`up`, none after `down -v`.
  - Linux wasn't tried.

The plan's infrastructure (§3, §18) uses **Docker + Docker Compose** for local development. Compose files live in `deploy/` (§16).

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (D8 revised, README working assumption 10). The database is a single file opened by the server, so there is no `postgres` service, no healthcheck to wait on, no `psql` target and no DB credentials. Compose now has two services, `server` and `web`, with the DB file on a named volume. Docker is optional for local development: `go run ./cmd/server` plus `npm run dev` works with no services running. This story no longer provides the database, so E0.5 and E1.6 do not depend on it. Points dropped from 2 to 1.

Production is a single container with the SPA embedded and the DB file on a persistent volume (E14.3, E14.4). Working assumption 8 (README): hosting is a single VPS or container, with HTTP/2 via a reverse proxy. Local dev does not need TLS or HTTP/2.

## Scope

- [x] `deploy/docker-compose.yml` with these services:
  - `server`: built from `deploy/Dockerfile.server` (multi-stage: `golang:1.23` build with `CGO_ENABLED=0` → `gcr.io/distroless/static` or `alpine` runtime; the `modernc.org/sqlite` driver is pure Go, so no C toolchain is needed). Named volume `dbdata` mounted at `/data`, with `DATABASE_PATH=/data/baseball.db`. Gets `HTTP_ADDR`, `LOG_LEVEL`, `LOG_FORMAT` and `ADMIN_TOKEN` from env (see E0.4), with a committed `deploy/.env.example` template. Port `8080`.
  - `web`: `node:20` image running `npm ci && npm run dev -- --host` with `web/` bind-mounted. Vite's proxy target is set through an env var (e.g. `VITE_API_TARGET=http://server:8080`) so it works both inside Compose and on the host. Port `5173`.
- [x] Make the Vite proxy target configurable in `web/vite.config.ts`. It defaults to `http://localhost:8080`.
- [x] Makefile targets: `compose-up` and `compose-down`.
- [x] `.dockerignore` excluding `web/node_modules`, `web/dist`, `data/` (local DB files) and binaries.
- [x] README section: "Run with Docker", noting that Docker is optional.

## Out of scope

- Production image with the embedded SPA: E14.3.
- Running migrations on start: E0.5 (embedded goose migrations).
- Reverse proxy, TLS and HTTP/2: E5.5, E14.x.
- Backups: E14.4.

## Technical notes

- **Packages / files:** `deploy/docker-compose.yml`, `deploy/Dockerfile.server`, `deploy/.env.example`, `.dockerignore`, `web/vite.config.ts`.
- **Config:** `DATABASE_PATH=/data/baseball.db` inside the container (E0.4; the default outside Docker is `data/baseball.db`).
- **Gotchas:** run the compose file from the repo root with `-f deploy/docker-compose.yml`, or set `name:` plus a `context: ..` build context. Bind-mounting `node_modules` from a macOS host breaks native modules, so use an anonymous volume for `/app/node_modules`. Do not bind-mount a host DB file into the container on macOS: SQLite WAL locking over the Docker Desktop file share is unreliable, so use the named volume. The distroless image runs as a non-root user, so the volume directory must be writable by it. The server container must not need the Go toolchain at runtime.
- Keep the server image small. It will later carry the embedded SPA (E14.3).

## Acceptance criteria

- [x] From a clean checkout, `cp deploy/.env.example deploy/.env && docker compose -f deploy/docker-compose.yml up --build` starts `server` and `web`.
- [x] `curl localhost:8080/healthz` returns 200, and `http://localhost:5173` serves the Vue app, which proxies `/api` to the server container.
- [x] Data in the DB file survives `docker compose down` and `up` (named volume). `down -v` wipes it.
- [x] The server image builds with `CGO_ENABLED=0` in under ~2 minutes on a warm cache, and the runtime image contains no Go toolchain.

## Test plan

- Manual smoke test of the commands above on macOS and Linux.
- E0.3 CI builds the Docker image (`docker build -f deploy/Dockerfile.server .`) to catch Dockerfile regressions.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
