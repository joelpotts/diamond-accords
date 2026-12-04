# Database schema

SQLite is the single source of truth (D8). Migrations live in `migrations/` (goose, embedded in the server, applied on start); queries live in `queries/` and are compiled by sqlc into `internal/store/db`.

Conventions, for every table:

- Tables are `STRICT`.
- JSON goes in `TEXT` columns guarded by `CHECK (json_valid(col))`.
- Timestamps are RFC3339 UTC text (`2026-04-01T19:05:00Z`), so they sort correctly as strings.
- `uint64` seeds are bit-cast into the signed 64-bit `INTEGER`: write `int64(seed)`, read `uint64(v)`. A seed ≥ 2^63 looks negative in a SQL shell. That's expected.

The reference tables (leagues, divisions, teams, players and their attributes, pitches, abilities, seasons, rosters, lineups) are described in `migrations/00002_reference_data.sql`.

Later columns on `seasons`: `number` and `previous_season_id` (E16.3, migration 00009: a persistent-league season and the one before), `closed_at` (E16.4, 00010: its standings are final), `sky_name` and `sky_hex` (E18.2, 00013: next season's sky, chosen at this season's close), and `stats_sealed` (0/1) with `unseals_at` (E17.1, 00011: the season's cumulative stats are hidden by the public API until its Audit; `unseals_at` is the planned Audit, RFC3339 UTC, for display only). `roster_entries` gained `attributes_version` and `snapshot` (E16.3).

## games

One row per game, season or exhibition (E6.1). It records everything needed to replay the game exactly (D10) and, once it ends, its outcome.

| Column | Type | Notes |
|---|---|---|
| `id` | TEXT PK | `2026-S1-G0457`; exhibitions `EX-<ulid>` |
| `season_id` | TEXT → `seasons` | NULL only for exhibitions |
| `kind` | TEXT | `season` (default) or `exhibition` |
| `game_day` | INTEGER | schedule day, NULL for exhibitions |
| `away_team_id`, `home_team_id` | TEXT → `teams` | must differ |
| `scheduled_at` | TEXT | RFC3339 UTC |
| `status` | TEXT | `scheduled` → `in_progress` → `final`, `failed` or `aborted` |
| `seed` | INTEGER | bit-cast uint64 |
| `engine_version` | TEXT | `engine.Version(constants)` |
| `schema_version` | INTEGER | `events.SchemaVersion` |
| `hooks` | TEXT JSON | the game's hook set (E8.5): `{"formatVersion": 1, "hooks": [spec, ...]}`, specs in run order (see [hooks.md](hooks.md#stored-with-the-game)). Default `[]`: no hooks (games stored before E8.5) |
| `setup_snapshot` | TEXT JSON | rosters, attributes and park as played. **Holds hidden attributes: never return it from a public endpoint.** |
| `final_state` | TEXT JSON | NULL until final; stays NULL for failed games |
| `failure_reason` | TEXT | set only when `failed` (E6.4) |
| `away_score`, `home_score`, `innings` | INTEGER | set at the end (E6.4) |
| `started_at`, `ended_at`, `created_at` | TEXT | RFC3339 UTC |

Indexes: `(season_id, scheduled_at)` for schedules, `(status)` for "what's live" and recovery.

A `failed` game (engine error, panic, replay mismatch) needs a human; `failure_reason` says why (recovery writes `determinism_mismatch at seq N: ...` or `engine_version_mismatch: stored X, running Y`). An `in_progress` game the server isn't running is resumed by crash recovery (E3.4) at startup. An `aborted` game was stopped on purpose by an admin (`Abort`) and needs nothing. Neither is resumed by crash recovery (E3.4) or counted in standings. There is no `suspended` or `postponed`: no rain (README working assumption 11).

## game_events

The game log: one row per event envelope (§7.1), append-only. Games are event-sourced (D3), so the rows for a game in `seq` order *are* the game. Box scores, standings and live state are all derived from them.

| Column | Envelope field | Notes |
|---|---|---|
| `game_id`, `seq` | `gameId`, `seq` | primary key. `seq` starts at 1 (`game_start`) with no gaps |
| `type`, `category`, `source`, `importance` | same | |
| `inning`, `half`, `pitch_of_pa` | `simTime` | `half` is `T` or `B` |
| `payload` | `payload` | JSON, decoded by type (`events.DecodePayload`) |
| `state` | `state` | JSON, the state after the event |
| `narration` | `narration` | NULL when empty |
| `display_ms` | `displayMs` | unscaled, so replays can re-pace |
| `tags` | `tags` | JSON array, `[]` when none |
| `created_at` | (none) | write time, with milliseconds |

Every envelope field has a column, so `store.RowToEnvelope(store.EnvelopeToRow(env))` gives back the identical envelope. The live-stream fallback (E5.4) and replay (E7.8) rely on that.

- **Paging:** `ListEventsAfter(game_id, after, limit)` returns `seq > after` in order. `after = 0` starts at the beginning. It is a range search on the primary key: a composite key on a rowid table is stored as the index `sqlite_autoindex_game_events_1`, which is what `EXPLAIN QUERY PLAN` shows.
- **Analysis:** a partial index on `type` covers `home_run`, `strikeout`, `walk`, `hit`, `out` and `error`. If a payload field is ever queried often, add an expression index on `json_extract(payload, '$.field')`.
- **Append-only:** no query updates or deletes events. Only `ON DELETE CASCADE` from `games` (dev resets) removes them.
- **No partitioning:** SQLite has none, and ~1.2–1.7M events a season is fine in one table.

### Writing events

`store.EventWriter` (E6.2) is the runner's event sink, one per game. It buffers envelopes and writes them in one transaction:

- every 20 events (`FlushEvery`), or when 5 s (`FlushInterval`) have passed since the last write, checked on each `Append` and by `FlushIfDue`
- whenever the runner calls `Flush` (inning end, pause, abort, game end)

Each flush is a few multi-row `INSERT ... ON CONFLICT (game_id, seq) DO NOTHING` statements of at most 500 rows (14 parameters a row, well under SQLite's 32,766). The full 500-row statement is prepared once per store. Rows that already exist are skipped and logged, so re-running a game after a crash (E3.4) can't fail on duplicates.

A failed flush (the writer connection busy past the 2 s `FlushTimeout`, a full disk) keeps the events buffered. Automatic flushes then back off from 1 s up to 30 s; an explicit `Flush` always tries. If 10,000 events (`MaxBuffered`) pile up, `Append` returns `ErrBackpressure`. The runner retries it a few times, then fails the game rather than lose events.

`FlushTx` writes the buffer inside a caller's transaction (the end-of-game transaction, E6.4). If that transaction rolls back, the events are gone, and the game must be recovered or marked failed.

Throughput: about 21,000 events/sec for ~1.1 KB envelopes on the development machine, darwin/arm64 (`go test -bench=EventWriter -benchtime=100000x ./internal/store`); the target is 5,000.

## Offseason items and the ledger (E19.1)

| Table | Key | Contents |
|---|---|---|
| `offseason_items` | `id` | every item, data and code (`store.UpsertOffseasonItems`): `name`, `description`, `kind`, `impl` (`data`/`code`), `version`. Never the faction or origin |
| `offseason_changes` | `(season_id, seq)` | one row per applied change, in Reveal order: `reveal_order`, `team_id`, `source`, `item_id`, `kind`, `player_id`, `other_team_id`, `targets`, `before`, `after` (JSON), `revealed_at`. `before`/`after` hold hidden attribute values: public reads serve deltas ([offseason.md](offseason.md#the-ledger)) |

`player_abilities` gained `acquired_season` (the season number whose offseason gave it; 0 = generated) and `source` (`generated` or the item ID), migration 00014.

## Gear (E20.1)

Migration 00017; rules in [gear.md](gear.md).

| Table | Key | Contents |
|---|---|---|
| `gear_types` | `id` | every catalog type (`store.UpsertGearTypes`, at every server boot and `cmd/seed`): `name`, `description`, `slot`, native `rarity`, `definition` (canonical JSON). Never the faction or origin |
| `gear` | `serial`, unique `(type_id, number)` and `(holder_player_id, slot)` | every piece made: `number` (1-9999), display `name`, `slot`, `rarity`, `bonuses` (JSON), `ability_id`, `holder_player_id` (NULL: the Lost & Found), `made_for_player_id`, `acquired_season`, `source` (`starting` or an item ID), `retired_into` (melted, E20.2), `created_season`. Partial index `gear_lost_and_found` |
| `gear_events` | `(serial, seq)` | a piece's history, `seq` from 1: `season_number`, `kind` (`issued`, `made`, `claimed`, `stolen`, `seized`, `repossessed`, `handed_down`, `upgraded`, `crafted`, `melted`, `lost`), from/to player and team, `source`, `change_id` (the E19.1 ledger row, E20.2) |

SQLite treats NULLs as distinct, so the Lost & Found can hold many pieces of one slot. `cmd/seed --reset` deletes `gear_events` and `gear` with the players.

## Team abilities (E21.3)

| Table | Key | Contents |
|---|---|---|
| `team_ability_grants` | `(season_number, team_id, ability_id)` | a team ability granted to a team for the season it applies to: `params` (JSON), `source` (`runner_up`, `last_place`, `settlement`). Inserted with `INSERT OR IGNORE` (awarding twice gives the same rows); the next-season step copies a season's rows into its config's `teamAbilities`, which is the truth from then on |

## The Hopper (E22.1)

| Table | Key | Contents |
|---|---|---|
| `hopper_pool` | `player_id` | a player waiting in the Great Hopper's pool: `left_team_id`, `position` (their lineup position when they left; `P` makes a former pitcher), `entered_season` (the season number whose Reveal sent them), `entered_at`. A row exists only while they're in the pool; entering and leaving are the ledger's `hopper_out` and `hopper_in` rows. Index `hopper_pool_eligible (position, entered_season)` |

`teams.crowns` (E18.2) goes back to 0 at a reset. `cmd/seed --reset` deletes `hopper_pool` with the players.

## The Audit (E18.4)

| Table | Key | Contents |
|---|---|---|
| `offseason_audits` | `season_id` | the season's Audit ran: `audited_at`, `categories_version`, `items_version`. Its stats are unsealed and the Audit never runs again |
| `offseason_categories` | `(season_id, category_id)`, unique `(season_id, draw_order)` | the drawn categories with names and awards copied, the winner (`winner_team_id`, `winner_player_id` for player scope), `value`, `display`, `tied`, and `ranks` (every team, JSON; never served) |
| `offseason_known_for` | `(season_id, team_id, slot)` | each team's three categories, best first, with its rank |
| `offseason_candidates` | `(season_id, team_id, slot)` | one item per known-for slot (fewer while the item pool is small, none for a Hoppered team) and Saturday's preview `targets` (never served) |

## Season results (E18.2)

| Table | Key | Contents |
|---|---|---|
| `season_results` | `(season_id, team_id)`, unique `(season_id, final_rank)` | written once by the close ([league.md](league.md#closing-a-season-e182)): `final_rank` (1 = champion, league-wide), `w`, `l`, `champion`, `runner_up`, `last_place` (0/1, at most one each per season, enforced by partial unique indexes), `tiebreak` (`head_to_head`, `coin_flip` or NULL), `crowns` (the team's crowns after the season) |

`teams.crowns` (00013) counts titles since the team's last Hopper (E22.1 resets it); all-time titles are counted from `season_results`.

## Stat lines and standings

Written in the end-of-game transaction (`store.FinishGame`, E6.4) from `stats.FromEvents` (see [stats.md](stats.md)), and rebuildable at any time with `cmd/recompute-stats`.

| Table | Key | Contents |
|---|---|---|
| `batting_lines` | `(game_id, player_id)` | the `BattingLine` fields: order, position, PA, AB, R, H, 2B, 3B, HR, RBI, BB, SO, HBP, SB, CS, SF, SH, LOB, and the Audit's counters (E18.1, migration 00012): `pitches_seen`, `fouls`, `bunts`, `wt_flyouts`, `hr_long_ft` (the game's longest HR, feet; 0 = none), `ability_triggers` |
| `pitching_lines` | `(game_id, player_id)`, unique `(game_id, team_id)` | one per team: outs, BF, H, R, ER, BB, SO, HBP, HR, pitches, strikes, `decision` (`W`, `L` or NULL), `wp` (E18.1) |
| `fielding_lines` | `(game_id, player_id, position)` | PO, A, E, DP |
| `team_lines` | `(game_id, team_id)` | one per team (E18.1): `home`, `won`, `rs`, `ra`, `innings`, `e`, `lob`, `dp_turned`, `max_deficit`, `walk_off_loss`; summed per season by the view `v_season_team` ([stats.md](stats.md#team-game-lines-e181)) |
| `standings` | `(season_id, team_id)` | W, L, RS, RA, `streak` (signed: +3 = won 3), `last10` (JSON `["W","L",...]`, newest first, at most 10), `best_win_streak` and `worst_loss_streak` (the season's longest, as counts; E18.1) |

Each line table has `player_id` and `team_id` indexes for season aggregates (E12.1). Exhibitions (`season_id` NULL) write lines but never touch standings. `store.RecomputeStandings` rebuilds a season's standings from its final games in schedule order.

`season_batting` gained `sh`, `lob` and the batting counters above (`hr_long_ft` the season's longest), `season_pitching` gained `wp` (E18.1). Migration 00012 backfilled `sh` and `lob` from the existing lines; the other new columns and `team_lines` stay 0 or empty for games played before it until `recompute-stats --all` runs once.

`games.final_state` (set by `FinishGame`) is `store.FinalState`: the last event's `state`, the `lineScore`, `rhe` (runs, hits, errors per side), `decisions` (`w`, `l`) and `lob` (each team's runners left on base, counted per half-inning). Games finished before `lob` was added (2026-11-10) read 0 until `recompute-stats --all` rewrites them; it now rewrites any final state that differs from a fresh one.
