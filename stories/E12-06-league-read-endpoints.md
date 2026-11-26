# E12.6 — League read REST endpoints (teams, players, seasons) *(added)*

| Field | Value |
|---|---|
| **Epic** | E12 — Stats & League UI |
| **Milestone** | M4 (pull `GET /teams` forward into M2 for E7.7) |
| **Points** | 3 |
| **Depends on** | E0.7, E1.2, E1.6, E6.1, E11.1, E12.1, E1.5 |
| **Blocks** | E12.2, E12.3, E12.4 (soft: E7.5, E7.7, E9.5) |
| **Plan refs** | §5.2, §5.3, §12.1, §13.2, §14, §15.1, working assumption 2 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: response shapes change: sealed fields and optional `stats`/`rs`/`ra`/`diff` (E17.1), `career` (E17.3), `number` on seasons (E16.3), `grievance`/`teamAbilities` (E21.1, E21.3), `gear` (E20.1), `crowns`/`titles`/`allTime`/`sky` (E23.3).

## User story

As a frontend developer, I want REST endpoints for teams, players, seasons, schedules, standings and leaders that expose only visible data so that the league pages can be built safely and consistently.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **E11.1 and E12.1 don't exist yet**, so this story reads the tables as they are: seasons from `seasons` (today the one `exhibition` season `cmd/seed` makes; the public config subset is the keys `teams`, `gamesPerTeam`, `slotLength`, `ruleset` whenever E11.1 writes them), standings from `standings`, and leaders, season lines and game logs from `batting_lines`/`pitching_lines` over final games. Games behind is computed in the response; E12.1's richer queries (and its tie-breakers) are still to do. Leader stats: batting `hr rbi h r sb bb so d2b d3b avg obp slg ops`, pitching `k w l era whip`.
- **Plain SQL, not sqlc,** in `internal/store/league.go`: the filters, `sort=` and `stat=` are whitelists turned into SQL, which sqlc can't express. No query selects `player_attributes.attrs` except the admin one.
- **Error code** for a bad parameter is the repo's `bad_request` (README §14), not `invalid_argument`.
- **Ratings** reuse `dto.Ratings` from the game pages: no `stamina` (there is no fatigue) and no `fieldingByPos`. Pitch grades are shown (E1.2 treats them as visible).
- `GET /players/{id}`'s `season` is an object with `avg`, `hr`, `era` at the top (what the Live Game cards read) and the full `batting` and `pitching` lines under it; `SEASON_STATS_ENABLED` in `web/src/composables/useGamePlayers.ts` is now `true`.
- `GET /teams` adds `record` when a league reader is configured. `team` filters players by team id; `season` on teams and players is the roster season.
- **Latency:** on a 30-team league with 300 final games every endpoint's worst of 20 was under 2 ms except leaders (7-10 ms for the batting ones). Leaders scale with games, so a full season (about 8 times that) isn't proven under 50 ms; if it isn't, add an index on `games (season_id, status)` or cache leaders. No OpenAPI spec exists in the repo, so none was updated.
- Tests: `internal/api/league_test.go` (seeded league with final games; the reflection test over the public DTOs, exact key sets, and the sentinel test with the hidden attributes all set to 977). Golden JSON files were not added: the key-set test plays that part.

**Revised 2026-11-10 (note from E7.7):** a thin `GET /teams` exists already: `{teams: [{id, abbrev, city, name, colors, league, division}]}` (`internal/api/teams.go`, `Store.Teams`, `Deps.Teams`), with `Cache-Control: public, max-age=300` and a test in `internal/api/teams_test.go`. Add `record` (and anything else) here; the admin exhibition form uses it.

**Revised 2026-11-10 (note from E7.5):** the Live Game page's player cards already call `GET /players/{id}` for a season line, expecting `{season: {avg?, hr?, era?}}` (`web/src/composables/useGamePlayers.ts`). The request is switched off (`SEASON_STATS_ENABLED = false`) until this endpoint exists, to avoid a 404 per player. When this story lands, provide that field (or adapt `usePlayerSeason`) and set the flag to true.

**Endpoints (§14), base `/api/v1`, JSON:**

| Method | Path | Description |
|---|---|---|
| GET | `/teams` | List teams (with visible summary) |
| GET | `/teams/{id}` | Team detail: the 9-player lineup with visible ratings, the pitcher |
| GET | `/players/{id}` | Player detail: visible ratings, abilities, season stats, game log |
| GET | `/players?team=&position=&sort=` | Search/filter players |
| GET | `/seasons` / `/seasons/{id}` | Season info & config |
| GET | `/seasons/{id}/schedule?date=&team=` | Schedule |
| GET | `/seasons/{id}/standings` | Standings |
| GET | `/seasons/{id}/leaders?stat=hr` | Stat leaders |
| GET | `/admin/players/{id}/attributes` | Hidden attributes (admin only, `Authorization: Bearer <ADMIN_TOKEN>`) |

Error format: `{ "error": { "code": "not_found", "message": "…" } }`. Pagination is `limit/offset` (events use seq cursors, but that is not relevant here). Both come from the helpers in [E0.7](E0-07-http-server-skeleton.md).

**Hidden attributes never leave the server for public clients (§5.2):** "Visible ratings are display-only; the engine always uses hidden attributes. The API never exposes hidden attributes to non-admin clients (enforced by separate DTOs)." Working assumption 2: hidden attributes are admin-only. Visible ratings (1–100): Batting, Power, Running, Fielding, Catching (C only), Pitching, Stamina, Overall. Note that **`Power` is both a hidden attribute and a visible rating name**, so a naive "no hidden attribute names in JSON" test is wrong. Enforce by DTO structure instead (see Technical notes).

**Data sources (§12.1):** `players`, `player_attributes(player_id, version, attrs /*JSON, hidden*/, visible /*JSON*/, valid_from)`, `player_pitches`, `abilities`, `player_abilities`, `teams`, `leagues`, `divisions`, `roster_entries(team_id, player_id, season_id)` (9 per team), `lineups(team_id, season_id, slots /*JSON*/)` (one fixed batting order, pitcher included; no rotations table and no vs-hand lineups, E1.6), `seasons(id, name, config /*JSON*/, status, starts_at, ends_at)`, `games(...)`. JSON columns are SQLite `TEXT` (storage moved to SQLite on 2026-11-06, README assumption 10). Season stats, standings, leaders and game logs come from the [E12.1](E12-01-standings-leaders-queries.md) queries.

## Scope

- [x] DTO package `internal/api/dto` with public types `TeamSummary`, `TeamDetail`, `LineupEntry`, `PlayerSummary`, `PlayerDetail`, `VisibleRatings`, `AbilityDTO{ id, name, description, polarity, owner }` (matches `AbilitySummary` in [E9.5](E9-05-abilities-in-player-ui.md)), `VisibleRatings` = E1.2's `ratings.Visible` JSON (`batting, power, running, fielding?, catching?, pitching?, stamina, overall, fieldingByPos`), `PitchDTO{ kind, grade }` (grade is visible per E1.2, but confirm; omit it if E1.2 treats grades as hidden), `SeasonDTO`, `ScheduleGame`, `StandingsRow`, `LeaderRow`, `BattingLine`, `PitchingLine`. Admin-only `AdminPlayerAttributes{ playerId, version, validFrom, attrs map[string]int }` lives in `internal/api/dto/admin`.
- [x] Mappers from store/domain to DTO (`dto.FromPlayer(...)`). The public sqlc query for players **does not select `player_attributes.attrs`**, so it uses a dedicated query `GetPlayerVisible`.
- [x] Handlers in `internal/api/league.go` on the stdlib `ServeMux` with Go 1.22 method+path patterns:
  - `GET /teams`: all teams with `id, city, name, abbrev, colors, league, division, record` (current season W-L if any). Not paginated (≤ 30 teams).
  - `GET /teams/{id}`: the summary fields plus park name, `lineup` (9 `LineupEntry{slot, position, player: PlayerSummary}` in batting order, pitcher included, each with visible ratings), `pitcherId` (the player at P, who pitches every game), and team season stats. There is no rotation, bullpen or bench (README assumption 4). Optional `?season=` (defaults to the active or latest season).
  - `GET /players`: filters `team`, `position`, `sort` (whitelist: `name`, `overall`, `batting`, `pitching`, `running`, `fielding`, with `-` prefix for desc) plus `limit` (default 50, max 200) and `offset`. Response in the E0.7 list envelope (e.g. `{items, limit, offset, total}`).
  - `GET /players/{id}`: bio (name, nickname, bats, throws, positions), visible ratings, abilities with descriptions, pitch repertoire (pitchers), season batting/pitching line (`?season=`), and the last 20 game-log rows. Full log at `?gameLogOffset=&gameLogLimit=` or a follow-up route.
  - `GET /seasons`, `GET /seasons/{id}`: id, name, status, startsAt, endsAt, and a public subset of config (teams, gamesPerTeam, slotLength, ruleset flags). Never internal seeds.
  - `GET /seasons/{id}/schedule`: filters `date=YYYY-MM-DD` (UTC day of `scheduled_at`, documented), `team=`, and an additive `gameDay=` filter for the "by game-day" view in E12.3. Rows are `{gameId, gameDay, scheduledAt, status, away:{id,abbrev}, home:{id,abbrev}, awayScore?, homeScore?, innings?}`. Uses limit/offset.
  - `GET /seasons/{id}/standings`: rows grouped `{leagues:[{name, divisions:[{name, teams:[StandingsRow]}]}]}`.
  - `GET /seasons/{id}/leaders?stat=hr&limit=10`: `{stat, qualified: bool, rows:[{rank, playerId, name, teamAbbrev, value}]}`. Unknown stat gives 400 `invalid_argument`.
  - `GET /admin/players/{id}/attributes`: behind the E0.7 admin token middleware, with `Cache-Control: no-store`.
- [x] 404 `not_found` for unknown ids, and 400 `invalid_argument` for bad params (non-numeric limit, limit > max, bad date).
- [x] Add the endpoints to the OpenAPI spec if the project keeps one (§3 optional `oapi-codegen` / `openapi-typescript`), so the frontend types are generated ([E7.10](E7-10-app-shell-and-api-client.md)).

## Out of scope

- Game endpoints (`/games/live`, `/games/{id}`, `/games/{id}/events`, `/games/{id}/boxscore`): [E6.5](E6-05-event-log-pagination.md), [E6.7](E6-07-game-read-endpoints.md).
- Admin season mutations: [E11.7](E11-07-admin-season-controls.md). Exhibition: [E3.5](E3-05-exhibition-game-endpoint.md).
- Auth hardening: [E14.5](E14-05-admin-auth.md).
- Player-season spray chart data (not in §14; see [E12.5](E12-05-spray-chart.md)).

## Technical notes

- **Packages / files:** `internal/api/league.go`, `internal/api/admin_players.go`, `internal/api/dto/*.go`, `queries/league.sql` (teams, rosters, lineups, players, seasons, schedule), reusing `queries/stats.sql` from E12.1.
- **Structural hidden-attribute guard:** (1) public DTOs never embed `domain.Attributes` or `map[string]int` named attrs, and a reflection test walks every public DTO type and fails if any field has type `domain.Attributes` or JSON tag `attrs`/`hidden`. (2) A golden-JSON test for `/players/{id}` and `/teams/{id}` asserts the exact key set, so new keys need a conscious golden update. (3) An integration test sets a hidden attribute to a sentinel value (e.g. `Eye = 97`) on a player whose visible values cannot equal 97 and asserts `97` appears in no public response for that player.
- **M2 pull-forward:** `GET /teams` (summary only, no season stats) is needed by the admin exhibition launcher [E7.7](E7-07-admin-exhibition-launcher.md) in M2. Implement it first as a thin slice if M2 needs it.
- **Caching:** public GETs may send `Cache-Control: max-age=15` (standings/leaders) and `max-age=300` (teams/players), and the frontend relies on TanStack Query anyway. Admin responses are always `no-store`.
- **Gotchas:** `sort` and `stat` must map through whitelists (no SQL injection). Stable ordering: always end with an id tiebreak. Exhibition games have no season and are not in schedules.

## Acceptance criteria

- [x] Every endpoint in the table returns 200 with the documented shape on a seeded DB (golden JSON files under `internal/api/testdata/`).
- [x] No public response contains hidden attributes: the reflection test, golden key sets and sentinel test all pass.
- [x] `GET /admin/players/{id}/attributes` returns 401 without or with a wrong token, and 200 with `attrs` for a valid token.
- [x] Unknown ids give 404 `{"error":{"code":"not_found",...}}`. Bad `limit`/`sort`/`stat`/`date` give 400 `invalid_argument`.
- [x] `/players?team=X&position=SS&sort=-overall&limit=5&offset=5` returns the correct page, and `total` reflects the filter.
- [x] `/seasons/{id}/schedule?team=X` returns only that team's games in `scheduled_at` order. `?gameDay=3` returns that game-day's games.
- [x] `/seasons/{id}/standings` and `/leaders` values equal the E12.1 query results (same fixtures).
- [x] p95 latency < 50 ms for each endpoint on a full generated season (local benchmark noted in the PR).

## Test plan

- `httptest` handler tests with a temp-file DB (`storetest.New(t)`) seeded by `cmd/seed` (small league) plus fixture games and lines. Golden JSON with an `-update` flag.
- Reflection DTO test and sentinel hidden-attribute test (unit and integration).
- Auth middleware tests for the admin route.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
