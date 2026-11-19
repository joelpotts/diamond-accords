# 0007. Server-Sent Events for live updates

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D7), §11.1–11.8

## Context

Viewers only watch: data flows from the server to the browser. The Live Board shows every game at once (about 15), and a game page shows one game in full. Over HTTP/1.1, a browser allows about 6 connections per domain, shared across tabs, so a connection per game won't work.

## Decision

Live updates use **SSE** with the standard library (`http.ResponseController`):
- **one multiplexed Live stream** (`/api/v1/stream/live`) of compact summaries of every live game, for the Live Board;
- a **per-game stream** (`/api/v1/stream/games/{id}`) of full event envelopes, using `seq` as the SSE id, so `Last-Event-ID` resumes it.

Everything else (schedules, box scores, admin actions) is plain REST.

## Consequences

- An in-process hub (`internal/realtime`) encodes each event once and fans out byte slices to bounded per-viewer queues. Slow viewers are dropped, never allowed to block a game (E5.1, E5.5). Measured at 500 Live and 100 game viewers on one instance (`docs/perf/sse-load.md`).
- Production serves **HTTP/2** through a reverse proxy that doesn't buffer streams (`deploy/Caddyfile`, `docs/ops/streaming.md`). Streams need per-write deadlines and keepalives rather than a server `WriteTimeout`.
- The browser's `EventSource` reconnects by itself; the frontend wraps it in stores (`web/src/realtime`).
- No viewer input is possible over the stream. A feature needing it would add REST calls or revisit this.

## Alternatives considered

- **WebSockets (`coder/websocket`):** bidirectional, but needs a library, its own reconnect and resume logic, and gains nothing for spectators. Revisit only if real-time viewer input is added (§11.1).
- **Polling:** simple, but laggy or wasteful at one event a second per game.
- **Scaling out:** NATS or Redis pub/sub feeding a hub per instance (§11.8). Not needed for v1 (single instance, ADR [0008](0008-sqlite-source-of-truth.md)).
