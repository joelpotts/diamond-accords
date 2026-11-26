# E6.4 — End-of-game transaction

| Field | Value |
|---|---|
| **Epic** | E6 — Persistence |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E6.1, E6.2, E6.3 |
| **Blocks** | E3.5, E6.7, E12.1, E6.6, E11.4, E14.4 |
| **Plan refs** | §4.3, §10.1, §12.1, §13.3, D3 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5 (E18.1): the end-of-game transaction also writes `team_lines`, the new counter columns and the `standings` streak columns.

## User story

As the system, I want a game's final state, remaining events, stat lines and standings update written in one transaction when the game ends, so that a finished game is never half-recorded.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/store/finish.go` and migration `00005_stat_lines_and_standings.sql`:
- **`FinishGameInput{GameID, Events, Writer}`:** no `SeasonID` or `Final`; the season comes from the games row and the final state from the last event. `Events == nil` reads the log back inside the transaction after flushing `Writer` (`*store.EventWriter`, optional).
- **Step order:** status check (`ErrAlreadyFinal` / `ErrNotInProgress`) → flush → score → lines → standings → `UPDATE games ... status='final'`. The update comes last because `final_state` needs the box score; all of it is one transaction.
- **Extra transitions:** `MarkInProgress(ctx, id, startedAt)` (`scheduled → in_progress`, else `ErrNotScheduled`) and `MarkAborted(ctx, id)` (`in_progress → aborted`, idempotent) next to `MarkFailed`. An unknown game returns `store.ErrNotFound`. `ResetFailedGame` also clears `started_at` and the scores, and deletes any stat lines (found by E3.5's tests).
- **`RecomputeStandings(ctx, seasonID)`** is a `Store` method with its own transaction (no `tx` parameter). It replays final games in **schedule order** (`game_day`, `scheduled_at`, `id`), which is canonical: incremental streaks/last10 can differ if games finished out of schedule order, and this corrects them.
- **Schema extras:** `pitching_lines` has `UNIQUE (game_id, team_id)`; `batting_order` is checked 1-9; `standings.last10` is checked to hold at most 10.
- **Exported:** `store.FinalState` (the `final_state` JSON, for E6.7) and the status constants.
- **Runner integration** (the `Lifecycle` adapter, with 3 attempts and backoff on `FinishGame`) lives with E3.5's wiring. If all attempts fail, the game ends up `failed` (the manager calls `MarkFailed`), not left `in_progress`: crash recovery (E3.4) doesn't exist yet, and a failed game is visible and can be replayed.
- `cmd/recompute-stats` support: `store.ReplaceLines` and the `UpdateGameResult` query.
- Test helpers in `storetest`: `League`, `Setup`, `FinishedGame`.

**Revised 2026-11-09 (from E3.2):** `runner.Lifecycle` now also has `MarkAborted(ctx, gameID) error`, called when an admin aborts a game. It sets `games.status = 'aborted'` (and `ended_at`), leaving `final_state` and `failure_reason` empty. Implement it alongside `MarkFailed`.

Sequence (§4.3): when the engine reports game over, the runner writes the final box score and stats in a transaction, then notifies the scheduler. §10.1: "On game end: persist final state, box score, player game lines, standings deltas in one transaction."

Tables (§12.1):

```sql
games(... status, final_state /*JSON TEXT*/, away_score, home_score, innings, ended_at /*RFC3339 TEXT*/ ...)
batting_lines(game_id, player_id, team_id, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf, …)
pitching_lines(game_id, player_id, team_id, outs, h, r, er, bb, so, hr, pitches, strikes, decision)
fielding_lines(game_id, player_id, position, po, a, e, dp)
standings(season_id, team_id, w, l, rs, ra, streak, last10 /*JSON TEXT*/)   -- updated per game
```

**Ownership of `standings` (interplay with E11/E12):** this story creates the stat-line tables and the `standings` table, and applies per-game standings deltas. League/season structure (which teams are in a season, divisions) comes from [E11.1](E11-01-league-structure-season-config.md). Standings reads, GB, leaders queries and the season summary tables are [E12.1](E12-01-standings-leaders-queries.md); E12.1 adds a summary-table step to this transaction. In M2 most games are **exhibitions** (`season_id IS NULL`), so the standings step is skipped. It becomes active in M4. Standings (and E12.1's season totals, which are derived from the lines) are the **only** state that carries between games: there is no rotation pointer, pitcher rest, fatigue or morale to update (README assumption 4; E11.5 is cancelled).

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (README working assumption 10). `FinishGame` runs in one `database/sql` transaction on the store's single writer connection (`store.WriteTx`), replacing the pgx transaction. Line rows use plain prepared inserts (about 30 rows per game) instead of `CopyFrom`. `ended_at` is set with an RFC3339 UTC `strftime` expression instead of `now()`, and `last10` is JSON in a `TEXT` column. With one writer, concurrent `FinishGame` calls from different runners are serialised, so the transaction must stay short. Tests use `storetest.New(t)` instead of testcontainers.

**Revised 2026-11-06:** this story also implements `Lifecycle.MarkFailed` (E3.1): a broken game (engine error, panic, replay mismatch) moves `in_progress -> failed` with a reason and needs a human. There are no suspended or postponed games (no rain, README working assumption 11).

## Scope

- [x] Migration `migrations/NNNN_stat_lines_and_standings.sql`:
  - `batting_lines` (all `BattingLine` fields from [E6.3](E6-03-box-score-from-events.md), including `batting_order`, `position`, `sh`, `lob`), PK `(game_id, player_id)`.
  - `pitching_lines` (incl. `bf`, `hbp`), PK `(game_id, player_id)`; exactly one row per team per game. `decision` is `W`, `L` or null (CHECK).
  - `fielding_lines`, PK `(game_id, player_id, position)`.
  - Indexes: `(player_id)` and `(team_id)` on each line table for season aggregates.
  - All tables `STRICT`, counts as `INTEGER`, `decision TEXT CHECK (decision IN ('W','L'))` (nullable).
  - `standings(season_id TEXT, team_id TEXT, w INTEGER, l INTEGER, rs INTEGER, ra INTEGER, streak INTEGER, last10 TEXT CHECK (json_valid(last10)), updated_at TEXT)` with PK `(season_id, team_id)`. `streak` is signed: +3 = W3, −2 = L2. `last10` is a JSON array of `"W"`/`"L"`, newest first, max 10.
- [x] `store.FinishGame(ctx, in FinishGameInput) error`, run in one write transaction (`store.WriteTx`, E0.5):
  1. `UPDATE games SET status='final', final_state=?, away_score=?, home_score=?, innings=?, ended_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=? AND status='in_progress'`. If 0 rows are affected, the game is already final, so return `ErrAlreadyFinal` (idempotent no-op) and roll back.
  2. Write remaining buffered events via `EventWriter.FlushTx(tx)` ([E6.2](E6-02-copy-event-writer.md)).
  3. Insert batting/pitching/fielding lines from `stats.FromEvents(allEvents)`.
  4. If `season_id IS NOT NULL`, upsert standings for both teams (`INSERT ... ON CONFLICT DO UPDATE`): w/l, rs/ra, streak, last10.
  5. Commit.
- [x] `final_state` JSON: the final envelope `state` plus `lineScore` (`[2][]int`), `rhe` (`{away:{r,h,e},home:{...}}`) and `decisions` (`{w,l}`), so [E6.7](E6-07-game-read-endpoints.md) can serve `/games/{id}` without recomputing.
- [x] Runner integration point: `runner` calls `FinishGame` after the `game_end` event is published. On error it retries with backoff (3 attempts), then logs an error and leaves the game `in_progress` for recovery ([E3.4](E3-04-crash-recovery.md)).
- [x] `store.MarkFailed(ctx, gameID, reason) error` (implements `Lifecycle.MarkFailed`): a single-row `UPDATE games SET status='failed', failure_reason=?, ended_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=? AND status='in_progress'` on the writer connection. Idempotent: if 0 rows are affected and the game is already `failed`, return nil; any other status returns `ErrNotInProgress`. It never writes `final_state`, box scores, stat lines or standings.
- [x] `store.ResetFailedGame(ctx, gameID, engineVersion string) error` (added 2026-11-06, used by the E3.5 replay endpoint): in one write transaction, delete the game's `game_events`, clear `failure_reason`, `ended_at` and `final_state`, set `engine_version`, and move `failed -> scheduled`. Any other status returns `ErrNotFailed` and changes nothing.
- [x] Standings recompute function `store.RecomputeStandings(ctx, tx, seasonID)` from `games` (used by `cmd/recompute-stats`, [E6.3](E6-03-box-score-from-events.md)).

## Out of scope

- Standings/leaders read queries, GB computation, and the season summary tables plus their `FinishGame` step ([E12.1](E12-01-standings-leaders-queries.md)).
- Rotation pointer, pitcher rest, player condition: not in the game (README assumption 4).
- Any other status transition. Only `in_progress -> final` (`FinishGame`), `in_progress -> failed` (`MarkFailed`) and `failed -> scheduled` (`ResetFailedGame`) are handled here.
- Deciding when to replay a `failed` game: an admin does (E3.5 endpoint, E11.7 UI).
- Hub `game_end` broadcast (already done by the runner publishing the event).

## Technical notes

- **Packages / files:** `internal/store/finish.go`, `queries/lines.sql`, `queries/standings.sql`, `migrations/`.
- **Interfaces:**
  ```go
  type FinishGameInput struct {
      GameID   string
      SeasonID *string
      Final    events.Envelope      // the game_end envelope
      Events   []events.Envelope    // full log (for stats)
      Writer   EventWriter          // pending events flushed in-tx
  }
  ```
- **Gotcha:** the runner should keep all events in memory (~700 × ~1.5 KB ≈ 1 MB/game) for `FromEvents`. Alternatively read them back inside the tx (`ListAllEvents`) after the flush. Either is fine; reading back is the more robust choice after a recovery.
- **Gotcha:** line inserts are ≈ 30 rows/game, so a reused prepared statement (or one multi-row `INSERT`) is fine. Keep the tx short (< 100 ms typical; usually a few ms), because it holds the single writer connection that every runner's event flushes also need.
- **Determinism:** nothing here touches the engine. `ended_at` is set by the DB (`strftime(...,'now')`), not the Go clock.

## Acceptance criteria

- [x] After a fast-mode exhibition game, there is exactly one tx commit. `games.status='final'`, scores and innings match the `game_end` state, every event is in `game_events`, and line rows exist for all 18 players (9 batting lines per team) plus one pitching line per team.
- [x] Atomicity: an injected failure in step 3 or 4 rolls back everything. The game stays `in_progress`, no line rows are written, and standings are unchanged.
- [x] Idempotency: calling `FinishGame` twice returns `ErrAlreadyFinal` the second time and changes nothing (row counts unchanged).
- [x] Season game: standings for both teams update correctly (w/l, rs/ra, streak sign flips, last10 capped at 10, newest first). Exhibition game: standings untouched.
- [x] `final_state` contains `lineScore`, `rhe` and `decisions` consistent with `stats.FromEvents`.
- [x] `MarkFailed` on an `in_progress` game sets `status='failed'` and `failure_reason`, leaves `final_state` NULL, and writes no lines or standings. A second call is a no-op; calling it on a `final` game returns `ErrNotInProgress` and changes nothing.
- [x] `ResetFailedGame` on a `failed` game leaves no events and `status = 'scheduled'` with the new engine version; on any other status it returns `ErrNotFailed` and changes nothing; an injected failure mid-transaction leaves the game `failed` with its events.
- [x] `RecomputeStandings` over a season equals the incrementally maintained standings (test with 50 games).

## Test plan

- Integration tests with `storetest.New(t)` (plain `go test`): happy path, injected failures (a test hook that fails step 3 or 4), idempotency, standings sequences (W, W, L, ...).
- End-to-end fast-mode game test (runner + store) shared with the §17 Integration row.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
