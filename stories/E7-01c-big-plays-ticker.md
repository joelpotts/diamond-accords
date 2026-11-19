# E7.1c — Big plays ticker & tile highlight

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E7.1a, E7.1b, E7.0 |
| **Blocks** | E9.4 |
| **Plan refs** | §7.1 (`importance`), §11.4 (`imp`), §15.1, §15.2, §15.3 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a Live Board viewer, I want big plays from any game to flash on their tile and appear in an "Around the League" ticker so that I never miss a home run or walk-off happening in another game.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below. Built with E7.1d.
- **No E7.0 fixture.** Playwright mocks the Live stream (`e2e/live-board.spec.ts`), with the big play in the reconnect response: a big play delivered in the same response as the snapshot arrives before the tile is drawn, so it wouldn't flash, as intended. The tests check:
  - the ticker text, and the link to the game;
  - the tile's `data-highlight` lighting and then clearing;
  - `animation-name: big-play`, and `none` with `reducedMotion: 'reduce'`.
  - It was also checked visually against `make demo`.
- **Ticker entries** (E7.1a's reducer) now copy `away`/`home` abbreviations and `score` when added, since the ticker outlives the tile.
- **Announcements:** new items are announced through a visually hidden `role="log"` `aria-live="polite"` element that receives only the newest item's text. The visible list is a plain list, so expanding "More" or a reconnect doesn't read everything out. Muting (`a11y.announce`, `src/utils/announce.ts`, a shared `announceEnabled` ref for E7.4) stops announcements and keeps the ticker.
- **Layout:**
  - the strip is a responsive grid, 1 column on phones, 3 from `md`, 5 from `xl`;
  - 5 items show from `md` up (`matchMedia`), 3 below, with "More (n)" for the rest;
  - on phones the "Around the League" heading is a button that folds the section; from `md` it's always open.
- **Highlight:**
  - `useHighlight(trigger, ms)` (`src/composables/useHighlight.ts`) ignores the initial value and `undefined`;
  - GameTile adds an amber ring, background and border, plus `motion-safe:animate-big-play`, a glow defined as `--animate-big-play` in `main.css` that runs 3 times;
  - with reduced motion only the static ring shows;
  - a test checks that it lasts 3 s, that other tiles don't re-render, and that a snapshot doesn't light anything.

**Revised 2026-11-06:** the ticker ships in M2 and shows every play with `imp >= 2` (home runs, lead changes, walk-offs, ...). It no longer waits for ability events: E9.4 (M3) adds the ability chip for `ability_triggered` entries to this ticker. This removes a milestone inversion (an M2 story depending on M3).

§15.3: "**Big plays:** events with `imp >= 2` (home runs, lead changes, walk-offs, ability triggers) briefly highlight their tile and are appended to the 'Around the League' ticker (capped, newest first)."

`importance` (§7.1): 0 = routine pitch … 3 = home run or game end. On the live stream it arrives as `imp` in each summary (§11.4):

```
{"g":"S1-G0457","seq":183,"t":"hit","imp":2,"txt":"Rivera lines one into the left-center gap!","s":{"inn":6,"half":"T",...}}
```

§15.2: "Animations: CSS transitions for runner movement and count lights; subtle highlight for importance ≥ 2 events."

[E7.1a](E7-01a-use-live-stream-and-live-board-store.md) already maintains `store.bigPlays` (newest first, cap 20, de-duplicated by `(g, seq)`, entries `{g, seq, t, imp, txt, inn, half, at}`) and sets `tile.lastImpAt` / `tile.lastBigPlaySeq` on `imp >= 2`. This story is the UI. Build against [E7.0](E7-00-mock-sse-fixture-server.md). The fixture contains a home run, a lead change and a walk-off.

## Scope

- [x] `web/src/components/live/BigPlaysTicker.vue`: on desktop, a horizontal strip above the grid (or a column in the side area). On mobile, a collapsible "Around the League" section above the grid. Each item shows the team abbrevs of that game with score, the inning label, and `txt`. Items with `imp === 3` get a stronger style. Each item links to `/games/:id`.
- [x] Shows at most N visible items (desktop 5, mobile 3), with a "More" expander for the rest of the capped list.
- [x] Tile highlight in `GameTile` ([E7.1b](E7-01b-live-board-page.md)): when `lastBigPlaySeq` changes, apply a highlight class for 3 s (ring/glow in a theme color, background fade) via a CSS transition. A newer big play during the highlight restarts it.
- [x] `prefers-reduced-motion: reduce`: no pulsing. Show a static border for the same duration instead.
- [x] Accessibility: the ticker list has `role="log"` and `aria-live="polite"` and announces only newly added items (not the whole list on snapshot). A "Mute announcements" toggle is shared with the feed's announce preference (key `a11y.announce`, stored in `localStorage` with try/catch). (through a separate hidden `role="log"` region that gets only the newest item; see the note)
- [x] Empty state: hide the ticker when `bigPlays` is empty.

## Out of scope

- Deciding what counts as a lead change or walk-off: the engine and projection set `imp` ([E2.5](E2-05-event-emission-and-envelope.md), [E5.2](E5-02-summary-projection.md)). The client only uses `imp >= 2`.
- Single-game feed importance styling: [E7.4](E7-04-play-by-play-feed.md).

## Technical notes

- **Files:** `web/src/components/live/BigPlaysTicker.vue`, highlight logic in `GameTile.vue` (a composable `useHighlight(trigger: Ref<unknown>, ms = 3000)` in `web/src/composables/useHighlight.ts` so E7.4 can reuse it).
- **Timer hygiene:** clear the highlight timeout on unmount. Use `vi.useFakeTimers()` in tests.
- **Snapshot:** the reducer does not add snapshot lines to `bigPlays`, so a reconnect does not flash every tile. Do not trigger highlights from snapshot-applied state either (compare `lastBigPlaySeq` changes only, and ignore the initial value).
- **Score in ticker items:** use the score from the tile at the time of the play. Store a copy on the ticker entry when it is added (E7.1a can include `score` in the entry, so add it there if missing).
- **Performance:** highlighting must not re-render other tiles. The class binding lives inside the tile.

## Acceptance criteria

- [x] A `play` with `imp >= 2` appears at the top of the ticker within one render frame. `imp <= 1` never appears.
- [x] The ticker is capped (20 in store, 5 or 3 visible), newest first, with no duplicates after a reconnect snapshot.
- [x] The tile of the big-play game gets the highlight class for about 3 s (fake timers). Other tiles do not re-render (render spy).
- [x] With reduced motion emulated, no animation runs and a static highlight appears instead.
- [x] A screen reader announces new ticker items politely. Muting stops announcements without hiding the ticker.
- [x] Clicking a ticker item navigates to that game.

## Test plan

- Vitest: `BigPlaysTicker` renders from store state, cap and ordering, link targets. `useHighlight` timing with fake timers. Highlight not triggered on initial mount or snapshot.
- Playwright against E7.0 at 10×: wait for the fixture's home run, assert a ticker item and a highlighted tile. Run with `reducedMotion: 'reduce'` and assert no `animation-name` on the tile.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
