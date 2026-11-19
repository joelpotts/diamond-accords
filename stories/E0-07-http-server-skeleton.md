# E0.7 — HTTP server skeleton, error format, health, admin token *(added)*

| Field | Value |
|---|---|
| **Epic** | E0 — Project Foundation |
| **Milestone** | M1 (needed by M2) |
| **Points** | 2 |
| **Depends on** | E0.1, E0.4, E0.5 |
| **Blocks** | E3.5, E5.3, E5.4, E5.5, E6.5, E6.7, E11.7, E12.6, E14.1, E14.2, E14.5, E7.7, E7.10, E14.3 |
| **Plan refs** | §3 (HTTP routing), §4.2 (API), §14, §11.6 (server settings), §18 (Health, Logging) |
| **Area** | backend |
| **Status** | Done |

## User story

As a backend developer, I want a standard-library HTTP server with versioned routing, a uniform JSON error format, request logging, panic recovery, health endpoints and an admin-token guard so that every later endpoint story only has to write its handler.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/api`:
- **Admin routes** are registered one by one with `s.admin(pattern, h)` (wrapped in `RequireAdmin`), not mounted with `http.StripPrefix`. Normal routes use `s.handle`, stream routes `s.stream` (see the comment on `api.New`).
- **Write deadlines:** every request gets a 30 s write deadline in the router (stream routes lift it), because Go doesn't reset deadlines between requests on a kept-alive connection. Normal routes also get a 30 s context timeout.
- **404/405** come from rewriting `ServeMux`'s own responses into JSON (the `Allow` header is kept).
- **`/readyz` failure body** is `{"status":"unavailable","checks":{"db":"fail"}}`; errors are logged, not returned. `/healthz` returns `{"status":"ok"}`.
- **`ReadinessCheck`** helper: `api.Check(name, fn)`. `/api/v1/version` returns `engineVersion`, `goVersion` and `revision`.
- **Middleware** shares one `statusWriter` (with `FlushError` and `Unwrap`); `Logger` logs a panicking request as 500 before re-panicking to `Recover`. The request logger is in `httpx.Logger(ctx)`.

The plan's backlog has no story for the HTTP foundation. This story supplies it, using only details from the plan body:

- **Routing (§3):** use `net/http` `ServeMux` with method + path patterns (Go 1.22+), e.g. `mux.HandleFunc("GET /api/v1/games/{id}", h)` and `r.PathValue("id")`. Avoid frameworks. chi is the plan's fallback only if middleware ergonomics become painful.
- **Base path (§14):** `/api/v1`, JSON. **Admin routes require `Authorization: Bearer <ADMIN_TOKEN>`.**
- **Error format (§14):** `{ "error": { "code": "not_found", "message": "…" } }`. Pagination is cursor-based on `seq` for events and `limit`/`offset` elsewhere. The shared parsing helper is defined here, and endpoints use it later.
- **Health (§18):** `/healthz` reports process liveness. `/readyz` reports that the DB is reachable and the scheduler is running. Before the scheduler exists, use a pluggable readiness-check list. `/metrics` comes in E14.1.
- **Logging (§18):** slog JSON with `game_id`, `season_id` and `seq` attributes where relevant (helpers from E0.4).
- **Streaming constraint (§11.6, E5.5):** SSE routes must not be killed by a global `WriteTimeout`. Design the server now so stream routes can opt out: either leave `WriteTimeout` at 0 and apply per-route deadlines with `http.ResponseController`, or set a timeout handler only on non-stream routes. Middleware must not wrap `ResponseWriter` in a way that hides `http.Flusher` and `Unwrap()`.
- **Admin auth:** a single bearer token (README working assumption 5). E14.5 hardens it later (constant-time compare is required already, plus rate limiting, rotation, and `pprof` behind auth).
- **Separate DTOs:** the API never exposes hidden attributes to non-admin clients (§5.2). This story sets up the convention that `internal/api` handlers return DTO structs, never `domain` types directly.

## Scope

- [x] `internal/api`: `api.New(deps Deps) http.Handler` builds the mux. `Deps` holds the logger, config, store (optional) and readiness checks. Later stories add hub, runner manager and league.
- [x] Route groups:
  - `GET /healthz` returns `200 {"status":"ok"}` always while the process is up.
  - `GET /readyz` runs every registered `ReadinessCheck` (`Name() string; Check(ctx) error`) with a short timeout. All OK returns `200 {"status":"ready","checks":{...}}`. Otherwise it returns `503` with the failing check names. The first check is the DB `Ping` (E0.5).
  - `/api/v1/...` public sub-mux (empty for now except a `GET /api/v1/version` returning build info and the engine version once E2.10 lands).
  - `/api/v1/admin/...` sub-mux wrapped in `RequireAdmin`.
  - Unknown routes return the JSON 404 error, and method mismatches return the JSON 405 error, instead of ServeMux's plain-text defaults.
- [x] Error helpers in `internal/api/httpx` (or `api/errors.go`):
  ```go
  type APIError struct { Status int; Code, Message string }
  func WriteError(w http.ResponseWriter, r *http.Request, err error) // maps APIError / unknown → 500 "internal"
  func WriteJSON(w http.ResponseWriter, status int, v any)
  ```
  Standard codes: `bad_request`, `unauthorized`, `forbidden`, `not_found`, `method_not_allowed`, `conflict`, `unavailable`, `internal`. 500 responses never leak internal error text. The real error is logged.
- [x] Shared query parsing: `ParseLimitOffset(r, defaultLimit, maxLimit)` and `ParseCursor(r, "after")`, both returning `bad_request` on invalid input.
- [x] Middleware, as plain `func(http.Handler) http.Handler` chained in a fixed order: `Recover` → `RequestID` → `Logger` → routes.
  - `Recover`: catches panics, logs the stack at error level, and returns the JSON 500 if no headers were written yet.
  - `RequestID`: reads `X-Request-ID` or generates one, sets the response header, and stores it in the context.
  - `Logger`: one slog line per request with method, path pattern, status, bytes, duration and request_id. The response-writer wrapper implements `Unwrap() http.ResponseWriter` so `http.ResponseController` still reaches `Flush`/`SetWriteDeadline`.
  - `RequireAdmin`: requires `Authorization: Bearer <token>`. It compares with `crypto/subtle.ConstantTimeCompare`. A missing or malformed header returns 401 `unauthorized` (with a `WWW-Authenticate: Bearer` header), and a wrong token returns 401 too. If `ADMIN_TOKEN` is unset in dev, admin routes return 503 `unavailable` ("admin disabled") instead of being open.
- [x] `cmd/server`: builds `http.Server{Addr, Handler, ReadHeaderTimeout: 5s, IdleTimeout: 120s}`. `WriteTimeout` is left at 0 on purpose (comment referencing E5.5), and non-stream routes get per-handler timeouts. Start/stop on SIGINT/SIGTERM with `srv.Shutdown(ctx)` (basic; E14.2 extends it).
- [x] A sample admin route `GET /api/v1/admin/ping` returning `{"ok":true}` to prove the guard works.

## Out of scope

- SSE handlers and the stream-route server config: E5.3, E5.4, E5.5.
- Real REST endpoints: E3.5, E6.5, E6.7, E12.6, E11.7.
- `/metrics` and pprof: E14.1.
- Token rotation, rate limiting and audit logging: E14.5.
- Full graceful shutdown (scheduler stop, runner flush): E14.2.
- OpenAPI spec and generated TS client (optional per §3): it can be added to E7.10/E12.6.

## Technical notes

- **Packages / files:** `internal/api/server.go` (mux assembly), `internal/api/httpx/{errors,json,params}.go`, `internal/api/middleware/{recover,requestid,logger,admin}.go`, `cmd/server/main.go`.
- **Config:** `HTTP_ADDR`, `ADMIN_TOKEN`, `LOG_*` (E0.4).
- **Gotchas:**
  - With Go's ServeMux, `/api/v1/admin/` must be mounted as a sub-handler with `http.StripPrefix`, or each admin route must be wrapped individually. Choose one approach and document it, since later stories copy the pattern.
  - Panic recovery must not swallow `http.ErrAbortHandler`. Re-panic it.
  - Don't buffer responses in middleware. It would break SSE.

## Acceptance criteria

- [x] `GET /healthz` returns 200 JSON. `GET /readyz` returns 200 when the DB is up, and 503 with `{"error":{"code":"unavailable",...}}` or a check-list body naming `db` when the DB ping fails (e.g. the store is closed or the file is unreadable).
- [x] `GET /api/v1/does-not-exist` returns 404 with body exactly shaped as `{"error":{"code":"not_found","message":"..."}}` and `Content-Type: application/json`. A wrong method returns 405 `method_not_allowed` in the same shape.
- [x] A handler that panics returns 500 `{"error":{"code":"internal","message":"internal server error"}}`. The server keeps serving, and the stack is logged.
- [x] `GET /api/v1/admin/ping` without a header, with `Bearer wrong` or with `Basic ...` returns 401 `unauthorized`. With the correct bearer token it returns 200. With `ADMIN_TOKEN` unset it returns 503.
- [x] Every request produces exactly one structured log line containing `request_id`, `method`, `status` and `duration_ms`. Responses carry `X-Request-ID`.
- [x] A test handler wrapped in all middleware can call `http.NewResponseController(w).Flush()` and `SetWriteDeadline` without `ErrNotSupported`, which proves SSE compatibility.
- [x] `ParseLimitOffset` rejects negative or non-numeric values with 400 `bad_request` and clamps to `maxLimit`.

## Test plan

- `httptest` table tests for each route and status above, each middleware, and the parsing helpers.
- Readiness test with a fake failing check, so no DB is needed.
- Manual: `curl -i` the endpoints against `make dev`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
