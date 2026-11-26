# E12.4 — Team & player pages

| Field | Value |
|---|---|
| **Epic** | E12 — Stats & League UI |
| **Milestone** | M4 |
| **Points** | 5 |
| **Depends on** | E7.10, E7.5, E9.5, E12.6 |
| **Blocks** | — |
| **Plan refs** | §5.2, §5.3, §12.1, §14, §15.1, §15.2, working assumption 2 |
| **Area** | frontend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: the Team and Player pages get sealed blocks and career lines (E17.3), gear (E20.3), Grievances (E21.1), and history from the offseason ledger (E23.3).

## User story

As a fan, I want team pages (the 9-player lineup, the pitcher, stats) and player pages (bio, visible ratings, abilities, season stats, game log) so that I can get to know the league's teams and players.

## Context

**Revised 2026-11-19 (implemented):** differences from the text below.
- **Radar without ECharts.** `RatingsRadar.vue` is a hand-built static SVG (rings at 25/50/75/100, the 50 ring dashed as league average, `aria-hidden`), not `vue-echarts`. ECharts isn't installed, E12.5 draws its chart in SVG too, and a ~1 MB dependency for one polygon isn't worth it. It is still lazy-loaded with `defineAsyncComponent`: the build puts it in its own chunk (`RatingsRadar-*.js`, 1.7 kB, 0.9 kB gzip). A spec checks that `PlayerView` imports it only dynamically; there is no build-output check in CI.
- **No "Fielding by position" table.** The API's `Ratings` has no `fieldingByPos` (or `stamina`): one `fielding` rating per player. `applicableRatings` drops both anyway if they ever appear.
- **API additions (E12.6's endpoints).** `GET /teams/{id}`: `leagueName`, `divisionName`, `divisionRank` (from the standings order), and per lineup entry the player's `abilities`, the pitcher's `pitches`, and the season `batting`/`pitching` lines. Its cache is now `max-age=15` (was 300): the lines change with every game. `docs/api.md` is updated.
- **Pitcher card.** `TeamPitcherCard.vue`, not E7.5's `PlayerCard`, which is built around a live game (today's line, pitch count). It shows Pitching and Batting, the abilities, the repertoire with grades, and the season line (W-L, ERA, IP, SO, WHIP), labelled "Pitches every game".
- **No pitch counts.** The season pitching line has no `pitches` column: `SeasonPitching` doesn't carry it (only the leaders do).
- **Repertoire on the player page.** Shown as `RatingBar`s of the pitch grades, with readable names (`pitchLabel`: "FourSeam" → "Four-seam fastball").
- **Season.** The pages pass `?season=` through only when it is in the URL; otherwise the server picks its current season, the same one `SeasonPicker` shows.
- **Game log.** One `useInfiniteQuery` over `GET /players/{id}`: page 1 is the player, each "Load more" asks for the next 20 with `gameLogOffset`.
- **E2E route.** The Live Board's tiles link to games, not players, so the Playwright journey goes Live Board → side-panel leader → player → team → a lineup player (at 375 and 1280 px), plus the 404s. `smoke.spec.ts` now accepts "Team not found"/"Player not found" with no server.
- `NotFoundView` takes an optional `title` and `message` for the "Team not found"/"Player not found" states. `RatingBar` leaves out its label when the label is empty (table cells).

**Routes (§15.1):**

| Route | Contents |
|---|---|
| `/teams/:id` | The 9-player lineup with visible ratings, the pitcher, team stats |
| `/players/:id` | Bio, visible ratings (bars/radar), abilities with descriptions, season stats, game log |

**Endpoints ([E12.6](E12-06-league-read-endpoints.md)):**
- `GET /teams/{id}?season=`: `TeamDetail` with id, city, name, abbrev, colors, league, division, record, and park name. It also has `lineup: LineupEntry[]` (9 entries in batting order: `slot`, `position` and a `PlayerSummary` with visible ratings), `pitcherId` (the player at P), and team season stats.
- `GET /players/{id}?season=`: `PlayerDetail` with bio (name, nickname, bats, throws, positions), `VisibleRatings`, `abilities: AbilityDTO[]`, pitch repertoire (pitchers), the season batting or pitching line, and the last 20 game-log rows (`gameLogOffset`/`gameLogLimit` for more).

**Visible ratings only (§5.2, working assumption 2).** Users see only visible ratings, never hidden attributes. The UI never calls `/admin/players/{id}/attributes`. `VisibleRatings` is E1.2's `ratings.Visible` JSON:

```json
{ "batting": 62, "power": 71, "running": 48, "fielding": 55, "stamina": 40, "overall": 60,
  "fieldingByPos": { "SS": 58, "2B": 61 } }
// "catching" appears only for catchers, "pitching" only for pitchers ("omitempty")
```

A zero or absent value means the rating does not apply, so it is **not shown**. A position player has no Pitching bar, and a non-catcher has no Catching bar. Ratings run 1–100 with 50 as league average.

**Team model (revised 2026-11-05, README assumption 4):** a team is exactly 9 players in one fixed batting order (`Team.Lineup`), one at each of P, C, 1B, 2B, 3B, SS, LF, CF and RF. The pitcher (`Team.Pitcher()`) pitches every inning of every game and bats in his lineup slot (no DH). There is no bench, rotation or bullpen, so the page has nothing else to show about the staff.

**Reusable components:**
- `RatingBar` and `PlayerCard` from [E7.5](E7-05-batter-pitcher-cards.md).
- `AbilityList` and `AbilityBadge` from [E9.5](E9-05-abilities-in-player-ui.md). E9.5's hand-off: place `<AbilityList :abilities="player.abilities" />` under the ratings on `/players/:id`, and put `sm` badges in the team lineup table. The `AbilitySummary` type is `{id, name, description, polarity, owner}`.
- Apache ECharts via `vue-echarts` (§3) for the radar chart.

## Scope

- [x] `web/src/views/TeamView.vue` at `/teams/:id`:
  - Header: team-colour band, city and name, abbrev, league and division, record (W-L, division rank), park name. A season picker sets `?season=`.
  - Tabs (`?tab=`): **Lineup**, **Stats**.
  - Lineup: one table of the 9 players in batting order, with slot, position, name (linked to `/players/:id`), bats/throws, Overall, and Batting, Power, Running and Fielding as compact `RatingBar`s, plus `sm` `AbilityBadge`s. Sortable by any rating column; the default sort is batting order.
  - The pitcher: a highlighted card above the table (`PlayerCard` from E7.5) with Pitching, the repertoire and his season pitching line, labelled "Pitches every game". He also appears in his batting-order row.
  - Stats: team season totals (record, RS/RA, team AVG, team ERA) plus a table of the 9 players' season batting lines and the pitcher's pitching line.
- [x] `web/src/views/PlayerView.vue` at `/players/:id`:
  - Bio header: name, nickname, team link, positions, bats/throws.
  - Ratings: a `RatingBar` list of the **applicable** ratings only, using a pure `applicableRatings(visible)` helper. A radar chart (`RatingsRadar.vue`) shows the same values. A "Fielding by position" mini-table lists `fieldingByPos` entries when there are 2 or more.
  - Abilities: `<AbilityList :abilities="player.abilities" size="md" />`.
  - Repertoire (pitchers): pitch kinds, with grades if E12.6 exposes them.
  - Season stats: a batting line (G, PA, AB, H, 2B, 3B, HR, RBI, BB, SO, SB, AVG/OBP/SLG/OPS) and, for the pitcher, a pitching line (G, IP, H, ER, BB, SO, HR, W-L, ERA, WHIP, pitches). The pitcher bats, so he gets both lines.
  - Game log: the last 20 games (date, opponent, result, and the line), each linking to `/games/:id`, with "Load more".
- [x] `web/src/game/ratings.ts`: `applicableRatings(v): {key, label, value}[]` keeps only values above 0 in a fixed display order (Overall, Batting, Power, Running, Fielding, Catching, Pitching). It always drops `stamina`: there is no fatigue (README assumption 4), so the rating has no effect and showing it would mislead.
- [x] Lazy-load ECharts (`defineAsyncComponent`) so the chart loads in its own bundle, outside the main bundle.
- [x] Loading skeletons. A 404 shows a "Team/Player not found" view.

## Out of scope

- Ability components themselves: [E9.5](E9-05-abilities-in-player-ui.md).
- Player-season spray chart. It is not in §14, so it would need a new endpoint. [E12.5](E12-05-spray-chart.md) covers only the in-game chart.
- Hidden-attribute or admin scouting views (working assumption 2).
- Editing lineups (viewers are spectators, working assumption 5).
- Rotations, bullpens, benches and probable starters: not in the game (README assumption 4).

## Technical notes

- **Files:** `web/src/views/{TeamView,PlayerView}.vue`, `web/src/components/team/{LineupTable,TeamPitcherCard}.vue`, `web/src/components/player/{RatingsRadar,SeasonLine,GameLogTable}.vue`, `web/src/game/ratings.ts`, `web/src/api/league.ts` (`getTeam`, `getPlayer`).
- **Radar accessibility:** the chart is `aria-hidden`. The `RatingBar` list gives the same values as text, so the chart is not the only source. It needs at least 3 axes. With fewer applicable ratings, hide the radar.
- **Colours:** use the team colour for the header band, and choose the text colour by luminance (the same helper as E7.1b and E7.2).
- **Hidden-attribute guard:** a test asserts that no request goes to `/admin/` and that no rendered key outside the `VisibleRatings` keys appears.
- **Gotchas:** pitchers bat (no DH), so always show their Batting rating. `fieldingByPos` keys are position codes. Map them to labels such as "SS" or "CF" and do not localize the codes.

## Acceptance criteria

- [x] `/teams/:id` shows the header, the 9-player lineup in batting order with sortable rating columns and ability badges, the pitcher card, and team stats, all matching the mocked `TeamDetail`.
- [x] `/players/:id` for a shortstop shows Overall, Batting, Power, Running and Fielding, and does **not** show Catching, Pitching or Stamina. For a pitcher it shows Pitching and Batting. For a catcher it shows Catching.
- [x] `applicableRatings` unit tests cover absent, zero and present values, and the display order.
- [x] The abilities section renders `AbilityList` with name and description. A player with no abilities shows "No special abilities".
- [x] The game log links to games, and "Load more" fetches the next page.
- [x] ECharts is not in the main bundle (build-output check), and the radar renders after lazy load.
- [x] At 375 px the layout is one column, tables scroll inside their containers, and there is no page-level horizontal scroll. Tabs use the `role="tablist"` pattern and are keyboard-accessible.
- [x] No `/admin/` requests are made, and no hidden attributes are rendered.

## Test plan

- Vitest: `applicableRatings`, view components with mocked team and player DTOs (position player, pitcher who bats, catcher), roster sort, the 404 state, and the no-admin-request spy.
- Playwright with `page.route()` fixtures: navigate Live Board → tile → player link → player page → team link → team page, at mobile and desktop widths.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
