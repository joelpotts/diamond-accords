# E17.1 — Seal season stats in the API

| Field | Value |
|---|---|
| **Epic** | E17 — Sealed Stats |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E16.3, E16.4 |
| **Blocks** | E17.3, E18.4 |
| **Plan refs** | M5 plan §1 (Stats), §2, §5, §6.1 |
| **Area** | backend (plus the minimum web type changes so no page breaks) |
| **Status** | Done |

> **Revised 2026-12-01 (planned):** E16.3 landed first, so this story wires the sealing into numbered seasons: add `SealStats` and `UnsealsAt` to `league.CreateOptions`, and have `league.CreateNextSeasonTx` (`internal/league/season.go`) pass `SealStats: true, UnsealsAt: spec.UnsealsAt` (the field is already on `NextSeasonSpec`, unused). Admin and `cmd/season` seasons stay unsealed.

## User story

As a fan following a season, I want the running season's cumulative numbers kept sealed until the Saturday Audit, so that the weekend reveal is a real reveal, while the standings, results and every single game stay open to watch.

## Context

**Revised 2026-12-01 (implemented):** differences from the text below.

- **The cycle unseals.** E16.4 landed first, so its audit step calls `store.UnsealSeasonStats` in its own transaction after `Steps.Audit` (whatever that step is, nil included). E18.4 doesn't need to call it; calling it too is harmless (idempotent). `CreateNextSeasonTx` passes `SealStats: true, UnsealsAt: spec.UnsealsAt` (the new season's AuditAt), so every cycle season is sealed until its Audit. E16.4's `Cycle.SealedUntil` isn't used: the `stats_sealed` column is the truth.
- **Queries:** both `CreateSeason` and E16.3's `CreateNumberedSeason` take `stats_sealed` and `unseals_at`.
- **`store.LookupLeaderStat(stat)`** (new) gives a sealed season's leaders the real `qualified` flag and keeps an unknown stat a 400 without ranking anything.
- **`unseals_at` stays on the row after the Audit** (for history); only `statsSealed` changes, so after unsealing `GET /seasons` still shows `unsealsAt`. Everything else is byte-for-byte what an unsealed season returns (`TestSealedSeason`'s round trip).
- **Tests:** the sealed key sets (team, player season) are checked in the new `TestSealedSeason` rather than in `TestLeagueResponseKeys`; `TestSeasonResponseKeys` (E16.3) now includes `statsSealed`.
- **Web:** besides the readers listed, `TeamBattingTable`'s `totals` prop is optional. Its totals row then shows what `batCells` gives a missing line (zeros), as it already did for a player with no line; E17.3 designs the sealed UI. A new `sealedViews.spec.ts` renders the Team (both tabs), Player, Standings and Leaders pages with sealed responses and fails on any render error.
- **Docs:** `docs/api.md` had the standings order as "win percentage, then wins, then id"; corrected to the run differential (and the sealed order added).

**Product decisions (already made):**
- Cumulative season stats are **sealed until Saturday's Audit** (M5 plan §1, §5). The Audit unseals them all at once (§2, §6.1).
- **Visible during the season:** standings W, L, PCT, GB, streak and last 10; results and the schedule; head-to-head records (E17.2); each game's box score, line score, play-by-play and replay. A single game's numbers are part of watching it.
- **Sealed until the Audit:** `GET /seasons/{id}/leaders` (`{sealed: true, unsealsAt}`); season lines and season team totals on team and player responses; **RS/RA** (and the run differential); a player's per-game log for the running season ("the season line in pieces"); the spray chart's season view.
- **Only the API seals.** Stats are computed as today (E6.4 end-of-game lines, E12.1 summary tables), because the Audit reads them. Someone could add up box scores by hand, and that's accepted (§5).
- **Past seasons are unaffected.** Once a season's Audit has run, its numbers are public for good.
- The Vercel/Turso plan is not going ahead: this is the single server with SQLite.

**How it works today** (all files as on `feat/redesign-live`; the Go side is the same on `main`):
- `seasons` table: `migrations/00002_reference_data.sql:84-91` (`id, name, config, status, starts_at, ends_at`). No notion of sealing.
- `store.SeasonInfo` and `scanSeason`: `internal/store/league.go:32-49` (`seasonCols = id, name, status, config, starts_at, ends_at`). `Seasons` (:52), `Season` (:70), `DefaultSeason` (:97).
- League handlers: `internal/api/league.go`.
  - `LeagueReader` interface :18-34, routes :38-51, `seasonParam` :65-77 (reads `Season` only when `?season=` is given).
  - `getTeam` :85-165: `TeamSeasonLines` (:96) into `out.Stats`; per lineup entry `PlayerSeasonLines` (:119) into `Batting`/`Pitching`; `out.Stats.RS/RA` from the standings row (:148); `divisionRank` from `dto.NewStandings` (:152). `cached(w, 15)`.
  - `getPlayer` :217-267: `PlayerSeasonLines` (:239) into `out.Season`, `PlayerGameLog` (:244) into `out.GameLog`. `cached(w, 300)`.
  - `getStandings` :388-400 and `getLeaders` :402-428 (`stat` required; unknown is a 400 from the store's whitelist).
- DTOs: `internal/api/dto/league.go`.
  - `TeamDetail` :81-93 has `Stats TeamStats` (not a pointer, always present) with `Games, RS, RA, Batting, Pitching` (:96-102).
  - `PlayerSeason` :194-201 (`id, avg?, hr?, era?, batting?, pitching?`); `PlayerDetail` :239-245.
  - `StandingsRow` :311-322 has `RS, RA, Diff` as plain ints; `NewStandings(season, rows)` :377-408; `sortStandings` :427-447 orders a division by **win percentage, then run differential (RS−RA), then team id**.
  - `Leaders` :420-425; `SeasonDTO` :248-255, `NewSeasonDTO` :270-282.
- There is **no season spray view** today: the spray chart (E12.5, `web/src/components/game/SprayChart.vue`) is per game only, and E12.5's Out of scope lists the season chart. Nothing to seal there.
- Other public responses carry no season totals: `GET /teams` (`internal/api/teams.go:32-49`) has only records; `GET /games/{id}` and `/boxscore` (`internal/api/games.go`) are single games; the SSE streams carry game events.
- The web reads these in `web/src/api/league.ts` (`getTeam`, `getPlayer`, `getStandings`, `getLeaders`), types in `web/src/types/api.ts:438-603`. Readers that would crash on a missing field:
  - `web/src/components/team/TeamHero.vue:45` (`t.stats.rs - t.stats.ra`);
  - `web/src/views/TeamView.vue:190,196` (`t.stats.games`, `t.stats.batting`);
  - `web/src/components/league/StandingsTable.vue:85,97-99,205-212` and `standingsSummary.ts:76-81` (`r.rs`, `r.ra`, `r.diff`, `maxAbsDiff`);
  - `web/src/components/league/standingsSort.ts:25` (`r[key]` for `rs`/`ra`/`diff`).
- The Live Game and Replay cards read `GET /players/{id}` without `?season=` through `usePlayerDetail` (`web/src/composables/useGamePlayers.ts:48-58`) and show `season.avg`, `season.hr`, `season.era` (`web/src/components/game/MatchupCard.vue:39-48`); they already show "—" when those are absent.
- Season creation: `league.CreateSeason` and `CreateOptions` (`internal/league/season.go:43-115`). E16.3 adds season numbers and the "next season from the league" path on top of it; this story hooks into whichever creation path E16.3 lands (today `CreateSeason`).

**Decision: how a season is marked sealed.** The plan doesn't say where the flag lives. A season is sealed when the persistent league creates it, and the Audit unseals it:
- two new columns on `seasons`: `stats_sealed` (0/1) and `unseals_at` (the planned Audit time, RFC3339 UTC, nullable);
- seasons made any other way (`POST /admin/seasons`, `cmd/season`, tests) are **not** sealed, so dev tools, demos and existing tests keep working;
- `unseals_at` is only for display (`unsealsAt` in responses). The cycle's Audit time is E16.4's config, which this story doesn't depend on, so `CreateOptions.UnsealsAt` is optional: E16.4 passes its Audit time when it creates a season (whichever of E16.4 and this story lands second wires the one line). Without it the field is omitted.
- The seal is lifted only by the Audit step (E18.4) calling `store.UnsealSeasonStats`, never by the clock, so a late Audit never reveals early.

**Decision: RS/RA in the standings.** The plan seals RS/RA on team pages; the standings show them too, and a run differential is the same number. So the standings rows drop `rs`, `ra` and `diff` while sealed, and the division order stops using the run differential while sealed (it would leak it). E17.2 replaces that tiebreak with head-to-head for every season.

## Scope

- [x] **Migration** (`make migrate-new name=sealed_season_stats`, the next free number):
  ```sql
  -- +goose Up
  -- Sealed season stats (E17.1): a persistent-league season's cumulative
  -- numbers are hidden by the public API until its Audit (E18.4) unseals
  -- them. The stats are still computed and stored as usual.
  ALTER TABLE seasons ADD COLUMN stats_sealed INTEGER NOT NULL DEFAULT 0 CHECK (stats_sealed IN (0, 1));
  ALTER TABLE seasons ADD COLUMN unseals_at TEXT; -- the planned Audit, RFC3339 UTC; display only

  -- +goose Down
  ALTER TABLE seasons DROP COLUMN unseals_at;
  ALTER TABLE seasons DROP COLUMN stats_sealed;
  ```
- [x] **Queries** (`queries/seasons.sql`, then `make sqlc`): `CreateSeason` takes `stats_sealed` and `unseals_at`; new `UnsealSeasonStats :execrows` (`UPDATE seasons SET stats_sealed = 0 WHERE id = ? AND stats_sealed = 1`).
- [x] **Store** (`internal/store/league.go`):
  - `SeasonInfo` gains `StatsSealed bool` and `UnsealsAt *string`; `seasonCols` and `scanSeason` read them.
  - `func UnsealSeasonStats(ctx context.Context, q *db.Queries, seasonID string) error`: for the Audit's own transaction (E18.4); a season already unsealed is a no-op, an unknown one `ErrNotFound`. Also `(*Store).UnsealSeasonStats(ctx, seasonID)` wrapping it in `WriteTx`, for tools and tests.
- [x] **Creation** (`internal/league/season.go`): `CreateOptions` gains `SealStats bool` and `UnsealsAt *time.Time`; `CreateSeason` writes them (`unseals_at` as `t.UTC().Format(time.RFC3339)`). The persistent league's season creation (E16.3's first-season and next-season paths) passes `SealStats: true`. `POST /admin/seasons` (`internal/api/admin_seasons.go:74`) and `cmd/season` leave it false.
- [x] **DTOs** (`internal/api/dto/league.go`):
  - `SeasonDTO` gains `StatsSealed bool \`json:"statsSealed"\`` and `UnsealsAt *string \`json:"unsealsAt,omitempty"\``, set by `NewSeasonDTO` (so `GET /seasons` and `GET /seasons/{id}` tell the UI).
  - `Leaders` gains `Sealed bool \`json:"sealed,omitempty"\`` and `UnsealsAt *string \`json:"unsealsAt,omitempty"\``.
  - `TeamDetail`: `Stats` becomes `*TeamStats \`json:"stats,omitempty"\``; add `Sealed` and `UnsealsAt` as on `Leaders`.
  - `PlayerSeason` gains `Sealed` and `UnsealsAt` as on `Leaders`.
  - `StandingsRow`: `RS`, `RA` and `Diff` become `*int` with `omitempty`. `Standings` gains `Sealed` and `UnsealsAt`.
  - `NewStandings(season string, rows []store.StandingRow, opts StandingsOptions)` with `type StandingsOptions struct { Sealed bool; UnsealsAt *string }`. Sealed: no `rs`/`ra`/`diff`, and `sortStandings` skips the run-differential step (win percentage, then team id). E17.2 adds its head-to-head records to `StandingsOptions`.
- [x] **Handlers** (`internal/api/league.go`): a helper `func (s *server) seal(ctx context.Context, season string) (sealed bool, unsealsAt *string, err error)` from `League.Season`. Then:
  - `getLeaders`: after the `stat` checks (an unknown stat is still a 400: check it against `store.LeaderStats()` before sealing), a sealed season returns `200 {season, stat, qualified, rows: [], sealed: true, unsealsAt?}` without calling `Leaders`. `qualified` is the stat's real value.
  - `getTeam`: sealed skips `TeamSeasonLines` and `PlayerSeasonLines`; no `stats`, no lineup `batting`/`pitching`; `sealed: true, unsealsAt?`. `record` and `divisionRank` stay (the standings are visible).
  - `getPlayer`: sealed skips `PlayerSeasonLines` and `PlayerGameLog`; `season` is `{id, sealed: true, unsealsAt?}`; `gameLog` is `{items: [], limit, offset, total: 0}`.
  - `getStandings` and `getTeam`'s rank: `NewStandings` with the season's `StandingsOptions`.
  - Cache headers unchanged (15 s for team, standings and leaders; 300 s for players).
- [x] **Web, the minimum so nothing breaks** (the real sealed UI is E17.3):
  - `web/src/types/api.ts`: `SeasonDTO.statsSealed: boolean`, `unsealsAt?: string`; `LeadersDTO.sealed?: boolean`, `unsealsAt?`; `TeamDetailDTO.stats?`, `sealed?`, `unsealsAt?`; `PlayerDetailDTO.season.sealed?`, `unsealsAt?`; `StandingsRowDTO.rs?`, `ra?`, `diff?`; `StandingsDTO.sealed?`, `unsealsAt?`.
  - Guard every reader listed above: a missing number shows "—"; `maxAbsDiff` ignores missing diffs; `standingsSort` sorts a missing value as 0; `TeamView` uses `t.stats?.games ?? 0` and passes no totals.
  - Update the web fixtures in `web/src/test/leagueFixtures.ts`/`teamFixtures.ts` only where the types force it.
- [x] **Docs:** `docs/api.md` (League pages section: the sealed shape of each response, `statsSealed`/`unsealsAt` on seasons, the standings order while sealed); `docs/league.md` (a short "Sealed stats" section: who seals, who unseals, what stays visible); `docs/schema.md` (the two columns).

## Out of scope

- The sealed blocks, notices and career lines in the UI: E17.3.
- Head-to-head records and the head-to-head tiebreak in the standings: E17.2.
- Running the Audit and unsealing: E18.4 (it calls `store.UnsealSeasonStats` in its transaction).
- The cycle's Audit time: E16.4 (it passes `CreateOptions.UnsealsAt`).
- A season spray chart (none exists; E12.5's Out of scope). If one is ever added, it must use the same `seal` helper.
- An admin bypass to read sealed stats over HTTP: admins and the Audit read the store directly.

## Technical notes

- **Packages / files:** `migrations/`, `queries/seasons.sql`, `internal/store/league.go`, `internal/store/db` (generated), `internal/league/season.go`, `internal/api/league.go`, `internal/api/dto/league.go`, `web/src/types/api.ts` and the guarded readers above, `docs/`.
- **Nothing is computed differently.** `FinishGame`, the summary tables, `store.Leaders`, `PlayerSeasonLines`, `PlayerGameLog` and `SeasonStandings` don't change. The seal is a branch in four handlers. A test proves the store still returns the numbers for a sealed season.
- **No leak through order or rank.** While sealed, the division order is win percentage then team id, so `divisionRank` and the row order never reveal RS−RA.
- **Determinism and purity:** untouched (no engine, hooks or stats code changes).
- **Gotchas:** `seasonParam` doesn't read the season row when `?season=` is absent, so the `seal` helper must read it. `GET /seasons` lists every season: each one carries its own `statsSealed`. A missing `stat` must stay a 400 even when sealed.

## Acceptance criteria

- [x] A season created with `SealStats: true` has `statsSealed: true` (and `unsealsAt` when given) on `GET /seasons` and `GET /seasons/{id}`; a season from `POST /admin/seasons` has `statsSealed: false`.
- [x] For a sealed season with final games, `GET /seasons/{id}/leaders?stat=hr` is `200` with `sealed: true` and `rows: []`; `?stat=nope` is still `400`; without `stat` still `400`.
- [x] `GET /teams/{id}` for a sealed season has `record` and `divisionRank` but no `stats` and no lineup `batting`/`pitching`, and has `sealed: true`.
- [x] `GET /players/{id}` for a sealed season has `season: {id, sealed: true, ...}` with no lines and an empty `gameLog` (`total: 0`).
- [x] `GET /seasons/{id}/standings` for a sealed season has `sealed: true` and no `rs`, `ra` or `diff` on any row; two teams with the same record are ordered by team id, whatever their run differential.
- [x] After `store.UnsealSeasonStats`, every one of those responses is exactly what it was before this story (same keys and values as an unsealed season).
- [x] The store still returns the sealed season's leaders, lines and game log (the Audit's view).
- [x] `TestLeagueResponseKeys` covers the sealed and unsealed key sets; `TestLeagueHidesHiddenAttributes` still passes.
- [x] The web builds and its tests pass; with a sealed fixture the Team, Player, Standings and Leaders pages render without errors (showing "—").

## Test plan

- `internal/api/league_test.go`: a sealed-season table test over the four endpoints (keys, status codes, `rows: []`, no `stats`, empty log, the order without RS−RA), and an unseal round trip comparing responses with an unsealed control season. Extend `TestLeagueResponseKeys`.
- `internal/store`: `SeasonInfo` reads the columns; `UnsealSeasonStats` is idempotent and reports `ErrNotFound`.
- `internal/league`: `CreateSeason` with `SealStats`/`UnsealsAt` stores them; without, the defaults.
- Web: a Vitest case per guarded component with a sealed fixture (no throw, "—").
- Commands: `make sqlc && make sqlc-check`; `gofmt -l cmd internal`; `go vet ./...`; `go build ./...`; `go test ./... -count=1`; `go test -race -short -count=1 ./...`; `make lint` (the pre-existing SA4000 finding in `internal/engine/override_test.go:644` may stop it early: run the web checks yourself); `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `build-only`, `test:e2e`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
