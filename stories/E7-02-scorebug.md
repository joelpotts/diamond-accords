# E7.2 — Scorebug + count/outs lights

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E7.10 |
| **Blocks** | E7.1b, E7.9 |
| **Plan refs** | §5.4, §7.1 (`state`), §11.4 (`s`), §15.1, §15.2 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a viewer, I want a broadcast-style scorebug showing teams, score, inning and the balls-strikes-outs lights so that I can read the game situation at a glance.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **File and type names:**
  - the component is `web/src/components/game/ScoreBug.vue`, because Vue's lint rule wants two-word component names; the status type is `ScoreBugStatus`;
  - the adapters return a `Situation` (`web/src/types/game.ts`: inning, half, count, outs, `score: {away, home}`, `bases: [bool, bool, bool]`), not a full `ScorebugProps`, since team metadata and status come from elsewhere;
  - `TeamMeta` is `{abbrev, color?, name?}`.
- **Shared with the Live Board:** `GameTile` now renders `ScoreBug size="sm"`, with the bases (`MiniDiamond`) passed through an `#extra` slot next to the count, and keeps its batter/pitcher line, narration and link. The reducer's `toDisplay` was removed in favour of `fromSummaryState`. The Live Board's tests (including the "only the changed tile re-renders" test) pass unchanged.
- **No score-change cue:** product decision 2026-11-10, no animations (see E7.3, cancelled). The count lights keep the subtle colour fade they had on the Live Board, which the product owner accepted as is; they have no transition under reduced motion.
- **Sizes:** `md` shows the teams' names (when given) and puts the inning and count on the right. `sm` greys a final game's team rows, as the tile did.
- **`pregame`** shows "Pregame · 7:05 PM" (from `scheduledAt`) and no score.
- **Not checked yet:** the 320 px `md` overflow check waits for E7.9, which puts the large scorebug on a page. The `sm` size is covered by the Live Board's 360 px Playwright test.
- **No snapshot files:** the tests compare rendered HTML directly (envelope vs summary input) instead.

§15.1, Live Game view: "Scorebug (teams, score, inning arrow, B-S-O lights)". The component list in §15.2 includes `Scorebug` and `CountIndicator`. Animations (§15.2): "CSS transitions for runner movement and count lights."

`CountIndicator` is shared. The Live Board tile ([E7.1b](E7-01b-live-board-page.md)) uses a compact version, and the Live Game page ([E7.9](E7-09-live-game-page.md)) uses the full scorebug. Both data sources must work, so the components take primitive props.

**Full envelope state (§7.1)**, the state after the event:
```json
"state": { "inning": 6, "half": "top", "outs": 1, "balls": 1, "strikes": 2,
           "bases": ["p_1001", null, null], "score": { "away": 3, "home": 2 },
           "batterId": "p_1042", "pitcherId": "p_2210" }
```

**Live summary state (§11.4):** `"s":{"inn":6,"half":"T","b":1,"st":2,"o":1,"bases":[1,0,0],"score":[3,2],"bat":"Rivera","pit":"Okafor","pc":78}`

Team metadata (abbrev, city/name, `colors: [primary, secondary]`, §5.3) comes from the game detail (`GET /api/v1/games/{id}`, [E6.7](E6-07-game-read-endpoints.md), mocked by [E7.0](E7-00-mock-sse-fixture-server.md)) or from tile meta.

Counts: balls 0–3 lights, strikes 0–2, outs 0–2 shown (the 3rd out ends the half, and state after `inning_end` has resets). Engine invariants (§17): 0 ≤ outs ≤ 3, balls ≤ 4, strikes ≤ 3. A post-event state can briefly hold 4 balls or 3 strikes or 3 outs depending on E2.5's convention, so clamp the display (all lights on) rather than overflow.

## Scope

- [x] `web/src/components/game/CountIndicator.vue`: props `balls`, `strikes`, `outs` (numbers) and `size: 'sm' | 'md'`. Three rows labelled B, S, O with 3/2/2 dots. On-dots for balls are green, strikes amber/red and outs red. Uses CSS transitions (`background-color`, `transform: scale`) when a light toggles. Clamps out-of-range values.
- [x] `web/src/components/game/Scorebug.vue`: props `away: TeamMeta`, `home: TeamMeta`, `score: {away, home}`, `inning`, `half: 'top'|'bottom'`, `outs`, `balls`, `strikes`, `status: 'pregame'|'live'|'final'`, `innings?` (for "F/10"). Shows two team rows (color chip, abbrev, score, leader bold), the inning number with a half arrow (up for top, down for bottom, as CSS/SVG and not an emoji), and `CountIndicator`. Final shows "Final" or "F/<n>" and hides the count. Pregame shows "Pregame" and the scheduled time if provided.
- [x] Adapters in `web/src/game/stateAdapters.ts`: `fromEnvelopeState(state)` and `fromSummaryState(s)` produce the same `ScorebugProps` shape (half `'T'|'B'` becomes `'top'|'bottom'`, and `score[0]` is away).
- [ ] ~~Score change cue: when a team's score increases, briefly highlight that score digit (1 s, honouring reduced motion).~~ Dropped 2026-11-10: no animations (see the note above).
- [x] Accessibility: the scorebug container has `role="group"` and an `aria-label` like "Barcelona 3, Portland 2. Top of the 6th, 1 out, count 1 and 2." Lights are `aria-hidden`. A visually hidden text equivalent is provided.

## Out of scope

- Base runners: [E7.3](E7-03-base-diamond-svg.md) (Live Game) and `MiniDiamond` in [E7.1b](E7-01b-live-board-page.md).
- Line score table: [E7.6](E7-06-line-score-box-score.md).
- Batter and pitcher details: [E7.5](E7-05-batter-pitcher-cards.md).

## Technical notes

- **Files:** `web/src/components/game/{Scorebug,CountIndicator}.vue`, `web/src/game/stateAdapters.ts`, `web/src/types/game.ts` (`TeamMeta`, `ScorebugProps`).
- **Purely presentational:** no store access inside these components. Parents pass props. This keeps per-tile re-render cheap and makes components testable in isolation.
- **Contrast:** compute text color on team chips by luminance and test with a light and a dark team color.
- **Sizes:** `sm` fits inside a tile (~80 px wide). `md` is the Live Game header. On mobile the scorebug is full width and must not wrap the team rows.
- **Gotchas:** the half arrow must be paired with text for screen readers. Do not rely on color alone for the B/S/O meaning, so the letters B, S and O are always visible.

## Acceptance criteria

- [x] Given envelope state `{inning:6, half:'top', outs:1, balls:1, strikes:2, score:{away:3,home:2}}`, the scorebug shows away 3 (bold), home 2, an up arrow with 6, B 1 lit, S 2 lit, O 1 lit.
- [x] The summary adapter fed `{"inn":6,"half":"T","b":1,"st":2,"o":1,"score":[3,2]}` renders identical output (snapshot test compares both).
- [x] Out-of-range values (balls 4, outs 3) render all lights on without errors.
- [x] A light toggle has a CSS transition (class or style assertion), and none under reduced motion.
- [x] A final game shows "Final" (or "F/10" with `innings: 10`) and no count lights.
- [x] Accessible label text is correct for top/bottom, singular/plural outs, and final.
- [ ] Renders without overflow at 320 px (scorebug `md`) and inside a 260 px tile (`sm`).

## Test plan

- Vitest + Vue Test Utils: adapter unit tests, component snapshot tests for live, pregame, final and clamped states, and an aria-label test.
- Visual check via a dev-only gallery route or Histoire/Storybook if the team adopts one (optional). Otherwise Playwright screenshot inside E7.9's suite.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
