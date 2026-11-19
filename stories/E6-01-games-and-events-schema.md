# E6.1 — Games & game_events schema

| Field | Value |
|---|---|
| **Epic** | E6 — Persistence |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E0.5, E1.6, E2.5 |
| **Blocks** | E6.2, E6.3, E6.4, E6.5, E6.6, E6.7, E3.4, E3.5, E5.4, E8.5, E11.1, E11.3, E12.1, E12.6, E13.4, E14.4 |
| **Plan refs** | §7.1, §10.4, §12.1, §12.2, D3, D8, D10 |
| **Area** | backend |
| **Status** | Done |

## User story

As the system, I want a `games` table that records each game's setup and outcome and an append-only `game_events` log, so that every game can be replayed, analyzed, recovered after a crash and served to late-joining viewers.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below:
- `seasons` already existed (E1.6), so migration `00004_games_and_events.sql` only adds `games` and `game_events`.
- **Status `aborted`** was added to `games.status` (2026-11-09, with E3.2): an admin stopped the game on purpose. Like `failed` it is never recovered or counted, but it needs no attention. The check is now `('scheduled','in_progress','final','failed','aborted')`; migration 00004 was edited in place since it was never deployed.
- **Extra checks:** `season_id IS NOT NULL OR kind = 'exhibition'`, and `seq >= 1`.
- **Extra query:** single-row `InsertGameEvent` (bulk writes are E6.2). `UpdateGameStatus` is `:execrows` and keeps `started_at` when passed NULL.
- **Mapping:** `EventRow` is an alias of the sqlc model `db.GameEvent`. `EnvelopeToRow` and `RowToEnvelope` return errors. `InsertEventParams(row)` and `Store.ListEventsAfter(ctx, id, after, limit) ([]events.Envelope, error)` were added. `events.DecodePayload(type, json)` was added to the events package for this.
- **Half** is stored `T`/`B` and converted from `top`/`bottom`; empty narration is stored NULL, no tags as `[]`.
- **Query plan:** SQLite shows `SEARCH game_events USING INDEX sqlite_autoindex_game_events_1 (game_id=? AND seq>?)`, not "USING PRIMARY KEY": that automatic index *is* the composite primary key. The test accepts either.
- Documented in a new `docs/schema.md`.

SQLite is the single source of truth (D8, revised). Games are event-sourced (D3): the log is an ordered list of envelopes, and state at any point is a fold over them. Each game records its roster snapshot, `seed` and `engine_version` (D10) so replays stay exact even after ratings change. Volume: ~500–700 events/game × 2,430 games ≈ 1.2–1.7M events/season, ~2–3 GB with indexes (§12.2).

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (README working assumption 10). The §12.1 types map as follows: `jsonb` → `TEXT` with `CHECK (json_valid(col))`, `timestamptz` → RFC3339 UTC `TEXT`, `smallint`/`bigint`/`int` → `INTEGER`, `char(1)` → `TEXT` with a `CHECK`, and `text[]` (tags) → a JSON array in `TEXT`. Tables are `STRICT`. Partitioning is dropped. Integration tests use `storetest.New(t)` (a temp-file DB, E0.5) instead of testcontainers.

**Revised 2026-11-06:** `games.status` is `scheduled`, `in_progress`, `final` or `failed`. There is no `suspended` or `postponed` (no rain, README working assumption 11). A `failed` game (engine error, panic, replay mismatch; E3.1 `Lifecycle.MarkFailed`) keeps `final_state` empty and stores the reason in a new nullable `failure_reason` column.

Schema adapted from §12.1 (SQLite DDL):

```sql
CREATE TABLE games (
  id             TEXT PRIMARY KEY,                 -- 2026-S1-G0457, exhibitions EX-<ulid>
  season_id      TEXT REFERENCES seasons(id),      -- NULL for exhibitions
  kind           TEXT NOT NULL DEFAULT 'season' CHECK (kind IN ('season','exhibition')),
  game_day       INTEGER,
  away_team_id   TEXT NOT NULL REFERENCES teams(id),
  home_team_id   TEXT NOT NULL REFERENCES teams(id),
  scheduled_at   TEXT,                             -- RFC3339 UTC
  status         TEXT NOT NULL DEFAULT 'scheduled'
                 CHECK (status IN ('scheduled','in_progress','final','failed')),
  seed           INTEGER NOT NULL,                 -- int64(seed) bit-cast of the uint64 seed
  engine_version TEXT NOT NULL,
  schema_version INTEGER NOT NULL,
  hooks          TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(hooks)),
  setup_snapshot TEXT NOT NULL CHECK (json_valid(setup_snapshot)),  -- full rosters/attributes/park used
  final_state    TEXT CHECK (final_state IS NULL OR json_valid(final_state)),  -- empty for failed games
  failure_reason TEXT,                             -- set only when status = 'failed'
  away_score     INTEGER, home_score INTEGER, innings INTEGER,
  started_at     TEXT, ended_at TEXT,
  created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  CHECK (away_team_id <> home_team_id)
) STRICT;

-- the game log (append-only)
CREATE TABLE game_events (
  game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  seq         INTEGER NOT NULL,
  type        TEXT NOT NULL,
  category    TEXT NOT NULL,
  source      TEXT NOT NULL,
  importance  INTEGER NOT NULL,
  inning      INTEGER NOT NULL,
  half        TEXT NOT NULL CHECK (half IN ('T','B')),
  pitch_of_pa INTEGER,
  payload     TEXT NOT NULL CHECK (json_valid(payload)),
  state       TEXT NOT NULL CHECK (json_valid(state)),
  narration   TEXT,
  display_ms  INTEGER NOT NULL,
  tags        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(tags)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
  PRIMARY KEY (game_id, seq)
) STRICT;
```

Indexes (§12.1): `game_events(game_id, seq)` (PK), `game_events(type)` partial indexes for common analysis, `games(season_id, scheduled_at)`, `games(status)`. §12.1's optional GIN index on `payload` has no SQLite equivalent; if a payload field is ever queried often, add an expression index on `json_extract(payload, '$.field')`.

Envelope (§7.1) fields: `gameId, seq, type, category, importance, simTime{inning,half,pitchOfPA}, payload, state, narration, displayMs, source, tags`. The DB must hold **every** envelope field so a stored event rebuilds the identical envelope. The game-stream DB fallback ([E5.4](E5-04-game-stream-endpoint.md)) and replay ([E7.8](E7-08-replay-mode.md)) depend on that. The §12.1 sketch lacks `category`, `display_ms`, `tags` and `pitch_of_pa`, so this story adds them.

## Scope

- [x] Goose migration `migrations/NNNN_games_and_events.sql` (up/down).
- [x] `seasons` table per §12.1, **if not already created by [E1.6](E1-06-reference-data-schema.md)**. It is a minimal table that [E11.1](E11-01-league-structure-season-config.md) extends. Coordinate so only one migration creates it.
- [x] `games` and `game_events` as in the DDL above. This adds `kind`, `created_at`, and the envelope fields missing from §12.1 (`category`, `pitch_of_pa`, `display_ms`, `tags`).
- [x] Indexes: `games(season_id, scheduled_at)`, `games(status)`, partial `game_events(type) WHERE type IN ('home_run','strikeout','walk','hit','out','error')` (SQLite supports partial indexes). No JSON expression indexes yet.
- [x] **No partitioning.** SQLite has no table partitioning, and ~2M rows/season is fine in one table. Record this as a note in the migration.
- [x] sqlc queries in `queries/games.sql` and `queries/game_events.sql`:
  - `CreateGame`, `GetGame`, `UpdateGameStatus` (with `started_at`), `ListGamesByStatus`, `ListInProgressGames` (recovery, [E3.4](E3-04-crash-recovery.md)).
  - `GetLastSeq(game_id)` (recovery), `ListEventsAfter(game_id, after, limit)` ordered by `seq` (used by E6.5 and E5.4), `ListAllEvents(game_id)` (stats/recompute), `CountEvents(game_id)`.
- [x] Mapping helpers in `internal/store/events.go`: `EnvelopeToRow(events.Envelope) EventRow` and `RowToEnvelope(EventRow) events.Envelope`, with a round-trip test proving equality.
- [x] Document both tables in `docs/schema.md` (or the existing schema doc from E1.6).

## Out of scope

- Writing events in bulk ([E6.2](E6-02-copy-event-writer.md)).
- Stat line and standings tables ([E6.4](E6-04-end-of-game-transaction.md) migrations; read by [E12.1](E12-01-standings-leaders-queries.md)).
- Hook set contents on the game record ([E8.5](E8-05-hook-set-persistence.md)). The `hooks` column exists here with default `[]`.
- Setting `failed` and `failure_reason` ([E6.4](E6-04-end-of-game-transaction.md) `MarkFailed`).

## Technical notes

- **Packages / files:** `migrations/`, `queries/games.sql`, `queries/game_events.sql`, `internal/store/` (sqlc output + mapping).
- **Types:** `payload`, `state` and `tags` are JSON in `TEXT`. In Go, keep `payload`/`state` as `json.RawMessage` in the row type so the writer does not re-marshal; store `[]byte` or `string` as TEXT. `seed` is `uint64` in the engine but SQLite `INTEGER` is a signed 64-bit value: store `int64(seed)` and convert back with `uint64(v)` (bit-preserving). Never store it as `REAL` or `TEXT`. Test the round-trip for seeds ≥ 2^63. Timestamps are written by Go as `time.Time.UTC().Format(time.RFC3339)` (or the DB default) so they sort correctly as strings.
- **Gotcha:** `setup_snapshot` contains **hidden attributes**. It must never be returned by public endpoints ([E6.7](E6-07-game-read-endpoints.md) DTOs exclude it).
- **Gotcha:** `seq` is assigned by the engine (`GameState.Seq`). Confirm with [E2.5](E2-05-event-emission-and-envelope.md) whether it is 0- or 1-based. Pagination (`after`) assumes 1-based with `after=0` meaning "from the start".
- **Append-only:** no `UPDATE`/`DELETE` queries on `game_events` other than `ON DELETE CASCADE` for dev resets.

## Acceptance criteria

- [x] `make migrate` (up), down, and up again succeed on a fresh DB file. `make sqlc` generates code with no diff in CI.
- [x] Envelope round-trip: an envelope of every event type (fixtures from E2.5) inserted and read back via `RowToEnvelope` is `reflect.DeepEqual` / JSON-equal to the original.
- [x] Constraint tests: invalid `status` and same away/home team are rejected. A duplicate `(game_id, seq)` is rejected.
- [x] Seed round-trip preserves values ≥ 2^63.
- [x] `ListEventsAfter('G', 100, 50)` returns seq 101..150 in order, using the PK index (`EXPLAIN QUERY PLAN` shows `SEARCH game_events USING PRIMARY KEY`, checked in a test or doc).
- [x] Exhibition game insert with `season_id NULL` and `kind='exhibition'` succeeds.
- [x] Invalid JSON in `payload`, `state` or `setup_snapshot` is rejected by the `json_valid` checks.

## Test plan

- Integration tests in `internal/store` using `storetest.New(t)` (temp-file DB, E0.5). They run in plain `go test ./...`, locally and in CI.
- Golden fixtures of envelopes reused from `internal/engine/events/testdata`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
