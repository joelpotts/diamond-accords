# E7.4 — Play-by-play feed

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E7.10 |
| **Blocks** | E7.8, E7.9 |
| **Plan refs** | §7.1, §7.2, §9.1, §15.1, §15.2, §19.2 (E7.4) |
| **Area** | frontend |
| **Status** | Done |

## User story

As a viewer, I want a running play-by-play feed with big moments emphasised and inning breaks marked, readable by screen readers, so that I can follow the story of the game.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **No new-item highlight:** product decision 2026-11-10, no animations (E7.3 cancelled). The feed is plain text.
- **Grouped by half-inning:** in a newest-first list each half-inning's heading sits above its plays, so the component renders groups (heading, then that half's plays newest first), newest half first. `feedModel.ts` keeps items oldest first: `FeedModel.append` is incremental, and `toFeedItems` builds the whole feed.
- **Resets:** the game store gained a `snapshots` counter. The feed takes it as `resetKey`, rebuilds without announcing when it changes, and announces only plays appended after.
  - One watcher handles both changes: a snapshot replaces the events and bumps the counter, and the order those reach the component isn't fixed. A test caught the snapshot being announced when they arrived the other way round.
- **No `FeedItem.vue`:** the items render inline in `PlayByPlayFeed.vue`.
- **No "Hide pitches" filter** (it was optional).
- **Badges:** `ability:<id>` becomes "Ability: Clutch Gene"; other non-engine sources use the payload `subtype` or the id, title-cased.
- **Announcements** use `useAnnouncer` (400 ms debounce) and the shared `announceEnabled` preference (`a11y.announce`, with E7.1c's ticker). The "Announce plays" checkbox mutes both.
- **Tested against a recorded full game** (`web/src/test/fixtures`), plus component and Playwright tests; the Playwright test isn't against E7.0, which isn't built.

§15.1 Live Game: "**play-by-play feed** (newest first, importance-based styling, inning separators)". §19.2 E7.4: "importance styling, inning separators, live region". §15.2 Accessibility: "feed is an ARIA live region (polite), toggleable."

Input is the store's envelopes (`useGameStore().events`, [E7.1](E7-01-sse-wrapper-and-use-game-stream.md)). The component itself takes `events: Envelope[]` as a prop so replay ([E7.8](E7-08-replay-mode.md)) can reuse it. Relevant envelope fields (§7.1):

```json
{ "seq": 183, "type": "ball_in_play", "importance": 2,
  "simTime": { "inning": 6, "half": "top", "pitchOfPA": 4 },
  "narration": "Rivera turns on a 1-2 slider and lines it hard into the left-center gap!",
  "source": "engine", "tags": ["rbi_opportunity", "two_strikes"],
  "state": { "outs": 1, "balls": 1, "strikes": 2, "score": { "away": 3, "home": 2 } } }
```

- `importance`: 0 (routine pitch) … 3 (home run, game end).
- `source`: `engine`, `hook:<id>` or `ability:<id>`. Custom events (animals on the field, crowd surges, ability procs; type `custom` with `subtype`) come from hooks and abilities and should be visually distinguishable.
- Narration (§9.1) is one line, occasionally two (action + color commentary). This story assumes a second line is separated by `\n` in `narration`. Confirm with [E2.5](E2-05-event-emission-and-envelope.md) / [E4.3](E4-03-selector.md).
- Event types in the catalog (§7.2) include `inning_start` / `inning_end`, which drive the separators.

## Scope

- [x] `web/src/components/game/PlayByPlayFeed.vue`: props `events: Envelope[]`, `announce?: boolean`, `maxItems = 300`. Renders newest first.
- [x] Grouping: pure function `web/src/game/feedModel.ts` `toFeedItems(events) → FeedItem[]` producing `{kind:'separator', inning, half, label:'Top 6th'}` at each `inning_start` (or at a change of `simTime.inning/half` if `inning_start` is missing), plus `{kind:'event', seq, imp, lines:[action, color?], type, source, scoreAfter, countAfter}`. Events with empty narration are skipped.
- [x] Importance styling: `imp 0` is muted small text, `imp 1` normal, `imp 2` bold with an accent left border, and `imp 3` a highlighted banner row (home run, game end). Custom-source events get a small badge ("Weather", "Ability: Clutch Gene"), derived from the source prefix and payload `subtype`.
- [x] Score-changing events show the new score inline ("BCN 4, POR 2").
- [x] Color line rendered as a second, italic line.
- [ ] ~~New-item highlight: the newest item fades in (reuse `useHighlight` from [E7.1c](E7-01c-big-plays-ticker.md) if present, otherwise a CSS enter transition). No animation under reduced motion.~~ Dropped 2026-11-10: no animations.
- [x] Accessibility: the visible list is a plain `<ol>` (newest first, not a live region). A **separate visually hidden** `aria-live="polite"` region announces only the narration of newly appended events (debounced so a batch announces as one message). The "Announce plays" toggle is persisted under the shared key `a11y.announce`. When off, the live region is emptied and `aria-live="off"`.
- [x] Rendering cap: show the latest `maxItems`, with a "Show earlier plays" button that reveals older items in 100s.

## Out of scope

- Fetching history beyond what the store holds (the store gets the last 50 events in the snapshot). Full history on the Live Game page is a follow-up: [E7.9](E7-09-live-game-page.md) may page in `GET /games/{id}/events` ([E6.5](E6-05-event-log-pagination.md)). Replay loads everything ([E7.8](E7-08-replay-mode.md)).
- Narration content itself: [E4](E4-01-tagger.md) / [E4b](E4b-01-pitch-and-count-lines.md).

## Technical notes

- **Files:** `web/src/components/game/PlayByPlayFeed.vue`, `web/src/components/game/FeedItem.vue`, `web/src/game/feedModel.ts`, `web/src/composables/useAnnouncer.ts`.
- **Performance:** `toFeedItems` runs incrementally. Keep a memo of items by seq and append only new events instead of recomputing 1000 events on each push. Use `:key="seq"` (separators use `sep-<inning>-<half>`).
- **Why a separate live region:** a newest-first list inserted at the top makes screen readers re-read or skip content unpredictably. Announcing only the new line in a hidden region is reliable.
- **Snapshot:** on `applySnapshot` do not announce the 50 historical events. The announcer starts after the first applied live `play` (track by `lastAnnouncedSeq`).
- **Gotchas:** pitches with `imp 0` are numerous (~300 per game). Muted styling keeps the feed scannable. Consider an optional "Hide pitches" filter (nice-to-have, behind a toggle).

## Acceptance criteria

- [x] Newest item is at the top. Separators "Top 1st", "Bottom 1st", … appear exactly once per half-inning in the right place.
- [x] Styling classes differ for importance 0, 1, 2 and 3 (component test checks classes). Custom `hook:`/`ability:` events show a badge.
- [x] A narration containing `\n` renders as two lines, the second styled as color.
- [x] Live region: appending 3 events announces their narration once (debounced). Applying a snapshot announces nothing. Toggling off silences announcements and the preference survives reload.
- [x] With 1000 events, only `maxItems` render initially. "Show earlier plays" reveals more.
- [x] Keyboard and screen-reader users can reach the toggle. The list has an accessible name ("Play-by-play").
- [x] Readable at 360 px. Long lines wrap with no horizontal scroll.

## Test plan

- Vitest: `toFeedItems` table tests (separators, skipping empty narration, color line split, custom badges). Incremental append correctness against a full recompute. `useAnnouncer` debounce with fake timers.
- Component tests: importance classes, toggle persistence (mock `localStorage`), snapshot not announced.
- Playwright (E7.9 suite) against E7.0: the feed grows while the game plays, and inning separators appear.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
