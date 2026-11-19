# E4b.2 — Outs by type/zone

| Field | Value |
|---|---|
| **Epic** | E4b — Narration Content |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E4.1, E4.2, E4.3, E4.4, E4b.1 (style guide) |
| **Blocks** | — |
| **Plan refs** | §6.4, §7.2, §9.2, §9.3, §9.5 |
| **Area** | content |
| **Status** | Done |

## User story

As a viewer, I want each out described by how and where it happened (a grounder in the hole, a lazy fly to center, a diving catch, a 6-4-3 double play), so that I can picture the play from the text alone.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Pools and weights:** each key's "generic" lines carry a one-key filter every event of the key matches (the coverage table shows them as `outs: [0,1,2]`), so the more specific lines share a pool with them instead of being the only candidates; see `docs/narration.md`.
- **Tagger fixes this needed** (`internal/narration`): `outs_after` and `situation: inning_over` are now right on an `out`, `sacrifice` or `caught_stealing` (their state is before the play; the tagger adds the outs the play made); a home run's `go_ahead`, `game_tying`, `lead_change` and `walk_off` count its own runs (it is emitted before they score); the strikeout, hit and home run get `pitch_kind` and `.Pitch.Kind` / `.Pitch.Mph` from the pitch before them; `margin: infield_fly` is set from the out's flag; an `error_kind` tag (`fielding`, `throwing`) was added.
- **Zone names** are the engine's (`third_base`, `third_base_hole`, `shortstop`, `shortstop_hole`, `up_the_middle`, `pitcher`, `second_base`, `second_base_hole`, `first_base`, `first_base_line`), two lines each. Fly outs are grouped left / center / right, three lines each. The generic filters are `outs`, not `hit_type`: a pop-up caught as an infield fly can carry the `fly` hit type, so a `hit_type` filter would have missed it.
- Inning-ending lines are `outs_after: ["3"]` (plus the universal key, so they always win on a third out). No line quotes the out count: an out's state is before the play, so only the inning-ending entries say anything about it.
- **Not done:** `out.tag` close-play-at-plate lines exist (3) but the engine emits plate tags as `runner_advance` outs, so they appear when it emits a tag out. Nothing says "thrown out at home" for a runner_advance out yet.

**Revised 2026-11-11 (voice and lore):** lines follow the E4b.1 style guide (`content/narration/README.md`): one neutral voice, light lore, Article IX (no bench, bullpen or managers; the pitcher bats), no injuries, and no gendered pronouns. The examples below were updated to match.

Outs are the most common plate-appearance result (roughly two-thirds of PAs). §9.5 requires "at least 5 variants for every common event (… outs by type …)". The physics-lite BIP model (E2b.1–E2b.4) produces zone, quality, fielder and margin details; the MVP table (E2.4) already produces hit type, zone, quality and fielder, so this content works in both modes.

Plan example (§9.3):

```yaml
- key: out.flyout
  when: { quality: [weak, under], zone: [center] }
  text:
    - "{{.Batter.Last}} gets under it — a lazy fly to center. {{.Fielder.Last}} camps under it. One away."
    - "Routine fly ball to center, {{.Fielder.Last}} squeezes it."
```

**Out keys (E4.2):** `out.groundout`, `out.flyout`, `out.lineout`, `out.popout`, `out.force`, `out.tag`, `out.double_play`, plus `sacrifice.fly`, `sacrifice.bunt`, `caught_stealing`.

**Filters (E4.1):** `hit_type`, `quality`, `direction`, `zone` (infield: `third_base_hole`, `shortstop_hole`, `up_the_middle`, `second_base_hole`, `first_base_line`, `infield_in`; outfield: `left_line` … `right_line`, `warning_track`, `deep`), `distance_band`, `outs`, `outs_after` (`"3"` = inning over), `situation` (`inning_over`, `risp`, `bases_loaded`, `two_outs`, `late_close`), `margin` (`diving`, `close_play`, `close_play_at_plate`).

**Fields (E4.2):** `.Batter`, `.Fielder` (with `.Pos`, use `{{posName .Fielder.Pos}}`), `.Runner` (tag/force/caught stealing), `.ZoneText`, `.Outs`, `.Score`, helpers `outsText`, `posName`, `zoneText`.

## Scope

- [x] `content/narration/outs.yaml` with:

  | Key | Minimum lines | Required filtered variants |
  |---|---|---|
  | `out.groundout` | 15 | ≥ 2 per infield zone; `quality: [topped, weak]` slow roller ≥ 3; `margin: [diving]` diving stop ≥ 3; `margin: [close_play]` bang-bang at first ≥ 3 |
  | `out.flyout` | 15 | ≥ 2 per outfield zone group (left / center / right); `zone: [warning_track]` or `distance_band: [deep, very_deep]` ≥ 4; `quality: [under, weak]` routine ≥ 3 (plan example); `margin: [diving]` ≥ 4 |
  | `out.lineout` | 8 | `quality: [solid, barrel]` "hit it right at the fielder" ≥ 3; `margin: [diving]` ≥ 2 |
  | `out.popout` | 6 | infield fly rule ≥ 2, filtered on `margin: [infield_fly]` (add this value to the E4.1 tag schema, set from the E2b.7 `infieldFly` payload flag) |
  | `out.force` | 5 | — |
  | `out.tag` | 5 | `margin: [close_play_at_plate]` ≥ 3 (thrown out at home) |
  | `out.double_play` | 8 | `situation: [inning_over]` ≥ 3 ("inning-ending double play") |
  | `sacrifice.fly` | 5 | — |
  | `sacrifice.bunt` | 5 | — |
  | `caught_stealing` | 5 | — |

- [x] Inning-ending variants: for `out.groundout`, `out.flyout`, `out.lineout`, `out.popout`, at least 3 lines each with `outs_after: ["3"]` that close the half ("…and that will end the inning").
- [x] Each line states the out count only via `{{outsText .Outs}}` or an `outs_after`-filtered phrase, never hard-coded ("One away" only in `outs_after: ["1"]` entries).
- [x] Coverage-test rows for all minimums above.

## Out of scope

- Strikeouts: [E4b.4](E4b-04-hr-and-strikeout-specials.md).
- Errors and reached-on-error lines: [E4b.3](E4b-03-hits-lines.md).
- New payload flags (diving, close play): produced by E2b.3/E2b.4; lines using those filters simply never match before then.

## Technical notes

- **Packages / files:** `content/narration/outs.yaml`, `internal/narration/coverage_test.go`.
- **Example lines:**
  ```yaml
  - key: out.groundout
    when: { zone: [shortstop_hole], margin: [diving] }
    text:
      - "Hard grounder into the hole — {{.Fielder.Last}} dives, pops up and fires. In time!"
  - key: out.double_play
    when: { situation: [inning_over] }
    text:
      - "Two-hopper to {{posName .Fielder.Pos}}, around the horn, and the double play ends the inning."
  - key: out.flyout
    when: { zone: [warning_track] }
    text:
      - "{{.Batter.Last}} drives it deep… {{.Fielder.Last}} back on the track — and makes the catch."
  ```
- **Gotchas:** `.Fielder` is the fielder who made the primary play. For double plays, don't name the pivot man unless E2.5/E2b.4 exposes `FielderIDs` in `TemplateData` (add `.Fielders` there first if needed). Do not invent the direction of a throw that the event does not describe.

## Acceptance criteria

- [x] Content validates (E4.2) and the coverage test passes with the minimums above.
- [x] Over 100 headless games, every out has a line from `outs.yaml` (not a fallback) and no line repeats within 20 events.
- [x] Inning-ending outs use an inning-ending line ≥ 80% of the time; non-inning-ending outs never use one (assert `outs_after` filter correctness).
- [x] Zone wording matches the event: a sample of 200 groundouts shows the line's zone phrase consistent with the event `zone` (spot-check test: lines with a `zone` filter only appear for that zone).

## Test plan

- `go test ./internal/narration -run 'Content|Coverage'`.
- Sample output from `simcli --seed 7` attached to the PR for review.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
