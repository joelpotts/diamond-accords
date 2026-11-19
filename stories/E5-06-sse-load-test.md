# E5.6 — SSE load test

| Field | Value |
|---|---|
| **Epic** | E5 — Realtime / SSE |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E5.3, E5.4, E5.5 (E3.5 optional, for real games), E5.1, E6.7 |
| **Blocks** | — |
| **Plan refs** | §3 (Infrastructure: k6 / Go load generator), §11.7, §17 (Realtime row), §18 |
| **Area** | backend / infra |
| **Status** | Done |

## User story

As an operator, I want a repeatable load test of 500 Live viewers and 100 game-stream viewers across 15 live games, so that I know one instance meets the v1 capacity target and how much headroom it has.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **Real games, not synthetic:** `make loadtest` (`deploy/loadtest.sh`) starts the server in demo mode (`DEMO_GAMES=15`, pace 1) on its own port and temporary database, not under Docker Compose (E0.2 isn't built). It waits until 15 games are live, then runs `cmd/sseload`.
  - The smoke test (`cmd/sseload/load_test.go`, skipped under `-short`) uses 3 synthetic games replaying the recorded fixture in-process.
- **Server numbers come from a new admin endpoint,** `GET /api/v1/admin/stats` (process CPU seconds, peak RSS, heap, goroutines, hub stats), because there's no `/metrics` until E14.1.
  - The hub's `Stats` gained `EventsPublished` and `PublishEncodes`, which give "encodes per event" exactly: `FramesEncoded` also counts snapshot encodes.
- **Viewers:** each one parses frames with `ssetest`, tracks per-game seqs, and counts events, gaps, duplicates, reconnects and keepalives. It also records time to first snapshot and per-game inter-arrival times.
  - Game viewers resume with `Last-Event-ID`.
  - Slow viewers read the first snapshot and then nothing, with a 2 KB receive buffer; at the end, sseload checks whether the server closed them.
- **No `--synthetic-games` server flag:** demo mode serves for real games.
- **Results:** in `docs/perf/sse-load.md`. 500 Live and 100 game viewers ran against 15 games for 10 minutes:
  - 0 gaps and 0 duplicates;
  - 2.00 encodes per event;
  - p95 time to first snapshot 5 ms;
  - 36% of a core, 95 MB RSS peak.
- **Slow viewers are cut off by the per-write deadline (E5.5), not by the hub's queue.** A stalled write stops the handler draining its queue before the queue can fill, so the hub's slow-disconnect count stays 0. How soon a stalled viewer is cut depends on how big the OS lets the socket buffers grow: in a 3-minute run with 2 KB receive buffers, 4 of 10 were cut and 6 were still open. The criterion below stays open.
- **HTTP/2:** a run through a proxy (all streams sharing one connection) needs the compose `proxy` profile, so it isn't measured yet.

v1 capacity target (§11.7): 15 concurrent games and 500+ concurrent viewers on one instance. Per event there are 2 encodes (full + summary) regardless of viewer count. Fan-out is a byte-slice send per subscriber. Each SSE viewer costs one goroutine and one buffered channel. The plan's load test (§17): "500 viewers on the Live stream + 100 on game streams with 15 live games". Record CPU/memory and drop counts (§19.2 E5.6).

Expected Live traffic: ~15 messages/sec ≈ 4–6 KB/s per viewer (§11.4), so ~2–3 MB/s total outbound for 500 viewers.

k6 needs an SSE extension (xk6-sse). A small Go load generator is simpler and reuses the SSE parser from E5.3 (`internal/api/ssetest`).

## Scope

- [x] `cmd/sseload` (or `tools/sseload`): Go load generator with flags `--base-url`, `--live N`, `--game M`, `--games-from /api/v1/games/live` (to spread game viewers across games), `--duration`, `--ramp`, `--slow K` (K clients that read slowly, to exercise slow-subscriber disconnect).
- [x] Each client parses frames and tracks per-game `seq`. It counts received events, gaps (`seq > last+1`), duplicates, reconnects, keepalives, time-to-first-snapshot, and inter-arrival jitter.
- [x] Event source for the test, either:
  - **Synthetic:** a `--synthetic-games 15` dev flag on the server (or a test-only publisher) that publishes fixture envelopes (the recorded game in `web/src/test/fixtures/game.ndjson`; E7.0 was cancelled) at ~1 event/sec per game, or
  - **Real:** 15 exhibition games via `POST /api/v1/admin/exhibition` ([E3.5](E3-05-exhibition-game-endpoint.md)) at live pace.
- [x] Collect server-side numbers: CPU % and RSS (from `/metrics` process collectors or `docker stats`), goroutine count, hub stats (subscribers, slow disconnects, encodes per event).
- [x] `make loadtest` target that runs the scenario against `docker compose` for 10 minutes and prints a summary table.
- [x] Write results to `docs/perf/sse-load.md` (date, commit, hardware, numbers, observations). Re-run guidance for later regressions.

## Out of scope

- Prometheus/Grafana dashboards ([E14.1](E14-01-metrics-dashboards.md)); this story may read raw `/metrics` if present.
- Multi-instance scaling (§11.8, future, not a story).
- Browser rendering performance ([E7.1b](E7-01b-live-board-page.md) covers 15-game UI smoothness).

## Technical notes

- **Packages / files:** `cmd/sseload/main.go`, reuse `internal/api/ssetest` parser, `Makefile`, `docs/perf/sse-load.md`.
- **Client limits:** 600 connections from one machine need `ulimit -n` ≥ 4096. Document it. Use one `http.Client` with `MaxConnsPerHost: 0` and HTTP/1.1 (or h2 via the proxy, where all streams share one connection, which is a different test). Run both and record both.
- **Gotcha:** Go's `http.Client` default `Timeout` would kill streams. Use `Timeout: 0` plus a context with the test duration.
- **Gotcha:** measure the drop count separately for "healthy" clients (should be 0) and "slow" clients (should be disconnected by design).

## Acceptance criteria

- [x] `make loadtest` runs 500 Live + 100 game-stream viewers against 15 live games for ≥ 10 minutes and prints a summary.
- [x] Healthy clients: 0 seq gaps, 0 duplicates, 0 slow-subscriber disconnects. Every Live client receives events from all 15 games.
- [ ] Slow clients (`--slow 10`): each is disconnected by the hub, the disconnect count is reported, and healthy clients are unaffected. *Partly: slow viewers are cut off by the per-write deadline, not the hub (whose queue never fills first), and only once the OS socket buffers fill (4 of 10 within 3 minutes with 2 KB receive buffers). Healthy viewers are unaffected. See `docs/perf/sse-load.md`.*
- [x] Hub reports exactly 2 encodes per published event during the run (encode-once holds under load).
- [x] Time to first snapshot p95 < 500 ms during the ramp.
- [x] Recorded in `docs/perf/sse-load.md`: CPU %, RSS, goroutines, outbound bandwidth, p50/p95 inter-arrival jitter, drop counts. If CPU > 1 core or RSS > 512 MB, open a follow-up issue.

## Test plan

- Smoke version of the load test as a Go test (`-short` skips it): 50 Live + 10 game viewers, 3 synthetic games, 15 s, asserting no gaps.
- Full run manually or via a nightly CI job (not on every PR).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
