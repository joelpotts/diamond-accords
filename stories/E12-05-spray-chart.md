# E12.5 — Spray chart

| Field | Value |
|---|---|
| **Epic** | E12 — Stats & League UI |
| **Milestone** | M4 |
| **Points** | 3 |
| **Depends on** | E7.1, E7.9, E2.5 (soft: E2b.2 for real distances), E2b.1 |
| **Blocks** | — |
| **Plan refs** | §3 (Field graphics), §6.4, §7.1, §7.2, §9.2, §15.1, §15.2, §21 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a viewer of a game, I want a spray chart showing where every ball in play landed and what happened to it so that I can see each team's contact pattern at a glance.

## Context

**Revised 2026-11-20 (implemented):** differences from the text below.
- **No pulse.** The newest point gets no pulse: the UI is static (working assumption 9, E7.3). New points just appear. No reduced-motion handling is needed, and a test checks the chart has no `animate`/`transition` classes.
- **Distances are always estimates, except home runs.** `ball_in_play` still carries no `distance` (E2b.2 did not add it to the payload), so every ball but a home run is hollow and drawn from the EV/LA lookup. `distanceFor` still prefers a payload `distance` if one ever appears. Bunts use a fixed 35 ft.
- **`pending` outcome.** `SprayOutcome` has an extra `pending` value (the grey marker for a ball with no outcome yet), as the edge-case notes describe. The point also carries `bunt` and `quality`.
- **Incremental model is a class.** `SprayTracker.sync(events)` reads only unseen events (by seq) and returns the same array when nothing changed. It starts over when the list was replaced, a replay scrub went back, or older events were loaded in front. `pairBallsInPlay` wraps it.
- **Whole game on live pages.** `useFullEventLog` (new composable) pages in `GET /games/{id}/events` through `loadEvents` only when the store's first event is not seq 1 (a late joiner or a reconnect snapshot), and puts the store's newer events after the loaded log. A game watched from the start never fetches. Replay uses the store as is, so scrubbing shows only what has been played.
- **No `spray` slot.** `GameDetail` renders `SprayChart` directly in place of the slot, under the line/box score.
- **Tooltip** is a text line under the chart (hover or focus) plus an `aria-label` on each point, not a floating box. Arrow keys, Home and End move between points (roving tabindex). The text alternative is a `<details>` table.
- **Fence and infield** are generic: fence 330 ft down the lines and 400 to centre (`fenceDistance`), foul lines, 90 ft diamond and the infield arc.
- **Tests:** model tests run in the node environment on the recorded game (57 balls in play, none pending, hits match); component tests read the fixture with `?raw`. `GameDetail.spec.ts` covers paging, live append and replay. `replay.spec.ts` has an e2e that jumps through the replay with the team filter at 375 px.
- Work for the follow-ups: park-specific fences and a payload `distance` (then hollow markers disappear).

§15.1 says the Live Game view includes a "spray chart of balls in play". §15.2 lists `SprayChart` among the components. §3 says field graphics are hand-built **SVG**, so this chart does not use ECharts. [E7.9](E7-09-live-game-page.md) leaves a named `spray` slot in `GameDetail`, which this story fills. Because `GameDetail` is reused, the chart also works in replay ([E7.8](E7-08-replay-mode.md)).

**Input (§7.1)** is the `ball_in_play` envelope payload:

```json
"payload": { "batterId": "p_1042", "pitcherId": "p_2210",
             "exitVelo": 103.4, "launchAngle": 18.2, "spray": -22.5,
             "hitType": "line_drive", "quality": "solid",
             "zone": "left_center_gap", "fielderId": "p_3307" }
```

`spray` is the horizontal angle in degrees, where negative means left field (§21). `hitType` is ground ball, line drive, fly ball or pop-up (§6.4 classifies by launch angle: under 10° is a ground ball, 10–25° a line drive, 25–50° a fly ball, over 50° a pop-up). The outcome comes from the **following** outcome event of the same plate appearance (§7.2: `hit` with kind single/double/triple, `home_run` with `Distance`, `out` with kind, `error`, `sacrifice`).

**Field coordinates (§6.4):** home plate is (0,0), measured in feet, and the landing point is `polar(distance, spray)`. E2b.2 fixes the convention: `x = d·sin(spray)`, `y = d·cos(spray)`, with +x toward right field and +y toward centre.

**Distance gap.** The `ball_in_play` payload shown in §7.1 has no `distance`. Only `home_run` carries `Distance`. E2b.2 adds optional `distance` and `hangTime` to the payload if E2.5 does not already have them. Until then, the chart estimates distance on the client (see Technical notes). The schema is identical in the MVP table model and the physics model (§6.4). In table mode, EV, LA and spray may be estimates, and `zone` is always present.

## Scope

- [x] `web/src/game/sprayModel.ts` (pure):
  - `pairBallsInPlay(events): SprayPoint[]` pairs each `ball_in_play` with the next outcome event of the same plate appearance (before the next `plate_appearance_start`). The result is `{seq, batterId, pitcherId, battingSide, inning, half, hitType, quality, zone, exitVelo, launchAngle, spray, outcome: 'single'|'double'|'triple'|'home_run'|'out'|'error'|'sacrifice', distanceFt, estimated: boolean}`.
  - `distanceFor(p)` uses, in order: `payload.distance`, then the `Distance` of a paired `home_run`, then a coarse estimate from EV and LA (a small lookup table that maps hit type and EV band to typical feet). If EV or LA is missing, it uses a fixed centroid distance for `zone` (§9.2 zones such as `infield_in`, `shortstop_hole`, `left_center_gap`, `warning_track`, `deep`). The table lives in `sprayModel.ts` and is unit-tested.
  - `toXY(distanceFt, sprayDeg)` returns `{x: d·sin, y: d·cos}`.
  - Incremental updates, memoised by seq, as in E7.4.
- [x] `web/src/components/game/SprayChart.vue`: SVG `viewBox` in feet (for example x from -350 to 350, y from -20 to 450), flipped so +y points up the screen. It draws foul lines at ±45°, an infield diamond (90 ft bases), the infield arc, and a generic outfield fence arc (about 330/400/330 ft). Each point is a marker:
  - Colour by outcome (out, single, double, triple, home run, error), and shape by hit type (circle for ground ball, triangle for line drive, square for fly ball, diamond for pop-up). The legend names both, so meaning never relies on colour alone.
  - Estimated points (`estimated: true`) are drawn hollow, and the legend explains this.
  - Filters: team (away, home, both), and an optional batter select. The filter state lives in the component.
  - Hover or focus on a point shows a tooltip with inning, batter name, outcome, EV/LA, and the distance ("~" prefix if estimated). Points can be reached with the keyboard (a roving tabindex inside the chart group).
  - The newest point gets a brief pulse (skipped with reduced motion).
- [x] Accessible summary: the SVG has `role="img"` and an `aria-label` ("12 balls in play: 4 hits, 8 outs"). A visually hidden or togglable table lists every point (inning, batter, result, zone, distance) as the text alternative.
- [x] Wire it into `GameDetail`'s `spray` slot ([E7.9](E7-09-live-game-page.md)), fed from `store.events`, with batter names from the game roster query ([E7.5](E7-05-batter-pitcher-cards.md) `useGamePlayers`).
- [x] Snapshot limitation: on the live page the store holds only the last 50 events after a snapshot. On mount, page in the full log via `GET /games/{id}/events?after=&limit=` ([E6.5](E6-05-event-log-pagination.md)), reusing `loadEvents` from E7.8, so earlier innings are plotted. Live events then append.

## Out of scope

- Player-season or team-season spray charts. These would need an aggregate endpoint that is not in §14, so file a follow-up if wanted.
- Park-specific fence drawing from `FenceProfile` (E2b.2). A generic fence is used. Using `GET /games/{id}` park data is a nice-to-have follow-up.
- Ball-flight animation.

## Technical notes

- **Files:** `web/src/game/sprayModel.ts`, `web/src/components/game/{SprayChart,SprayLegend}.vue`, and a fixture test using the recorded game `web/src/test/fixtures/game.ndjson` (E7.0 was cancelled).
- **Coordinate flip:** SVG y grows downward, so render with `transform="scale(1,-1)"` on the field group, or map `svgY = -y`. Keep text labels outside the flipped group so they are not mirrored.
- **Estimate table (initial, tune with E13 data):** ground ball around 90–140 ft (infield) by EV, line drive around 180–300 ft, fly ball around 220–400 ft, pop-up around 60–180 ft. When E2b.2's `distance` is present, it always wins.
- **Pairing edge cases:** a `ball_in_play` followed by an `error` is plotted as an error. A double play is an out. If no outcome follows before the stream ends (a live game mid-play), show a pending grey marker until the outcome arrives.
- **Performance:** about 50–70 balls in play per game, so a plain SVG is fine. Do not use canvas.
- **Gotchas:** `spray` sign convention: negative is left field, and left field must appear on the left side of the chart. Test that with a fixture value of −30°.

## Acceptance criteria

- [x] `toXY(300, -30)` gives x ≈ -150, y ≈ 259.8. That point renders in the left-centre area of the chart.
- [x] `pairBallsInPlay` correctly pairs fixture events, including hits, outs, errors and home runs (where the HR `Distance` overrides the estimate). Unpaired events stay pending.
- [x] `distanceFor` priority holds: payload `distance` first, then HR `Distance`, then the EV/LA estimate, then the zone centroid. The `estimated` flag is set correctly.
- [x] In the Live Game page against `make demo` or a mocked stream (E7.0 cancelled), new balls in play appear within one render of the outcome event. The team filter hides the other team's points.
- [x] Every point is keyboard-focusable with a tooltip. The aria-label count and the text table match the plotted points.
- [x] The legend shows the colour and shape meaning plus the hollow (estimated) meaning. The chart scales from 300 px (mobile) to 480 px wide without clipping, and the page does not scroll horizontally.
- [x] Replay: scrubbing to an inning shows only balls in play up to that point.

## Test plan

- Vitest: `sprayModel.ts` table tests (`toXY`, pairing, distance priority, zone centroids, estimate bands), and `SprayChart` component tests (markers, filters, aria-label, text table, reduced motion).
- Fixture test: run all `three-games.ndjson` events through the model and assert a point count equal to the number of `ball_in_play` events per game.
- Playwright (E7.9 suite): the spray chart gains points as the mocked game plays.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
