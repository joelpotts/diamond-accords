# E23.2 — The History page

| Field | Value |
|---|---|
| **Epic** | E23 — Persistent League UI and Lore |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E18.2, E22.1 |
| **Blocks** | — |
| **Plan refs** | M5 plan §3.2, §5 (career numbers through last season), §11.1, §13 (History page), §14 (the sky) |
| **Area** | frontend / backend (one read endpoint) |
| **Status** | Done |

> **Revised 2026-12-07 (implemented):** What was built, where it differs from the text below:
> - **"Completed" means audited.** The Audit publishes a season's close (`docs/league.md`), so `GET /history` shows a season only once its `offseason_audits` row exists. A closed but unaudited season and the running one never appear; the store test seeds both and checks none of their numbers show. A season's `sky` appears only once its Reveal (which announces it) is published.
> - **Crowns.** A team's `crowns` are those after its latest audited season (`season_results.crowns`), or 0 when a Reveal since Hoppered it, not `teams.crowns`, which the close moves before the Audit publishes it. Titles, seasons, W-L and last places count audited seasons only. (The Standings and Team page's crowns and titles from E23.3 still read `teams.crowns` and all of `season_results`, so for the few hours between a close and its Audit they can run ahead of the History page.)
> - **Store and DTO.** `store.History` reads the raw rows in one read transaction (hand-written SQL over `seasons`, `season_results`, `standings`, `offseason_audits`, `offseason_reveals` and `hopper_pool`, plus E22.1's `loadHopperResets`); `dto.NewHistory` builds the response and the records in Go, so the records and their ties are unit-tested without a database. Ties: the earlier season, then the lower team ID. For `most_titles` and `most_last_places`, which aren't one season, the tie goes to the team that reached the count first. `biggest_margin` reads "1 game" for one. Pool count comes from `hopper_pool`.
> - **Response.** As the table below, with `hopper.resets` built from the same ledger rows as `GET /hopper` and `HistoryTeamDTO.hoppered` always an array. The handler is in `internal/api/history.go` beside E23.3's history reads; `LeagueReader` gained `History`.
> - **Nav.** History sits after Offseason. To fit seven links on one row at 1280 px with the widest live status ("Reconnecting…"), the links' padding went from `md:px-3` to `md:px-2`, the gap between links from 6 px to 4 px, and the header's gap between its groups from 36 px to 24 px at `lg`. An e2e test guards it.
> - **Page.** Components in `web/src/components/history/` (`ChampionsTable`, `HistoryTeamsTable`, `RecordsGrid`, `HopperHistory`, and `historySort.ts` with the sort and the summary line). The Hopper tag sits in the champion's cell (the Hoppered team is always that season's champion). A Hopper line links to the team's History tab (`?tab=history`). The empty state adds "The first season's results appear here after its Audit." and a Standings button.
> - **Fixtures.** `leagueHistory()`, `emptyHistory()` and `historyFetch()` were added to E23.3's `web/src/test/historyFixtures.ts`.

> **Revised 2026-12-07 (planned):** From E23.3 (implemented): `web/src/components/ds/CrownBadge.vue` exists (`crowns`, `size 'sm'|'md'`; nothing for 0; sr-only "2 crowns"); use it in the Champions table. `SeasonDTO.sky {name, color}` is on `GET /seasons` and `GET /seasons/{id}` (the season's own sky, chosen at the previous Reveal), and `SkyDTO` is in `web/src/types/api.ts`. A season's sky row can read it from there instead of a new field. `TeamDetail` has `crowns`, `titles` and `allTime {w, l, pct, seasons}`; `store.TeamHonours` and `store.TeamAllTime` (summing `season_results`) back them, so the all-time table can reuse both. Per-team history is the Team page's History tab (`/teams/{id}?tab=history`); a row can link there. The history fixtures are `web/src/test/historyFixtures.ts`.

> **Revised 2026-12-07 (planned):** From E23.1 (implemented): `/offseason?season=<id>` shows any completed season's Audit and Reveal, so a History row can link there rather than repeat them. `getOffseason`, `getCycle` (`GET /cycle`, public: `{enabled, state?, seasonId?, seasonNumber?, auditAt?, revealAt?, nextSeasonAt?}`) and the Reveal types are in place; `components/offseason/` has `TeamLine`, `PlayerLink` and the Reveal and Audit sections. The desktop nav has six links at `md:px-3`; a seventh (History) won't fit at 1280 px next to the live status: put History somewhere other than the main nav, or rework the nav.

## User story

As a fan, I want a History page with every season's champion, every team's crowns and titles, the Hopper's resets, each season's sky and the all-time records, so that the league's past is in one place.

## Context

**Product decisions (already made):**
- The History page shows **champions per season, crowns, Hopper events and records** (M5 plan §13). A title adds a crown; three crowns send the team into the Hopper, which resets its crowns to 0 while it keeps its **all-time titles** (§11.1). The champion's **Diamond Scepter** chooses **next season's sky**, a colour drawn from the champion's colours and shown as text (§14).
- Stats of the **running** season are sealed until the Audit (§5). History shows **completed** seasons only, so it never shows sealed numbers.
- Static UI, pointer cursor on clickables, side panels never stretch to long lists. Reference the lore, never explain it: the page shows crowns and Hopper resets without saying why a team was Hoppered, and has no glossary for lore terms. They/them for players.

**How it works today:**
- **Standings** are one row per team and season (`migrations/00005_stat_lines_and_standings.sql`, `standings` table line 54; served by `GET /seasons/{id}/standings`, `docs/api.md` line 200). Seasons are listed by `GET /seasons` (`internal/store/league.go` line 52 `Seasons`).
- There is no cross-season endpoint and no History route (`web/src/router/index.ts` lines 19-89; nav in `web/src/layouts/AppLayout.vue` lines 8-14).
- **Design system** components: `PageTitle`, `SectionTitle`, `Frame`, `TeamBadge`, `NumberChip`, `StatTile`, `Tag`, `Pill` (`web/src/components/ds/README.md`). Tables follow `StandingsTable.vue` (`web/src/components/league/StandingsTable.vue`: `scope` on headers, sortable headers with `aria-sort`, a phone layout of rows).
- **No design exists for this page** (`docs/design/` covers the existing pages). **Decision: build it from the existing design-system components, no design import**: a page of tables and cards like Standings and Leaders. A dedicated design can follow later through `figcraft-design-import` → `figcraft-to-vue`.
- **Planned by the stories this depends on:** **E18.2** writes `season_results` (season, team, final rank, W, L, champion / runner-up / last flags), keeps each team's crowns and all-time titles, and draws the sky colour from the champion's colours; **E16.3** gives seasons a `number`; **E22.1** writes `hopper_reset`/`hopper_in` ledger rows, keeps `hopper_pool`, and serves `GET /hopper` (`{pool: {count, players}, resets: [{seasonId, seasonNumber, team, returns, arrived}]}`).

**Decision: one read endpoint, `GET /history`, built by this story.** Nothing else serves cross-season data, and one request is better than N (the skill's "prefer enriching one response"). It reads `season_results`, `standings`, E18.2's crowns/titles/sky and E22.1's ledger rows. It needs no new table.

### API this page needs

| Response (TypeScript, `web/src/types/api.ts`) | Provided by |
|---|---|
| `GET /history` → `HistoryDTO` `{seasons: HistorySeasonDTO[], teams: HistoryTeamDTO[], records: HistoryRecordDTO[], hopper: {poolCount: number, resets: HopperResetDTO[]}}` | **This story** |
| `HistorySeasonDTO` `{id: string, number: number, name: string, champion: {team: TeamRef, w: number, l: number}, runnerUp: {team: TeamRef, w: number, l: number}, last: {team: TeamRef, w: number, l: number}, championCrowns: number, sky?: {name: string, color: string}, hopper?: {team: TeamRef}}`, completed seasons, newest first. `championCrowns` is the champion's crown count after that close; `sky` is the sky that champion chose for the next season | This story, from E18.2 (`season_results`, crowns, sky) and E22.1 (`hopper_reset` rows) |
| `HistoryTeamDTO` `{team: TeamRef, crowns: number, titles: number, seasons: number, w: number, l: number, pct: string, lastPlaces: number, hoppered: number[]}` (`hoppered`: season numbers of its resets; `w`/`l`/`pct` over completed seasons) | This story, from E18.2 (crowns, titles), `standings`, `season_results`, E22.1 |
| `HistoryRecordDTO` `{id: string, label: string, value: string, team: TeamRef, seasonNumber?: number}` | This story |
| `HopperResetDTO` `{seasonId: string, seasonNumber: number, team: TeamRef, returns: number}` | E22.1 (the same rows as `GET /hopper`'s `resets`, without the arrivals) |

**All-time records** (`records`, in this order; ties: the earlier season, then team ID; each absent when no season is complete):

| `id` | `label` | `value` |
|---|---|---|
| `best_season` | Best record | `"98-16"` (highest win percentage in one completed season) |
| `worst_season` | Worst record | `"31-83"` |
| `most_titles` | Most titles | `"4"` (all-time, Hopper or not) |
| `most_last_places` | Most last-place finishes | `"3"` |
| `most_runs` | Most runs in a season | `"712"` (team RS, completed seasons only) |
| `fewest_runs_allowed` | Fewest runs allowed in a season | `"401"` |
| `biggest_margin` | Biggest title margin | `"9 games"` (the champion's wins minus the runner-up's) |

## Scope

- [x] **`GET /history`** (`internal/api`, `internal/api/dto`, a store read in `internal/store`, `docs/api.md`, exact-key test, `Cache-Control: public, max-age=300`): the shape above, over **completed** seasons only (never the running one). Hand-written SQL over the tables (views where `REAL` columns would mis-type, as the skill says). Empty league: `{seasons: [], teams: [every team with zeros], records: [], hopper: {poolCount, resets: []}}`.
- [x] **Client:** `getHistory()` in `web/src/api/league.ts`, `STALE.history = 5 * 60_000`, `qk.history()`, the types in `web/src/types/api.ts`, fixtures in `web/src/test/historyFixtures.ts` (six seasons, one Hopper reset with a return, a tie in a record; and an empty league).
- [x] **Route** `/history` (`name: 'history'`, `meta: {title: 'History', redesigned: true}`), lazy `web/src/views/HistoryView.vue`, nav link "History" after Offseason (or after Leaders if E23.1 hasn't landed).
- [x] **Page** (`HistoryView.vue`, components in `web/src/components/history/`):
  - `PageTitle` "History" with a subtitle like "12 seasons · 3 Hopper resets".
  - **Champions** (`ChampionsTable.vue`): one row per completed season, newest first: Season N, the champion (badge, name linking to the team, W-L, crowns after the close as E23.3's `CrownBadge` if present, else a number), runner-up, last place, the sky (its name as text with a small static swatch, `aria-hidden`), and a `Tag` "Hopper" on a season whose Reveal Hoppered a team (the tag names the team: "Hopper: Dreamdeck Snoozers"). Phones: one card per season.
  - **Teams** (`HistoryTeamsTable.vue`): every team, sortable (`aria-sort`) by titles (default, descending), crowns, all-time W-L %, seasons, last places; the Hopper seasons as a list of "Season 9" tags. Phones: rows that open, like `StandingsTable`.
  - **Records** (`RecordsGrid.vue`): the records above as `StatTile`s (label, value, team badge, "Season N").
  - **The Hopper** (`HopperHistory.vue`): one line per reset, newest first: "Season 9: Dreamdeck Snoozers" and "2 returns" when there were any, plus "In the Hopper: 17" (the pool count). No explanation of what the Hopper is.
  - Empty league: an `EmptyState` "No seasons completed yet".
- [x] **Links:** team names link to `/teams/:id` (with `?season=<id>` on a season row), never to an admin route.
- [x] **Smoke test:** add `{ link: 'History', path: '/history', heading: 'History' }` to `web/e2e/smoke.spec.ts`.
- [x] **E2E** `web/e2e/history.spec.ts` with `page.route()` mocks: the tables, a sort, a team link, at 375 and 1280 px without sideways page scroll.

## Out of scope

- Per-team offseason history (the ledger) and per-player Hopper history: E23.3.
- The Offseason page (one weekend in full): E23.1.
- Head-to-head records: E17.2.
- Player all-time leaders (career totals across seasons): not in M5; E17.3 shows a player's career lines on the player page.

## Technical notes

- **Files:** Go: `internal/store/history.go` (+ test), `internal/api/history.go` (+ test), `internal/api/dto`, `docs/api.md`. Web: `web/src/views/HistoryView.vue`, `web/src/components/history/{ChampionsTable,HistoryTeamsTable,RecordsGrid,HopperHistory}.vue`, a pure `web/src/components/history/historySort.ts`, `web/src/api/league.ts`, `web/src/api/queryClient.ts`, `web/src/types/api.ts`, `web/src/router/index.ts`, `web/src/layouts/AppLayout.vue`, `web/src/test/historyFixtures.ts`, `web/e2e/smoke.spec.ts`, `web/e2e/history.spec.ts`.
- **Sealed stats:** the endpoint filters to completed seasons in SQL; a test seeds a running season with standings and checks none of its numbers appear (E17.1's rule).
- **Determinism of ties:** records break ties by the earlier season, then team ID, in SQL `ORDER BY`, so the page never flickers between equal records.
- **Static:** no transitions; loading shows plain grey blocks. Tables scroll inside `overflow-x-auto`.

## Acceptance criteria

- [x] `/history` is in the nav and the smoke test; h1 "History".
- [x] With the fixture league the page lists every completed season newest first with champion, runner-up, last place, the champion's crowns, the sky and the Hopper tag where one happened.
- [x] The Teams table lists every team with crowns, titles, all-time W-L and its Hopper seasons, sorts by any column with `aria-sort`, and defaults to titles descending.
- [x] Records show the seven records with values, teams and seasons; ties go to the earlier season.
- [x] A running season's numbers never appear (store test).
- [x] An empty league shows "No seasons completed yet".
- [x] `GET /history` exact keys tested, `max-age=300`, documented; no request goes to `/admin/`.
- [x] No glossary or tooltip defines a lore term; at 375 px nothing scrolls sideways.

## Test plan

- `go test ./internal/store -run History -count=1` (fixture league with several closed seasons, a Hopper reset, a running season) and `go test ./internal/api -run History -count=1`.
- Vitest: `historySort.ts`, `HistoryView` with both fixtures, the no-admin spy.
- Playwright: `history.spec.ts` and the smoke test.
- Web checks: `type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `npx prettier --check e2e`, `build-only`, `test:e2e`.
- Look at the page at 375 and 1280 px (the skill's "Running the app safely"; a temp database with a few dev-cycle seasons from E16.5).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go test ./... -count=1`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
