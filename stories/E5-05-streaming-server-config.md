# E5.5 — Server config for streaming

| Field | Value |
|---|---|
| **Epic** | E5 — Realtime / SSE |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E0.7, E0.4, E5.3, E5.4, E5.1 |
| **Blocks** | E5.6, E14.2 |
| **Plan refs** | §3 (Infrastructure), §11.1, §11.6 (server settings), §18 (Deploy), D7 |
| **Area** | backend / infra |
| **Status** | Done |

## User story

As an operator, I want the HTTP server and reverse proxy configured so that SSE connections stay open, flush immediately, share one HTTP/2 connection per browser, and close cleanly on shutdown.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below. Parts were built with E5.3/E5.4 (per-write deadlines, `SSE_*` config, `RegisterOnShutdown(hub.Close)`, `Unwrap` on writers).
- **Timeouts:** `api.NewHTTPServer(addr, handler)` sets `ReadHeaderTimeout` 10 s, `ReadTimeout` 30 s, `WriteTimeout` 30 s and `IdleTimeout` 120 s; `cmd/server` and the tests use it.
  - The API's own per-request write deadline in `ServeHTTP` was removed. It existed only because `WriteTimeout` was 0, and net/http now sets a fresh deadline per request from `WriteTimeout`.
- **What protects streams:**
  - **Write deadline:** the stream route lifts it, and every stream write sets its own (`SSE_WRITE_TIMEOUT`). A mutation check showed the per-write deadline alone keeps a stream alive; the lift only matters before the first write.
  - **`ReadTimeout`:** it can't cut a stream off. net/http clears the read deadline itself before its background read (`connReader.startBackgroundRead`), so no read-deadline lift was added. A test confirms a stream outlives both timeouts many times over.
- **Shutdown comment:** streams write `: shutdown` before closing when the hub shuts down.
- **Config:** `HUB_SUBSCRIBER_BUFFER` (256), `HUB_RING_SIZE` (500), and `TLS_CERT_FILE` / `TLS_KEY_FILE` (both or neither). With TLS set, the server uses `ListenAndServeTLS`, and Go serves HTTP/2 itself.
- **Samples and docs:** `deploy/Caddyfile` and `deploy/nginx.conf.example`, with `gzip off` for event streams in nginx and no `encode` in Caddy, plus `docs/ops/streaming.md`.
- **Not verified here:** the Caddy check through the compose `proxy` profile needs Docker Compose (E0.2), and the Docker daemon was not running. It's left open.
- **Revised 2026-11-10 (implemented):** checked with E0.2's Compose `proxy` profile (Caddy 2 with `deploy/Caddyfile`): `curl -skN --http2 https://localhost/api/v1/stream/live` was HTTP/2, with the `snapshot` after 8 ms and 9 events in 4 s.
- **Tests** (`internal/api/serverconfig_test.go`, real `http.Server`s):
  - a stream outlives 300 ms timeouts for 2 s under `-short` (2 s timeouts for 10 s otherwise);
  - a normal route past `WriteTimeout` fails;
  - a client that stops reading at the TCP level is cut off;
  - `Shutdown` with 50 streams open takes milliseconds, each stream gets `: shutdown`, and goroutines return to baseline;
  - stream headers, and no gzip.

SSE streams are long-lived responses. Default server and proxy settings break them in several ways:

- A global `http.Server.WriteTimeout` kills every stream after N seconds. §11.6: "disable `WriteTimeout` for stream routes (use `http.ResponseController.SetWriteDeadline` per write instead), and make graceful shutdown close all subscriber channels."
- nginx buffers proxied responses unless `X-Accel-Buffering: no` is set or `proxy_buffering off`.
- Over HTTP/1.1, browsers allow ~6 connections per domain shared across tabs. **Production must serve HTTP/2** (TLS via a reverse proxy such as Caddy or nginx, or Go's built-in TLS server) so SSE connections share one TCP connection (§3, §11.1).
- `http.Server.Shutdown` waits for connections to go idle. SSE handlers never go idle, so streams must be closed explicitly (via `hub.Close()` and `Server.RegisterOnShutdown`), or shutdown always hits its timeout.

Assumption (README #8): hosting is a single VPS/container with the SQLite file on a persistent volume, with HTTP/2 via a reverse proxy.

## Scope

- [x] `http.Server` settings in `cmd/server`: `ReadHeaderTimeout` 10 s, `ReadTimeout` 30 s, `IdleTimeout` 120 s, `WriteTimeout` 30 s for normal routes. Stream handlers clear it at the start with `rc.SetWriteDeadline(time.Time{})` and then set a per-write deadline (`SSE_WRITE_TIMEOUT`, default 10 s) before each write.
- [x] Shared SSE helper (`internal/api/sse.go`) owns this. E5.3 and E5.4 both use it.
- [x] Ensure middleware compatibility: response-writer wrappers implement `Unwrap() http.ResponseWriter`. Compression middleware (if any) skips `text/event-stream`. `http.TimeoutHandler` is not applied to `/api/v1/stream/*`.
- [x] Graceful stream close: `srv.RegisterOnShutdown(hub.Close)` so all subscriber channels close and handlers return. Handlers may write a final comment `: shutdown\n\n` before returning. Browsers reconnect after `retry: 3000`.
- [x] Optional direct TLS: when `TLS_CERT_FILE` and `TLS_KEY_FILE` are set, use `ListenAndServeTLS` (Go enables HTTP/2 automatically). Otherwise plain HTTP for the proxy.
- [x] Reverse proxy samples in `deploy/`:
  - `deploy/Caddyfile`: `reverse_proxy server:8080 { flush_interval -1 }`, automatic TLS, HTTP/2.
  - `deploy/nginx.conf.example`: `http2 on`, `proxy_buffering off`, `proxy_cache off`, `proxy_read_timeout 1h`, `proxy_http_version 1.1`, `proxy_set_header Connection ""`.
- [x] Config via E0.4 env: `SSE_WRITE_TIMEOUT`, `SSE_KEEPALIVE` (20s), `SSE_REPLAY_LIMIT` (1000), `HUB_SUBSCRIBER_BUFFER` (256), `HUB_RING_SIZE` (500), `TLS_CERT_FILE`, `TLS_KEY_FILE`.
- [x] Short ops note in `docs/ops/streaming.md` (proxy requirements, HTTP/2 check, `curl -N` recipe).

## Out of scope

- Full process shutdown orchestration (scheduler stop, runner flush, recovery marking) in [E14.2](E14-02-graceful-shutdown.md). This story only makes streams closable.
- Metrics for streams ([E14.1](E14-01-metrics-dashboards.md)).
- Embedded SPA serving ([E14.3](E14-03-embedded-spa-binary.md)).
- Multi-instance / CDN streaming (§11.8). This is a future path, not a story.

## Technical notes

- **Packages / files:** `cmd/server/main.go`, `internal/api/sse.go`, `internal/config`, `deploy/Caddyfile`, `deploy/nginx.conf.example`.
- **Per-write deadline pattern:**
  ```go
  rc := http.NewResponseController(w)
  _ = rc.SetWriteDeadline(time.Time{}) // clear server WriteTimeout for this stream
  write := func(b []byte) error {
      _ = rc.SetWriteDeadline(time.Now().Add(cfg.SSEWriteTimeout))
      if _, err := w.Write(b); err != nil { return err }
      return rc.Flush()
  }
  ```
- **Gotcha:** `SetWriteDeadline` requires Go 1.20+ and a writer chain that supports it. Test through the real middleware stack, not a bare handler.
- **Gotcha:** HTTP/2 has no `Connection` header. Do not set `Connection: keep-alive` unconditionally (Go drops it on h2, but proxies may complain).

## Acceptance criteria

- [x] With server `WriteTimeout` = 2 s in a test, a stream stays open and delivers events for ≥ 10 s.
- [x] A client that stops reading at the TCP level (full socket buffer) is cut off after the per-write timeout, and the handler returns.
- [x] Non-stream routes still enforce `WriteTimeout`.
- [x] Calling `srv.Shutdown(ctx)` with 50 open SSE connections returns in < 2 s (not the context timeout). All handlers return, and the goroutine count returns to baseline.
- [x] Through the sample Caddy config (docker compose profile `proxy`), `curl -N --http2 https://localhost/api/v1/stream/live` shows events arriving without buffering delay (first `snapshot` < 500 ms), and the response is HTTP/2. *Checked 2026-11-10 with E0.2's `proxy` profile: HTTP/2, first `snapshot` after 8 ms, 9 events in 4 s.*
- [x] Responses on stream routes carry `X-Accel-Buffering: no` and `Cache-Control: no-cache`, and are not gzip-encoded.

## Test plan

- Integration tests in `internal/api` using `httptest.NewUnstartedServer` with real `http.Server` timeouts.
- Shutdown test with N concurrent streaming clients.
- Manual proxy check documented in `docs/ops/streaming.md`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
