# E11.3 — Slot assignment & seeds

| Field | Value |
|---|---|
| **Epic** | E11 — League & Season |
| **Milestone** | M4 |
| **Points** | 2 |
| **Depends on** | E11.1, E11.2, E6.1, E2.1 |
| **Blocks** | E11.4, E11.7, E12.3 |
| **Plan refs** | §7.1, §12.1, §13.1, §13.2 (steps 4–5), §15.3, D10 |
| **Area** | backend |
| **Status** | Done |

## User story

As the scheduler, I want every scheduled game persisted with a stable game ID, a wall-clock start time and a deterministic seed so that games start at predictable times and every game can be replayed exactly.

## Context

**Revised 2026-11-19 (implemented):** differences from the text below.

- **Start times:** games start on the hour, all together, never on a rest day: `scheduled_at` is `cfg.SlotTime(gameDay)` (E11.1), with no stagger. `staggerMax`, the stagger shuffle and the Live Board "lockstep" argument (§15.3) are gone. Default season: game-day 1 on Monday 00:00 UTC, game-day 114 on Friday 17:00 UTC.
- **Types and packages:** `league.ScheduledGame` is the generator's game type (`schedule.ScheduledGame` is an alias of it), because `schedule` imports `league` and the reverse would be a cycle. So `AssignSlots(season, cfg, games []ScheduledGame) ([]GameRow, error)` takes the games, not a `schedule.Schedule`, and returns an error for a game-day outside the season. `GameID(season, n)` builds the IDs. Files: `internal/league/slots.go`, `internal/league/seed.go`.
- **Wiring:** `league.ScheduleWith(generate, logger)` is the `Scheduler` for `CreateSeason` (E11.1): generate, `AssignSlots`, `PersistSchedule`, log the report. The real generator is `schedule.Games` (a `league.GenerateFunc`). E11.7 calls `CreateSeason(..., CreateOptions{Scheduler: league.ScheduleWith(schedule.Games, log)})`.
- **Persisting:** `PersistSchedule(ctx, q *db.Queries, season, rows)` (no `cfg`: the rows already hold everything) runs on the season's write transaction and inserts one row at a time with the generated `InsertScheduledGame` query, not batched multi-row `INSERT`s: sqlc cannot generate those, and creating plus scheduling the whole default season (1,140 games) takes about 30 ms. `engine_version` is empty, `hooks` `[]`, `setup_snapshot` `{}` and `schema_version` the current one until the game starts; E11.4 fills them with `SetGameSetup`. New queries: `InsertScheduledGame`, `ListSeasonGames` (schedule order, no setup).
- **Tests** (`internal/league/slots_test.go`): the default season (1,140 IDs in order, one start time per game-day on the hour, Monday to Friday, seeds), `GameSeed` pinned (`GameSeed(42, "2026-S1-G0001") = 11489429207777033502`, checked against an independent implementation), determinism and another seed, skipping a rest day (Saturday 23:00 to Monday 00:00 with only Sunday resting), refusing game-days outside the season, `CreateSeason` with the real generator for dev (60 games, `scheduled`, seed round-trip with seeds >= 2^63, index use) and for the default season, and a failed insert rolling back. Documented in `docs/league.md`.

**Revised 2026-11-06:** games are never moved (no rain, README working assumption 11). `games.status` is `scheduled`, `in_progress`, `final` or `failed` (E6.1).

This story implements steps 4–5 of §13.2 and writes the `games` rows:

4. Assign `scheduled_at` = the start of the game-day's slot: one slot per hour, counting only hours that are not on a rest day. **No stagger** (revised 2026-11-19).
5. Generate per-game seeds from season seed: `seed = hash(seasonSeed, gameID)`.

With the defaults (§13.1, revised 2026-11-19), there is one game-day per hour (`slotLength = 1h`) for 114 game-days, Monday to Friday, round the clock. Each game-day has 10 games and **all 10 start at exactly the same time, on the hour**. A game-day is never started the moment the previous one ends: it waits for the next hour. Saturday and Sunday (UTC) have no slots, so Friday 23:00 is followed by Monday 00:00 if the season were longer; the default season ends before that (114 of the 120 slots are used, 6 are spare).

`games` schema (§12.1, as created in SQLite by E6.1):

```sql
games(id TEXT PK, season_id FK, game_day INTEGER, away_team_id, home_team_id,
      scheduled_at TEXT /*RFC3339 UTC*/, status 'scheduled'|'in_progress'|'final'|'failed',
      seed INTEGER /*int64 bit-cast of uint64*/, engine_version TEXT, schema_version INTEGER,
      hooks TEXT /*JSON*/, setup_snapshot TEXT /*JSON*/, final_state TEXT /*JSON*/,
      away_score INTEGER, home_score INTEGER, innings INTEGER, started_at TEXT, ended_at TEXT) STRICT
-- index games(season_id, scheduled_at), games(status)
```

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (README working assumption 10). Seeds are stored in a signed 64-bit `INTEGER` column (bit-cast, never `REAL` or `TEXT`), `scheduled_at` is RFC3339 UTC text, and the schedule is written with batched multi-row `INSERT`s instead of `COPY`. Tests use `storetest.New(t)` instead of testcontainers.

At creation, only `id`, `season_id`, `game_day`, the team IDs, `scheduled_at`, `status='scheduled'` and `seed` are set. `engine_version`, `hooks` and `setup_snapshot` are filled when the game starts (E11.4, D10).

## Scope

- [x] **Game ID format.** IDs must be stable, sortable and human-readable. Number games by `(game_day, home team ID)` order from E11.2: `fmt.Sprintf("%s-G%04d", seasonCode, n)`, for example `2026-S1-G0457`, which matches the §7.1 example.
- [x] **Slot time.** `scheduled_at = cfg.SlotTime(gameDay)` (E11.1): the (gameDay-1)-th playing slot after `startsAt`. With game-day 1-based the first game-day starts at `startsAt`. Slots on a rest day (`restDays`, UTC, Saturday and Sunday by default) are skipped, so with no rest days it is `startsAt + (gameDay-1) × slotLength`. Every game of a game-day has the same `scheduled_at`. Fail with a clear error if a game-day would fall after `startsAt + seasonDuration`.
- [x] **No stagger.** The stagger (`staggerMax`, the `"stagger"` shuffle) is removed (revised 2026-11-19): games of a game-day do not differ in start time.
- [x] **Seed.** `seed = hash(seasonSeed, gameID)`. Use a documented, stable hash: the first 8 bytes of SHA-256 over `uint64LE(seasonSeed) || gameID`, as a big-endian `uint64`. Store it in `games.seed` (SQLite `INTEGER`, signed 64-bit) by bit-casting `int64(seed)`, and convert back with `uint64(...)`. Never store seeds as `REAL` (loses precision above 2^53) or `TEXT`. Document this in `docs/adr` or the package doc.
- [x] `league.PersistSchedule(ctx, tx, seasonID, cfg, schedule)` bulk-inserts all games with batched multi-row `INSERT`s (chunked to stay under SQLite's 32766 bound-parameter limit, e.g. 500 rows per statement) on the writer connection, in the same transaction as `CreateSeason` (E11.1). It then moves the season to status `scheduled`.
- [x] Expose `league.GameSeed(seasonSeed uint64, gameID string) uint64` as a pure function so other components (recovery, replay tooling) compute seeds the same way.

## Out of scope

- Moving games: none (README working assumption 11).
- What happens on Saturday and Sunday: undecided; those days only have no game slots for now.
- Starting games: E11.4.
- Postseason game IDs (§13.4, stretch).

## Technical notes

- **Packages / files:** `internal/league/slots.go`, `internal/league/seed.go`, `queries/games.sql` (add `InsertScheduledGames`, `ListGamesBySeasonDay`).
- **Interfaces / types:**
  ```go
  type GameRow struct {
      ID          string
      SeasonID    string
      GameDay     int
      AwayTeamID  TeamID
      HomeTeamID  TeamID
      ScheduledAt time.Time
      Seed        uint64
  }
  func AssignSlots(seasonCode string, cfg SeasonConfig, sch schedule.Schedule) []GameRow // pure
  func GameSeed(seasonSeed uint64, gameID string) uint64                              // pure
  ```
- **Gotchas:**
  - Keep `AssignSlots` pure and pass `cfg.StartsAt` in. Never call `time.Now()`.
  - Store times in UTC with one fixed format (`2006-01-02T15:04:05Z`), so string comparison and `ORDER BY scheduled_at` sort chronologically. Mixed offsets or fractional seconds would break ordering.
  - A sign-bit-set seed is stored as a negative `INTEGER`. The round-trip test must cover it.
  - The seed depends only on `(seasonSeed, gameID)`, which keeps replays stable.

## Acceptance criteria

- [x] For the default config, 1,140 `games` rows are inserted with unique IDs. All 10 games of game-day 1 start at `startsAt` (a Monday 00:00 UTC) and all 10 of game-day 114 start at `startsAt+113h`, on the hour, still on Friday. No game starts on a Saturday or Sunday.
- [x] Within every game-day all games have the same `scheduled_at`, on a slot boundary (minutes and seconds are zero with the default slot). No `scheduled_at` falls on a rest day. A config whose game-days do not fit in the playing slots is refused.
- [x] With a custom rest-day config (for example only Sunday) and a season that crosses the weekend, game-day slots skip exactly the rest-day hours (unit test across a weekend, including the Friday 23:00 to Monday 00:00 jump).
- [x] `seed == GameSeed(seasonSeed, id)` for every row. A golden test pins `GameSeed(42, "2026-S1-G0001")` to a fixed value so the hash can never change silently.
- [x] Seeds round-trip through the SQLite `INTEGER` column, including values ≥ 2^63.
- [x] Running `AssignSlots` twice with the same inputs gives identical rows. A different season seed changes the seeds, but not the game IDs, game-days or start times.
- [x] After `PersistSchedule`, the season status is `scheduled`. If the insert fails, the transaction is rolled back and no season or games remain.

## Test plan

- Unit: `AssignSlots` and `GameSeed` (golden values, ordering, start times, weekend skipping).
- Integration (`storetest.New(t)`, temp-file DB): `CreateSeason` + `PersistSchedule` for the dev config. Assert counts, the `(season_id, scheduled_at)` index use (`EXPLAIN QUERY PLAN` optional), and the seed round-trip.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
