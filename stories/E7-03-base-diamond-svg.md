# E7.3 — Base diamond SVG with runner animations

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E7.10 |
| **Blocks** | E7.9 |
| **Plan refs** | §3 (Field graphics), §7.1 (`state.bases`), §7.2 (running events), §15.1, §15.2 |
| **Area** | frontend |
| **Status** | Cancelled |

## Cancelled (2026-11-10)

**Reason:** product decision 2026-11-10. The frontend stays simple: plain text and simple static images, like the Live Board. No animations, including runner movement.

**Where the surviving bits went:**
- The bases are shown by `MiniDiamond` (`web/src/components/live/MiniDiamond.vue`, E7.1b): three squares filled when occupied, `role="img"` with a label like "Runners on first and third". The Live Game page (E7.9) uses it, at a larger size if needed.
- Who is on which base (names) can be shown as text by E7.9 or E7.4, from `state.bases`.

## User story

As a viewer of a single game, I want a diamond graphic where runners visibly move from base to base so that I can follow base running as it happens.

## Context

§15.1 Live Game: "**base diamond SVG** with runners". §3: field graphics are hand-built **SVG** components (diamond, base runners, spray chart). §15.2: `BaseDiamond` component. Animations use CSS transitions for runner movement.

Data comes from the envelope `state.bases` (§7.1), an array of 3 runner ids or null for 1B, 2B and 3B, after the event:

```json
"bases": ["p_1001", null, null]
```

Running-related event types (§7.2): `runner_advance`, `run_scored`, `stolen_base`, `caught_stealing`, `wild_pitch`, `passed_ball`, plus outcomes `hit`, `home_run`, `walk`, `out` (force, DP). Because each envelope carries full post-state, the diamond can animate by **diffing consecutive `bases` arrays by runner id**. It does not need to interpret each event type. `run_scored` events (payload has the runner id, per E2.5) tell the diamond which disappearing runners scored rather than were put out.

The compact, non-animated `MiniDiamond` for tiles is in [E7.1b](E7-01b-live-board-page.md). This story is the full-size, animated `BaseDiamond` for [E7.9](E7-09-live-game-page.md) and replay [E7.8](E7-08-replay-mode.md).

## Scope

- [ ] `web/src/components/game/BaseDiamond.vue`: SVG with `viewBox="0 0 200 200"`, home plate, 3 bases, base paths and the pitcher's mound. Props: `bases: [string|null, string|null, string|null]`, `runnerNames?: Record<string, string>`, `scoredRunnerIds?: string[]` (from the latest batch of `run_scored`), `batterId?`, `animate = true`, `durationMs?` (default 400 ms per base).
- [ ] Pure diff function `web/src/game/runnerDiff.ts`: `diffBases(prev, next, scored, batterId?) → Move[]`, where `Move = { runnerId, from: 0|1|2|3|'out', to: 1|2|3|4|'out' }` (0 = home/batter, 4 = scored).
  - A runner id present in both arrays at different indices moves forward along the base path.
  - A new runner id moves from home (0), for example a batter reaching base.
  - A runner missing from `next` is `to: 4` if in `scored`, otherwise `'out'` (fade out in place).
- [ ] Animation: each runner is an SVG `<g>` keyed by runner id. Movement goes through every intermediate base (1B to 3B passes 2B) by chaining transforms, using the Web Animations API or sequenced CSS transitions. Total duration is capped at `min(segments × durationMs, 1500ms)` so it finishes before the next paced event (the minimum `displayMs` is 1000 ms, §10.2).
- [ ] Runner label: last name (from `runnerNames`) shown on hover/focus as an SVG `<title>`. Occupied bases are filled with the batting team's color (prop `teamColor`).
- [ ] When a new batch arrives mid-animation, jump the running animation to its end state, then start the new one (no queue buildup).
- [ ] `prefers-reduced-motion` or `animate=false`: render the final positions immediately.
- [ ] Accessibility: `role="img"` with `aria-label` describing occupancy ("Runners on first and third"; "Bases empty"; "Bases loaded").

## Out of scope

- Spray chart and field-coordinate plotting: [E12.5](E12-05-spray-chart.md).
- Fielder positions or ball flight animation (not in plan v1).
- Mini diamond on tiles: [E7.1b](E7-01b-live-board-page.md).

## Technical notes

- **Files:** `web/src/components/game/BaseDiamond.vue`, `web/src/game/runnerDiff.ts`, `web/src/game/diamondGeometry.ts` (coordinates for home and bases, path waypoints).
- **Parent wiring (done in E7.9):** pass `bases` from `store.state.bases`, and `scoredRunnerIds` collected from `run_scored` envelopes with the same pitch batch. A batch is the events between two state changes. Simplest: E7.9 tracks scored ids since the previous diamond update.
- **Snapshot / jump:** when the parent applies a snapshot or replay scrub, pass `animate=false` for that update so runners appear in place.
- **Gotchas:** runner ids can repeat across innings (same player on base again), so key on id, but reset the diff baseline at `inning_start`. There are no pinch runners or substitutions (README assumption 4), so a different id on the same base always means a runner movement.

## Acceptance criteria

- [ ] `diffBases([a,null,null],[null,a,null],[])` gives `a: 1→2`. `([a,b,null],[null,null,b],[a])` gives `a: 1→4 (scored), b: 2→3`. A new batter `c` on first gives `c: 0→1`. A runner vanishing without `scored` gives `'out'`.
- [ ] Home run with bases loaded: all 4 runners animate to home and disappear, and the diamond ends empty.
- [ ] Movement from 1B to 3B visits 2B (waypoints asserted in the geometry/animation plan).
- [ ] Each animation finishes within 1500 ms. A new update mid-animation results in the correct final positions.
- [ ] Reduced motion or `animate=false` renders final positions with no animation.
- [ ] The aria-label correctly describes all 8 occupancy combinations.
- [ ] Scales cleanly from 160 px (mobile) to 320 px (desktop) with no clipping.

## Test plan

- Vitest: table-driven `diffBases` tests covering all transitions above, plus geometry waypoint tests.
- Component tests with fake timers / mocked `Element.animate`: correct keys, final positions, reduced-motion path, aria-label.
- Manual: run the E7.9 page against E7.0 at 1× and watch a double, a steal and a home run.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
