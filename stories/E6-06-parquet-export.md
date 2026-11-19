# E6.6 — Parquet export command

| Field | Value |
|---|---|
| **Epic** | E6 — Persistence |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E6.1, E6.4 |
| **Blocks** | E14.4 |
| **Plan refs** | §3 (Infrastructure: DuckDB), §12.1, §12.2, §12.3, §16 (`cmd/export`), D8 |
| **Area** | backend |
| **Status** | Done |

## User story

As an analyst, I want to export a season's (or a game's) event log and stat lines to Parquet files, so that I can analyze them in DuckDB or pandas without loading the production database.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **Library:** `github.com/parquet-go/parquet-go` **v0.25.1**, the last release that works with the project's Go 1.23 pin (v0.26 and later need Go 1.24.9). `go.mod` keeps `go 1.23.0`.
- **No `queries/export.sql`:** sqlc's `:many` queries load every row into a slice, which a season-sized export can't afford. `internal/export` iterates `*sql.Rows` itself, one short query per game and table (the WAL note below), handing the writer batches of 10,000 rows.
- **Scopes and layout:** `--season`, `--game` and `--exhibitions` write to `season=<id>/`, `game=<id>/` and `kind=exhibition/`. With `--include-setup`, `games.parquet` uses a second row type with `setup_snapshot` as its last column; without it the column doesn't exist.
- **`tags`** is decoded from the JSON text and written as a Parquet list, which DuckDB reads as `VARCHAR[]` (checked). No tags becomes an empty list.
- **Command:** `cmd/export` (`--db`, default `$DATABASE_PATH` or `data/baseball.db`) prints a summary: rows and bytes per file, and events a second. `make export SEASON=<id> [OUT=out]`.
- **Measured** on 1,000,248 synthetic events (1,704 copies of the recorded game, one season), Apple M1:
  - 10.5 s, about 95,700 events a second (the target was 50,000);
  - **peak RSS 240 MB** (the limit was 300 MB);
  - DuckDB (2.0, in a throwaway venv) gives the same `count(*)` and `count(DISTINCT game_id)` as SQLite, and reads `tags` as `VARCHAR[]`.
  - The file was 13 MB with zstd, unrealistically small because the games are identical.
- **Tests** (`internal/export/export_test.go`, a temp-file store with three finished games):
  - row counts per file against SQL;
  - **every** event row read back with parquet-go and compared field by field to the database, including the JSON, the tags list and the convenience columns;
  - no `setup_snapshot` without `--include-setup`;
  - the scopes;
  - errors;
  - a cancelled export leaves nothing behind, and leftover `.tmp` files are removed.

SQLite is the source of truth (D8, revised 2026-11-06). Heavy analysis goes through an optional Parquet export (D8). §12.3: "`cmd/export`: dump a season's `game_events` to **Parquet** (via `parquet-go`) for DuckDB/pandas analysis." Volume is ~1.2–1.7M events/season, ~1–2 KB each (§12.2), so the export must stream rather than load everything into memory.

Source tables ([E6.1](E6-01-games-and-events-schema.md), [E6.4](E6-04-end-of-game-transaction.md)): `games`, `game_events(game_id, seq, type, source, category, importance, inning, half, pitch_of_pa, payload, state, narration, display_ms, tags, created_at)` (`payload`, `state` and `tags` are JSON in `TEXT` columns), `batting_lines`, `pitching_lines`, `fielding_lines`.

## Scope

- [x] `cmd/export/main.go` with flags: `--season <id>` | `--game <id>` | `--exhibitions`, `--out <dir>` (required), `--tables events,games,lines` (default all), `--row-group-size` (default 100,000), `--compression zstd|snappy` (default zstd).
- [x] Output layout (Hive-style, DuckDB-friendly):
  ```
  <out>/season=<id>/games.parquet
  <out>/season=<id>/game_events.parquet
  <out>/season=<id>/batting_lines.parquet
  <out>/season=<id>/pitching_lines.parquet
  <out>/season=<id>/fielding_lines.parquet
  ```
- [x] `game_events` Parquet schema: all columns, with `payload`/`state` as JSON strings, plus flattened convenience columns extracted in SQL with `json_extract` (e.g. `json_extract(state, '$.outs')`): `season_id`, `batter_id`, `pitcher_id`, `outs`, `balls`, `strikes`, `away_score`, `home_score`. Sort by `(game_id, seq)`.
- [x] `games` export **excludes `setup_snapshot` by default** (hidden attributes). Include it only with `--include-setup` (admin/analysis use).
- [x] Stream rows from the store's reader pool (`*sql.Rows` iteration, flushing to `parquet-go` `GenericWriter[T]` every 10k rows). Memory stays bounded regardless of season size.
- [x] Write atomically: write `*.parquet.tmp`, then rename on success. Print a summary (rows per table, bytes, duration).
- [x] `docs/export.md`: schema per file plus DuckDB examples, e.g.
  ```sql
  SELECT type, count(*) FROM 'out/season=S1/game_events.parquet' GROUP BY 1 ORDER BY 2 DESC;
  ```
- [x] `make export SEASON=<id>` target.

## Out of scope

- Scheduled/automatic exports and cold-storage archiving (see notes in [E14.4](E14-04-backup-restore-notes.md)).
- Import from Parquet back into the database.
- Analysis notebooks and the ability balance report ([E13.4](E13-04-ability-balance-report.md)).

## Technical notes

- **Packages / files:** `cmd/export/`, `internal/export/` (writer logic, testable), `queries/export.sql`.
- **Library:** `github.com/parquet-go/parquet-go`. Define Go structs with `parquet:"name,optional"` tags. Use `optional` for nullable columns (`pitch_of_pa`, `final_state`).
- **Gotcha:** `tags` is a JSON array in `TEXT`. Decode it and write a Parquet `LIST<STRING>`. Verify DuckDB reads it as `VARCHAR[]`.
- **Gotcha:** `seed` is a `uint64` stored as a signed SQLite `INTEGER` (`int64(seed)` bit-cast). Export as `INT64` and document the bit-cast (same as E6.1).
- **Gotcha:** a long read transaction in WAL mode does not block the writer, but the WAL cannot be checkpointed past it, so the `-wal` file grows while the export runs. Run big exports between game-day slots, or read in per-game chunks with separate short queries.
- **Aside:** DuckDB can also attach the SQLite file directly (`INSTALL sqlite; ATTACH 'baseball.db'`) for ad-hoc queries. Parquet stays the supported path because it is a stable, columnar snapshot.
- **Performance target:** ≥ 50k events/sec on the dev machine (a full season in < 1 min).

## Acceptance criteria

- [x] `export --season S1 --out ./out` produces the five files. Row counts equal `SELECT count(*)` for each source table restricted to that season.
- [x] Reading `game_events.parquet` back with `parquet-go` in a test yields rows equal to the DB rows (sample of 1,000 compared field by field, including JSON).
- [x] If `duckdb` is on PATH (optional CI step), `SELECT count(*), count(DISTINCT game_id)` on the export matches the DB.
- [x] `games.parquet` has no `setup_snapshot` column unless `--include-setup` is passed.
- [x] Peak RSS stays < 300 MB while exporting 1M synthetic events (measured once, recorded in the PR).
- [x] A failed export (e.g. killed midway) leaves no partial `.parquet` files, only `.tmp` files, which are cleaned up on the next run.

## Test plan

- Integration test with `storetest.New(t)` (temp-file DB): seed 3 games (fast mode or fixtures), export, read back, compare.
- Unit tests for the row-mapping functions.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
