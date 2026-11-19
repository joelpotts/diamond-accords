# 0003. Event sourcing for games

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D3), §7.1, §10.4, §11.5, §12.1, §12.3

## Context

The same game is shown live, joined halfway through, replayed afterwards, recovered after a crash, summarized in box scores and analysed in bulk. Storing only the final result, or mutable game rows, would need a separate mechanism for each.

## Decision

A game is its **ordered log of structured events** (`game_events`, keyed by `game_id` and a contiguous `seq` from 1). The game's state at any point is a fold over the events. For convenience, every event's envelope (`internal/engine/events.Envelope`) also carries a **state snapshot** after the event, so readers never need to fold.

## Consequences

- The log is the source of truth. Box scores and season stats are derived from it (`internal/stats`, `cmd/recompute-stats`), and can be rebuilt at any time.
- `seq` maps directly onto the SSE event id: a viewer resumes with `Last-Event-ID` (ADR [0007](0007-sse-for-live-updates.md)), and late joiners start from the latest snapshot.
- Replays (E7.8) and crash recovery (E3.4) read the log; recovery regenerates it and compares event by event.
- Events are appended, never updated (narration aside, ADR [0004](0004-structured-events-separate-narration.md)). The runner persists an event before publishing it.
- Changing an event's shape is a contract change: `schema_version` on games, regenerated `docs/events.md` and TypeScript types (`make generate`).
- Storage costs more than final results only (snapshots repeat state), about 2–3 GB a season. Acceptable (§12.2).

## Alternatives considered

- **Store only results and box scores:** small, but no replay, no resume, no late joiners.
- **Snapshots only, no fold:** the snapshot is a convenience on top of the log, not a replacement; the events still say *what happened*.
