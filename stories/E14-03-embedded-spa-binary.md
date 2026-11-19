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
| **Status** | To do |

> **Revised 2026-11-19 (planned): content the binary needs.** If you embed `content/` rather than copy it, include `content/names` as well as `content/narration`: `cmd/seed` reads it, and after [E1.7](E1-07-lore-aligned-generation.md) it holds `teams.yaml` (sponsors, mascots, parks, league names) beside `first.txt`, `last.txt` and `nicknames.txt`. Any future in-season replacement of a removed player would also generate names from it on the server.

## User story

As an operator, I want one Go binary (and one container image) that serves the Vue SPA, the REST API and the SSE streams, so that production deploys are a single artifact plus a persistent volume for the SQLite DB file.

## Context

D9: modular monolith, one Go binary. §3: "Single production binary option: build Vue -> embed `dist/` via `embed.FS` -> one Go binary serves API, SSE streams and SPA." §18: "Production: one container with embedded SPA + managed Postgres." Since 2026-11-06 storage is SQLite (README working assumption 10), so production is one container with the embedded SPA and the DB file on a persistent volume (`DATABASE_PATH`, e.g. `/data/baseball.db`); there is no database service. In development, Vite's dev server still serves the frontend with a proxy to the Go server (E0.1/E0.2). Embedding is for production builds only.

Repository layout (§16): `cmd/server/`, `web/` (Vue 3 + Vite + TS), `deploy/` (Dockerfiles, compose). Routes the SPA must not shadow: `/api/v1/*` (REST + `/api/v1/stream/*`), `/healthz`, `/readyz`, `/metrics`, `/debug/pprof/*`. Frontend routes (§15.1): `/`, `/games/:id`, `/games/:id/replay`, `/schedule`, `/standings`, `/teams/:id`, `/players/:id`, `/leaders`, `/admin`. These are history-mode deep links that must return `index.html`.

## Scope

- [ ] `web/embed.go` (Go file in the `web` dir, package `web`) with `//go:embed all:dist` and `var Dist embed.FS`, behind build tag `embedspa`. A stub file without the tag exposes an empty FS, so `go build ./...` and `go test ./...` work without a frontend build.
- [ ] `internal/api/spa.go`: SPA handler mounted at `/` (lowest priority):
  - Serves existing files from `dist` (`fs.Sub(web.Dist, "dist")`).
  - Unknown non-API paths without a file extension return `index.html` (history-mode fallback).
  - Paths under `/api/` never fall back. Unknown API routes return the E0.7 JSON 404.
  - Unknown asset paths (with extension, e.g. `/assets/missing.js`) return 404, not `index.html`.
- [ ] Cache headers: hashed assets under `/assets/` get `Cache-Control: public, max-age=31536000, immutable`. `index.html` gets `Cache-Control: no-cache`. Serve precompressed `.br`/`.gz` if Vite produces them (optional).
- [ ] Security headers on SPA responses: `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`, and a basic CSP (`default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'`).
- [ ] When the binary is built without the tag, or `SPA_DIR` is set, serve from disk (`os.DirFS(SPA_DIR)`) for local testing of the prod build. If neither exists, `/` returns a plain message pointing to the Vite dev server.
- [ ] Makefile: `make build` runs `npm ci && npm run build` in `web/`, then `go build -tags embedspa -o bin/server ./cmd/server`.
- [ ] `deploy/Dockerfile`, multi-stage: `node:20-alpine` builds `web/dist` -> `golang:1.23` builds with `CGO_ENABLED=0 -tags embedspa -trimpath -ldflags "-s -w -X main.version=$(git describe)"` -> `gcr.io/distroless/static` (non-root) with the binary only (the `modernc.org/sqlite` driver is pure Go, so a static binary works). Declare `/data` as the volume for the DB file and make it writable by the non-root user. Also copy `content/` and `config/`, or embed them (decide and document; embedding `content/narration` and `config/*.yaml` is recommended for a true single artifact).
- [ ] Vite `base: '/'`. The frontend API client uses relative URLs (`/api/v1/...`) so the same build works behind any host.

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

- [ ] `make build` produces a single `bin/server`. Running it with only `DATABASE_PATH` and `ADMIN_TOKEN` (no other services) serves the SPA at `/`, the API at `/api/v1/*`, and streams at `/api/v1/stream/*`.
- [ ] Deep link `GET /games/abc123` returns `index.html` (200, `text/html`). `GET /api/v1/nope` returns a JSON 404 (E0.7 format). `GET /assets/nope.js` returns 404.
- [ ] Hashed assets have the immutable cache header. `index.html` has `no-cache`.
- [ ] The Docker image runs as non-root, contains no Node runtime, and is < 50 MB.
- [ ] Playwright smoke against the container: Live Board loads and receives SSE events (`snapshot` arrives).
- [ ] `go test ./...` passes without a frontend build (stub FS).

## Test plan

- Handler tests with an `fstest.MapFS` standing in for `dist`: fallback rules, API exclusion, cache headers.
- CI job: build the image and run the Playwright smoke test.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
