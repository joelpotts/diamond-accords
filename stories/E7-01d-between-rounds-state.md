# E7.1d — Between-rounds state

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E7.1a, E7.1b, E5.3, E7.0 |
| **Blocks** | — |
| **Plan refs** | §11.3 (`slot`, `game_end`), §13.1, §13.3, §15.1, §15.3 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a Live Board viewer arriving between game-days, I want to see the finals of the last round and a countdown to the next one so that the board is never empty and I know when play resumes.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below. Built with E7.1c.
- **Exhibition finals age out.** The removal rule below only fires when a new round starts. Exhibitions have no rounds, and other games are usually live, so `make demo` filled the board with Final tiles. A Final tile with no `scheduledAt` (an ad-hoc game) is removed `AD_HOC_FINAL_TTL_MS` (2 min) after the board learned it was final:
  - `expireFinals` in the reducer; `useLiveStream` runs it every 5 s;
  - `finalAt` is set on `game_end`, or on first sight in a snapshot, and kept across reconnects;
  - the hub drops those tiles on the same schedule (`Hub.Sweep`, with the game's topic after its 2-minute grace), so a reconnect doesn't bring them back.
  - Scheduled games' finals stay until the next round, as specified.
- **Slot shape:**
  - the Go `SlotInfo` gained `gameDay` (omitted when 0) and each `SlotMatchup` an optional `scheduledAt`, matching the proposal;
  - matchup teams are `TeamInfo` objects, not abbreviation strings;
  - the countdown says "Next games start in…" when there's no `gameDay`;
  - when a game of the slot starts, `nextSlot` is cleared.
- **Countdown component:** its prop is `next`, because `slot` clashes with Vue's deprecated slot attribute. It shows `m:ss`, or `h:mm:ss` from an hour.
- **One clock:** `useNow()` (`src/composables/useNow.ts`) runs one shared 1 s interval while anything uses it. A test confirms the tiles don't re-render as it ticks, and a mutation check confirms that test can fail.
- **Page states:**
  - `phase` is a store getter, from `boardPhase()` in the reducer;
  - the sort control shows only while games are live;
  - between rounds the page shows the countdown (when a slot is known), the ticker, "Final scores" and the finals;
  - a slot with no finals shows only the countdown;
  - Final tiles show "Box score / Replay →"; the whole tile is the link.
- **Finals from the snapshot:** the snapshot does include `status: "final"` entries (E5.1's hub keeps them until a slot clears them, or for ad-hoc games until the sweep), so finals survive a reconnect.

Season pacing (§13.1): one game-day per hour, with about 15 concurrent games each taking ~10–15 min live, so there are roughly 45 minutes between rounds with no live games. §13.3: when a game-day finishes, the hub emits a `slot` message announcing the next round.

§15.3 **Lifecycle:** "`game_start` adds a tile; `game_end` turns it into a 'Final' tile that stays until the next round starts. Between rounds, show the finals plus a countdown (`slot` message) to the next game-day."

§11.3 messages used:
- `game_end`: final state. The Live Board marks the tile "Final".
- `slot`: next game-day slot info (start time, matchups) for the countdown between rounds.
- `snapshot`: includes upcoming slot info.

Proposed `slot` data (documented by [E7.0](E7-00-mock-sse-fixture-server.md), implemented for real in [E5.3](E5-03-live-stream-endpoint.md) and emitted by the scheduler [E11.4](E11-04-scheduler-service.md)):

```json
{"gameDay":2,"startsAt":"2026-04-01T19:00:00Z","games":[{"g":"S1-G0016","away":"BCN","home":"NYH","scheduledAt":"2026-04-01T19:02:00Z"}]}
```

The store ([E7.1a](E7-01a-use-live-stream-and-live-board-store.md)) holds `nextSlot` and tile `status`. In M2 there is no season (exhibitions only), so `slot` may never arrive. The UI must handle that.

## Scope

- [x] Derived store getter `phase`: `'live'` (at least one tile `live`), `'between_rounds'` (no live tiles, and either finals present or `nextSlot` set), or `'idle'` (nothing at all).
- [x] Removal rule: when a `game_start` arrives for a game whose id is in `nextSlot.games` (or any `game_start` once `phase === 'between_rounds'`), remove all `final` tiles from the previous round, then add the new tile. Implement it in the E7.1a reducer and cover it with reducer tests.
- [x] `web/src/components/live/NextSlotCountdown.vue`: "Game-day 2 starts in 12:34", computed from `nextSlot.startsAt` vs `Date.now()` and ticking every second. At or below zero it shows "Starting soon…". Lists upcoming matchups ("BCN @ NYH 19:02") in the viewer's local time (`Intl.DateTimeFormat`).
- [x] Between-rounds banner in `LiveBoardView`: a heading "Final scores" above the grid of final tiles, with `NextSlotCountdown` prominent at the top. If there is no `nextSlot`, show only "Final scores" and no countdown.
- [x] Idle state is the E7.1b empty state, plus the countdown if `nextSlot` exists.
- [x] Final tile link: "Box score / Replay" goes to `/games/:id` (the Live Game page shows final state and links to replay).

## Out of scope

- Generating `slot` messages and game-day scheduling: [E11.4](E11-04-scheduler-service.md).
- Standings recap and leaders between rounds: [E12.2](E12-02-live-board-side-panel.md).

## Technical notes

- **Files:** `web/src/components/live/NextSlotCountdown.vue`, getter and reducer changes in `web/src/stores/liveBoard*.ts`, banner in `LiveBoardView.vue`.
- **Clock:** use one shared `useNow(1000)` composable (or `@vueuse/core` `useNow`) so only the countdown re-renders each second, never the tiles.
- **Clock skew:** the countdown uses the client clock. That is acceptable for v1, so do not try to correct it.
- **Reconnect between rounds:** finals survive a reconnect only if the snapshot includes them. E7.0 proposes snapshot entries with `status: "final"` for the current round. Confirm with E5.3, because the plan's snapshot text says "all active games" only.
- **Countdown accessibility:** do not put the ticking value in a live region (it would announce every second). Use `<time datetime="…">` and give the region an `aria-label` with the absolute start time.

## Acceptance criteria

- [x] After the last `game_end` of a round, all tiles show "Final" and the banner "Final scores" appears. If a `slot` arrived, the countdown shows the correct remaining time (fake timers).
- [x] The first `game_start` of the next round removes the previous finals and shows the new live tile.
- [x] With no `slot` (exhibition-only M2), finals remain and no countdown is shown. When finals are empty the idle empty state appears.
- [x] Countdown reaching zero shows "Starting soon…" and does not go negative.
- [x] Only `NextSlotCountdown` re-renders on each tick (render spy on a tile).
- [x] Mobile 375 px: the countdown sits above the finals grid in a single column.

## Test plan

- Vitest: reducer sequences (round 1 plays, then all `game_end`, then `slot`, then a round-2 `game_start`), `phase` getter, countdown formatting with `vi.setSystemTime`.
- Playwright against E7.0 `three-games.ndjson` at 10×: wait for all finals, assert the banner and countdown text, and with `--loop` assert the finals clear when the next round starts.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
