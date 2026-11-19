# E12.2 — Live Board side panel

| Field | Value |
|---|---|
| **Epic** | E12 — Stats & League UI |
| **Milestone** | M4 |
| **Points** | 2 |
| **Depends on** | E7.1a, E7.1b, E7.10, E12.6, E11.4 |
| **Blocks** | — |
| **Plan refs** | §11.3, §13.3, §14, §15.1, §15.3, §19.2 (E12.2) |
| **Area** | frontend |
| **Status** | To do |

## User story

As a Live Board viewer, I want a standings snippet and league leaders next to the game grid so that I can see how today's results affect the race without leaving the board.

## Context

§15.1 says the Live Board (`/`) includes a "side panel with standings snippet and leaders". §19.2 E12.2: "standings snippet and league leaders next to the game grid."

**Data (REST, §14, served by [E12.6](E12-06-league-read-endpoints.md) on top of the [E12.1](E12-01-standings-leaders-queries.md) queries):**

| Call | Response used |
|---|---|
| `GET /api/v1/seasons` | find the season with `status` active (or the latest one) |
| `GET /api/v1/seasons/{id}/standings` | `{leagues:[{name, divisions:[{name, teams:[StandingsRow]}]}]}`, where a row has team id/abbrev, W, L, PCT, GB, streak, last10 |
| `GET /api/v1/seasons/{id}/leaders?stat=hr&limit=5` | `{stat, qualified, rows:[{rank, playerId, name, teamAbbrev, value}]}` |

**Freshness.** Standings are updated per game in the end-of-game transaction (E6.4) and read directly from the `standings` table. Leaders come from season summary tables that are also updated in the end-of-game transaction (E12.1), so they are current too. The live store ([E7.1a](E7-01a-use-live-stream-and-live-board-store.md)) sees `game_end` messages (§11.3). Use them to invalidate standings instead of polling.

**Layout context ([E7.1b](E7-01b-live-board-page.md)).** `LiveBoardView` has a side-panel slot. The grid is 1 column on mobile and 3–5 columns on desktop (§15.3). The panel must not break per-tile re-rendering. It reads TanStack Query data, never the tiles map.

In M2 (exhibitions only) there is no season. The panel must hide itself cleanly in that case.

## Scope

- [ ] `web/src/components/live/LiveBoardSidePanel.vue` mounted in the `LiveBoardView` side slot. It contains:
  - `StandingsSnippet.vue`: one compact table per division (abbrev, W-L, GB, and streak on wide screens). A league/division selector (tabs) shows one division at a time on small screens. Teams with a live game get a small "live" dot (from `store.tiles` ids, using a computed set of live team ids, not a per-tile read). A "Full standings" link goes to `/standings`.
  - `LeadersSnippet.vue`: the top 5 for a few categories (default HR, AVG, SO for pitchers, ERA), switchable via a select. Player names link to `/players/:id`. A "All leaders" link goes to `/leaders`.
- [ ] `web/src/composables/useCurrentSeason.ts`: a query on `/seasons` that picks the active season. It returns `null` when there is none, and the panel then renders nothing (the grid takes the full width).
- [ ] Query keys `qk.standings(seasonId)` and `qk.leaders(seasonId, stat, limit)`, with `staleTime` 60 s for standings and 5 min for leaders.
- [ ] Invalidation: watch the live store's `game_end` handling. Expose `store.lastGameEndAt` (a small addition to E7.1a) and invalidate `qk.standings` at most once every 10 s. Invalidate leaders when `phase` becomes `between_rounds` ([E7.1d](E7-01d-between-rounds-state.md)).
- [ ] Responsive: from `xl` up, a right column about 320 px wide next to the grid. Below `xl`, a collapsible section under the grid ("Standings & leaders"), collapsed by default on mobile. The collapse state is kept in `localStorage` (wrapped in try/catch).
- [ ] Loading skeletons. On error, show a muted "Standings unavailable" message with a retry button. The grid is never blocked.

## Out of scope

- Full standings, leaders and schedule pages: [E12.3](E12-03-schedule-standings-leaders-views.md).
- Query and endpoint implementation: [E12.1](E12-01-standings-leaders-queries.md), [E12.6](E12-06-league-read-endpoints.md).
- Live "if the season ended now" projections (not in the plan).

## Technical notes

- **Files:** `web/src/components/live/{LiveBoardSidePanel,StandingsSnippet,LeadersSnippet}.vue`, `web/src/composables/useCurrentSeason.ts`, and query functions in `web/src/api/league.ts` (shared with E12.3 and E12.4).
- **Formatting:** PCT uses `.613` style. GB shows "–" for the leader and `2.5` otherwise. AVG uses `format.avg`. ERA uses 2 decimals.
- **Re-render isolation:** the live-team-id set is a `computed` over `store.order` plus status. It changes only on `game_start` and `game_end`, not on plays.
- **Gotchas:** do not refetch standings on every `play`. A tie in the leaders list keeps the server's order. Do not re-sort on the client.

## Acceptance criteria

- [ ] With an active season (mocked responses), the panel shows a division standings table and a top-5 leaders list, both with working links.
- [ ] With no active season, the panel is not rendered and the grid uses the full width.
- [ ] A `game_end` on the live stream triggers one standings refetch (fetch spy). A burst of 5 `game_end`s within 10 s triggers at most 2 refetches.
- [ ] Applying `play` events does not re-render the side panel (render spy).
- [ ] At 1440 px the panel sits beside a grid of at least 3 columns. At 375 px it is a collapsed section below the tiles, and there is no horizontal page scroll.
- [ ] Tables have captions and scoped headers. The collapse toggle has `aria-expanded`.

## Test plan

- Vitest: `useCurrentSeason` selection logic, snippet components with mocked query data, invalidation throttling with fake timers, and the render-isolation test.
- Playwright: a `page.route()` mock of the Live stream (E7.0 was cancelled; see `e2e/live-board.spec.ts`) plus `page.route()` stubs for the season endpoints. Assert the panel is visible on desktop and collapsed on mobile.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
