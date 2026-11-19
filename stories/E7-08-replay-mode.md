# E7.8 — Replay mode

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E7.1, E7.9, E6.5, E6.7, E7.4 |
| **Blocks** | — |
| **Plan refs** | §2 (D3), §7.1, §10.2, §14, §15.1, §15.2 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a fan who missed a game, I want to replay it with play/pause, speed control and inning scrubbing so that I can relive it at my own pace.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **Loader:** `loadEvents(gameId)` (`web/src/replay/loadEvents.ts`) pages `?after=&limit=500` until `hasMore` is false. It exposes `events`, `done`, `error` and `status`; there's no `total`, because E6.5 doesn't return one. The progress shows `n / loaded` with "…" while loading.
- **Pacer** (`createPacer`) as specified, plus:
  - `step(±1)`, `stepHalf(±1)`, `halves()` (the half-innings in the log) and `notify()`: when it reaches the end of what's loaded, it waits for more.
  - It takes `apply` and `seek` callbacks instead of touching the store.
  - Pausing keeps the rest of the current wait; a speed change rescales it.
- **Store:** no new store API was needed. `seek` uses `applySnapshot` (events up to the position, at most 1000; status `final` only at `game_end`), and playback uses `applyEvent`. The replay page creates its own store (mode `replay`) and disposes it on leaving.
- **`GameDetail` in replay:**
  - the line score is `seedFromEvents` over the events played so far, not REST;
  - plays aren't announced at 5× and above (the viewer's toggle still applies at 1× and 2×);
  - the box score is labelled "Final box score: the whole game, not the replay position" (the recommended option).
- **Cards in replay** show today's lines as of the replay position, tallied from the events (E7.5).
- **No animations** (2026-11-10), so no `animate` flag.
- **Controls:**
  - play/pause (`aria-pressed`);
  - the speed group (`aria-pressed` on each);
  - a "Jump to" select (Start, every half-inning in the log, End);
  - a range slider as the seekable progress bar;
  - "Back to live" / "Caught up. Go live" for a game still in progress;
  - a "Keyboard shortcuts" disclosure.
- **URL:** `?seq=&speed=` is updated on pause, seek and speed changes, and every 5 s while playing. A link opens paused there.
- **Keyboard:** shortcuts are ignored in inputs, selects and textareas; on a focused button, Space is the button's own.
- **Switching games:** the app's `RouterView` now keys pages by route name and id, so moving to another game's replay remounts the page (query changes don't).
- **Tests:** the pacer on fake timers, the loader, the controls, and the replay page over the recorded game (`?raw` import), plus Playwright (`e2e/replay.spec.ts`) with mocked REST built from the recording. Also checked against a running server with a finished fast exhibition.
- **Tooling:** `tsconfig.vitest.json` now has `lib: ES2023 + DOM`, so tests can use `Array.prototype.at`.

**Revised 2026-11-10:** E7.0 was cancelled. For tests, use the recorded game in `web/src/test/fixtures/` (587 events, with the server's box score), and Playwright `page.route()` mocks of `/games/{id}/events` built from it, as `e2e/game-page.spec.ts` does for the stream. `GameDetail` (E7.9) already takes a game store, for replay to feed.

§15.1, route `/games/:id/replay`, **Replay**: "Same component in replay mode: load events via REST, play/pause, speed 1×/2×/5×/10×, scrub by inning." §15.2: "`useGameStore` (Pinia) per game; **the same store powers live and replay** (replay feeds stored events through a client-side pacer)."

D3 (§2): event sourcing, so the game log is an ordered list of envelopes, each carrying the state **after** the event (§7.1: "late joiners and replays never need to recompute"). Jumping to any point means taking that envelope's `state`. Nothing has to be folded.

**REST (§14):** `GET /api/v1/games/{id}/events?after=&limit=` is a paginated event log, cursor-based on `seq` ([E6.5](E6-05-event-log-pagination.md), mocked by [E7.0](E7-00-mock-sse-fixture-server.md)). `GET /api/v1/games/{id}` gives metadata. A game has ~450–700 events (§12.2, §13.1).

**Pacing:** each envelope has `displayMs` set by the runner (§10.2 defaults: pitch 1000 ms; ball in play → result 1500 ms, +1000 ms for importance ≥ 2; home run and game end 3000 ms; inning end and pitching change 2500 ms). The client pacer waits `displayMs / speed` after applying each event. That is the same cadence the live viewers saw.

Layout is reused from `GameDetail` ([E7.9](E7-09-live-game-page.md)) with `mode="replay"`.

## Scope

- [x] `web/src/replay/loadEvents.ts`: fetch all events by paging `after=<lastSeq>&limit=500` until exhausted. The first page renders quickly and later pages prefetch in the background. Expose `loaded`, `total` (if E6.5 returns it) and `error`.
- [x] `web/src/replay/pacer.ts`: framework-free `createPacer({ events, apply, clock })` with `play()`, `pause()`, `setSpeed(1|2|5|10)`, `seekToSeq(seq)` and `seekToInning(inning, half)`, plus a `state` of `'idle'|'playing'|'paused'|'ended'` and `cursor`. Uses an injectable clock (`setTimeout`/`clearTimeout`) so tests run with fake timers. Changing speed mid-wait reschedules the remaining wait proportionally.
- [x] Store integration: add `mode: 'replay'` support to `useGameStore` ([E7.1](E7-01-sse-wrapper-and-use-game-stream.md)). `seekToSeq(n)` resets the store, applies `state` from envelope n, and populates `events` with envelopes 1…n (or the last 1000) via `applySnapshot` so the feed, line score and cards are consistent. Normal playback calls `applyEvent`.
- [x] `web/src/components/replay/ReplayControls.vue`: play/pause button, speed segmented control (1×, 2×, 5×, 10×), an inning scrubber (buttons or a select for Top/Bottom of each inning present in the log, plus Start / End), a progress bar showing seq position (seekable by click), and "Back to live" when the game is still in progress.
- [x] `web/src/views/ReplayView.vue` at `/games/:id/replay`: loads metadata and events and renders `GameDetail` with `mode="replay"` plus `ReplayControls`. URL state `?seq=&speed=` makes positions shareable, restoring on load paused at that seq.
- [x] Keyboard: Space toggles play/pause, Left/Right go to the previous/next event, Shift+Left/Right go to the previous/next half-inning. Shortcuts are disabled while focus is in a form field.
- [x] Feed announcements stay off by default in replay at 5×/10× (too fast to be useful). The user toggle still applies.
- [x] Replay of an in-progress game plays up to the latest stored seq, then shows "Caught up" with a "Go live" link to `/games/:id`.

## Out of scope

- Server-side pagination: [E6.5](E6-05-event-log-pagination.md).
- Re-narration with newer templates (§9.1 "re-narration is possible later"), which is not in v1.
- Spray chart in replay: comes automatically once [E12.5](E12-05-spray-chart.md) fills the `GameDetail` slot.

## Technical notes

- **Files:** `web/src/replay/{loadEvents,pacer}.ts`, `web/src/components/replay/ReplayControls.vue`, `web/src/views/ReplayView.vue`, store extension in `web/src/stores/game.ts`.
- **Seek cost:** `seekToInning` binary-searches the index of the first envelope with `simTime.inning/half` matching (or the `inning_start` event). Keep an `inningIndex: Map<'6T', idx>` built once after loading.
- **Line score on seek:** call `seedFromEvents(events[0..n])` from [E7.6](E7-06-line-score-box-score.md) rather than API data, which reflects the final state.
- **Box score in replay:** the API box score shows final numbers. Label it "Final box score" in replay, or hide the tab until `ended`. Pick one and document it (recommended: label it).
- **Animations:** at 10× a pitch shows for 100 ms, so pass `animate=false` to `BaseDiamond` when `speed >= 5` and disable feed enter transitions.
- **Gotchas:** dispose timers on unmount. Never let two pacers run for the same store (route change or hot reload).

## Acceptance criteria

- [x] Loading a 600-event fixture game shows the first state within 1 s on a local mock and starts paused at seq 1 (or at `?seq=`).
- [x] At 1×, the time between applied events equals `displayMs` (±50 ms with fake timers exact). At 10× it equals `displayMs/10`. Changing speed mid-wait takes effect without skipping or duplicating events.
- [x] Pause stops application immediately. Play resumes from the same cursor.
- [x] "Top 6th" scrub jumps the scorebug, diamond, feed and line score to the state at the start of the top of the 6th, matching the envelope `state` at that seq.
- [x] At the end, the state is `ended` and the UI shows the final score equal to `GET /games/{id}` final state.
- [x] `?seq=300&speed=5` restores position and speed on reload.
- [x] Keyboard shortcuts work and are documented in a tooltip/help popover. Controls have accessible names and the speed control exposes its pressed state.
- [x] Controls and layout work at 375 px (controls wrap, no horizontal page scroll).

## Test plan

- Vitest: `pacer.ts` with fake timers (timing, speed change, pause/resume, seek, end), `loadEvents` paging with mocked fetch, store replay mode (seek consistency), `ReplayControls` interactions.
- Playwright against E7.0 (REST `/games/{id}/events` stub): open replay, play at 10×, scrub to an inning, assert the scorebug matches the fixture state at that seq.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
