# E4b.3 — Hits by type/zone/quality

| Field | Value |
|---|---|
| **Epic** | E4b — Narration Content |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E4.1, E4.2, E4.3, E4.4, E4b.1 (style guide) |
| **Blocks** | — |
| **Plan refs** | §1 (flavor goals), §6.4, §7.1, §7.2, §9.2, §9.3, §9.5 |
| **Area** | content |
| **Status** | Done |

## User story

As a viewer, I want hits described by how they were struck and where they went (a bloop over short, a liner into the gap, a smash off the wall), and runs called out as they score, so that the big moments of the game come alive.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Pools and weights:** each key's "generic" lines carry a one-key filter every event of the key matches (the coverage table shows them as `outs: [0,1,2]`), so the more specific lines share a pool with them instead of being the only candidates; see `docs/narration.md`.
- **Tagger fixes this needed** (`internal/narration`): `outs_after` and `situation: inning_over` are now right on an `out`, `sacrifice` or `caught_stealing` (their state is before the play; the tagger adds the outs the play made); a home run's `go_ahead`, `game_tying`, `lead_change` and `walk_off` count its own runs (it is emitted before they score); the strikeout, hit and home run get `pitch_kind` and `.Pitch.Kind` / `.Pitch.Mph` from the pitch before them; `margin: infield_fly` is set from the out's flag; an `error_kind` tag (`fielding`, `throwing`) was added.
- Files: `hits.yaml` (hits, `error`, `diving_play`) and `running.yaml` (`run_scored`, `runner_advance`, `ball_in_play`, `fielded`, `throw`, `catch`).
- **Hole zones** for singles are the engine's five (`third_base_hole`, `shortstop_hole`, `up_the_middle`, `second_base_hole`, `first_base_line`), two lines each. `error` lines split on the new `error_kind` tag. `diving_play` lines are written so they stay true whether or not the dive was made (a catch or `fielded` event follows when it was).
- Go-ahead, tying and lead-change `run_scored` lines carry weight 6; a test checks a go-ahead line only appears when the lead changed (100 games).

**Revised 2026-11-11 (voice and lore):** lines follow the E4b.1 style guide (`content/narration/README.md`): one neutral voice, light lore, Article IX (no bench, bullpen or managers; the pitcher bats), no injuries, and no gendered pronouns. The examples below were updated to match.

Functional goal (§1): "Describe actions with flavor: hit type, quality of contact, direction, fielder involved, situational color." §9.5: at least 5 variants for each hit type.

Plan example (§9.3):

```yaml
- key: hit.double
  when: { quality: [solid, barrel], zone: [left_center_gap, right_center_gap] }
  weight: 3
  text:
    - "{{.Batter}} drives one into the {{.ZoneText}}! It rolls to the wall — {{.Batter.Last}} cruises into second."
    - "Smoked! {{.Batter.Last}} splits the outfielders and that's a stand-up double."
```

And the envelope example (§7.1): "Rivera turns on a 1-2 slider and lines it hard into the left-center gap!"

**Keys (E4.2):** `hit.single`, `hit.double`, `hit.triple`, plus related ball-in-play and running events this story owns: `ball_in_play` (optional set-up line; keep short), `error`, `diving_play`, `fielded`, `throw`, `catch`, `runner_advance`, `run_scored`.

**Filters (E4.1):** `hit_type` (`grounder`, `liner`, `fly`, `popup`), `quality` (`weak`, `topped`, `under`, `flare`, `solid`, `barrel`), `direction` (`pull`, `center`, `oppo`), `zone`, `distance_band`, `count`, `pitch_kind`, `runners_on`, `situation` (`risp`, `bases_loaded`, `two_outs`, `rbi_opportunity`, `lead_change`, `go_ahead`, `game_tying`, `late_close`, `walkoff_chance`), `margin` (`off_wall`, `diving`, `close_play`).

**Fields (E4.2):** `.Batter`, `.Pitcher`, `.Fielder`, `.Runner`, `.Pitch.Kind`, `.CountBefore`, `.ZoneText`, `.ExitVelo`, `.Distance`, `.Runs`, `.RBI`, `.Score`. Helpers `mph`, `pitchName`, `zoneText`, `plural`, `possessive`.

## Scope

- [x] `content/narration/hits.yaml` with:

  | Key | Minimum lines | Required filtered variants |
  |---|---|---|
  | `hit.single` | 20 | `hit_type: [grounder]` with ≥ 2 per infield hole zone (through the hole / up the middle); `quality: [flare]` bloop ≥ 4; `hit_type: [liner]` ≥ 4; `quality: [topped, weak]` infield single ≥ 3; `direction: [oppo]` ≥ 2 |
  | `hit.double` | 12 | gap doubles (plan example) ≥ 4; down the line (`zone: [left_line, right_line]`) ≥ 3; `margin: [off_wall]` ≥ 3 |
  | `hit.triple` | 6 | `zone: [right_center_gap, right_line]` ≥ 2 |
  | `error` | 6 | split fielding vs throwing via payload kind ≥ 2 each |
  | `diving_play` | 5 | (diving attempt that misses; the out version lives in E4b.2) |
  | `run_scored` | 8 | `situation: [go_ahead]` ≥ 2; `[game_tying]` ≥ 2; `[lead_change]` ≥ 2 |
  | `runner_advance` | 5 | short lines; the frontend may hide importance-0 events |
  | `ball_in_play`, `fielded`, `throw`, `catch` | 3 each | short connective lines |

- [x] RBI-aware variants: for `hit.single` and `hit.double`, ≥ 3 lines each filtered on `situation: [rbi_opportunity]` or `runners_on: ["2","3"]` that mention runners coming around, worded so they stay true whether or not a run actually scores on the same event (runs are separate `run_scored` events).
- [x] Coverage-test rows for all minimums above.

## Out of scope

- Home runs: [E4b.4](E4b-04-hr-and-strikeout-specials.md).
- Milestone colour (first hit of the game, cycle watch): [E4b.5](E4b-05-situational-color-milestones.md).
- Stolen bases, WP/PB: [E4b.5](E4b-05-situational-color-milestones.md).

## Technical notes

- **Packages / files:** `content/narration/hits.yaml`, `content/narration/running.yaml` (`run_scored`, `runner_advance`), `internal/narration/coverage_test.go`.
- **Example lines:**
  ```yaml
  - key: hit.single
    when: { quality: [flare] }
    text:
      - "{{.Batter.Last}} fists one… it falls in! A bloop single to {{.ZoneText}}."
  - key: hit.double
    when: { zone: [left_line, right_line] }
    text:
      - "{{.Batter.Last}} rips it down the line, fair! Into the corner, and {{.Batter.Last}} is in with a double."
  - key: run_scored
    when: { situation: [go_ahead] }
    text:
      - "{{.Runner.Last}} crosses the plate, and {{.BattingTeam.Name}} take the lead!"
  ```
- **Gotchas:**
  - Event order within a beat (E2.5/E2b.4): the `hit` event may come before or after `runner_advance`/`run_scored`. Don't write hit lines that claim a specific number of runs scored; `run_scored` lines carry that.
  - `.ExitVelo` is only meaningful in physics mode (E2b.1); in table mode it is an estimate. Use it sparingly (`quality: [barrel]` lines only).

## Acceptance criteria

- [x] Content validates and the coverage test passes with the minimums above.
- [x] Over 100 headless games, no hit line repeats within 20 events, and every hit uses a `hits.yaml` line rather than a fallback.
- [x] Lines with a `zone` filter only appear for that zone, and lines with a `margin` filter only appear when the payload carries the flag (assertion test).
- [x] `run_scored` lines for go-ahead runs appear only when the lead actually changes (tag correctness on sample games).

## Test plan

- `go test ./internal/narration -run 'Content|Coverage'`.
- Sample output from `simcli --seed 11` attached to the PR.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
