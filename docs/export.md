# Parquet export

SQLite is the source of truth. For analysis, `cmd/export` writes a season's stored data as Parquet files that DuckDB, pandas or Polars read directly (E6.6).

```sh
make export SEASON=S1                      # out/season=S1/*.parquet
go run ./cmd/export --season S1 --out ./out
go run ./cmd/export --exhibitions --out ./out --tables events
go run ./cmd/export --game EX-01M7... --out ./out
```

| Flag | |
|---|---|
| `--season <id>` / `--game <id>` / `--exhibitions` | what to export: exactly one |
| `--out <dir>` | required: files go in `<dir>/season=<id>/`, `game=<id>/` or `kind=exhibition/` (Hive-style, so DuckDB can filter on the directory name) |
| `--tables events,games,lines` | which files (default all) |
| `--row-group-size` | rows per Parquet row group, default 100,000 |
| `--compression zstd\|snappy` | default zstd |
| `--include-setup` | add `games.setup_snapshot`, which holds **hidden attributes**: admin analysis only, never for publishing |
| `--db <path>` | the database, default `$DATABASE_PATH` or `data/baseball.db` |

**Atomic files:** each file is written as `<name>.parquet.tmp` and renamed when complete. A failed or killed export leaves no partial `.parquet`, and the next export into the same directory removes any leftover `.tmp`.

**Streaming:** rows are read a game at a time with short queries (a long read would stop SQLite checkpointing the WAL), and written in batches of 10,000. Memory stays bounded: about 240 MB peak for a million events.

**Speed:** about 95,000 events a second on an M1, so a season of around 1.5M events takes under 20 s.

## Files

### `game_events.parquet`

Every `game_events` column, sorted by `(game_id, seq)`, plus convenience columns pulled from `state`:

| Column | Type | |
|---|---|---|
| `game_id`, `seq` | VARCHAR, BIGINT | |
| `type`, `category`, `source` | VARCHAR | see [events.md](events.md) |
| `importance`, `inning` | BIGINT | |
| `half` | VARCHAR | `T` or `B` |
| `pitch_of_pa` | BIGINT, nullable | |
| `payload`, `state` | VARCHAR | JSON, as stored |
| `narration` | VARCHAR, nullable | |
| `display_ms` | BIGINT | |
| `tags` | VARCHAR[] | the event's tags: narration tags, plus `ability`, `ability:<id>` and `ability_active:<id>` ([abilities.md](abilities.md#announcements-and-tags)) |
| `created_at` | VARCHAR | RFC 3339 |
| `season_id` | VARCHAR, nullable | the game's season |
| `batter_id`, `pitcher_id` | VARCHAR, nullable | from `state` |
| `outs`, `balls`, `strikes`, `away_score`, `home_score` | BIGINT | from `state`, after the event |

### `games.parquet`

Every `games` column except `setup_snapshot`, unless `--include-setup` is passed: `id`, `season_id`, `kind`, `game_day`, `away_team_id`, `home_team_id`, `scheduled_at`, `status`, `seed`, `engine_version`, `schema_version`, `hooks` (JSON), `final_state` (JSON), `failure_reason`, `away_score`, `home_score`, `innings`, `started_at`, `ended_at`, `created_at`.

`seed` is the uint64 seed bit-cast to a signed BIGINT, as the database stores it ([schema.md](schema.md)). Seeds of 2^63 or more look negative; recover them with `seed::UBIGINT`, or by adding 2^64 to negatives.

### `batting_lines`, `pitching_lines`, `fielding_lines`

The stat-line tables' columns as they are ([stats.md](stats.md)). `pitching_lines.decision` is nullable.

## DuckDB

```sql
-- What happens in a season
SELECT type, count(*) FROM 'out/season=S1/game_events.parquet' GROUP BY 1 ORDER BY 2 DESC;

-- Home runs by inning
SELECT inning, count(*) FROM 'out/season=S1/game_events.parquet' WHERE type = 'home_run' GROUP BY 1 ORDER BY 1;

-- Reading the JSON
SELECT json_extract_string(payload, '$.kind') AS hit_kind, count(*)
FROM 'out/season=S1/game_events.parquet' WHERE type = 'hit' GROUP BY 1;

-- Tags are a list
SELECT unnest(tags) AS tag, count(*) FROM 'out/season=S1/game_events.parquet' GROUP BY 1 ORDER BY 2 DESC;

-- Batting leaders
SELECT player_id, sum(h)::DOUBLE / nullif(sum(ab), 0) AS avg, sum(hr) AS hr
FROM 'out/season=S1/batting_lines.parquet' GROUP BY 1 HAVING sum(ab) >= 30 ORDER BY avg DESC LIMIT 10;

-- Every exported season at once
SELECT season, count(*) FROM read_parquet('out/season=*/game_events.parquet', hive_partitioning = true) GROUP BY 1;
```

DuckDB can also attach the SQLite file directly (`INSTALL sqlite; ATTACH 'data/baseball.db' AS db (TYPE sqlite);`) for one-off queries. The Parquet export is the supported path because it's a stable, columnar snapshot.
