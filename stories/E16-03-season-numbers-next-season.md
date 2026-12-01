# E16.3 — Season numbers and the next season from the league

| Field | Value |
|---|---|
| **Epic** | E16 — Persistent League Foundation |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E16.2 |
| **Blocks** | E16.4, E17.1, E17.2, E19.1, E21.1, E21.3 |
| **Plan refs** | M5 plan §2 (Monday 00:00), §3.2, §3.3, §12 (seasons gain a number and a link) |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** Three later stories plug into the next-season step: E21.3's `AwardTeamAbilities` (copy the season's `team_ability_grants` into the new season config, so the Grudge, Underdog and Injunction apply); E21.1's loaded Grievance stakes passed to `CreateSeason` (`CreateOptions.Stakes`), which files the Grievances in the same transaction; and E17.1's `CreateOptions.SealStats: true` / `UnsealsAt`. Season N+1 is always copied from the current-state roster (`CurrentRosterSeason`), which the Reveal (E19.6) and the Hopper (E22.1) write to.

## User story

As the league, I want every season to have a number, a seed derived from the league seed, a link to the season before it, and rosters snapshotted from the league as it is now, so that season after season can be created automatically and every season replays the same from the same league.

## Context

**Revised 2026-12-01 (implemented):** differences from the text below.

- **The worked example matched:** `SeasonSeed(20261130, n)` is 9753653949138151012, 1675839773551203092 and 18108314484926185135 for n = 1, 2, 3 (pinned by `TestSeasonSeedWorkedExample`). `simcli schedule --seed 9753653949138151012` schedules the default league (hash `8794c1c05c46d492`, 1,140 games over 114 game-days). Season 1 from Monday 2026-12-07 runs from `2026-12-07T00:00:00Z` to `2026-12-11T17:00:00Z` (stored without milliseconds).
- **Sealed stats aren't wired:** E17.1 hasn't landed, so `CreateOptions` has no `SealStats`/`UnsealsAt` yet. `NextSeasonSpec.UnsealsAt` exists but is unused; E17.1 passes it on in `CreateNextSeasonTx` (planned note added there).
- **The snapshot is built in the store:** `store.SnapshotRoster(ctx, q, team, from, to)` loads each player as `loadPlayer` does and writes `InsertRosterSnapshot`; `CreateSeasonTx` calls it for numbered seasons. The snapshot's JSON forms are the domain types' (`domain.Hand`, `PositionRating`, `Traits`, `PitchType`, `AbilityRef`), the same ones game setup snapshots use. Slots come from the new `ListRosterEntries` query.
- **`LoadTeam`** reads `ListRosterEntries` alongside the players and overlays a snapshot entry's fields and pinned attributes version (`GetAttributesVersion`); it now errors if the entries and players disagree in number.
- **`CreateSeasonTx` doesn't re-validate** the config: `CreateSeason` and `CreateNextSeasonTx` validate and check the layout before calling it.
- **`MaxSeasonNumber`** casts to `INTEGER` so sqlc types it as `int64`.
- **API test:** no exact-key test covered the seasons responses, so `TestSeasonResponseKeys` was added (`endsAt` and `number` optional).
- The snapshot test was checked by disabling the overlay: it fails ("a live change moved a season game's setup").

E16.2 seeds the persistent league. This story makes the function that creates **season N** of it: numbered, seeded from the league seed, linked to season N−1, configured from `config/season.default.yaml`, with each team's nine players and fixed lineup copied from the league's current state and snapshotted. E16.4's weekly cycle calls it every Monday (and once for season 1). Offseason items (E19.x) change the current state on Sunday; the next season's snapshot picks the changes up.

**Product decisions (already made):**

- Current state lives in the existing league tables: `teams`, `players`, `player_attributes` (versioned: each upgrade adds a version), `player_pitches`, `player_abilities`. Per-season snapshots are `roster_entries` and `lineups` per season, plus each game's `setup_snapshot` and `hooks`, so old games replay exactly after players change (M5 plan §3.2).
- Season *N*'s seed = `hash(leagueSeed, N)`. The schedule, Grievance pairings, category draw, candidate picks, Sunday draws and Hopper draws each use their own named stream from it (M5 plan §3.3, the E2.1 stream discipline).
- With no votes, every offseason is a pure function of (league state, season results, season seed): rebuilding from the config file and replaying every season reproduces the league for the same engine version (M5 plan §3.2).
- Monday 00:00 UTC: the next season starts with new rosters (snapshots of the changed league) and a new schedule (M5 plan §2).
- Seasons gain a `number` and a link to the previous season (M5 plan §12).
- A game must replay by itself from its stored `setup_snapshot` and `hooks`: nothing in a game reads live standings or other games.

**Decision (season IDs):** a numbered season's ID is `S<N>` (`S1`, `S12`) and its name `Season N`; game IDs follow as today (`S3-G0001`). The current scheme, `<year>-S<n>` counted per calendar year (`nextSeasonID`, `internal/league/season.go:117-133`), would make the 53rd weekly season `2027-S1`. Random-league seasons created by `cmd/season` or `POST /admin/seasons` keep the old scheme and have no number. The scheduler's prefix match `season+"-G"` (`scheduler.go:732`) keeps `S1` and `S10` apart.

**Decision (the current state's rosters, the single place offseason changes are written):** the league's current rosters and lineups are the `roster_entries` and `lineups` rows of the `exhibition` season (`league.DefaultRosterSeason`, `season.go:33`), the ones `cmd/seed` and E16.2's `store.SeedFileLeague` write. The constant gets a second name, `league.CurrentRosterSeason`, so later stories read clearly. **Every offseason change to who plays where is written there and only there:** position swaps, Mound Audition and Batting Order Rewrite (E19.4) and the Hopper reset (E22.1) update the `CurrentRosterSeason` rows; nothing ever edits a closed (or any numbered) season's `roster_entries` or `lineups`. Season N+1's rosters and lineups are copied from `CurrentRosterSeason`, **never from season N's rows**, by `CreateNextSeasonTx` (section 3) with `CopyLineup` and the new `InsertRosterSnapshot` (`FromSeason = CurrentRosterSeason`). Player-level changes (attributes, abilities, pitches, bats) are written to the live player tables (`player_attributes` as a new version, `player_abilities`, `player_pitches`, `players`) and are picked up by the snapshot.

**Decision (sealed stats, names from E17.1):** numbered seasons are created with E17.1's `CreateOptions.SealStats: true` and `CreateOptions.UnsealsAt` (the Audit time, which E16.4 passes in `NextSeasonSpec.UnsealsAt`). Admin, dev-tool and test seasons (`Admin.CreateSeason`, `cmd/season`) stay unsealed. Whichever of E16.3 and E17.1 lands second wires these two fields.

**Decision (what the roster snapshot holds):** each copied roster entry pins the player's attributes version and a JSON snapshot of everything about the player an offseason item can change that isn't versioned: bats, throws, positions, traits, the pitch repertoire and the abilities. `LoadTeam` uses the snapshot for that season. So a season's games always play the players as they were when the season was created, whatever changes later, and a past season's roster can be shown as it was. Gear joins the snapshot in E20.1. Names aren't snapshotted: no item renames a player.

### How it works today

- **Creating a season.** `league.CreateSeason` (`internal/league/season.go:56-113`) validates the config, loads and checks the structure (`LoadStructure`, `Structure.Check`, `structure.go:83-122`), then in one `st.WriteTx`: `nextSeasonID` (`season.go:117-133`), `q.CreateSeason` (status `draft`, the resolved config JSON, `starts_at`, `ends_at`; `queries/seasons.sql:4-8`), `q.CopyRoster` and `q.CopyLineup` for every team from `opts.RosterFrom` (default `exhibition`; `queries/seasons.sql:31-40`), and `opts.Scheduler` (`ScheduleWith`, `internal/league/slots.go:104-122`: generate, `AssignSlots`, `PersistSchedule`, which moves the season to `scheduled`). Callers: `league.Admin.CreateSeason` (`admin.go:97-123`), `cmd/season` (`cmd/season/main.go:192`), tests.
- **Season config.** `SeasonConfig` (`internal/league/config.go:121-143`): `Seed` is `league.Seed` (a `uint64` that marshals as a string), `Default()` reads `config/season.default.yaml` (`config.go:148`), `Merge` applies overrides, `Validate` checks it. The resolved config is stored on the season and is the truth for it (`docs/league.md`).
- **Game seeds.** `league.GameSeed(seasonSeed, gameID)` (`internal/league/seed.go:18-25`) is SHA-256 over the season seed and the game ID; E11.3 stores each game's seed.
- **Hashing.** `rng.Hash64(root, parts...)` (`internal/engine/rng/rng.go:82-88`): `h = SplitMix64(root)`, then `h = SplitMix64(h ^ FNV1a64(part))` per part. Frozen.
- **Seasons table** (`migrations/00002_reference_data.sql:84-91`): `id, name, config, status, starts_at, ends_at`. `store.SeasonInfo` and `scanSeason` (`internal/store/league.go:33-50`), `seasonCols`, `Seasons`, `Season`, `DefaultSeason` (`league.go:97-109`, ordered by status then `starts_at`).
- **Rosters.** `roster_entries (team_id, player_id, season_id, slot)` and `lineups (team_id, season_id, slots JSON)` (`00002_reference_data.sql:94-112`). `store.LoadTeam` (`internal/store/reference.go:221-287`) reads the team, `ListPlayersByTeam` and each player's **current** attributes, pitches and abilities through `loadPlayer` (`reference.go:309-362`), and the lineup. `league.BuilderSetups` (`internal/league/setup.go:21-24`) builds a season game's setup through `games.Builder`, which calls `LoadTeam` with the game's season.
- **Season DTO.** `dto.SeasonDTO` (`internal/api/dto/league.go:248-255`: id, name, status, startsAt, endsAt, public config) for `GET /seasons` and `GET /seasons/{id}`; web type `SeasonDTO` in `web/src/types/api.ts:302-308`.

## Scope

### 1. Schema

- [x] A new migration (`make migrate-new name=season_numbers`):

```sql
-- +goose Up
-- Season numbers (E16.3): a persistent-league season has a number N (1, 2,
-- ...) and a link to season N-1. NULL for random-league seasons and the
-- exhibition season.
ALTER TABLE seasons ADD COLUMN number INTEGER CHECK (number IS NULL OR number >= 1);
ALTER TABLE seasons ADD COLUMN previous_season_id TEXT REFERENCES seasons (id) ON DELETE RESTRICT;
CREATE UNIQUE INDEX seasons_number ON seasons (number) WHERE number IS NOT NULL;

-- The roster snapshot: the player's attributes version and everything an
-- offseason item can change that isn't versioned, as they were when the
-- season was created. NULL: use the live rows (older seasons, exhibition).
ALTER TABLE roster_entries ADD COLUMN attributes_version INTEGER;
ALTER TABLE roster_entries ADD COLUMN snapshot TEXT CHECK (snapshot IS NULL OR json_valid(snapshot));
-- +goose Down
ALTER TABLE roster_entries DROP COLUMN snapshot;
ALTER TABLE roster_entries DROP COLUMN attributes_version;
DROP INDEX seasons_number;
ALTER TABLE seasons DROP COLUMN previous_season_id;
ALTER TABLE seasons DROP COLUMN number;
```

- [x] Queries (`queries/seasons.sql`): `CreateNumberedSeason` (id, name, config, number, previous_season_id, starts_at, ends_at; status `draft`), `GetSeasonByNumber`, `MaxSeasonNumber` (`COALESCE(MAX(number), 0)`), `InsertRosterSnapshot` (team, player, season, slot, attributes_version, snapshot). `GetSeason` and the store's `seasonCols` return `number` and `previous_season_id`. `make sqlc`.

### 2. Season seeds and IDs (`internal/league/seed.go`)

- [x] ```go
  // SeasonSeed is season n's seed (M5 plan §3.3): rng.Hash64(leagueSeed, "season", strconv.Itoa(n)).
  // Frozen: changing it changes every season. Each part of a season draws from
  // its own named stream of it: rng.New(SeasonSeed(...)).Stream("<name>").
  func SeasonSeed(leagueSeed uint64, n int) uint64

  // NumberedSeasonID is season n's ID, "S<n>".
  func NumberedSeasonID(n int) SeasonID
  ```
- [x] **Worked example** (computed with a re-implementation of `rng.Hash64`; if the Go test disagrees, Go is right and the Revised note fixes this table). League seed `20261130` (E16.1):

  | N | ID | Name | Seed |
  |---|---|---|---|
  | 1 | S1 | Season 1 | 9753653949138151012 |
  | 2 | S2 | Season 2 | 1675839773551203092 |
  | 3 | S3 | Season 3 | 18108314484926185135 |

  Season 3's first game is `S3-G0001` with seed `GameSeed(18108314484926185135, "S3-G0001")`. Note that seed 3 is above 2^63: stored as a negative `INTEGER` in `games.seed`, and as the string `"18108314484926185135"` in the season config JSON (`league.Seed`).
- [x] **Stream names** are documented in `docs/league.md` as a table so stories don't collide. The schedule keeps using the season config's `seed` as today (`schedule.Generate`, E11.2), which is now `SeasonSeed(leagueSeed, N)`. Reserved for later stories: `tiebreak` and `sky` (E18.2), `categories` (E18.3), `candidates` (E18.4), `reveal` and `items` (E19.x), `gear` (E20.x), `grievances` (E21.1), `underdog` (E21.5), `hopper` (E22.1). A story adding randomness adds its row.

### 3. Creating season N (`internal/league/season.go`)

- [x] Split `CreateSeason` so the work can run inside a caller's transaction (E16.4 runs it inside the step that moves the cycle on):

```go
// CreateSeasonTx does CreateSeason's work in an existing write transaction.
// cfg must be valid and layout must fit it.
func CreateSeasonTx(ctx context.Context, q *db.Queries, cfg SeasonConfig, layout Structure, opts CreateOptions) (SeasonID, error)
```

  `CreateSeason` keeps its signature and behaviour (validate, load and check the structure, then `st.WriteTx` around `CreateSeasonTx`), so `Admin.CreateSeason`, `cmd/season` and their tests don't change.
- [x] `CreateOptions` gains `Numbered *NumberedSeason` (`{Number int; Previous SeasonID}`). Set: the ID is `NumberedSeasonID(Number)`, the row has the number and the link, and rosters are copied **with a snapshot** (section 4). Unset: today's behaviour exactly.
- [x] Add `const CurrentRosterSeason = DefaultRosterSeason` with a comment: the league's current rosters and lineups, which offseason items edit and each new season copies.
- [x] The function the cycle calls:

```go
// NextSeasonSpec decides season N of the persistent league.
type NextSeasonSpec struct {
	LeagueSeed uint64
	Number     int       // the new season's number: 1, or one more than the newest
	StartsAt   time.Time // UTC; must be a playing slot boundary
	// Base is config/season.default.yaml with the cycle's season overrides
	// (E16.4). Name, Seed, StartsAt and the league's shape are replaced.
	Base      SeasonConfig
	Scheduler Scheduler // ScheduleWith(schedule.Games, logger)
	// UnsealsAt is the season's Audit time (E16.4's CycleTimes.AuditAt),
	// passed on as CreateOptions.UnsealsAt (E17.1). nil: not shown.
	UnsealsAt *time.Time
}

// CreatedSeason is a season CreateNextSeasonTx made.
type CreatedSeason struct {
	ID       SeasonID
	Number   int
	Seed     uint64
	Previous SeasonID // "" for season 1
	Config   SeasonConfig
}

// CreateNextSeasonTx creates season spec.Number in an existing write
// transaction: numbered, seeded with SeasonSeed, linked to the season before,
// rosters and lineups copied from CurrentRosterSeason with a snapshot, and
// scheduled. It is left "scheduled"; the cycle (E16.4) starts it.
func CreateNextSeasonTx(ctx context.Context, q *db.Queries, layout Structure, spec NextSeasonSpec) (CreatedSeason, error)

// CreateNextSeason is CreateNextSeasonTx in its own transaction (tools, tests).
func CreateNextSeason(ctx context.Context, st *store.Store, spec NextSeasonSpec) (CreatedSeason, error)
```

  Rules, each an error wrapping `ErrInvalidConfig` or the new `ErrSeasonNumber`:
  1. `Number` is `MaxSeasonNumber + 1` (so 1 on an empty league). Anything else is `ErrSeasonNumber` (`league: season 4 requested, the next is 3`).
  2. For `Number > 1`, season `Number − 1` exists and is `completed` (its games are over; the cycle has closed it). Its ID is `Previous`.
  3. The config is `spec.Base` with `Name = "Season N"`, `Seed = SeasonSeed(LeagueSeed, N)`, `StartsAt`, and `Teams`, `Leagues`, `DivisionsPerLeague` from `layout`; it must `Validate()`.
  4. It calls `CreateSeasonTx` with `Numbered`, `RosterFrom: CurrentRosterSeason`, `SealStats: true` and `UnsealsAt: spec.UnsealsAt` (E17.1's fields).
  5. The league must be a file league (`league_meta.source = 'file'`, E16.2): numbered seasons don't belong in a random league (`league: numbered seasons need the persistent league (config/league.yaml)`).
- [x] **Worked example.** Season 2 (`S2`, status `completed`) started `2026-12-07T00:00:00Z`. The cycle calls `CreateNextSeasonTx` with `Number: 3`, `StartsAt: 2026-12-14T00:00:00Z`, `Base: Default()`. Result: season `S3`, name `Season 3`, number 3, `previous_season_id = 'S2'`, seed `18108314484926185135`, 20 teams in 2 leagues of 2, 1,140 games `S3-G0001` … `S3-G1140`, game-day 1 at Monday 00:00, game-day 114 at Friday 17:00; 180 roster entries with an `attributes_version` and a `snapshot`; status `scheduled`. Calling it again with `Number: 3` fails (`the next is 4`) and writes nothing.

### 4. The roster snapshot

- [x] When `Numbered` is set, `CreateSeasonTx` copies each team's roster with `InsertRosterSnapshot` instead of `CopyRoster`, always from `CurrentRosterSeason` (never from the previous numbered season): for every player of the team in `CurrentRosterSeason` (by slot), `attributes_version` is their newest version and `snapshot` is built in Go from rows read in the same transaction, encoded deterministically:

```json
{"bats":"S","throws":"R",
 "positions":[{"position":"SS","proficiency":61}],
 "traits":{"pullPct":0.41,"groundBallPct":0.47,"aggressiveness":0.52},
 "pitches":[],
 "abilities":[{"id":"night_owl","params":{}}]}
```

  (Positions, traits, pitches and ability params use the same JSON forms `savePlayer` writes today, `internal/store/reference.go:112-191`; pitches in slot order, abilities in slot order.) The lineup is copied as today (`CopyLineup`).
- [x] `store.LoadTeam` (`reference.go:221-287`): for a roster entry with a snapshot, the player gets the pinned attributes version (a new `GetAttributesVersion` query) and the snapshot's bats, throws, positions, traits, pitches and abilities instead of the live rows. Entries without one behave exactly as today. `LoadPlayer` (current state) is unchanged.
- [x] So a season game's setup comes from the snapshot. A test proves it: create season 2, then change a player's live attributes (a new version), pitches and abilities; `BuilderSetups.PrepareSetup` for an `S2` game gives the same `setup_snapshot` bytes as before the change.

### 5. API

- [x] `store.SeasonInfo` gains `Number *int` and `PreviousID *string`; `dto.SeasonDTO` gains `number` (`json:"number,omitempty"`). `GET /seasons` and `GET /seasons/{id}` return it for numbered seasons. Update the exact-key tests for the seasons responses in `internal/api` (delete the optional key before comparing), `docs/api.md`, and `web/src/types/api.ts` (`number?: number`). The previous-season link stays internal.

### 6. Docs

- [x] `docs/league.md`: season numbers, IDs and names, `SeasonSeed` with the worked example, the stream-name table, `CreateNextSeasonTx`, the current rosters (`CurrentRosterSeason`) and the roster snapshot.

## Out of scope

- *When* seasons are created (season 1 at first boot, N+1 on Monday 00:00) and moving them to `running`: E16.4.
- Refusing `POST /admin/seasons` and `cmd/season` on a file league: E16.4.
- Grievances and team abilities attached to a new season: E21.1 and E21.3 plug into E16.4's new-season hooks.
- Gear in the snapshot: E20.1. Sealed season stats: E17.1.
- Showing a past season's roster as it was on team and player pages: E23.3 can use the snapshot; this story doesn't change any page.

## Technical notes

- **Packages / files:** a new migration; `queries/seasons.sql`, `queries/reference.sql`; `internal/store/league.go`, `internal/store/reference.go`; `internal/league/season.go`, `internal/league/seed.go`; `internal/api/dto/league.go`, `internal/api/league.go`; `web/src/types/api.ts`; `docs/league.md`, `docs/api.md`.
- **Determinism:** `SeasonSeed` depends only on (league seed, N); the snapshot JSON is built in slot order with sorted keys (`encoding/json` on structs, or maps with sorted keys), so the same database gives the same bytes. Nothing reads the clock: `StartsAt` is passed in.
- **One transaction:** creating, copying, snapshotting and scheduling a season is one write transaction (`CreateNextSeasonTx` runs in the caller's). A failure leaves nothing behind.
- **Hidden attributes:** the snapshot holds no attributes (they stay in `player_attributes`, by version); no public endpoint reads `snapshot` in this story.
- **Readers of what changes:** `seasonCols`/`scanSeason` (`internal/store/league.go`), `GetSeason` (scheduler, admin, `LoadConfig`), `CopyRoster` (unchanged for random leagues), `LoadTeam` (the games builder, the exhibition endpoint, `internal/games` recovery, tests). Exhibitions read `exhibition` rows, which have no snapshot: unchanged.

## Acceptance criteria

- [x] `SeasonSeed(20261130, n)` for n = 1, 2, 3 matches the worked example (or the corrected values, recorded).
- [x] On a seeded file league, `CreateNextSeason` with `Number: 1` creates `S1` (`Season 1`, number 1, no previous) with 1,140 scheduled games and 180 snapshotted roster entries; with `Number: 2` before `S1` is completed it fails; after `S1` is completed, `Number: 2` creates `S2` linked to `S1`.
- [x] A wrong number, an invalid config or an unschedulable one leaves no season, roster, lineup or game behind.
- [x] Two databases seeded from the same file, each creating seasons 1 and 2 with the same `StartsAt`, have byte-identical `seasons.config`, `games` (id, seed, scheduled_at, teams) and `roster_entries` (including snapshots).
- [x] A lineup edited in `CurrentRosterSeason` after season N is created (swap two batting slots) shows up in season N+1's `lineups` row and not in season N's; season N's rows are never written after creation.
- [ ] Numbered seasons are created with stats sealed and `unseals_at` set when `UnsealsAt` is given (once E17.1 has landed). *(Left for E17.1: see the Revised note.)*
- [x] Changing a player's live attributes, pitches or abilities after season N is created doesn't change the `setup_snapshot` of season N's games (the test in section 4).
- [x] `CreateSeason` without `Numbered` behaves exactly as before: every existing test in `internal/league`, `internal/api` and `cmd/season` passes unchanged.
- [x] `GET /seasons` has `number` on numbered seasons and no `number` key on others.

## Test plan

- `go test ./internal/league -count=1` (seeds, numbering rules, rollback, the snapshot setup test, determinism across two databases with `storetest.New(t)`).
- `go test ./internal/store ./internal/api ./internal/games -count=1`.
- `make sqlc`, then `make sqlc-check`.
- `go run ./cmd/simcli schedule --seed 9753653949138151012`: the default league schedules with season 1's seed.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`; `npm --prefix web run type-check` for the web type.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
