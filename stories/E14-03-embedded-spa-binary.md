# E14.3 — Embedded SPA single binary

| Field | Value |
|---|---|
| **Epic** | E14 — Ops & Hardening |
| **Milestone** | M4 |
| **Points** | 2 |
| **Depends on** | E0.1, E0.2, E0.7, E7.10 |
| **Blocks** | — |
| **Plan refs** | §3 (Infrastructure: single production binary), §16, §18 (Deploy), D9 |
| **Area** | infra / backend |
| **Status** | Done |

> **Revised 2026-11-19 (planned): content the binary needs.** If you embed `content/` rather than copy it, include `content/names` as well as `content/narration`: `cmd/seed` reads it, and after [E1.7](E1-07-lore-aligned-generation.md) it holds `teams.yaml` (sponsors, mascots, parks, league names) beside `first.txt`, `last.txt` and `nicknames.txt`. Any future in-season replacement of a removed player would also generate names from it on the server.

## User story

As an operator, I want one Go binary (and one container image) that serves the Vue SPA, the REST API and the SSE streams, so that production deploys are a single artifact plus a persistent volume for the SQLite DB file.

## Context

**Revised 2026-11-20 (implemented):** how the code differs from the text below. Build, routes and headers: [docs/ops/deploy.md](../docs/ops/deploy.md).
- **`config/` and `content/` are copied into the image, not embedded** (the story left it open): the loaders read directories, content is a deploy-time change, and `content/names` comes along with the rest, as the 2026-11-19 note asks. The artifact is the image; run the bare binary with those directories beside it.
- **Handler:** `internal/api/spa.go`, registered as `GET /` after every other route, only when `Deps.SPA` is set; otherwise only `GET /{$}` answers, with the plain message. `/api`, `/metrics` and `/debug` get the API's JSON 404. A non-`GET` to a path nothing handles still gets the mux's JSON 405.
- **`SPA_DIR`** (config) serves a directory instead of the embedded app; `cmd/server/spa.go` picks (`SPA_DIR`, else embedded, else none) and the startup line logs `web_app` and `version` (`-X main.version`).
- **Not done:** precompressed `.br`/`.gz` (optional; Vite makes none, and compression is the proxy's job).
- **Image** `deploy/Dockerfile` (node:22-alpine, not 20: the project is on Node 24 locally and 22 is the LTS in the dev Compose). `.dockerignore` no longer excludes all of `web/`, only `node_modules`, `dist` and test output.
- **Verified:** handler tests on an `fstest.MapFS`; the real embedded binary (17 MB) run by hand on a port of its own, with `curl` for the headers and the new Playwright spec `web/e2e/prod.spec.ts` (`npm run test:e2e:prod`, skipped without `PROD_URL`): the app loads under its CSP with no console errors, a `snapshot` arrives on the live stream, deep links and 404s behave. **Not verified here:** the Docker image itself (no Docker daemon in this environment), so its size, user and the new CI steps (build, size and user checks, run, Playwright) have not run; they are in the `docker` job, which is not part of the required `ci` check until they have.

D9: modular monolith, one Go binary. §3: "Single production binary option: build Vue -> embed `dist/` via `embed.FS` -> one Go binary serves API, SSE streams and SPA." §18: "Production: one container with embedded SPA + managed Postgres." Since 2026-11-06 storage is SQLite (README working assumption 10), so production is one container with the embedded SPA and the DB file on a persistent volume (`DATABASE_PATH`, e.g. `/data/baseball.db`); there is no database service. In development, Vite's dev server still serves the frontend with a proxy to the Go server (E0.1/E0.2). Embedding is for production builds only.

Repository layout (§16): `cmd/server/`, `web/` (Vue 3 + Vite + TS), `deploy/` (Dockerfiles, compose). Routes the SPA must not shadow: `/api/v1/*` (REST + `/api/v1/stream/*`), `/healthz`, `/readyz`, `/metrics`, `/debug/pprof/*`. Frontend routes (§15.1): `/`, `/games/:id`, `/games/:id/replay`, `/schedule`, `/standings`, `/teams/:id`, `/players/:id`, `/leaders`, `/admin`. These are history-mode deep links that must return `index.html`.

## Scope

- [x] `web/embed.go` (Go file in the `web` dir, package `web`) with `//go:embed all:dist` and `var Dist embed.FS`, behind build tag `embedspa`. A stub file without the tag exposes an empty FS, so `go build ./...` and `go test ./...` work without a frontend build.
- [x] `internal/api/spa.go`: SPA handler mounted at `/` (lowest priority):
  - Serves existing files from `dist` (`fs.Sub(web.Dist, "dist")`).
  - Unknown non-API paths without a file extension return `index.html` (history-mode fallback).
  - Paths under `/api/` never fall back. Unknown API routes return the E0.7 JSON 404.
  - Unknown asset paths (with extension, e.g. `/assets/missing.js`) return 404, not `index.html`.
- [x] Cache headers: hashed assets under `/assets/` get `Cache-Control: public, max-age=31536000, immutable`. `index.html` gets `Cache-Control: no-cache`. Serve precompressed `.br`/`.gz` if Vite produces them (optional).
- [x] Security headers on SPA responses: `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`, and a basic CSP (`default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'`).
- [x] When the binary is built without the tag, or `SPA_DIR` is set, serve from disk (`os.DirFS(SPA_DIR)`) for local testing of the prod build. If neither exists, `/` returns a plain message pointing to the Vite dev server.
- [x] Makefile: `make build` runs `npm ci && npm run build` in `web/`, then `go build -tags embedspa -o bin/server ./cmd/server`.
- [x] `deploy/Dockerfile`, multi-stage: `node:20-alpine` builds `web/dist` -> `golang:1.23` builds with `CGO_ENABLED=0 -tags embedspa -trimpath -ldflags "-s -w -X main.version=$(git describe)"` -> `gcr.io/distroless/static` (non-root) with the binary only (the `modernc.org/sqlite` driver is pure Go, so a static binary works). Declare `/data` as the volume for the DB file and make it writable by the non-root user. Also copy `content/` and `config/`, or embed them (decide and document; embedding `content/narration` and `config/*.yaml` is recommended for a true single artifact).
- [x] Vite `base: '/'`. The frontend API client uses relative URLs (`/api/v1/...`) so the same build works behind any host.

## Out of scope

- TLS/HTTP2 termination ([E5.5](E5-05-streaming-server-config.md) reverse proxy).
- CI image publishing pipeline beyond the existing Docker build step ([E0.3](E0-03-ci-pipeline.md)).
- CDN hosting of assets.

## Technical notes

- **Packages / files:** `web/embed.go`, `web/embed_stub.go`, `internal/api/spa.go`, `Makefile`, `deploy/Dockerfile`.
- **Gotcha:** `//go:embed` cannot reference parent directories, so the embed directive must live in a Go file inside `web/`. Exclude `web/node_modules` from the Go module view. `node_modules` has no `.go` files, but make sure `go vet ./...` does not crawl it (`./web` contains only the two Go files).
- **Gotcha:** `all:` prefix is needed so files beginning with `_` or `.` (some Vite chunks) are embedded.
- **Gotcha:** route precedence with Go 1.22+ `ServeMux`: register `/api/v1/...` patterns explicitly, and register the SPA as `GET /`. More specific patterns win automatically.

## Acceptance criteria

- [x] `make build` produces a single `bin/server`. Running it with only `DATABASE_PATH` and `ADMIN_TOKEN` (no other services) serves the SPA at `/`, the API at `/api/v1/*`, and streams at `/api/v1/stream/*`.
- [x] Deep link `GET /games/abc123` returns `index.html` (200, `text/html`). `GET /api/v1/nope` returns a JSON 404 (E0.7 format). `GET /assets/nope.js` returns 404.
- [x] Hashed assets have the immutable cache header. `index.html` has `no-cache`.
- [ ] The Docker image runs as non-root, contains no Node runtime, and is < 50 MB. (By construction and in CI; not built here.)
- [ ] Playwright smoke against the container: Live Board loads and receives SSE events (`snapshot` arrives). (Passes against the binary; the container run is in CI.)
- [x] `go test ./...` passes without a frontend build (stub FS).

## Test plan

- Handler tests with an `fstest.MapFS` standing in for `dist`: fallback rules, API exclusion, cache headers.
- CI job: build the image and run the Playwright smoke test.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
