# E17.3 — Sealed stats in the UI and career lines

| Field | Value |
|---|---|
| **Epic** | E17 — Sealed Stats |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E17.1 |
| **Blocks** | — |
| **Plan refs** | M5 plan §5, §13, §14 |
| **Area** | frontend + backend (one response field) |
| **Status** | Done |

> **Revised 2026-12-02 (implemented):** differences from the text below.
> - **Copy module:** E23.4's `web/src/offseason/copy.ts` doesn't exist yet, so the strings live in `web/src/components/league/sealedCopy.ts` (`SEALED_LABEL`, `SEALED_SHORT`, `sealedLine(what, opens, singular)`), for E23.4 to take over.
> - **Grammar:** `SealedNotice` has a `singular` prop, so the game log reads "This season's game log **is** sealed…". The Team page's pitching notice says "This season's pitching numbers" (not "pitching", which needed "is" too). It also takes a `now` prop for tests.
> - **No `aria-label` on the run-differential tile:** an `aria-label` on the tile's plain `div` inside a `dl` is prohibited ARIA; the tile reads "Run differential" / "Sealed" as it is. The Stats tab also hides its "In batting order · N games" meta while sealed (it would say 0 games).
> - **Store order:** `COALESCE(starts_at, ''), COALESCE(number, 0), id, team id` (the season number exists since E16.3, so it breaks start-time ties rather than replacing them). Rows with `g = 0` are filtered in SQL. The handler reads the career before the seal check, so it is the same sealed or not.
> - **Player page layout:** the sealed season is its own "This season" section with the notice, then **Career**, then the "Game log" section with its notice. The career is one table at every width in an `overflow-x-auto` wrapper (no phone rows).
> - **Last season:** when the season before the game's has two rows (a team change), the card combines them (AVG from summed H/AB, ERA from summed ER/outs) instead of showing only the newest row. `MatchupCard`'s `season` prop became `last: LastSeason`; it reads "Last season" / "—" until the player's detail loads. `usePlayerSeason` had no callers left and was removed.
> - **Leaders:** the feature, chips and cards mount only once the season detail has loaded (`isPending`, which also covers the moment before `/seasons` answers), so there is no request or flicker before the seal is known. The Stat type toggle and the glossary stay.
> - **Standings while sealed: wins and losses only** (product decision 2026-12-02, replacing "W, L, PCT, GB, streak and last 10" from M5 plan §5): rank, team, W and L; no PCT, GB, streak, last 10 or runs, no division summary ("… lead by 1 game") or leader highlight; the phone rows link to the team page instead of opening; the glossary keeps W · L and H2H. The head-to-head matrix stays (it is wins and losses). The notice reads "Everything but wins and losses is sealed until the Audit." The API is unchanged: it still sends PCT, GB, streak and last 10.
> - **Fixtures:** `web/src/test/sealedFixtures.ts` (`sealedFetch`, moved out of E17.1's spec) seals S1 in any fixture fetch, including `statsSealed` on `/seasons`; `teamFixtures.ts` gives every player an `S0` career (the shortstop with two teams).

> **Revised 2026-11-26 (planned):** The sealed-block wording comes from E23.4's copy module (`web/src/offseason/copy.ts`) once it exists; until then use the same text as a local constant.

## User story

As a fan, I want the Team, Player, Leaders and Standings pages to say plainly that this season's numbers are sealed until the Audit, and to show each player's career by season and team up to last season, with the live game cards showing today's line and last season's, so that the pages stay useful all week without giving the weekend away.

## Context

**Product decisions (already made):**
- During the season the Team and Player pages show no season lines, no season team totals and no RS/RA. They show *"This season: sealed until the Audit."*, with the lore line **"THE LEDGER IS SEALED."** (M5 plan §5, §14). The game references the lore and never explains it (`lore.md` §0.3): no tooltip or glossary entry says what the Audit is or why the ledger is sealed.
- **Career numbers through last season** are visible (§5). The Player page shows career lines by season and team (§13).
- **Live game batter and pitcher cards** show this game's line and last season's line (§5).
- Leaders for the running season are sealed (§5). The standings show W, L, PCT, GB, streak and last 10, not RS/RA (§5).
- Simple static UI: no animations or transitions (no `animate-pulse`), a pointer cursor on every clickable element, side panels never stretch to long lists, tables scroll inside an `overflow-x-auto` wrapper, nothing scrolls sideways at 375 px. They/them pronouns in all copy.

**How it works today** (on `feat/redesign-live`, after E17.1):
- E17.1 makes the API return, for a sealed season: `GET /seasons[/{id}]` with `statsSealed: true` and `unsealsAt?`; `GET /seasons/{id}/leaders` with `sealed: true, rows: []`; `GET /teams/{id}` with `sealed: true`, no `stats`, no lineup `batting`/`pitching`; `GET /players/{id}` with `season: {id, sealed: true, unsealsAt?}` and an empty `gameLog`; `GET /seasons/{id}/standings` with `sealed: true` and no `rs`/`ra`/`diff`. E17.1 only guards the web so it doesn't crash ("—").
- **Standings:** `web/src/views/StandingsView.vue` (glossary :46-79 includes RS, RA and DIFF; `maxDiff` :44); `web/src/components/league/StandingsTable.vue` (columns :38-48 include `rs`, `ra`, `diff`; diff bar :85; phone details :97-99; cells :205-212); `standingsSummary.ts:76-81` (`maxAbsDiff`).
- **Team:** `web/src/views/TeamView.vue`: Stats tab :184-222 (`TeamBattingTable` with `t.stats.batting`, the pitcher's tiles from `pitcher.pitching`, "No games yet this season."); `web/src/components/team/TeamHero.vue:31-47` (tiles: record, rank, streak, **run differential** `t.stats.rs - t.stats.ra`); `web/src/components/team/PitcherCard.vue:91-104` (season tiles or "No games yet this season.").
- **Player:** `web/src/views/PlayerView.vue`: season blocks :89-97 and :272-312 ("No games yet this season."), game log :314-346; `web/src/components/player/PlayerHero.vue:31` (`keyStats`, four season tiles, `playerSummary.ts:89-105`).
- **Leaders:** `web/src/views/LeadersView.vue` renders `LeaderFeature` (:139-145) and a `LeaderCard` per category (:157-166); each fetches `GET /seasons/{id}/leaders` (`LeaderFeature.vue:34`, `LeaderCard.vue:28`). The page already reads the season (`detail`, :50-55) to tell a 404.
- **Live and Replay cards:** `web/src/components/game/MatchupCard.vue` shows "Today" and "Season" (:103-128, `season` computed :39-48 from `SeasonLine {avg?, hr?, era?}`); fed by `usePlayerDetail` (`web/src/composables/useGamePlayers.ts:48-58`, `GET /players/{id}` with no season) in `web/src/views/LiveGameView.vue:95-96,288-303` and `web/src/views/ReplayView.vue:125-126,410-425`.
- **No career data** exists in any response. The summary tables `season_batting` and `season_pitching` (`migrations/00007_season_stat_totals.sql`) have one row per season, player and team, which is exactly a career line. `store.BattingTotals`/`PitchingTotals`, `scanBatting`/`scanPitching` and `seasonBattingSums`/`seasonPitchingSums` are in `internal/store/league.go:503-544`; `dto.NewSeasonBatting`/`NewSeasonPitching` in `internal/api/dto/league.go:151-190`.
- Reusable pieces: `EmptyState`, `SectionTitle`, `StatTile`, `GlossarySection`, `TeamBadge` (`web/src/components/ds/`), `useSeasonParam`/`useQueryParams` (`web/src/composables/useSeason.ts`), `avg`/`ip` (`web/src/utils/format.ts`), `rate`/`two` (`playerSummary.ts:73-75`).

**Decision: the live cards always show last season.** The plan says "this game's line and last season's line". The card's second box becomes **Last season** in every game, sealed or not, so it never switches meaning mid-week. "Last season" is relative to the game being watched: the newest career season before the game's season (for a replay of an old game, the season before that game's). For an exhibition (no season) it is the newest career season. A player with no earlier season shows "First season".

**Decision: where career data comes from.** A `career` field on `GET /players/{id}`, built from the summary tables over **unsealed** seasons only. It doesn't depend on `?season=`. One request per player page (the cards already make that request), no new endpoint.

## Scope

- [x] **API: career lines** (`internal/store/league.go`, `internal/api/league.go`, `internal/api/dto/league.go`):
  - Store: `type CareerRow struct { SeasonID, SeasonName string; Team TeamRef; Batting *BattingTotals; Pitching *PitchingTotals }` and `func (s *Store) PlayerCareer(ctx context.Context, player string) ([]CareerRow, error)`: the player's `season_batting` and `season_pitching` rows joined to `seasons` and `teams`, **only seasons with `stats_sealed = 0`**, one row per season and team, oldest first (`COALESCE(s.starts_at, ''), s.id, team id`; E16.3's season number may replace `starts_at` once it exists). Two queries (batting, pitching) merged by (season, team) in Go; a row with `g = 0` is nil.
  - DTO: `PlayerDetail` gains `Career Career \`json:"career"\`` with
    ```go
    type Career struct {
        Seasons []CareerSeason `json:"seasons"`          // oldest first; [] for none
        Batting  *SeasonBatting  `json:"batting,omitempty"`  // the sum of the rows
        Pitching *SeasonPitching `json:"pitching,omitempty"`
    }
    type CareerSeason struct {
        Season   CareerSeasonRef `json:"season"`   // {id, name}
        Team     TeamRef         `json:"team"`
        Batting  *SeasonBatting  `json:"batting,omitempty"`
        Pitching *SeasonPitching `json:"pitching,omitempty"`
    }
    ```
    Totals are summed `BattingTotals`/`PitchingTotals` through `NewSeasonBatting`/`NewSeasonPitching`, so the rates are recomputed from the sums (never averaged).
  - Add `PlayerCareer` to `api.LeagueReader`; extend `TestLeagueResponseKeys` (`career`) and `docs/api.md`.
- [x] **A sealed notice** `web/src/components/league/SealedNotice.vue` (`defineOptions({ name: 'SealedNotice' })`), static text in a bordered block:
  - a mono label **THE LEDGER IS SEALED.**;
  - a line, by prop `what` (default "This season's numbers"): "*{what}* are sealed until the Audit." plus, when `unsealsAt` is in the future, " It opens Saturday at 00:00 UTC." (the weekday and time of `unsealsAt` in UTC, through a new `utils/format.ts` helper `auditTime(iso): string`, e.g. `"Saturday at 00:00 UTC"`; a dev cycle's Audit gives another day and time. A past or missing `unsealsAt` drops that sentence);
  - `role="note"`, no icon animation, `data-test="sealed"`.
- [x] **Standings** (`StandingsView.vue`, `StandingsTable.vue`): when `standings.sealed`, no RS, RA or DIFF columns, header sorts or phone detail rows, no diff bar, and the glossary drops those three items; one `SealedNotice` with `what="Runs scored and allowed"` under the page title. `maxAbsDiff` isn't computed.
- [x] **Team page:**
  - `TeamHero.vue`: when `team.sealed`, the run-differential tile reads "Sealed" (`aria-label` "Run differential: sealed until the Audit").
  - Stats tab: when sealed, a `SealedNotice` replaces the batting table and the pitching tiles (the section titles stay).
  - `PitcherCard.vue`: when the team is sealed, the season tiles give way to "Sealed until the Audit." (not "No games yet this season."). Pass `sealed` from `TeamView`.
- [x] **Player page:**
  - `PlayerHero.vue`: when `player.season.sealed`, the four season tiles are replaced by one "This season: sealed" tile (keep the layout height).
  - The season blocks give way to a `SealedNotice`; the game log section shows `SealedNotice what="This season's game log"` and no "Load more". Box scores of single games stay reachable from the schedule.
  - A new **Career** section after the season section (`web/src/components/player/CareerTable.vue` + pure `careerRows.ts`): a batting table for everyone (the pitcher bats) and a pitching table for anyone with pitching rows. Columns: Season, Team (`TeamBadge`, links to `/teams/:id?season=`), then batting G, PA, AVG, OBP, SLG, OPS, H, HR, RBI, BB, SO, SB; pitching G, W-L, ERA, IP, SO, BB, HR, WHIP. A totals row ("Career") when there are two or more rows. `<th scope="col">`/`scope="row"`, inside `overflow-x-auto`. Empty career: "No finished seasons yet." Seasons in the table link to the player's page for that season (`?season=`).
- [x] **Leaders** (`LeadersView.vue`): when the season detail has `statsSealed`, render a `SealedNotice what="This season's leaders"` instead of the chips, `LeaderFeature` and the cards, and fire **no** `/leaders` requests (`enabled: false`). Picking an unsealed season in the `SeasonPicker` shows leaders as today.
- [x] **Live and Replay cards:**
  - `useGamePlayers.ts`: `PlayerDetailLite` gains `career?: CareerDTO`; a pure `lastSeasonLine(career, gameSeasonId?): { label: string; title?: string; line?: SeasonLine }` in a new `web/src/game/lastSeason.ts`: the newest `career.seasons` entry strictly before the one with `season.id === gameSeasonId` when that is in the list, else the newest entry; `label` is "Last season" (with the season's name in a `title`), or "First season" when there is none. `SeasonLine` takes `avg`/`hr` from `batting`, `era` from `pitching`.
  - `MatchupCard.vue`: the second box's `dt` is the label ("Last season"); the value as today ("—" without a line). `LiveGameView.vue` and `ReplayView.vue` pass the game's `seasonId`.
- [x] **Types and fixtures:** `web/src/types/api.ts` (`CareerDTO`, `CareerSeasonDTO`, `PlayerDetailDTO.career`); sealed and career fixtures in `web/src/test/leagueFixtures.ts`/`teamFixtures.ts` (relative imports).
- [x] **E2E:** `web/e2e/team-player.spec.ts` and `league.spec.ts` gain sealed cases (mocked with `page.route()`); `smoke.spec.ts` headings are unchanged.
- [x] **Docs:** `docs/api.md` (`career`); a line in `docs/league.md`'s "Sealed stats" section about what the UI shows.

## Out of scope

- Sealing itself and the response shapes: E17.1. Unsealing: E18.4.
- The head-to-head matrix: E17.2.
- Crowns, titles, team abilities, Grievances and offseason history on these pages: E23.3. Gear slots: E20.3.
- A team career (all-time record) table: E23.3.
- A countdown that ticks: the UI is static; the notice shows a fixed time.

## Technical notes

- **Files:** `internal/store/league.go`, `internal/api/{league.go,dto/league.go}`, `web/src/components/league/{SealedNotice.vue,StandingsTable.vue}`, `web/src/components/team/{TeamHero.vue,PitcherCard.vue}`, `web/src/components/player/{PlayerHero.vue,CareerTable.vue,careerRows.ts}`, `web/src/components/game/MatchupCard.vue`, `web/src/game/lastSeason.ts`, `web/src/composables/useGamePlayers.ts`, `web/src/utils/format.ts`, the four views.
- **Sealed is read from the response, not computed.** Pages never compare dates to decide whether something is sealed: they use `sealed`/`statsSealed` from the API. `unsealsAt` is only shown.
- **Career excludes sealed seasons on the server.** The client never filters; a sealed season's line can't reach the browser.
- **Lore rule:** "the Audit" and "THE LEDGER IS SEALED." are used as names, with no explanation, no tooltip and no glossary entry.
- **Gotchas:** the pitcher bats, so pitchers get both career tables. A player's career can span teams (a Hopper return, E22.1): one row per season and team. Prettier and the linters rewrite files: re-read before editing after `npm run format`.

## Acceptance criteria

- [x] With a sealed season: the Standings page has no RS, RA or DIFF anywhere (table, phone rows, glossary) and shows the notice; the Team page's hero says "Sealed" for the run differential and its Stats tab shows the notice; the Player page shows the notice instead of the season blocks and the game log; the Leaders page shows the notice and makes no `/leaders` request.
- [x] With an unsealed season every page looks exactly as before this story (snapshot or DOM assertions on the existing specs still pass unchanged).
- [x] `GET /players/{id}` has `career.seasons` for unsealed seasons only, oldest first, with summed totals whose AVG is total H / total AB; a test proves a sealed season's line never appears.
- [x] The Player page's Career tables show one row per season and team, a "Career" totals row with two or more, and link each season and team.
- [x] On the Live Game and Replay pages the second box reads "Last season" with the previous season's AVG · HR (batter) or ERA (pitcher), or "First season" with "—"; a replay of an old game uses the season before that game's.
- [x] No transition or animation classes in the new components (a spec checks); clickable elements have a pointer cursor; at 375 px the career tables scroll inside their wrapper and the page doesn't scroll sideways.
- [x] No request goes to `/admin/`.

## Test plan

- Go: `PlayerCareer` (ordering, merge of batting and pitching rows, sealed seasons excluded, totals); `TestLeagueResponseKeys` with `career`.
- Vitest: `lastSeason.spec.ts` (game season present, absent, exhibition, first season); `careerRows.spec.ts`; `SealedNotice` (with/without/past `unsealsAt`); view specs for sealed and unsealed fixtures (exact request URLs, `/leaders` not called when sealed, no `/admin/`); `MatchupCard` label.
- Playwright (`page.route()` mocks): sealed Standings, Team, Player and Leaders at 375 and 1280 px, checking `document.documentElement.scrollWidth - window.innerWidth <= 0`.
- Look at the pages with a temp database and a sealed season (feature-development skill, "Running the app safely": high ports, scratchpad DB, never :8080).
- Commands: `gofmt -l cmd internal`; `go vet ./...`; `go build ./...`; `go test ./... -count=1`; `go test -race -short -count=1 ./...`; `make lint`; `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `build-only`, `test:e2e`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
