# E16.4 — The weekly cycle

| Field | Value |
|---|---|
| **Epic** | E16 — Persistent League Foundation |
| **Milestone** | M5 |
| **Points** | 8 |
| **Depends on** | E16.3 |
| **Blocks** | E16.5, E17.1, E18.2, E18.4, E19.6, E21.1, E21.3 |
| **Plan refs** | M5 plan §1 (Weekend), §2, §3.2, §3.3, §12 (`league_meta`), §13 (Admin) |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-12-01 (planned):** E16.2 shipped `league.Boot`; the server keeps its `league.BootResult` on `app.league`. Run the cycle only when `app.league.Mode.Persistent()` (modes `seeded` or `file`); a random-league database boots with `mode=random`.

## User story

As the league, I want the server to run the week by itself (play Monday to Friday, close the season, hold the Audit on Saturday, the Reveal on Sunday and start the next season on Monday), safely across crashes and restarts, so that the same teams play season after season without anyone pressing a button.

## Context

**Revised 2026-12-01 (implemented):** differences from the text below.

- **`cycle_steps.season_id` has no foreign key.** A failed `first_season` records its failure against `S1`, which its rolled-back transaction would have created, so the row can't reference `seasons`.
- **The claim keeps the season; creating steps set it afterwards.** `MoveCycle` moves the state with `cycle_season_id` unchanged; `first_season` and `next_season` then create the season and set it with `SetCycleSeason` (`league_meta.cycle_season_id` references `seasons`, so it can't name the new season before it exists). All in the same transaction.
- **`cycle_steps` keys:** `first_season` is keyed by `S1` with `due_at` = S1's start; `next_season` is keyed by the season it leaves (N), with `due_at` = N's NextSeasonAt.
- **`ErrSeasonNotOver` is defined here** (`internal/league/cycle.go`); E18.2's `CloseSeasonTx` returns it (planned note added there).
- **Sealing isn't wired:** E17.1 hasn't landed, so `NextSeasonSpec.UnsealsAt` is passed (the new season's AuditAt) but unused, and the audit step with no `Steps.Audit` does nothing. `Cycle.SealedUntil` is ready for E17.1.
- **A step cancelled mid-transaction** (the context ends: shutdown) is rolled back and **not** recorded as a failure, so the next tick runs it at once; a panic is recovered, rolled back and recorded as a failure.
- **Extras:** `league.Backoff(attempts)`, `BootMode.Persistent()`, `CycleStatus.Persistent`, `RetryAt`, `StepRecord`. The cycle polls at `SCHEDULER_POLL_INTERVAL`. `store.ErrSeasonClosed` is checked inside `ResetFailedGame`'s transaction; `games.ErrSeasonClosed` is the same error.
- **`make league-season` (E16.2) changed:** `cmd/season` now refuses the persistent league, so the target seeds the league and starts the server; the cycle creates the seasons. `LEAGUE_SHAPE`, `GAMES`, `SLOT` and `PACE` no longer apply; `LEAGUE_CYCLE` picks the cycle config (E16.5 ships a fast one).
- **Manual run** (6-team dev league, a 2-minute cycle with `anchor: now`, games in fast mode): `first_season → close → audit → reveal → next_season` ran on time; the close ran as soon as the games ended and recorded the planned CloseAt. The server was killed during S2 and restarted: it continued with S2's close, Audit and Reveal, no step ran twice, and `/readyz` showed the `cycle` check.

E16.2 seeds the persistent league and E16.3 can create season N of it. This story adds the **cycle**: a crash-safe state machine in the server that moves the league through each week and calls the steps that later stories write (closing the standings, the Audit, the Reveal, Monday's Grievances and team abilities). Until those stories land, their steps are no-ops and the cycle just moves on, so a league can already run week after week with new seasons.

**Product decisions (already made):**

- The weekly cycle, UTC (M5 plan §2):

```
Mon 00:00 ─────────────── Fri ~18:00 │ Fri → Sat 00:00 │ Sat 00:00     │ Sun 12:00             │ Mon 00:00
Season N: 114 game-days, hourly      │ quiet           │ THE AUDIT     │ THE REVEAL            │ Season N+1
```

- **Friday close:** the last game-day ends at about 18:00. Standings are locked; champion, runner-up and last place are decided (E18.2). **Saturday 00:00, the Audit** (E18.4). **Sunday, the Reveal**, at a configurable time, default 12:00 UTC (E19.6). **Monday 00:00:** the next season starts automatically, with new rosters, a schedule, Grievances and team abilities (M5 plan §2).
- The server runs this as a **crash-safe state machine**. Each step is idempotent and runs in **one transaction**, so a restart mid-step resumes cleanly, like E3.4 (M5 plan §2).
- With no votes, every offseason is a pure function of (league state, season results, season seed) (M5 plan §3.2). Season N's seed is `hash(leagueSeed, N)` with a named stream per use (M5 plan §3.3; `league.SeasonSeed`, E16.3).
- `league_meta` holds the league seed, config hash, current season number and cycle state (M5 plan §12).
- The Vercel/Turso plan isn't going ahead: this runs in the single server, next to the E11.4 scheduler, on SQLite.
- A game must replay by itself from its stored `setup_snapshot` and `hooks`; steps never touch a game that is being played.

**Decision (states):** the plan lists `season_running → season_closed → audited → revealing → revealed → next season`. Because the Reveal is one transaction (E19.6), nothing is ever observed "revealing", so the stored states are `running`, `closed`, `audited` and `revealed`; the next-season step moves `revealed` to `running` for season N+1.

**Decision (times are offsets from the season's start):** the cycle config gives `auditAfter` (120h: Saturday 00:00), `revealAfter` (156h: Sunday 12:00) and `period` (168h: the next season starts the following Monday 00:00), measured from each season's `startsAt`. The same shape fits the dev cycle (E16.5), whose "week" is half an hour. Season N+1 always starts at season N's `startsAt + period`, never "the next Monday after now", so an outage never skips a season: after downtime the missed games catch up in fast mode (E11.4) and the cycle catches up step by step.

**Decision (season 1):** seasons start at `anchor + k × period` (the anchor is a Monday 00:00 UTC). Season 1 starts at the latest such start that is still before its Audit time (so booting on a Wednesday starts this week's season, already under way, and its due game-days catch up in fast mode, like `make season CATCH_UP=1`); booting on a Saturday or Sunday starts next Monday's.

**Decision (close waits for the games, not the clock):** the close step runs as soon as the season is `completed` (the scheduler marks it so when no game is scheduled or in progress; failed games don't block it, E11.4). The Audit still waits for its time. A paused season delays the close and so the whole weekend; the admin status says so (E16.5).

**Decision (names from E17.1 and E18.2):** the close step's work is E18.2's `league.CloseSeason`, which returns `league.ErrSeasonNotOver` while any game is `scheduled` or `in_progress` and doesn't change `seasons.status`. The cycle treats `ErrSeasonNotOver` from any step as **"not due yet"**: it rolls back, records no failure and tries again on the next tick. The Audit step (E18.4) calls `store.UnsealSeasonStats(ctx, q, season)` in its transaction. Seasons are created sealed through E16.3's `NextSeasonSpec.UnsealsAt` (set to `CycleTimes.AuditAt`) and E17.1's `CreateOptions.SealStats`/`UnsealsAt`. `seasons.closed_at` is added here (E16.4 lands first) and set by the close step; E18.2's `CloseSeason` sets it too (`CloseSeasonRow ... WHERE closed_at IS NULL`), so **E18.2's migration must not add the column again**. Because a step runs inside the cycle's transaction, E18.2 must expose a transaction-taking form, `CloseSeasonTx(ctx, q, d CloseDeps, season)`, which `CloseSeason` wraps; a step that opened its own `store.WriteTx` inside the cycle's transaction would wait on the single writer forever.

**Decision (until the step stories land):** with `Steps.Close` nil the close step sets `closed_at` itself; with `Steps.Audit` nil the audit step calls `store.UnsealSeasonStats` once E17.1 has added it (whichever of E16.4 and E17.1 lands second wires that line), so stats never stay sealed for lack of E18.4.

**Decision (failed games after the close):** once a season is closed its standings are final, so `POST /admin/games/{id}/replay` refuses a failed game of a closed season with 409 `season_closed`. Before the close, replaying a failed game works as today.

**Decision (who creates seasons):** on a file league the cycle is the only thing that creates seasons. `POST /admin/seasons` returns 409 `cycle_managed` and `cmd/season` refuses (`season: this league runs on the weekly cycle (config/league.yaml); seasons are created by the server`). The other season controls (pause, resume, pace, fast-forward, force-run) still work on cycle seasons.

### How it works today

- **The scheduler** (`internal/league/scheduler.go`, E11.4). `Run` (lines 180-198) recovers in-progress season games, then ticks at once and whenever the next game is due, a game finishes, a season changes (`poke`, lines 214-220, unexported) or `SCHEDULER_POLL_INTERVAL` passes. `Tick` (lines 225-258) starts every **running** season's due games. `gameFinished` → `afterGame` → `complete` (lines 497-515) moves a running or paused season with nothing left to play to `completed`. `Healthy` backs `/readyz`. There is no hook when a season completes. Seasons are only ever created by `league.CreateSeason` (admin endpoint, `cmd/season`).
- **Season statuses**: `draft`, `scheduled`, `running`, `paused`, `completed` (`internal/league/season.go:19-25`; the `seasons.status` CHECK, `migrations/00002_reference_data.sql:88`). `SetStatus` (`season.go:149-160`).
- **`league_meta`** after E16.2: `id = 1`, `seed`, `options`, `created_at`, `source` (`random` or `file`), `config_hash`.
- **E16.3:** `CreateNextSeasonTx(ctx, q, layout, NextSeasonSpec) (CreatedSeason, error)` creates season N in the caller's transaction, left `scheduled`; `SeasonSeed`, `NumberedSeasonID`, `ErrSeasonNumber`.
- **E16.2:** `league.Boot` returns `BootResult{Mode}`; `BootSeeded` and `BootFile` mean the database holds the persistent league.
- **Store transactions:** `Store.WriteTx(ctx, func(q *db.Queries) error)` (`internal/store/store.go:142`) is exported; `writeTx(ctx, func(tx *sql.Tx, q *db.Queries) error)` (`store.go:148`) is not.
- **The server** (`cmd/server/main.go:187-290`): opens the store, builds `gameServices` (the scheduler at lines 114-117, `league.Admin` at line 118), recovers games (lines 221-229), runs the scheduler loop in a goroutine (lines 249-255), and shuts down through `shutdownPlan` (`cmd/server/shutdown.go:34-46`: stop the scheduler and demo, stop games, close streams, drain, close the store).
- **Replays:** `games.Service.Replay` (`internal/games/service.go:231-…`) reruns a failed game from scratch; `POST /admin/games/{id}/replay` (`internal/api/admin_games.go`) calls it.
- **Fake clock:** `runnertest.NewFakeClock` (`internal/runner/runnertest/runnertest.go:24-34`), used by the scheduler tests.

## Scope

### 1. The cycle config (`config/cycle.default.yaml`, `internal/league/cycleconfig.go`)

- [x] Ship:

```yaml
# The weekly cycle (E16.4, M5 plan §2). Times are offsets from each season's
# start, a Monday 00:00 UTC: games Monday to Friday, the Audit on Saturday
# 00:00, the Reveal on Sunday 12:00, and the next season the following
# Monday 00:00. All UTC.
anchor: "2026-01-05T00:00:00Z"   # a Monday 00:00: seasons start at anchor + k × period
period: 168h                     # one season a week: season N+1 starts at season N's start + period
auditAfter: 120h                 # Saturday 00:00
revealAfter: 156h                # Sunday 12:00
season: {}                       # overrides on config/season.default.yaml for every season (YAML, only what changes)
```

- [x] Types:

```go
// CycleConfig is when each week's steps happen (config/cycle.*.yaml).
type CycleConfig struct {
	Anchor      Anchor          `json:"anchor"`      // a time, or "now" (the dev cycle: the current slot at first boot)
	Period      Duration        `json:"period"`
	AuditAfter  Duration        `json:"auditAfter"`
	RevealAfter Duration        `json:"revealAfter"`
	Season      json.RawMessage `json:"season"` // merged onto Default() for every season
}

// Anchor is a fixed instant, or Now for "now".
type Anchor struct {
	At  time.Time
	Now bool
}

// CycleTimes are one season's step times.
type CycleTimes struct {
	StartsAt, CloseAt, AuditAt, RevealAt, NextSeasonAt time.Time
}

// LoadCycleConfig reads a cycle config file (unknown keys are errors) and validates it.
func LoadCycleConfig(path string) (CycleConfig, error)
// SeasonBase is Default() with the Season overrides applied.
func (c CycleConfig) SeasonBase() (SeasonConfig, error)
// Validate reports every problem; teams, leagues, divisions is the league's shape (E16.1's Shape).
func (c CycleConfig) Validate(teams, leagues, divisions int) error
// Times are the step times of a season starting at startsAt. CloseAt is
// when the last game-day's slot ends (Friday 18:00 by default): the close
// runs when the season completes, and CloseAt is the time it records.
func (c CycleConfig) Times(base SeasonConfig, startsAt time.Time) CycleTimes
// FirstSeasonStart is season 1's start: the latest anchor + k×period not after
// now whose AuditAt is still ahead, else the next one. With Anchor.Now, the
// start of the slot now falls in.
func (c CycleConfig) FirstSeasonStart(base SeasonConfig, now time.Time) time.Time
```

- [x] `Validate`: `period > 0`; `0 < auditAfter < revealAfter < period`; the season base merged with the shape and a start at the anchor validates (`SeasonConfig.Validate`); its last game-day ends by the Audit (`SlotTime(GameDays()) + slotLength ≤ startsAt + auditAfter`); `seasonDuration ≤ period`; a fixed anchor is a playing slot boundary. Every problem is reported, naming the key.
- [x] **Worked example** (defaults, season starting Monday `2026-12-14T00:00:00Z`): game-day 1 Monday 00:00, game-day 114 Friday 17:00, `CloseAt` Friday `2026-12-18T18:00:00Z`, `AuditAt` Saturday `2026-12-19T00:00:00Z`, `RevealAt` Sunday `2026-12-20T12:00:00Z`, `NextSeasonAt` Monday `2026-12-21T00:00:00Z`. `FirstSeasonStart` at Wednesday `2026-12-16T09:30Z` is `2026-12-14T00:00Z` (this week, under way); at Saturday `2026-12-19T08:00Z` it is `2026-12-21T00:00Z` (next week).
- [x] `internal/config`: `CycleConfigPath string \`env:"CYCLE_CONFIG_PATH" envDefault:"config/cycle.default.yaml"\`` (add it to `config_test.go:14`'s list). The server loads and validates it in `setup` (fail fast) when it loads the league file.

### 2. State (a new migration, `make migrate-new name=league_cycle`)

```sql
-- +goose Up
-- The weekly cycle (E16.4): where the persistent league is in its week.
ALTER TABLE league_meta ADD COLUMN cycle_state TEXT
    CHECK (cycle_state IS NULL OR cycle_state IN ('running', 'closed', 'audited', 'revealed'));
ALTER TABLE league_meta ADD COLUMN cycle_season_id TEXT REFERENCES seasons (id) ON DELETE RESTRICT;
ALTER TABLE league_meta ADD COLUMN cycle_updated_at TEXT;

-- Set by the close step: the season's standings are final.
ALTER TABLE seasons ADD COLUMN closed_at TEXT;

-- One row per season and step: done (in the step's own transaction) or
-- failed (written after the step's transaction rolled back).
CREATE TABLE cycle_steps (
    season_id       TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    step            TEXT NOT NULL CHECK (step IN ('first_season', 'close', 'audit', 'reveal', 'next_season')),
    status          TEXT NOT NULL CHECK (status IN ('done', 'failed')),
    due_at          TEXT NOT NULL,
    attempts        INTEGER NOT NULL CHECK (attempts >= 1),
    last_error      TEXT,
    last_attempt_at TEXT NOT NULL,
    done_at         TEXT,
    PRIMARY KEY (season_id, step)
) STRICT;
-- +goose Down
DROP TABLE cycle_steps;
ALTER TABLE seasons DROP COLUMN closed_at;
ALTER TABLE league_meta DROP COLUMN cycle_updated_at;
ALTER TABLE league_meta DROP COLUMN cycle_season_id;
ALTER TABLE league_meta DROP COLUMN cycle_state;
```

  The current season number is `seasons.number` of `cycle_season_id` (no copy in `league_meta`). For `first_season`, `cycle_steps.season_id` is the new season `S1`. Queries in a new `queries/cycle.sql`: `GetCycle`, `MoveCycle` (the compare-and-set below), `SetSeasonClosed`, `UpsertStepDone`, `UpsertStepFailed`, `GetStep`, `ListSteps` (newest first, limit). `make sqlc`.

### 3. The state machine

| From | Step | To | Due | What runs, in one transaction |
|---|---|---|---|---|
| (no state) | `first_season` | `running` (S1) | at once, on a file league with no season | `CreateNextSeasonTx` (N = 1, start `FirstSeasonStart`, `UnsealsAt` = its `AuditAt`), status `running`, then `Steps.NewSeason` |
| `running` | `close` | `closed` | the season is `completed` | `Steps.Close` (E18.2's `CloseSeasonTx`; `ErrSeasonNotOver` = not yet), `seasons.closed_at` |
| `closed` | `audit` | `audited` | `now ≥ AuditAt` | `Steps.Audit` (E18.4, which calls `store.UnsealSeasonStats`) |
| `audited` | `reveal` | `revealed` | `now ≥ RevealAt` | `Steps.Reveal` (E19.6) |
| `revealed` | `next_season` | `running` (N+1) | `now ≥ NextSeasonAt` | `CreateNextSeasonTx` (N+1, start `StartsAt + period`, `UnsealsAt` = the new season's `AuditAt`; rosters and lineups from `CurrentRosterSeason`, where the Reveal wrote its changes), status `running`, then `Steps.NewSeason` (E21.1, E21.3) |

- [x] **One step, one transaction.** Each step runs inside one write transaction, in this order: (1) **claim**: `MoveCycle` updates `league_meta` to the new state (and season) `WHERE cycle_state IS :from AND cycle_season_id IS :season`; zero rows means someone else already moved it (another tick, an admin advance): roll back and stop, it's not an error; (2) the step's work and hooks; (3) `UpsertStepDone`. Any error rolls back all three. Because the database's single writer serialises transactions, two concurrent attempts can't both pass the claim.
- [x] **Failure.** After a rollback, a separate small transaction writes `UpsertStepFailed` (attempts + 1, the error text, `last_attempt_at` = wall clock), and the failure is logged at error level with `season_id`, `step`, `attempts`. The step is retried on a later tick after a backoff of `min(1m × 2^(attempts−1), 1h)` (1, 2, 4, 8, 16, 32 minutes, then hourly). Nothing else moves while a step is failing: the cycle is strictly in order. E16.5 shows failures and adds a manual retry.
- [x] **Restart.** Nothing is in memory that matters: the state, the season and failures are in the database. A crash mid-step leaves the transaction uncommitted (SQLite rolls it back), so the step simply runs again on the next tick. A crash after the commit but before the scheduler is poked is harmless: the scheduler polls on its own.
- [x] **Catch-up.** A tick keeps running due steps until none is due (at most 5 per tick, then it yields to the loop). After an outage that spans a weekend, the next tick may run close (if the scheduler has finished the season's games), audit, reveal and next season in a row; the new season's past game-days then catch up in fast mode through E11.4. An outage of several weeks repeats this week by week (each season's games must complete before its close).

### 4. The step interface (what E18.2, E18.4, E19.6, E21.1 and E21.3 plug into)

```go
// CycleState is league_meta.cycle_state.
type CycleState string

const (
	CycleRunning  CycleState = "running"
	CycleClosed   CycleState = "closed"
	CycleAudited  CycleState = "audited"
	CycleRevealed CycleState = "revealed"
)

// StepName is cycle_steps.step.
type StepName string

const (
	StepFirstSeason StepName = "first_season"
	StepClose       StepName = "close"
	StepAudit       StepName = "audit"
	StepReveal      StepName = "reveal"
	StepNextSeason  StepName = "next_season"
)

// StepContext is what a step gets. It runs inside the write transaction
// that moves the cycle on; returning an error rolls back the step, the
// state change and everything else written in it.
type StepContext struct {
	Tx         *sql.Tx      // for hand-written SQL
	Q          *db.Queries  // sqlc queries on the same transaction
	LeagueSeed uint64
	// Season is the season the step is about: the one closing, audited or
	// revealed; for NewSeason hooks, the season just created.
	Season CreatedSeason // E16.3: ID, Number, Seed, Previous, Config
	Step   StepName
	// At is when the step was due (CycleTimes), not the wall clock: record it
	// in any row the step writes, so a rerun writes the same rows.
	At  time.Time
	Log *slog.Logger
}

// StepFunc is one piece of a cycle step. It must be deterministic: the same
// database state and StepContext give the same writes. It draws randomness
// only from named streams of sc.Season.Seed (rng.New(seed).Stream("<name>"),
// the names in docs/league.md), never the wall clock, global randomness or
// map order. It must not commit, roll back or open another transaction, and
// it must not touch a game that isn't final or failed.
type StepFunc func(ctx context.Context, sc StepContext) error

// CycleSteps are the injected steps. A nil step does nothing; the cycle still
// moves on. NewSeason hooks run in order after the new season is created and
// running, in the same transaction.
type CycleSteps struct {
	Close     StepFunc   // E18.2: CloseSeasonTx (lock standings, champion, runner-up, last place); ErrSeasonNotOver = not yet
	Audit     StepFunc   // E18.4: categories, awards, candidates; E21.2's verdicts
	Reveal    StepFunc   // E19.6: items, Settlements, gear, team abilities, the Hopper
	NewSeason []StepFunc // E21.1 Grievances, E21.3 team abilities
}
```

  Later stories compose their pieces inside their step (E19.6's Reveal calls E21.2's Settlements and E22.1's Hopper itself) and add themselves to `cmd/server`'s `CycleSteps`; nothing in `league` names them. `league.Cycle` itself never imports the stories' packages.

- [x] Add `func (s *Store) WriteTxSQL(ctx context.Context, fn func(tx *sql.Tx, q *db.Queries) error) error` (exported `writeTx`) so the cycle can hand steps both.

### 5. The `Cycle` service (`internal/league/cycle.go`)

```go
// CycleDeps are what a Cycle is built from. Store, Scheduler, Generate and Config are required.
type CycleDeps struct {
	Store     *store.Store
	Scheduler *SeasonScheduler // poked after a new season; E16.5's advance fast-forwards through it
	Generate  GenerateFunc     // schedule.Games
	Config    CycleConfig
	Steps     CycleSteps
	Clock     runner.Clock     // nil: the wall clock
	Poll      time.Duration    // longest sleep (default DefaultPollInterval)
	Logger    *slog.Logger
}

// NewCycle builds the cycle and registers for the scheduler's season-completed callback.
func NewCycle(d CycleDeps) *Cycle
// Run ticks until ctx ends: at once, whenever the scheduler completes a season,
// at the next step's due time, or every Poll, whichever comes first.
func (c *Cycle) Run(ctx context.Context) error
// Tick runs every due step in order (Run calls it; tests call it with a fake clock).
func (c *Cycle) Tick(ctx context.Context) error
// Wake asks for an early tick without blocking.
func (c *Cycle) Wake()
// Status is the cycle for the admin panel (E16.5 serves it).
func (c *Cycle) Status(ctx context.Context) (CycleStatus, error)
// SealedUntil says whether a season's cumulative stats are sealed and until
// when (E17.1): sealed while it is the cycle's season in state running or
// closed, until its AuditAt. Other seasons are never sealed.
func (c *Cycle) SealedUntil(ctx context.Context, season SeasonID) (until time.Time, sealed bool, err error)
// Healthy is the /readyz check: the loop ticked within the last three polls.
func (c *Cycle) Healthy(ctx context.Context) error
```

  `CycleStatus` holds the season (ID, number), state, the season's `CycleTimes`, the next step and when it is due (or what it waits for: `season` while games remain, `time` otherwise), the failing step if any (step, attempts, last error, last attempt, next retry), and the last 20 `cycle_steps` rows. E16.5 turns it into JSON.

- [x] **Coexisting with the E11.4 scheduler.** The scheduler still owns games: starting, catching up, recovering, completing a season. The cycle owns seasons on a file league: creating, starting (status `running` in the step's transaction), closing. The two meet in two places only:
  - `SeasonScheduler.OnSeasonCompleted(fn func(SeasonID))` (new, like `GameStarter.OnFinished`): `complete` calls it after a season moves to `completed`; the server passes `cycle.Wake`.
  - `SeasonScheduler.Poke()` (exported `poke`): the cycle calls it after `first_season` and `next_season` commit, so game-day 1 starts without waiting for a poll.
- [x] **The server** (`cmd/server/main.go`): when `BootResult.Mode` is `seeded` or `file`, build the cycle after `newGameServices` with `Steps` from the stories that exist (none yet: all nil), run it in its own goroutine after `gs.scheduler.RecoverInProgress`, add `api.Check("cycle", cycle.Healthy)` to `/readyz`, and stop it **before** the scheduler in `shutdownPlan` (`stopCycle`, `cycleDone`). With `BootRandom`, no cycle: everything behaves as today. Log one line per step: `cycle step done` (season_id, step, state, due_at, took).
- [x] **Admin and tools on a file league** (`internal/league/admin.go`, `cmd/season/main.go`): `Admin.CreateSeason` returns the new `ErrCycleManaged` when `league_meta.source = 'file'`; the API maps it to 409 `cycle_managed` (`internal/api/admin_seasons.go`, `docs/api.md`). `cmd/season` refuses with the message in the Context. 
- [x] **Replays after the close:** `games.Service.Replay` returns the new `games.ErrSeasonClosed` for a game whose season has `closed_at`; `POST /admin/games/{id}/replay` maps it to 409 `season_closed` (`docs/api.md`; the admin panel shows the message as it shows other 409s).

### 6. Docs

- [x] `docs/league.md`, "The weekly cycle": the timeline with the default times, the states and steps table, the config keys, season 1's start, catch-up after downtime, failures and backoff, what each later story plugs in, and `CYCLE_CONFIG_PATH`. `docs/api.md`: `cycle_managed`, `season_closed`. `README.md`: the environment variable.

## Out of scope

- The steps' contents: closing the standings (E18.2), the Audit (E18.4), the Reveal (E19.6), Grievances (E21.1), team abilities (E21.3). Until they land, those steps are no-ops.
- Sealing stats in the API: E17.1 (it uses `SealedUntil`).
- The dev cycle config, `make` target, admin endpoints and panel: E16.5.
- Offseason pages: E23.1.

## Technical notes

- **Packages / files:** `internal/league/cycle.go`, `cycleconfig.go`, `cycle_test.go`; `internal/league/scheduler.go` (`OnSeasonCompleted`, `Poke`); `internal/league/admin.go`; `internal/store/store.go` (`WriteTxSQL`); a new migration and `queries/cycle.sql`; `internal/games/service.go`; `internal/api/admin_seasons.go`, `admin_games.go`; `internal/config/config.go`; `config/cycle.default.yaml`; `cmd/server/main.go`, `shutdown.go`; `cmd/season/main.go`; docs.
- **Determinism:** steps get `At` (the due time), not the wall clock, and the season's seed; only `cycle_steps.last_attempt_at` and log lines use the wall clock. Rebuilding a league from the file and running the same number of seasons gives the same database apart from those timestamps.
- **Purity:** `internal/league` is not a pure package (it already uses the store and the clock interface), but the cycle must take its clock from `CycleDeps.Clock` so tests drive it with `runnertest.NewFakeClock`.
- **Concurrency:** `Run` is one loop; `Tick` may also be called by E16.5's handlers, so it holds a mutex for the whole tick. Steps never run concurrently with each other. The claim (compare-and-set) makes a step that lost a race a no-op.
- **Long steps:** the Reveal (E19.6) writes many rows in one transaction. The single writer blocks game event writes meanwhile; that's acceptable on a Sunday with no games. Keep each step's work in memory and write it in one pass.
- **Hidden data:** no lore faction or origin is written by the cycle; `cycle_steps.last_error` is admin-only (E16.5).

## Acceptance criteria

- [x] With a fake clock, a file league (6 teams from `config/league.dev.yaml` and a small season) runs `first_season → close → audit → reveal → next_season` twice, creating `S1`, `S2`, `S3` linked in order, each moving to `running` at its start; `cycle_steps` has a `done` row per step with `due_at` equal to the step's time.
- [x] A `Close` step returning `ErrSeasonNotOver` leaves no `failed` row and no backoff; the close runs on a later tick once the games are over.
- [x] Audit and Reveal never run before their times, even if the season completed early; close never runs before the season is `completed`.
- [x] A step whose `StepFunc` returns an error leaves the state, the season and every table unchanged except a `failed` row (attempts 1, the error); it is retried after 1 minute, then 2, …; when the step succeeds the row becomes `done` and the cycle moves on.
- [x] A step that panics or whose process dies mid-transaction (simulated by cancelling the context inside a `StepFunc`) leaves no partial writes, and the next tick runs it again.
- [x] Two `Tick`s at once (two goroutines) run each step once.
- [x] Booting on a Wednesday of the anchor's week creates `S1` starting that Monday; booting on a Saturday creates it for the next Monday (unit tests of `FirstSeasonStart` plus one integration test).
- [x] A server restart between any two steps (stop the loop, build a new `Cycle` on the same database) continues from the stored state with no step run twice.
- [x] With the default config, `CycleTimes` for a season starting `2026-12-14T00:00:00Z` match the worked example; an invalid cycle config (audit after reveal, last game-day after the Audit) is refused at startup with every problem named.
- [x] On a file league, `POST /admin/seasons` returns 409 `cycle_managed` and `cmd/season` exits with an error; on a random league both behave as before. Replaying a failed game of a closed season returns 409 `season_closed`.
- [x] On a random-league database the server starts no cycle and `/readyz` has no `cycle` check.

## Test plan

- `go test ./internal/league -run 'Cycle' -count=1` (fake clock, `storetest.New(t)`, the full-week run, failures and backoff, the race, restarts, `FirstSeasonStart` and `CycleTimes` tables).
- `go test ./internal/league ./internal/games ./internal/api ./cmd/server ./cmd/season -count=1`.
- `go test -race -short -count=1 ./internal/league ./cmd/server`.
- `make sqlc`, then `make sqlc-check`.
- A manual run on a scratchpad database with a cycle config of a few minutes (E16.5 ships the real one): `APP_ENV=dev DATABASE_PATH=<scratchpad>/cycle.db HTTP_ADDR=:18123 ADMIN_TOKEN=dev CYCLE_CONFIG_PATH=<scratchpad>/cycle.yaml LEAGUE_CONFIG_PATH=config/league.dev.yaml go run ./cmd/server`; watch the `cycle step done` lines; kill it mid-week and start it again. Never on `:8080` or `data/baseball.db`.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
