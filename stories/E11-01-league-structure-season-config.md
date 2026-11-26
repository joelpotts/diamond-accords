# E11.1 — League structure & season config

| Field | Value |
|---|---|
| **Epic** | E11 — League & Season |
| **Milestone** | M4 |
| **Points** | 3 |
| **Depends on** | E1.4, E1.5, E1.6, E6.1, E0.4, E10.5 |
| **Blocks** | E11.2, E11.3, E11.4, E11.7, E12.1, E12.6 |
| **Plan refs** | §5.3, §6.5, §10.2, §12.1, §13.1, §13.2, §20 (Q1) |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: `CreateSeason` gains a transaction form `CreateSeasonTx` and a numbered-season option (E16.3), sealing options (E17.1) and Grievance filing (E21.1); `SeasonConfig` gains `teamAbilities` (E21.3). Persistent-league season IDs are `S<N>`.

## User story

As an admin, I want to define a league (leagues, divisions, teams) and a validated season configuration so that the schedule generator and scheduler have one source of truth for how big the season is and how fast it runs.

## Context

**Revised 2026-11-19 (implemented):** the default season is now **20 teams** (2 leagues × 2 divisions of 5), **114 games per team** and **no games on Saturday or Sunday** (UTC). Game-days run one per hour, around the clock, Monday to Friday: 120 playing slots, of which 114 are used and 6 are spare at the end of Friday. 20 × 114 / 2 = **1,140 games**, **10 games per game-day**, 10 live games at peak. All games of a game-day start at the same moment, on the hour (no stagger). The season starts Monday 00:00 UTC and ends before the next Monday 00:00 UTC: it never spills into a weekend or the following week.

**Revised 2026-11-19 (implemented): what changed in the code.**

- `config/season.default.yaml` is 20 teams, 2 leagues × 2 divisions, 114 games, `seasonDuration: 168h`, `slotLength: 1h`, `startsAt` Monday 2026-01-05 00:00 UTC, `restDays: [saturday, sunday]`, `maxConcurrentGames: 10`. `staggerMax` is gone from the config, the struct, validation and the warning (an unknown key now, so an old file naming it is an error). `season.dev.yaml` keeps 6 teams × 20 games with `restDays: []`.
- `restDays` is a `[]Weekday` (`type Weekday time.Weekday`, written `saturday` in YAML and JSON, any case in, lower case out). Validation: no repeats, not all seven, `startsAt` on a slot boundary (a multiple of `slotLength` after midnight UTC) and not on a rest day, and **the playing slots must cover the game-days** (`114 game-days, but only 100 playing slots ...`).
- New pure helpers: `IsRestDay(t)`, `SlotStarts() []time.Time` (every playing slot from `startsAt`, whole slots only, a slot that starts on a rest day is skipped), `SlotTime(gameDay) (time.Time, ok)` (1-based, `SlotStarts()[n-1]`; every game of a game-day starts together). `Slots()` now counts playing slots (120 by default) and `BufferSlots()` is `Slots() - GameDays()` (6).
- Seed targets for the default league (`make seed-full`, `make demo-seed`, the compose seed) are 20 teams, 2 leagues, 2 divisions. The SSE load test script and the seed command's own 30-team test keep 30 teams: they don't depend on the season.
- Tests: the default-config, validation (new rest-day, start and capacity cases), weekday JSON, `TestSlotTimes` (game-day 1 on Monday 00:00, game-day 114 on Friday 17:00, no slot on a weekend) and `TestSlotTimesSkipTheWeekend` (Saturday 23:00 followed by Monday 00:00 when only Sunday rests). The schedule tests use the new default (1,140 games, 10 a day, 57 home games each); `docs/league.md` is updated.
- If the math ever leaves slots unused (for example an odd number of teams), prefer giving a few teams an off day in a slot over adding games on a rest day or in the next week. Games are never scheduled outside the playing slots; the generator already supports off days (E11.2).

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Types:** `Duration` (a string like `"1h"` in YAML and JSON) and `Seed` (a number or string in, a string out) instead of `time.Duration` and `uint64`, so the stored JSON reads well and seeds survive JavaScript. `Rules` is a small `{innings, extraInningRunner, infieldFly}` (JSON key `ruleset`, with `Engine()` giving the `engine.RuleSet`), not the engine type: no debug or test fields in a stored config. `Events` is `eventscfg.Config` (E10.5), and a season changes single values in it (`Merge`). JSON keys are camelCase, including the four E12.6 shows publicly (`teams`, `gamesPerTeam`, `slotLength`, `ruleset`).
- **Loading:** `Default()`, `Dev()` and `cfg.Merge(yaml-or-json)` with unknown keys rejected (not koanf). `Slots()` is added next to the derived values.
- **Structure:** the stored teams already have divisions (`teams.division_id` is required, and E12.6 reads it), so `CreateSeason` uses `LoadStructure` and refuses a stored layout that isn't the shape the config asks for (`Structure.Check`), with a message saying what differs. `Assign` is the pure "lay these teams out as the config says" builder (sorted by ID, contiguous blocks, errors with too few teams); seed with matching `--teams/--leagues/--divisions`. `Assign` uses blocks while the generator deals teams round robin, so the two layouts differ for the same IDs; schedules (E11.2) read the stored one.
- **Season rows:** the `seasons` table, its status check and `EnsureSeason` already existed (E1.6, E6.1), so there was no migration. New queries are in `queries/seasons.sql` (`CreateSeason`, `GetSeason`, `UpdateSeasonStatus`, `ListDivisionsWithTeams`, `CopyRoster`, `CopyLineup`, plus two for the id). Season ids are `<year>-S<n>`.
- **`CreateSeason(ctx, store, cfg, opts)`**: `opts.RosterFrom` (default `exhibition`) says where rosters and lineups are copied from, and `opts.Scheduler` (an interface taking the transaction's `*db.Queries`) runs inside the same transaction, which is how E11.2 and E11.3 plug in. `storetest.LeagueShaped` seeds a league with a given number of leagues and divisions.
- Documented in `docs/league.md`. The admin endpoint is E11.7.

**Revised 2026-11-06:** no rain (README working assumption 11), so there are no rain-outs, make-ups or doubleheaders. `BufferSlots()` is just the spare hours left after the last game-day.

E11 turns the single-game pipeline from M2 (runner, persistence, SSE) into a full season. This story defines the **shape** of a season. Later stories consume it: E11.2 builds the schedule, E11.3 assigns slots and seeds, and E11.4 runs the games.

**Season math, default config (§13.1):**

- 20 teams, organised as 2 leagues × 2 divisions (5 teams per division). 114 games per team ⇒ 20 × 114 / 2 = **1,140 games**.
- The season is organised into **114 game-days**. Each game-day has 10 games played concurrently, so every team plays once per game-day.
- The season runs Monday 00:00 to the next Monday 00:00 UTC (168 hours) but **Saturday and Sunday are rest days** (`restDays`), so the playing slots are the 120 hours of Monday to Friday. **One game-day per hour** fits: 114 slots plus 6 spare hours at the end of Friday (never scheduled; slack for catch-up after downtime). A game-day never falls on a rest day, and a series may run across the end of a day but never across a weekend, because the whole season sits inside Monday to Friday.
- A paced game is about 450–650 events, which is **10–15 minutes** live. That leaves about 45 minutes between game-days for catch-up and standings recaps.
- Peak concurrency is 10 live games.
- These values are configurable: `teams`, `gamesPerTeam`, `seasonDuration`, `slotLength`, `paceMultiplier`, `restDays`. Every game-day starts exactly on a slot boundary: all games of a game-day start at the same time.

**Working assumption 1 (README):** league size is configurable. The default is 20 × 114 (was 30 × 162 until 2026-11-19). Dev and test use small leagues, for example 6 teams × 20 games.

**Schema (§12.1)** this story uses or completes (SQLite since 2026-11-06, README assumption 10; JSON columns are `TEXT` with `CHECK (json_valid(...))`, timestamps are RFC3339 UTC `TEXT`):

```sql
leagues(id PK, name), divisions(id PK, league_id FK, name)
teams(id PK, city, name, abbrev, colors json, division_id FK, park json)
roster_entries(team_id FK, player_id FK, season_id FK)   -- the 9
lineups(team_id FK, season_id FK, slots json)           -- one fixed batting order
seasons(id PK, name, config json, status, starts_at, ends_at)
```

Reference tables (`leagues`, `divisions`, `teams`, …) come from E1.6. If `seasons` was not created by E6.1 (`games.season_id` is an FK to it), this story adds the migration. Rosters and lineups are **per season** (`season_id`). Creating a season therefore copies each team's current 9-player roster and its single fixed lineup (E1.4) into season-scoped rows. There is no rotation, bullpen or vs-hand lineup (README assumption 4, E1.6).

The season config also carries values that other epics read:
- The pace multiplier (§10.2): `1.0` is live and `0` is fast mode. This is used by E3.1 and E11.7.
- The wind and flavor-event config block from E10.5 (revised 2026-11-11: weather events became flavor events).

## Scope

- [x] `internal/league/config.go`: `SeasonConfig` type with defaults, YAML/JSON tags, and `Validate()`.
- [x] `config/season.default.yaml` (20 × 114, Monday to Friday) and `config/season.dev.yaml` (6 teams × 20 games, `slotLength` 2m, for local and dev).
- [x] Derived values: `GameDays()`, `TotalGames()`, `BufferSlots()`, `EndsAt()`.
- [x] League structure builder: assign seeded teams (E1.5) to leagues and divisions according to the config, deterministically by team ID order. If too few teams exist, fail with a clear error.
- [x] `seasons` migration if it is missing, plus the status enum: `draft`, `scheduled`, `running`, `paused`, `completed`.
- [x] `league.CreateSeason(ctx, store, cfg) (SeasonID, error)`: insert the `seasons` row (`config` = the fully resolved config including defaults, as JSON text), and copy the roster and lineup per team for the season. This runs in one transaction. Schedule generation is delegated to E11.2 and E11.3 through an interface, so this story can merge first.
- [x] sqlc queries: `CreateSeason`, `GetSeason`, `UpdateSeasonStatus`, `ListDivisionsWithTeams`, the season roster/lineup copy queries.

## Out of scope

- Schedule generation: E11.2. Slots and seeds: E11.3.
- The admin HTTP endpoint `POST /admin/seasons`: E11.7.
- Postseason brackets (§13.4, stretch). Not a story.
- Aging, progression and transactions across seasons (working assumption 3).

## Technical notes

- **Packages / files:** `internal/league/config.go`, `internal/league/structure.go`, `internal/league/season.go`, `migrations/NNNN_seasons.sql`, `queries/seasons.sql`, `config/season.*.yaml`.
- **Interfaces / types:**
  ```go
  type SeasonConfig struct {
      Name               string        `yaml:"name"`
      Seed               uint64        `yaml:"seed"`
      StartsAt           time.Time     `yaml:"startsAt"`
      Teams              int           `yaml:"teams"`              // 30
      Leagues            int           `yaml:"leagues"`            // 2
      DivisionsPerLeague int           `yaml:"divisionsPerLeague"` // 3
      GamesPerTeam       int           `yaml:"gamesPerTeam"`       // 162
      SeasonDuration     time.Duration `yaml:"seasonDuration"`     // 168h
      SlotLength         time.Duration `yaml:"slotLength"`         // 1h
      RestDays           []time.Weekday `yaml:"restDays"`          // [saturday, sunday] (UTC); none in dev
      PaceMultiplier     float64       `yaml:"paceMultiplier"`     // 1.0; 0 = unpaced
      SeriesLength       [2]int        `yaml:"seriesLength"`       // [2,4]
      OpponentWeights    struct{ Division, League, Interleague float64 } `yaml:"opponentWeights"`
      MaxConcurrentGames int           `yaml:"maxConcurrentGames"` // passed to runner.Manager
      Rules              engine.RuleSet `yaml:"rules"`             // no DH (the pitcher bats); auto-runner off
      Events             EventsConfig  `yaml:"events"`             // owned by E10.5; opaque here
  }
  ```
- **Validation rules:**
  - `Teams % (Leagues*DivisionsPerLeague) == 0`.
  - `Teams*GamesPerTeam` is even.
  - `GameDays = GamesPerTeam` when `Teams` is even. Otherwise off days are needed: `GameDays = ceil(Teams*GamesPerTeam/2 / floor(Teams/2))`.
  - The number of **playing slots** in `[StartsAt, StartsAt+SeasonDuration)` (hours that are not on a rest day) is at least `GameDays`.
  - `restDays` are valid weekday names (no duplicates, not all seven), and `StartsAt` is on a slot boundary of a playing day (hour boundary with the default `slotLength`).
  - `PaceMultiplier >= 0`.
  - `SeriesLength[0] >= 1 && SeriesLength[0] <= SeriesLength[1]`.
  - The weights are non-negative and not all zero.
  - **Warn** (do not fail) when the expected paced game length (about 15 min × `PaceMultiplier`) exceeds `SlotLength`.
- **Config precedence:** file defaults, then the YAML file, then the overrides in the admin request body (E11.7). The resolved config is stored in `seasons.config` so a season never depends on files changing later.
- **Gotchas:**
  - Keep `SeasonConfig` free of DB types so `internal/league/schedule` stays pure and unit-testable.
  - `time.Duration` in YAML must accept `"1h"` strings. Use a custom unmarshal or koanf (E0.4).

## Acceptance criteria

- [x] With the default config, `GameDays() == 114`, `TotalGames() == 1140`, `Slots() == 120`, `BufferSlots() == 6`, and `EndsAt() == StartsAt + 168h` (the next Monday 00:00 UTC; `StartsAt` is a Monday).
- [x] The dev config (6 teams × 20 games) validates. The structure builder produces the configured leagues and divisions, and every team is in exactly one division.
- [x] Each validation rule above has a failing-config unit test with a descriptive error, for example `teams (31) not divisible by leagues×divisions (6)`.
- [x] `CreateSeason` inserts one `seasons` row with status `draft` and the fully resolved `config` JSON. For every team it writes 9 `roster_entries` and one `lineups` row. All of this happens in a single transaction: a forced failure leaves no rows.
- [x] The resolved config round-trips: unmarshal the stored JSON back to `SeasonConfig`, and it equals the original.
- [x] Assigning teams to divisions is deterministic: the same teams always give the same divisions.

## Test plan

- Unit: table-driven `Validate()` tests, derived-value tests, and structure-builder tests (`go test ./internal/league/...`).
- Integration (`storetest.New(t)`, temp-file DB): seed 20 teams (E1.5), call `CreateSeason`, then assert row counts and the transaction rollback on injected failure.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
