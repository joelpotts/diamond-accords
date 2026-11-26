# E12.3 — Schedule, standings, leaders views

| Field | Value |
|---|---|
| **Epic** | E12 — Stats & League UI |
| **Milestone** | M4 |
| **Points** | 5 |
| **Depends on** | E7.10, E12.6, E11.3 |
| **Blocks** | — |
| **Plan refs** | §12.1, §13.1, §13.2, §14, §15.1 |
| **Area** | frontend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: the Standings and Leaders pages get sealed states (E17.3), a head-to-head matrix (E17.2), crowns and team-ability badges and a Grievance column (E21.1, E23.3).

## User story

As a league follower, I want schedule, standings and leaderboard pages so that I can browse the season's games, the race in every division and the top performers.

## Context

**Revised 2026-11-19 (implemented):** differences from the text below.

- **One API addition:** `GET /seasons/{id}` now also returns `gameDays` and `currentGameDay` (`store.SeasonGameDays`), so the schedule opens on the game-day containing now without loading the whole season. The rest uses E12.6's endpoints as they are.
- **No failure reason:** a `failed` (or `aborted`) row shows only "Not played" (the scope's newer rule: the reason is admin-only, E11.7; the schedule endpoint doesn't send it).
- **Season picker:** `useSeason.ts` (`useCurrentSeason`, `useSeasonParam`, `useQueryParams`) picks the current season as the server does (running, paused, scheduled, then newest; a draft season last) and keeps the choice in `?season=`. The picker shows only when there is more than one season; switching drops `?gameDay=` (it belongs to the other season). E12.2 can reuse `useCurrentSeason`.
- **Files:** as planned, plus `components/league/standingsSort.ts` (client-side sort, ties in server order), `leaderStats.ts` (categories and formats), `src/test/leagueFixtures.ts` (the 6 × 20 fixture shared by Vitest and Playwright). `qk.schedule` and `qk.leaders` keys gained their filter and limit.
- **Leaders:** pitching strikeouts are `k` (E12.1). Values: AVG/OBP/SLG/OPS as `.312`, ERA and WHIP to 2 places, K/9 to 1, counts whole. "More" sets `?stat=` (limit 50), "‹ All … leaders" clears it; `?tab=` follows an expanded stat's tab.
- **Schedule:** game-day mode fetches one day (`limit=200`) and refetches every 30 s while the day has a live game; team mode pages 50 at a time with "Load more" (`useInfiniteQuery`). Times use the viewer's zone with the weekday. Stale times: seasons 60 s, schedule 30 s (no separate 60 s for finals), standings 60 s, leaders 5 min.
- **States:** loading and error messages, "No games scheduled.", "No standings yet.", "No one yet." for an empty leaderboard, "Couldn't load the seasons" when `/seasons` fails, and the 404 page for an unknown `?season=`. Loading is a line of text, not an animated skeleton (no animations, E7.3).
- **Also fixed:** `src/layouts/__tests__/AppLayout.spec.ts` now installs Vue Query; it mounted real pages without it, which was an unhandled error before this story and a failing test with the new pages.
- **Tests:** Vitest `src/api/__tests__/league.spec.ts` (query building), `src/composables/__tests__/useSeason.spec.ts`, `src/components/league/__tests__/standingsSort.spec.ts`, `src/views/__tests__/leagueViews.spec.ts` (day mode with final/extras/live/failed rows and links, stepping in the URL, team mode with 60 games paged 50 + 10, empty day, unknown season, standings values and `aria-sort`, leaders cards, qualified note, tab and `?stat=` sync, season switch). Playwright `e2e/league.spec.ts` (the same flows against `page.route` fixtures, reload keeping state, no sideways scroll at 375 px with RS/RA/L10 hidden, three leader cards a row at 1280 px). Go: the season detail in `TestLeagueSeasons`, `TestSeasonGameDays`.

**Revised 2026-11-19 (planned, from E12.1):** leader stat keys are batting `avg obp slg ops hr rbi r h sb bb` (also `so d2b d3b`) and pitching `era whip w k9 pitches` (also `l`); pitching strikeouts are **`k`**, not `so` (`so` is the batters'). Qualification is per the player's team's games.

**Revised 2026-11-06:** no postponed or suspended games and no doubleheaders (no rain, README working assumption 11). A broken game has status `failed`; its row shows a "Not played" badge with the failure reason (public, decided 2026-11-06). Once an admin replays it to completion it shows its final score like any other game.

**Routes (§15.1):**

| Route | View | Contents |
|---|---|---|
| `/schedule` | Schedule | By game-day / by team |
| `/standings` | Standings | Divisions, GB, streak, last 10 |
| `/leaders` | Leaders | Stat leaderboards |

The placeholder views and routes already exist from [E7.10](E7-10-app-shell-and-api-client.md). This story replaces them.

**Endpoints ([E12.6](E12-06-league-read-endpoints.md), §14):**
- `GET /seasons`, `GET /seasons/{id}`: season list plus info (status, startsAt, endsAt, public config such as teams and gamesPerTeam).
- `GET /seasons/{id}/schedule?date=&team=&gameDay=&limit=&offset=`: rows `{gameId, gameDay, scheduledAt, status, away:{id,abbrev}, home:{id,abbrev}, awayScore?, homeScore?, innings?, failureReason?}` (`failureReason` only for `failed` games; public). `status` is one of `scheduled | in_progress | final | failed` (§12.1, revised in E6.1). `date` is the UTC day of `scheduled_at`. `gameDay` is an E12.6 addition that supports the "by game-day" view.
- `GET /seasons/{id}/standings`: `{leagues:[{name, divisions:[{name, teams:[StandingsRow]}]}]}`. Each `StandingsRow` has team id, abbrev, name, W, L, PCT, GB, RS, RA, DIFF, streak, last10.
- `GET /seasons/{id}/leaders?stat=&limit=`: `{stat, qualified, rows:[{rank, playerId, name, teamAbbrev, value}]}`. Batting stats: `avg, obp, slg, ops, hr, rbi, r, h, sb, bb`. Pitching stats: `era, whip, so, w, k9, pitches` (no saves). Rate stats only include qualified players (E12.1). An unknown stat returns 400.
- List responses use the E0.7 envelope `{items, limit, offset, total}`.

**Season shape (§13.1):** the default is 20 teams, 2 leagues × 2 divisions and 114 game-days, one per hour, Monday to Friday only (revised 2026-11-19). Dev leagues are smaller. 10 games share each game-day and all start together on the hour (no stagger). The schedule view shows no games on Saturday and Sunday, so days without games must render as an empty weekend, not as an error. The UI must not assume these counts.

## Scope

- [x] Season selector (shared `SeasonPicker.vue`). It defaults to the active season from `useCurrentSeason` ([E12.2](E12-02-live-board-side-panel.md); create it here if E12.2 has not landed). The selection is kept in the `?season=` query param.
- [x] `web/src/views/ScheduleView.vue`:
  - Two modes in `?view=day|team`. **By game-day:** previous/next game-day stepper plus a picker. The page lists the games of that day (`gameDay=`). **By team:** a team select from `GET /teams`, and the page lists that team's games (`team=`), paginated in 50s with "Load more".
  - Row: local start time (`Intl.DateTimeFormat`), "BCN @ POR", and a status badge. Final games show the score plus "F/10" for extras and links to `/games/:id` and `/games/:id/replay`. In-progress games show a "Live" badge linking to `/games/:id`. `failed` games show a neutral "Not played" badge with no score (the failure reason is admin-only, E11.7).
  - Default: the game-day containing "now", otherwise the first game-day.
- [x] `web/src/views/StandingsView.vue`: one table per division, grouped by league. Columns: Team, W, L, PCT, GB, RS, RA, DIFF, STRK, L10. Team links go to `/teams/:id`. Sortable columns within a division (client-side; the default is server order). Less important columns hide on mobile (RS, RA, L10).
- [x] `web/src/views/LeadersView.vue`: tabs for Batting and Pitching. Each tab is a grid of category cards (top 10 per stat), with a "more" option that loads `limit=50` for one stat in `?stat=`. Each card shows a "Qualified players only" note for rate stats when `qualified` is true. Player links go to `/players/:id`.
- [x] Shared league query functions in `web/src/api/league.ts` (`getSeasons`, `getSchedule`, `getStandings`, `getLeaders`, `getTeams`) with `qk.*` keys. `staleTime`: schedule 30 s (60 s for finals), standings 60 s, leaders 5 min.
- [x] While the current game-day has live games, the schedule refetches every 30 s, so scores and status stay current.
- [x] Empty, loading and error states for each view. An unknown season id shows the 404 view.

## Out of scope

- Live Board snippets: [E12.2](E12-02-live-board-side-panel.md).
- Team and player pages: [E12.4](E12-04-team-player-pages.md).
- Queries and endpoints: [E12.1](E12-01-standings-leaders-queries.md), [E12.6](E12-06-league-read-endpoints.md).
- Postseason bracket (§13.4, stretch).
- Admin schedule changes: [E11.7](E11-07-admin-season-controls.md).

## Technical notes

- **Files:** `web/src/views/{ScheduleView,StandingsView,LeadersView}.vue`, `web/src/components/league/{SeasonPicker,ScheduleRow,StandingsTable,LeaderCard}.vue`, `web/src/api/league.ts`.
- **URL state:** every filter (season, view, gameDay, team, tab, stat) lives in the query string, so pages can be shared and the back button works. Use `router.replace` for filter changes.
- **Tables:** semantic `<table>`, `<caption>` and `<th scope>`. Numbers are right-aligned with `tabular-nums`. Sortable headers use `aria-sort`. Wide tables scroll inside their own container (`overflow-x-auto`) with a sticky first column. The page never scrolls horizontally.
- **Time zones:** display in the viewer's local zone. The `date` filter is UTC (E12.6), so build day navigation on `gameDay` rather than calendar dates.
- **Gotchas:** never derive standings on the client. Show the server values.

## Acceptance criteria

- [x] `/schedule?view=day&gameDay=3` lists exactly the games returned for game-day 3. Stepping to the next or previous day updates the URL and the list.
- [x] `/schedule?view=team&team=<id>` lists that team's games in order, paginated. Final rows link to the game and its replay, and live rows link to the live game.
- [x] `/standings` renders every league and division with W, L, PCT (`.613`), GB ("–" for the leader), STRK and L10, matching the API response. Column sort works and sets `aria-sort`.
- [x] `/leaders` shows the top 10 per category for batting and pitching. `?stat=era` expands ERA to 50. The qualified note appears for rate stats.
- [x] Switching seasons via the picker reloads all three views for the selected season.
- [x] At 375 px: one-column layouts, tables scroll inside their container, and there is no page-level horizontal scroll. At 1280 px the leaders cards show 3 or more per row.
- [x] Loading skeletons, empty states ("No games scheduled") and API error messages render correctly.

## Test plan

- Vitest: view components with mocked query data (day and team modes, final, live and failed rows), standings sort, leaders tab/stat URL sync, and `api/league.ts` query building.
- Playwright: `page.route()` fixtures for a 6-team × 20-game season (the dev working assumption). Navigate all three views and test URL round-trips, at mobile and desktop widths.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
