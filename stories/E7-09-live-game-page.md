# E7.9 — Live Game page composition *(added)*

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E7.1, E7.2, E7.4, E7.5, E7.6, E7.10, E7.0, E5.4, E6.7 |
| **Blocks** | E7.8, E12.5 |
| **Plan refs** | §11.2, §11.5, §15.1, §15.2, §17, §19.1 (M2) |
| **Area** | frontend |
| **Status** | Done |

## User story

As a viewer, I want a single-game page that brings the scorebug, diamond, player cards, play-by-play and line/box score together, live, so that I can follow one game in full detail.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below. E7.4, E7.5 and E7.6 were built first, the same day.
- **Base diamond:** E7.3 was cancelled (no animations). The page shows the Live Board's `MiniDiamond` at a larger size (`size="lg"`), with the runners' names as text ("1B Rivera · 3B Soto"). There is no scored-runner wiring, `useScoredRunners` or `animate` flag.
- **Spray chart:** the `spray` slot exists but renders nothing; no placeholder card.
- **Connection status:** `ConnectionStatus` gained a `status` prop. The page shows its own stream's status next to the heading; the header's indicator stays the Live Board's (hidden here, since that stream is closed). The page never calls `useLiveStream`.
- **Not found and failed games:**
  - a 404 from `GET /games/{id}` shows "Game not found", and no stream is opened (the id passed to `useGameStream` is empty);
  - failed games show their `failureReason`, aborted ones "This game was stopped early", and both use the final layout.
- **Final games:** "Final" in the scorebug, the box score tab by default, a "Watch replay" link, and no bases or cards.
- **Title:** "AWY 3 – HOM 2 · Top 6th" (or "Bot", or "Final").
- **No E7.0 mock.** The Playwright tests (`e2e/game-page.spec.ts`) replay the recorded game through mocked REST and stream responses. Each stream request gets the next chunk, overlapping the last by 5 events, then ends, so the browser reconnects. The tests check:
  - the feed stays unique and contiguous across reconnects;
  - the tabs and `?tab=`;
  - a final game, and an unknown id;
  - 1 column at 375 px and 3 at 1280 px, with no sideways scroll;
  - no stream reconnect after leaving the page.
  - The page was also checked against a running server with a live demo game.
- **Gap recovery** is covered by E7.1's tests: a gap reopens the stream with `?lastEventId=`. The page itself only consumes the store.

§15.1, route `/games/:id`, **Live Game**: "Scorebug (teams, score, inning arrow, B-S-O lights), **base diamond SVG** with runners, current batter card (today's line, season AVG/HR, visible ratings), current pitcher card (pitch count, ERA), **play-by-play feed** (newest first, importance-based styling, inning separators), line score, toggle to box score, spray chart of balls in play."

§15.2: `useGameStream(gameId)` opens `/api/v1/stream/games/{id}` (dedupe by `seq`, gap → reopen for `Last-Event-ID` resume). `useGameStore` (Pinia) per game, and **the same store powers live and replay**. This page composes components that already exist:

| Component | Story | Data |
|---|---|---|
| `Scorebug` + `CountIndicator` | [E7.2](E7-02-scorebug.md) | `store.state` via `fromEnvelopeState`, plus team meta |
| `MiniDiamond` (E7.3 cancelled 2026-11-10: no animations) | [E7.1b](E7-01b-live-board-page.md) | `store.state.bases` (occupied or not) |
| `PlayerCard` ×2 | [E7.5](E7-05-batter-pitcher-cards.md) | `state.batterId` / `pitcherId`, game roster, tally |
| `PlayByPlayFeed` | [E7.4](E7-04-play-by-play-feed.md) | `store.events` |
| `LineScore` / `BoxScore` | [E7.6](E7-06-line-score-box-score.md) | `useLineScore`, `qk.boxscore` |
| `SprayChart` | [E12.5](E12-05-spray-chart.md) | slot only in this story |

Stream and store: [E7.1](E7-01-sse-wrapper-and-use-game-stream.md). Game metadata: `GET /api/v1/games/{id}` ([E6.7](E6-07-game-read-endpoints.md), mocked by [E7.0](E7-00-mock-sse-fixture-server.md)).

To let replay ([E7.8](E7-08-replay-mode.md)) reuse the layout, the composition lives in a `GameDetail` component that takes a store. The route view only wires the live stream.

## Scope

- [x] `web/src/components/game/GameDetail.vue`: props `store` (a game store instance), `mode: 'live'|'replay'`. Lays out every component in the table, with a `LineScore | Box score` segmented toggle (synced to the `?tab=box` query param), and a named slot `spray` (empty placeholder card until E12.5).
- [x] `web/src/views/LiveGameView.vue` at `/games/:id`: calls `useGameStream(route.params.id)`, fetches `qk.game(id)` for team meta and roster, renders `ConnectionStatus` (`web/src/components/common/ConnectionStatus.vue`, specified in [E7.1b](E7-01b-live-board-page.md). If this story lands first, create it here with the same prop `status: SseStatus`) bound to the stream status, and renders `GameDetail`. Re-subscribes when the route id changes.
- [x] States: loading skeleton. 404 from metadata or stream shows "Game not found" with a link to `/`. `scheduled` shows a pregame view (scorebug "Pregame", scheduled time, lineups if available). `final` shows "Final", line score defaulting to the box score tab, and a "Watch replay" link to `/games/:id/replay`.
- [ ] ~~Wiring details: track `run_scored` runner ids since the previous diamond update and pass them to `BaseDiamond`. Pass `animate=false` on snapshot application.~~ Dropped: E7.3 cancelled, no animations.
- [x] Layout (Tailwind): mobile is one column ordered scorebug, diamond + count, batter/pitcher cards, feed, line/box score, spray. At `lg` and up it is a 3-column grid: left (diamond + cards), centre (feed), right (line score / box score / spray), with the scorebug spanning the top. The scorebug is sticky at the top on mobile.
- [x] Document title updates to "BCN 3 – POR 2 · Top 6th" (helps tab switching).
- [x] Leaving the page closes the stream and disposes the store.

## Out of scope

- Replay controls and the client pacer: [E7.8](E7-08-replay-mode.md).
- Spray chart implementation: [E12.5](E12-05-spray-chart.md).
- Paging in older history beyond the snapshot's 50 events (follow-up within [E7.4](E7-04-play-by-play-feed.md) / [E6.5](E6-05-event-log-pagination.md) if needed).

## Technical notes

- **Files:** `web/src/views/LiveGameView.vue`, `web/src/components/game/GameDetail.vue`, `web/src/composables/useScoredRunners.ts`.
- **Re-render scope:** `GameDetail` passes primitive or narrow props (e.g. `state.bases`, not the whole store) so a pitch only re-renders the scorebug, count and feed, not the box score.
- **Two data paths:** live state comes from SSE, and metadata and box score come from TanStack Query. Never derive team names from SSE events.
- **Gotchas:** the route param changes without unmount when navigating game to game (Vue Router reuses the component), so watch `route.params.id`. Do not open a second SSE connection for the Live Board from this page. `useLiveStream` must not be called here (one connection budget per tab, §11.1).

## Acceptance criteria

- [ ] Against E7.0 at 10×, opening `/games/<id>` shows the count, score, diamond, cards and feed updating live (Playwright: count text changes within 5 s).
- [x] Kill and restore the connection (`/__mock/disconnect`): status shows "Reconnecting…", then "Live". The feed has no duplicated or missing seqs (assert contiguous `data-seq` attributes).
- [ ] Force a gap (`/__mock/skip`): the page recovers to contiguous seqs without reload.
- [x] The Line score / Box score toggle works and is reflected in `?tab=`. The box score tab is keyboard-accessible (`role="tablist"` pattern).
- [x] A final game shows "Final" and a working replay link. An unknown id shows "Game not found".
- [x] Layout: one column at 375 px with no horizontal page scroll, three columns at 1280 px.
- [x] Navigating away closes the `EventSource` (no open stream connections in DevTools / Playwright request tracking).
- [x] The feed's polite live region announces new plays and the toggle works (smoke check via E7.4 behaviour).

## Test plan

- Vitest: `GameDetail` renders with a pre-filled store (live, pregame, final). `LiveGameView` wiring with mocked `useGameStream` and query. Route id change re-subscribes.
- Playwright against E7.0 (`three-games.ndjson`, 10×): live update, reconnect, gap recovery, tab toggle, final state, mobile and desktop screenshots.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
