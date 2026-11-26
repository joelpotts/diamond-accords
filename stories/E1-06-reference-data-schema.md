# E1.6 — DB schema for reference data

| Field | Value |
|---|---|
| **Epic** | E1 — Domain Model & Data Generation |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E0.5, E1.1 |
| **Blocks** | E1.5, E6.1, E11.1, E12.6, E3.5, E6.7, E9.1, E11.4 |
| **Plan refs** | §12.1 (reference data), §5.2, §5.3, §14, D8, D10 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: `players.bats`, `players.positions` and `player_pitches` can change after creation (E19.4); `player_abilities` gains `acquired_season` and `source` (E19.1); `roster_entries` gains `attributes_version` and `snapshot` (E16.3); `teams` gains `crowns` (E18.2).

## User story

As a backend developer, I want SQLite tables and sqlc queries for players, versioned attributes, pitches, abilities, leagues, divisions, teams (with park), 9-player rosters and one fixed lineup per team so that generated leagues can be stored, loaded into engine snapshots and served by the API.

## Context

SQLite is the single source of truth (D8, revised). **Revised 2026-11-05 (README assumption 4):** a team is 9 players with one fixed batting order (`domain.Team.Roster` and `domain.Team.Lineup`, E1.1); its pitcher pitches every game and bats. So, compared with §12.1, there is **no `rotations` table**, `lineups` has **no `vs_hand`** (one lineup per team per season), `roster_entries` has **no bullpen `role`**, and `teams` has **no `strategy`** column. 

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (README working assumption 10). Every `jsonb` column becomes `TEXT` holding JSON with `CHECK (json_valid(col))`, timestamps become RFC3339 UTC `TEXT`, `char(1)` becomes `TEXT` with a `CHECK`, `smallint` becomes `INTEGER`, and every table is `STRICT`. `SaveLeague` uses plain prepared inserts inside one write transaction instead of `pgx.Batch`/`CopyFrom`. Integration tests use `storetest.New(t)` (a temp-file DB, from E0.5) instead of testcontainers, so they run in plain `go test ./...`. The story no longer depends on E0.2 (Docker Compose).

Reference-data schema, adapted from §12.1 (JSON columns are `TEXT` checked with `json_valid`):

```sql
players(id PK, first_name, last_name, nickname, bats, throws, positions json, traits json, created_at)
player_attributes(player_id FK, version, attrs json, visible json, valid_from,
                  PRIMARY KEY(player_id, version))
player_pitches(player_id FK, kind, grade, usage, velo_off)
abilities(id PK, name, description, kind 'data'|'code', definition json, version)
player_abilities(player_id FK, ability_id FK, params json)
leagues(id PK, name), divisions(id PK, league_id FK, name)
teams(id PK, city, name, abbrev, colors json, division_id FK, park json)
roster_entries(team_id FK, player_id FK, season_id FK)          -- exactly 9 per team and season
lineups(team_id FK, season_id FK, slots json)                  -- 9 x {player_id, position}, batting order, pitcher included
seasons(id PK, name, config json, status, starts_at, ends_at)   -- listed under "seasons & games"
```

Example DDL for the first two tables:

```sql
CREATE TABLE players (
  id         TEXT PRIMARY KEY,
  first_name TEXT NOT NULL,
  last_name  TEXT NOT NULL,
  nickname   TEXT,
  bats       TEXT NOT NULL CHECK (bats IN ('L','R','S')),
  throws     TEXT NOT NULL CHECK (throws IN ('L','R')),
  positions  TEXT NOT NULL CHECK (json_valid(positions)),
  traits     TEXT NOT NULL CHECK (json_valid(traits)),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
) STRICT;

CREATE TABLE player_attributes (
  player_id  TEXT NOT NULL REFERENCES players(id) ON DELETE CASCADE,
  version    INTEGER NOT NULL,
  attrs      TEXT NOT NULL CHECK (json_valid(attrs)),
  visible    TEXT NOT NULL CHECK (json_valid(visible)),
  valid_from TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  PRIMARY KEY (player_id, version)
) STRICT;
```

**Gaps this story resolves (raise them in review):**

1. `roster_entries` and `lineups` reference `season_id`, but `seasons` is listed with the games tables (E6.1). **This story creates `seasons`** exactly as in §12.1, so the FKs exist. E6.1 and E11.1 add to it and must not create it again. The seed command (E1.5) creates a default "exhibition" season row for non-season rosters.
2. "Parks" (E1.6 title) are stored as `teams.park` (JSON in `TEXT`) per §12.1, not as a separate table. This keeps the snapshot simple (D10).
3. `Player.Positions` and `Traits` (§5.2) have no columns in §12.1. Add `positions` and `traits` JSON columns to `players` so `domain.Player` round-trips. (`Condition` was removed from `domain.Player`: no fatigue or morale, README assumption 4.)

**Implemented 2026-11-06.** Differences from the scope below:
- **Order columns.** `player_pitches`, `player_abilities` and `roster_entries` have a `slot` column (unique per player or per team and season). The story's primary keys don't record order, and the round-trip AC needs it: the fastball is always the first pitch, and `Team.Roster` has an order.
- **Children are replaced, not upserted.** Pitches, abilities and a team's roster for a season are deleted and re-inserted on save (`DeletePlayerPitches`/`InsertPlayerPitch`, `DeleteRoster`/`InsertRosterEntry`), so a removed pitch or player can't linger. That replaces the story's `ReplacePlayerPitches`/`UpsertRosterEntry`.
- **Seasons.** `EnsureSeason` (`ON CONFLICT DO NOTHING`) replaces `UpsertSeason`, so re-seeding never overwrites a season's status. E11 adds the full upsert.
- **Extra constraints:** `UNIQUE (player_id, season_id)` on `roster_entries` (a player is on one team per season), a `kind` CHECK on pitches, and `usage > 0`.
- **No separate `player_attributes(player_id, version DESC)` index.** The primary key already serves "latest version", because SQLite scans it backwards.
- **`SaveLeague(ctx, gl, seasonID, weights)`** takes the ratings weights, because it stores visible ratings with each attributes version. It returns `SaveResult{Teams, Players, NewPlayers, NewVersions}`. The season must already exist.
- **`LoadTeam` reads in one read transaction** (a consistent WAL snapshot) and returns an error if the stored team fails `Validate()`. There is also `LoadPlayer` and `store.ErrNotFound`.

**Versioned attributes:** `player_attributes` holds one row per version. The *current* version is the one with the max `version`. The engine snapshot copies attributes at game start (D10), so later rating changes never affect past games. `visible` stores derived ratings (E1.2). Hidden `attrs` are only ever returned by admin endpoints (§14 `GET /admin/players/{id}/attributes`).

## Scope

- [x] Migration `migrations/0000N_reference_data.sql` (goose Up/Down):
  - All tables `STRICT`.
  - `players` and `player_attributes` as in the DDL above (IDs like `p_1042`; no `condition` column, since `Condition` was removed).
  - `player_pitches(player_id, kind TEXT, grade INTEGER CHECK (grade BETWEEN 1 AND 100), usage REAL, velo_off REAL, PRIMARY KEY(player_id, kind))`.
  - `abilities`, `player_abilities (PK player_id, ability_id)`, `leagues`, `divisions`, `teams` (with `abbrev` UNIQUE), `seasons` (`status text` with CHECK covering at least `draft`, `scheduled`, `running`, `paused`, `completed`), `roster_entries (PK team_id, player_id, season_id)`, `lineups (PK team_id, season_id)` with `CHECK (json_valid(slots) AND json_array_length(slots) = 9)`. Every other JSON column gets `CHECK (json_valid(col))`.
  - FKs with `ON DELETE CASCADE` where the child cannot exist without its parent (attributes, pitches, player_abilities). Use `RESTRICT` for teams and players referenced by rosters.
  - Indexes: `roster_entries(season_id, team_id)`, `player_attributes(player_id, version DESC)`.
  - Upserts use `INSERT ... ON CONFLICT (...) DO UPDATE SET ...`.
- [x] sqlc queries in `queries/reference.sql`:
  - Upserts: `UpsertPlayer`, `InsertPlayerAttributesVersion`, `ReplacePlayerPitches` (delete + insert in a tx), `UpsertLeague`, `UpsertDivision`, `UpsertTeam`, `UpsertSeason`, `UpsertRosterEntry`, `UpsertLineup`.
  - Reads: `GetPlayer`, `GetCurrentAttributes` (latest version), `ListPlayerPitches`, `ListTeams`, `GetTeam`, `ListRoster(team, season)`, `GetLineup`, `ListPlayersByTeam`.
- [x] `internal/store/reference.go`: hand-written mapping between `domain.Player`/`domain.Team` and the rows:
  - `SaveLeague(ctx, GeneratedLeague, seasonID)` in a single write transaction on the writer connection (prepared statements reused per row; a few hundred rows is fast in SQLite).
  - `LoadTeam(ctx, teamID, seasonID) (domain.Team, []domain.Player, error)`, which rebuilds full domain values including current attributes and pitches. The loaded team must pass `Team.Validate()` (9 players, every position covered once).
- [x] Integration test round-trip: generate a 6-team league (E1.4), save it, load each team, and check deep-equality with the generated values.

## Out of scope

- `games`, `game_events` and stat-line tables: E6.1.
- Standings: E6.4 / E12.1.
- Season config semantics: E11.1. This story only creates the table.
- API DTOs: E12.6.
- Rotations, bullpen roles, vs-hand lineups and team strategy: not in the game (README assumption 4).

## Technical notes

- **Packages / files:** `migrations/`, `queries/reference.sql`, `internal/store/reference.go`, `internal/store/db/` (generated).
- **Gotchas:**
  - The attributes JSON must use the E1.1 `Attributes` JSON form (keys are attribute names), so new attributes don't need a migration. Missing keys default on load.
  - Keep `domain` free of DB types. Mapping lives in `store`.
  - JSON columns map to `string`/`[]byte` in sqlc's SQLite output; marshal and unmarshal in `store`.
  - Foreign keys are only enforced because E0.5 sets `foreign_keys=ON` on every connection. The FK rejection test proves it.
  - `created_at`/`valid_from` are RFC3339 UTC strings; parse them with `time.Parse(time.RFC3339, ...)` when needed.

## Acceptance criteria

- [x] `make migrate` applies cleanly on an empty DB and `make migrate-down` reverts it fully. `make sqlc-check` passes.
- [x] Round-trip integration test: a generated 6-team league saved via `SaveLeague` and reloaded via `LoadTeam` is deep-equal to the input, covering attributes, visible ratings, pitches, positions, traits, the 9-player roster, the single lineup (order and positions, pitcher included) and park.
- [x] Inserting a second `player_attributes` version makes `GetCurrentAttributes` return it, and the old version stays queryable.
- [x] CHECK constraints reject invalid `bats`/`throws`/`grade` values, and FKs reject roster entries for unknown players (tested).
- [x] `SaveLeague` is atomic: an injected failure midway leaves no partial rows.
- [x] Saving a 30-team league (270 players) takes under 2 seconds on a temp-file DB.

## Test plan

- Integration tests using `storetest.New(t)` (temp-file SQLite DB with migrations applied, E0.5). They run in plain `go test ./internal/store/...` with no build tag, env var or Docker.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
