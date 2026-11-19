# E14.1 — Metrics & dashboards

| Field | Value |
|---|---|
| **Epic** | E14 — Ops & Hardening |
| **Milestone** | M4 |
| **Points** | 3 |
| **Depends on** | E0.7, E3.2, E5.1, E6.2, E11.4 |
| **Blocks** | E14.5 |
| **Plan refs** | §3 (Metrics: prometheus/client_golang, pprof), §10.5, §11.7, §14 (`/metrics`), §18 |
| **Area** | backend / infra |
| **Status** | To do |

## User story

As an operator running a Monday-to-Friday season, I want Prometheus metrics and a Grafana dashboard for live games, event throughput, SSE viewers, DB flushes and schedule lag, so that I can see at a glance whether the season is healthy and on time.

## Context

§18 metrics list: **live games, events/sec, SSE subscribers (live vs game streams), slow-subscriber disconnects, DB flush latency, engine step latency, games behind schedule.** Library: `prometheus/client_golang`, exposed at `GET /metrics` (§14 Ops row, alongside `/healthz` and `/readyz` from E0.7). Profiling (`pprof`) must sit behind admin auth (§18). Route protection is [E14.5](E14-05-admin-auth.md). Logging is `slog` JSON with `game_id`, `season_id`, `seq` attributes (E0.4).

Sources of each metric:
- Runner manager ([E3.2](E3-02-runner-manager-concurrency.md)): live games, engine step latency (timed in the runner around `engine.Next()`; the engine itself stays clock-free).
- Hub ([E5.1](E5-01-hub-core.md)): subscribers by stream, slow disconnects, frames/encodes.
- Event writer ([E6.2](E6-02-copy-event-writer.md)): `OnFlush` hook -> flush latency, events persisted, flush errors.
- Scheduler ([E11.4](E11-04-scheduler-service.md)): games behind schedule (due but not started), next slot lag.

## Scope

- [ ] `internal/metrics` package registering collectors on a non-global `prometheus.Registry` (plus Go/process collectors):

  | Metric | Type | Labels |
  |---|---|---|
  | `bsim_live_games` | gauge | `mode` (live/fast) |
  | `bsim_events_published_total` | counter | `mode` |
  | `bsim_events_persisted_total` | counter | — |
  | `bsim_sse_subscribers` | gauge | `stream` (live/game) |
  | `bsim_sse_connections_total` | counter | `stream` |
  | `bsim_sse_slow_disconnects_total` | counter | `stream` |
  | `bsim_hub_encodes_total` | counter | `topic` (game/live) |
  | `bsim_db_flush_seconds` | histogram | — (buckets 1ms..2s) |
  | `bsim_db_flush_errors_total` | counter | — |
  | `bsim_engine_step_seconds` | histogram | — (buckets 10µs..50ms) |
  | `bsim_games_behind_schedule` | gauge | — |
  | `bsim_schedule_lag_seconds` | gauge | — |
  | `bsim_http_requests_total` / `bsim_http_request_seconds` | counter/histogram | `route` (pattern), `method`, `code` |

- [ ] Wire adapters: hub `Metrics` interface, writer `OnFlush`, runner/scheduler hooks. No package outside `internal/metrics`/`cmd/server` imports Prometheus directly (keeps `realtime`/`store`/`runner` testable).
- [ ] HTTP middleware for request metrics using the ServeMux **pattern** (`r.Pattern`, Go 1.23) as the `route` label, never the raw path. Stream routes are excluded from the duration histogram (they are long-lived).
- [ ] Expose `GET /metrics` (`promhttp.HandlerFor(reg, ...)`). Config `METRICS_ADDR`: when set (e.g. `:9090`), serve `/metrics` on that internal listener instead of the public mux.
- [ ] Register `net/http/pprof` handlers under `/debug/pprof/` behind the admin middleware (E0.7 now, hardened in [E14.5](E14-05-admin-auth.md)).
- [ ] Docker Compose profile `observability`: Prometheus (scrape `server:8080/metrics` or `METRICS_ADDR`) + Grafana with provisioned datasource and dashboard JSON at `deploy/grafana/dashboards/baseball-sim.json`.
- [ ] Dashboard panels: live games, events/sec (rate), SSE subscribers by stream, slow disconnects (rate), DB flush p50/p95/p99, engine step p99, games behind schedule, HTTP error rate, goroutines/RSS/CPU.
- [ ] Optional alert rules file `deploy/prometheus/alerts.yml`: games behind schedule > 0 for 10 min, flush errors > 0, flush p95 > 500 ms.

## Out of scope

- Hardening auth for pprof/admin routes ([E14.5](E14-05-admin-auth.md)).
- Tracing (OpenTelemetry). Not planned for v1.
- Log aggregation stack.
- Load testing ([E5.6](E5-06-sse-load-test.md)), which may consume these metrics.

## Technical notes

- **Packages / files:** `internal/metrics/`, `internal/api/middleware_metrics.go`, `cmd/server/main.go`, `deploy/docker-compose.yml` (profile), `deploy/grafana/`, `deploy/prometheus/`.
- **Gotcha:** **no high-cardinality labels.** Never label by `game_id`, `player_id`, `season_id` or raw URL path. 1,140 games/season would explode series counts. Per-game detail belongs in logs.
- **Gotcha:** the engine must not import `metrics` or `time` (DoD rule). Time `Next()` in the runner.
- **Gotcha:** `bsim_sse_subscribers` must decrement on every exit path (client gone, slow drop, shutdown). Derive it from hub state rather than inc/dec in handlers to avoid drift.

## Acceptance criteria

- [ ] `curl localhost:8080/metrics` (or `METRICS_ADDR`) exposes every metric in the table with correct types and help strings.
- [ ] With 3 games running and 2 live + 1 game-stream viewers: `bsim_live_games{mode="live"} 3`, `bsim_sse_subscribers{stream="live"} 2`, `{stream="game"} 1`, and `rate(bsim_events_published_total[1m])` ≈ 3/s.
- [ ] Forcing a slow subscriber increments `bsim_sse_slow_disconnects_total` and decrements the subscriber gauge.
- [ ] `bsim_db_flush_seconds_count` increases with every writer flush.
- [ ] A metrics test asserts that no registered metric has a label named `game_id`, `player_id`, `season_id` or `path`.
- [ ] `/debug/pprof/` returns 401 without the admin token and 200 with it.
- [ ] `docker compose --profile observability up` shows a populated Grafana dashboard while exhibition games run.

## Test plan

- Unit tests using `prometheus/testutil` (`CollectAndCompare`, `ToFloat64`) for each adapter.
- Middleware test for route-pattern labels.
- Manual dashboard check documented in `docs/ops/metrics.md`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
