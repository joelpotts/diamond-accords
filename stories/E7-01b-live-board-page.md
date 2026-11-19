# E7.1b — Live Board page

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E7.1a, E7.2, E7.10, E7.0, E5.3 |
| **Blocks** | E7.1c, E7.1d, E12.2 |
| **Plan refs** | §11.4, §13.2, §15.1, §15.2, §15.3, §17, §19.2 (E7.1b), §19.1 (M2) |
| **Area** | frontend |
| **Status** | Done |

## User story

As a spectator, I want to see every active game on one page, each tile updating live, so that I can follow the whole league at a glance and click into any game.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **No E7.0 mock or `fifteen-games.ndjson`.** Two substitutes:
  - Playwright (`e2e/live-board.spec.ts`) mocks the Live stream with `page.route`. Each request gets a canned response that ends at once, so `EventSource` reconnects after its `retry: 3000`. That covers the reconnect without `/__mock/disconnect`: the test records every status shown and checks Live → Reconnecting… → Live, with the second snapshot rebuilding the board.
  - Manually, against `make demo-server` with 6 games: the Go server was killed under an open board, which kept its tiles and showed "Reconnecting…". After a restart it went back to "Live" and rebuilt from the new snapshot.
  - No Chrome performance profile was taken.
- **E7.2's `CountIndicator`** isn't otherwise built, so `web/src/components/game/CountIndicator.vue` was built here to E7.2's spec: primitive props `balls`, `strikes`, `outs`, `size`; 3/2/2 lights; clamped; CSS transitions; `role="img"` with a text label. E7.2 adds the scorebug around it.
- **Other new pieces:**
  - `components/common/TeamChip.vue`: the abbreviation on the team colour, with black or white text by WCAG luminance (`utils/color.ts`). Near-white colours get an outline, since one team's primary colour is white.
  - `components/live/tileSort.ts`: the close-games ordering and the remembered choice.
- **The tile's content is a `RouterLink`'s slot.** Vue tracks slot content against the `RouterLink`, so a play updates that tile's `RouterLink` and children, and `GameTile` itself doesn't re-render. The re-render test counts updates by the tile they're inside, and fails if the board reads any tile's fields (checked by mutation).
- **Close games first:**
  - live games before finals; then the smallest run differential; then the later inning; ties keep schedule order;
  - re-sorted every 10 s, and when games come, go or end (it watches statuses only, never scores);
  - stored in `localStorage` as `baseball-sim.liveBoard.sort`;
  - the control is a `<select>` labelled "Sort".
- **Missing team info:** a tile without teams shows "AWAY"/"HOME" placeholders.
- **Narration:** only the first line of each narration is shown, up to the latest 2.
- **Page states:** a loading state ("Connecting to the live feed…") shows until the first snapshot. `ConnectionStatus` shows nothing when no page uses the stream.
- **Playwright** now reads `data-test` attributes for `getByTestId` (`testIdAttribute` in `playwright.config.ts`).
- **Noticed, not fixed here:**
  - In `make demo`, finished exhibitions stay as Final tiles until a slot clears them, and exhibitions never get one, so the board fills with finals over time. The removal rules are E7.1d's.
  - The narration for the pitch that ends a plate appearance shows the count after it ("…misses, 4-0", "…3-3"). That's narration content (E4).

Route `/` is the **Live Board** (§15.1): "All active games on one page, fed by the single Live stream. A responsive grid of game tiles plus an 'Around the League' ticker of big plays; between rounds shows finals and a countdown to the next slot; side panel with standings snippet and leaders. Click a tile → Live Game."

**§15.3, the details this story implements:**
- **Tile contents:** team abbreviations/colors, score, inning + half arrow, balls/strikes/outs lights, mini base diamond, current batter and pitcher (with pitch count), latest 1–2 narration lines.
- **Rendering:** each `GameTile` is its own component reading only its own entry from the store, so an event re-renders only that tile. Avoid deep watchers over the whole map.
- **Ordering & layout:** tiles sorted by scheduled start (stable, so tiles don't jump around). Responsive grid: 1 column on mobile, 3–5 on desktop. Optional "close games first" sort toggle.
- **Connection status:** a small indicator showing "Live" or "Reconnecting…". On reconnect the snapshot rebuilds the board without a page refresh.
- **Starts are not staggered** (revised 2026-11-19): the season's games of a game-day all start together on the hour, so tiles begin in lockstep. The page must handle 10 tiles starting at once.

Data comes from `useLiveBoardStore` / `useLiveStream` ([E7.1a](E7-01a-use-live-stream-and-live-board-store.md)). Each tile reads a §11.4 summary state `s = {inn, half:'T'|'B', b, st, o, bases:[1,0,0], score:[away,home], bat, pit, pc}` plus team meta and `lines`. The B-S-O lights reuse `CountIndicator` from [E7.2](E7-02-scorebug.md) at a compact size.

M2 milestone outcome (§19.1): "Admin starts several exhibition games; the Live Board shows all of them updating on one page." Build against the mock [E7.0](E7-00-mock-sse-fixture-server.md) (`fifteen-games.ndjson`).

## Scope

- [x] `web/src/views/LiveBoardView.vue`: calls `useLiveStream()` once. Layout has a main grid area plus slots for the ticker ([E7.1c](E7-01c-big-plays-ticker.md)), the between-rounds banner ([E7.1d](E7-01d-between-rounds-state.md)) and the side panel ([E12.2](E12-02-live-board-side-panel.md)).
- [x] `web/src/components/live/LiveBoard.vue`: CSS grid `grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5`, iterating `store.order` with `:key="gameId"`. Renders `<GameTile :game-id="id" />` (it passes the id, not the entry object).
- [x] `web/src/components/live/GameTile.vue`: reads `useTile(gameId)`. Shows away/home rows (abbrev, team-color chip, score, with a bold leader), inning label with up/down half arrow (CSS/SVG triangle) or "Final", `CountIndicator size="sm"`, `MiniDiamond`, batter `bat` and pitcher `pit` with `pc` ("P: 78"), and the latest 1–2 `lines` truncated to 2 lines each. The whole tile is a `RouterLink` to `/games/:id` with an accessible name ("BCN 3, POR 2, top 6th. Open game").
- [x] `web/src/components/live/MiniDiamond.vue`: small SVG with 3 bases filled or empty from `bases: [0|1,0|1,0|1]`. Uses `role="img"` with an `aria-label` ("Runner on first"). No animation required (full animations are [E7.3](E7-03-base-diamond-svg.md)).
- [x] `web/src/components/common/ConnectionStatus.vue`: dot plus text "Live" / "Connecting…" / "Reconnecting…" driven by `store.connection`. Rendered in the AppLayout header slot ([E7.10](E7-10-app-shell-and-api-client.md)). Status text is in an `aria-live="polite"` region.
- [x] Sort toggle "Schedule order / Close games first" (close = smallest run differential, late innings first). Its value is remembered in `localStorage` (try/catch). Default is schedule order.
- [x] Empty state: "No games live right now", with a link to `/admin` (exhibition launcher) and `/schedule`.
- [x] Final tiles: greyed header, "Final" (or "F/10" for extra innings), no count lights.

## Out of scope

- Big-plays ticker and tile highlight: [E7.1c](E7-01c-big-plays-ticker.md).
- Between-rounds finals and countdown: [E7.1d](E7-01d-between-rounds-state.md).
- Standings and leaders side panel: [E12.2](E12-02-live-board-side-panel.md).
- Full single-game view: [E7.9](E7-09-live-game-page.md).

## Technical notes

- **Files:** `web/src/views/LiveBoardView.vue`, `web/src/components/live/{LiveBoard,GameTile,MiniDiamond}.vue`, `web/src/components/common/ConnectionStatus.vue`.
- **Per-tile re-render:** `GameTile` takes `gameId: string` and gets its entry via `computed(() => store.tiles.get(props.gameId))`. Do not pass `tile` objects through `v-for` props from a computed array that is rebuilt on every play. Wrap `GameTile` content so that heavy children (`MiniDiamond`, `CountIndicator`) get primitive props and re-render only when those change.
- **Sorting:** "close games first" re-sorts `order` at most every 10 s or on `game_end`, not on every play, so tiles don't jump constantly.
- **Team colors:** use `colors[0]` as the chip background. Pick the text color by contrast (simple luminance check) so the abbreviation stays readable.
- **Inning label:** `inningLabel(inn, half)` from `utils/format.ts` ("Top 6th"). The visual arrow is `aria-hidden`, and the text label is visually hidden but available to screen readers.
- **Gotchas:** narration may contain a second color line separated by `\n`. Show only the first line on tiles.

## Acceptance criteria

- [ ] With `fifteen-games.ndjson` at 1× and 10×, all 15 tiles render and update. A Chrome performance profile at 10× shows no long task above 50 ms caused by tile updates (attach a screenshot to the PR). *Not done: E7.0 was cancelled and no performance profile was taken. Checked with up to 19 tiles on `make demo`.*
- [x] **Only the changed tile re-renders:** a Vitest test mounts `LiveBoard` with 5 tiles, applies a `play` for game C, and asserts (via an `onUpdated` counter or render spy) that only tile C updated.
- [x] Tiles stay in scheduled-start order as plays arrive (order unchanged after 100 interleaved plays).
- [x] Layout: 1 column at 375 px, 3 or more columns at 1280 px, 5 columns at 1920 px. No horizontal page scroll at 360 px.
- [x] The tile shows abbrevs, score, inning and half, B-S-O, bases, batter, pitcher with pitch count, and the last 1–2 lines, all matching the latest summary.
- [x] Clicking or pressing Enter on a tile navigates to `/games/:id`.
- [x] Killing the connection (`/__mock/disconnect`) shows "Reconnecting…". After recovery the board is rebuilt from the snapshot with no page refresh, and the status returns to "Live". (verified with a Playwright stream mock and by restarting the real server; E7.0 was cancelled)
- [x] Accessibility: tiles are reachable by keyboard with visible focus, each tile has a descriptive accessible name, and the connection status is announced politely.

## Test plan

- Vitest + Vue Test Utils: `GameTile` rendering from a fixture `TileState` (live and final), `MiniDiamond` aria labels, the per-tile re-render test, sort toggle.
- Playwright against E7.0 (`npm run test:e2e`): open `/`, assert at least 3 tiles show changing scores or counts within 10 s at 10×, call `/__mock/disconnect`, assert "Reconnecting…" then "Live", and assert the tiles are still present.
- Responsive Playwright screenshots at 375, 1280 and 1920 px.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
