# E11.4 — Scheduler service

| Field | Value |
|---|---|
| **Epic** | E11 — League & Season |
| **Milestone** | M4 |
| **Points** | 5 |
| **Depends on** | E11.3, E3.2, E3.3, E3.4, E6.4, E5.3, E3.1, E8.5, E10.5, E11.1, E1.6 |
| **Blocks** | E11.7, E12.2, E14.1, E14.2 |
| **Plan refs** | §4.3, §10.3, §10.4, §10.5, §11.3, §13.1, §13.3, §18 |
| **Area** | backend |
| **Status** | To do |

## User story

As a league operator, I want a scheduler that starts each season game when its slot arrives, catches up after downtime, and survives restarts so that a 1,140-game season runs unattended over one working week (Monday to Friday).

## Context

**Revised 2026-11-19 (planned):** the season runs Monday to Friday, one game-day per hour, and the whole game-day starts at the same time on the hour (no stagger, E11.3). Consequences for this story: the poll finds all 10 games of a game-day due together and starts them at once (concurrency limit at least 10); there are no due games on Saturday and Sunday, so the loop simply idles (no catch-up is needed or wanted for slots that do not exist); after downtime the catch-up logic works on the playing slots only, and games are never started later than the end of Friday. Sunday and Saturday behaviour is still to be defined and is out of scope.

**Revised 2026-11-10 (note from E3.4):** crash recovery exists: `games.Recoverer.RecoverAll(ctx, mode, pace)` and `Recover(ctx, id, mode, pace)`. Until this story, `cmd/server` calls `RecoverAll` at startup with live mode at pace 1.0 (or `DEMO_PACE`), because a game's pace isn't stored. The scheduler's startup should take that over and choose live or fast per game (within its slot or not), as specified below.

**Revised 2026-11-06:** no rain (README working assumption 11), so no game is postponed, suspended or rescheduled. A game that breaks (engine error, panic, replay mismatch) is marked `failed` (E3.1 `Lifecycle.MarkFailed`) and left for an admin.

The scheduler lives in `internal/league` and calls the runner (§4.2: "Generates season schedule, assigns wall-clock slots, starts runners, updates standings"). The plan's "manages pitcher rest" no longer applies: a team is 9 players with a fixed lineup and one pitcher who pitches every game, and nothing about a team carries between games except its record (README assumption 4; E11.5 is cancelled).

**§13.3 Scheduler service:**
- Polls DB (every 10 s) or uses timers for next due games; starts runners for games whose time arrived (bounded concurrency).
- Before starting: loads both teams (9-player roster, fixed lineup, park) and snapshots everything into `setup_snapshot` (D10). *(Revised: no starting-pitcher selection, rest, reliever availability or lineup vs hand. This story owns the simple loader.)*
- After `game_end`: updates standings (E6.4); the hub emits `game_end` and, when a game-day finishes, a `slot` message announcing the next round.
- *(Revised 2026-11-06: nothing is rescheduled; every slot produces a finished game or a `failed` one.)*
- Admin controls: start/pause season, adjust speed, force-run a game, run remaining games in fast mode. *(The endpoints are E11.7. This story exposes the service methods.)*

**Runner modes (§10.3):**
- **Live:** paced, broadcast, persisted. This is the default for season games.
- **Fast:** unpaced, persisted, not broadcast. Used for backfills, catch-up after downtime, and calibration with persistence.
- **Headless:** unpaced, not persisted. Used by `simcli`.

**Crash recovery (§10.4):** on startup, the scheduler finds games with status `in_progress`, reads the last persisted `seq`, re-creates the engine from the stored setup and runs it in fast mode up to `seq`, checking that event types match. A mismatch flags a determinism bug. The game then continues live. The mechanism is E3.4. This story invokes it at startup.

**Concurrency (§10.5):** `runner.Manager` (E3.2) owns runners, keyed by game ID, with a bounded semaphore `maxConcurrentGames` (for example 50). Normal peak load is 10 live games (§13.1, revised 2026-11-19): all 10 games of a game-day start at the same instant.

**Metrics (§18):** "games behind schedule". `/readyz` reports that the scheduler is running.

## Scope

- [ ] `league.Scheduler` with `Run(ctx)`. The loop wakes on whichever comes first: a 10 s ticker (configurable `SCHEDULER_POLL_INTERVAL`), or a `time.Timer` set to the next `scheduled_at`. It acts only on seasons with status `running`.
- [ ] **Due-game query:** games with `status='scheduled' AND scheduled_at <= now`, for running seasons, ordered by `(game_day, scheduled_at)`.
- [ ] **Per-team ordering guard:** a game is eligible only when both teams have no earlier game (lower `game_day`) still `scheduled` or `in_progress`. A team can't play two games at once, and standings and the `slot` message assume a team's previous game is final.
- [ ] **Atomic claim:** `UPDATE games SET status='in_progress', started_at=? WHERE id=? AND status='scheduled' RETURNING id` (SQLite ≥ 3.35 supports `RETURNING`; `started_at` is RFC3339 UTC text). Only a returned row may start a runner, so two loops or two restarts never double-start a game. The claim runs in a write transaction on the store's single writer connection (`store.WriteTx`, E0.5), so claims are serialised without row locks. Call `PrepareSetup` inside the same transaction, and write `setup_snapshot`, `seed`, `engine_version`, `schema_version` and `hooks` before committing. Keep this transaction short (a few ms): event flushes from running games wait on the same writer.
- [ ] **`PrepareSetup`** (`internal/league/setup.go`, taking over the surviving part of the cancelled E11.5): load both teams for the season via E1.6 `LoadTeam` (9 players, fixed `Lineup`, park), build `engine.TeamSnapshot`s with `engine.NewTeamSnapshot` (E2.2), take `Park` from the home team, `Rules` and the global hooks from the season config (E10.5, E8.5), add the ability hooks of the 18 players, `Seed` from `games.seed` and `Version` from `simcfg.Version`. No RNG, no decisions: the same DB state always gives the same `setup_snapshot` bytes.
- [ ] **Mode choice:**
  - Live when `now - scheduled_at < catchUpThreshold`. The default is `slotLength`; otherwise use the threshold configured for the season.
  - Otherwise fast (catch-up). When the season is behind (after downtime, or a slot overrun because the semaphore was full), missed games run in fast mode, in game-day order, until the season is back on schedule. Live play then resumes with the current slot.
- [ ] Respect the `runner.Manager` semaphore. If the manager is full, leave the game `scheduled` and retry on the next tick. Do not block the loop.
- [ ] **Startup recovery:** before the first tick, list `in_progress` games and hand each to E3.4 recovery. Recovery runs fast-forward to the last `seq`, then live if the game is still within its slot, otherwise fast. Log determinism mismatches at error level; recovery marks the game `failed` (`Lifecycle.MarkFailed`) for an admin to look at. No automatic retry. Do not crash the scheduler.
- [ ] **Game-finished callback** (`OnGameFinished(result)` from the runner, §4.3):
  - E6.4 persists standings. This story does not write them twice. There are no other post-game updates.
  - If every game of that game-day is `final` or `failed`, publish a hub `slot` message (§11.3): the next game-day number, its `scheduled_at`, and its matchups with each team's pitcher (`Team.Pitcher()`, the same player every game).
  - When no `scheduled` or `in_progress` games remain, set the season to `completed`. `failed` games do not block completion; admins see them in E11.7.
- [ ] **Service methods** used by E11.7: `Start(seasonID)`, `Pause(seasonID)`, `Resume(seasonID)`, `SetPace(seasonID, multiplier)`, `ForceRun(gameID, mode)`, `FastForwardRemaining(seasonID)`.
  - Pause stops new starts and calls `Pause` on that season's active runners.
  - Resume reverses both.
- [ ] **Metrics:** `scheduler_games_behind` (gauge: due but not started, plus catch-up queue), `scheduler_games_started_total{mode}`, `scheduler_tick_duration_seconds`. Add a `readyz` check that the loop ticked within the last 3 poll intervals.
- [ ] Inject a `Clock` (`Now()`, `NewTimer()`) so tests can drive time. Production uses the real clock.

## Out of scope

- Starting-pitcher selection, rotations, rest, reliever availability, lineups vs hand and fatigue: not in the game (README assumption 4).
- Retrying or rescheduling `failed` games: an admin decides (E11.7).
- HTTP endpoints and UI: E11.7.
- Multi-instance leader election. v1 is a single process (D9). The atomic claim keeps a second instance safe but is not a full design.
- Postseason (§13.4, stretch).

## Technical notes

- **Packages / files:** `internal/league/scheduler.go`, `internal/league/setup.go`, `internal/league/scheduler_test.go`, `queries/scheduler.sql`, wiring in `cmd/server/main.go`.
- **Interfaces / types:**
  ```go
  type Clock interface { Now() time.Time; NewTimer(d time.Duration) Timer }
  type SetupPreparer interface { // this story; a fake in unit tests
      PrepareSetup(ctx context.Context, tx *sql.Tx, game GameRow) (engine.Setup, error)
  }
  type RunnerStarter interface { // E3.2 runner.Manager
      Start(ctx context.Context, setup engine.Setup, mode runner.Mode, pace float64) error // ErrAtCapacity when full
      Pause(gameID string) error; Resume(gameID string) error; SetSpeed(gameID string, m float64) error
  }
  ```
- **Config:** `SCHEDULER_POLL_INTERVAL` (10s), `SCHEDULER_CATCHUP_THRESHOLD` (defaults to the season `slotLength`), `MAX_CONCURRENT_GAMES` (shared with E3.2).
- **Gotchas:**
  - Never run the same team's games concurrently. The ordering guard covers this.
  - Catch-up in fast mode can run many games in parallel up to the semaphore, but only across different teams.
  - The scheduler must not import `engine` internals. It builds `engine.Setup` only through `PrepareSetup` and `engine.NewTeamSnapshot` (E2.2).
  - Graceful shutdown (E14.2) stops the loop first, then the runners flush.

## Acceptance criteria

- [ ] With a fake clock, a dev season (6 teams × 20 games, 2 min slots) runs to `completed`. Every game is started exactly once, on or after its `scheduled_at`, and games of one team never overlap.
- [ ] Games whose time has arrived start within one poll interval (≤ 10 s by default) when capacity is available.
- [ ] **Catch-up:** stop the scheduler for 3 game-days of fake time, then restart it. The missed games run in **fast** mode in game-day order. The current slot's games run **live** once the backlog for those teams is cleared. `scheduler_games_behind` returns to 0.
- [ ] **Idempotent restart:** kill and restart the scheduler process mid-game-day. No game is started twice, because the atomic claim returns 0 rows for already-claimed games. `in_progress` games resume through E3.4 at the same `seq` with identical events.
- [ ] A determinism mismatch during recovery marks that game `failed`, logs an error with `game_id`, and does not stop other games.
- [ ] At-capacity: with `maxConcurrentGames=2` and 3 due games, two start and the third starts after one finishes. The loop never blocks.
- [ ] When the last game of a game-day finishes, exactly one `slot` message is published with the next game-day's start time and matchups.
- [ ] Pause stops new starts and pauses active runners. Resume restarts both. Neither loses events.
- [ ] `setup_snapshot` contains both teams' 9-player rosters, attributes, fixed lineups, park, rules, hooks, seed and engine version. A replay that uses only `setup_snapshot` reproduces the identical event stream, and two `PrepareSetup` calls on the same DB state produce byte-identical snapshots.
- [ ] `/readyz` fails when the scheduler loop has not ticked within 3 poll intervals.

## Test plan

- Unit: the scheduler with a fake clock, a fake `RunnerStarter` (records start calls, simulates completion) and a fake store. Covers due-game selection, the ordering guard, mode choice and slot publishing.
- Integration (`storetest.New(t)`, temp-file DB): a dev season in fast mode end to end. Assert all games are `final`, standings sum to `wins == losses == total games`, and the season is `completed`.
- Restart test: start an integration season, cancel the scheduler's context mid-day, start a new scheduler on the same DB, and assert no duplicate `game_events` primary-key conflicts and no duplicate starts.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
