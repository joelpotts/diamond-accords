# E4.4 — Fallback templates for every event type

| Field | Value |
|---|---|
| **Epic** | E4 — Narration Engine |
| **Milestone** | M1 |
| **Points** | 2 |
| **Depends on** | E4.2, E2.5 |
| **Blocks** | E3.1, E2.8, E4b.1, E4b.2, E4b.3, E4b.4, E4b.5, E4b.6 |
| **Plan refs** | §7.2, §9.4 (step 5), §9.5, §17 (Narration tests) |
| **Area** | content |
| **Status** | Done |

## User story

As a viewer, I want every event, even rare or brand-new ones, to have a sensible line of text, so that the play-by-play never shows a blank or a template error.

## Context

**M1 critical path:** together with the loader ([E4.2](E4-02-template-loader-validator.md)) these fallbacks are the minimum `simcli` (E2.8) needs to print a readable play-by-play. Rich content comes in M3 (E4b). Until the full selector (E4.3) lands, `simcli` can narrate with a trivial picker exported by this story, `narration.Basic(lib).Narrate(env)`: first line of the first candidate key that exists, then `fallback.<type>`, with no tags and no RNG. E4.3 replaces it behind the same `Narrator` interface used by the runner.

§9.4 step 5: "Fallback generic template per event type (guaranteed coverage; a test asserts every event type has a fallback)." §17: "Every event type has a fallback."

Event catalog (§7.2, plus E2.5 additions):

| Category | Types |
|---|---|
| Game flow | `game_start`, `lineups_announced`, `weather_report`, `inning_start`, `inning_end`, `game_end` |
| At-bat | `plate_appearance_start` (the plan's `pitching_change`, `defensive_change`, `pinch_hitter` and `mound_visit` were removed from the catalog in E2.5: no manager, no substitutions) |
| Pitch | `pitch` (results `ball`, `called_strike`, `swinging_strike`, `foul`, `in_play`, `hbp`), `pickoff_attempt` |
| Ball in play | `ball_in_play`, `fielded`, `throw`, `catch`, `error`, `diving_play` |
| Outcomes | `strikeout`, `walk`, `hit_by_pitch` (added by E2.5), `hit` (single/double/triple), `home_run`, `out` (ground/fly/line/pop/force/tag/DP), `sacrifice` |
| Running | `runner_advance`, `run_scored`, `stolen_base`, `caught_stealing`, `wild_pitch`, `passed_ball` |
| Custom | `custom` (subtypes `crowd_roar`, `crowd_frenzy`, `animal_on_field`, `fan_interference`, `power_outage`, `power_restored`, `ability_triggered`, `delay`; E8.3/E10.x/E9.4) |

Fallback keys are `fallback.<type>` with no `when` filters (E4.2). The selector ([E4.3](E4-03-selector.md)) uses them after all specific keys. Some events are better left nearly silent in the feed (for example `fielded`, `throw`, `runner_advance` that duplicate the outcome line). Still give them a short line; the frontend can choose to hide importance-0 bookkeeping events.

**Implemented 2026-11-06.** Differences from the scope below:
- **Two files:** `content/narration/fallback.yaml` has `fallback.<type>` for all 31 catalog types. `baseline.yaml` has the sub-variants, including `runner_advance.out` and `runner_advance.batter_out` ("That's two away."), the reserved custom subtypes, and `game_end` lines filtered on `end_reason` (walk-off, called).
- **`Basic` uses only entries without a filter**, so the filtered `game_end` lines, and count-aware lines such as "ball four" (Basic prints "Ball. The curveball misses, 4-2."), wait for E4.3's tags.
- **Out lines don't quote the out count**, because an `out` event's state still shows the outs before the play (E2.2). The batter's out `runner_advance` that follows carries the count.
- **The 100-game coverage test** lives in `cmd/simcli` (`TestNarrationCoverage`), using the real models.
- Rain removed 2026-11-06 (no rain in the game for now): `game_suspended`, `game_resumed`, the `rain_*` subtypes and the `called` end reason left the catalog, so their fallback and `game_end` lines go too.

## Scope

- [x] `content/narration/fallback.yaml` with a `fallback.<type>` entry for **every** type in `events.Catalog`, with 1–3 neutral lines each.
- [x] Sub-variant fallbacks so the generic line is still correct: `fallback.pitch` covers all results using `{{.Pitch.Result}}`-aware wording through dedicated entries `pitch.ball`, `pitch.called_strike`, `pitch.swinging_strike`, `pitch.foul`, `pitch.in_play`, `pitch.hbp` (one line each, no filters), and likewise `hit.single|double|triple`, `out.groundout|flyout|lineout|popout|force|tag|double_play`, `strikeout.swinging|looking`, `sacrifice.fly|bunt`. These are the M1 baseline lines.
- [x] Generic custom fallback using payload data: `fallback.custom` → "{{.Payload.subtype}}…" style line that reads acceptably for any subtype, plus one line each for the reserved subtypes listed above (`custom.<subtype>`), and `game_end` lines that handle `end_reason` `walk_off` via filters.
- [x] Coverage test: for every `events.Catalog` type, a `fallback.<type>` exists, has no `when`, and renders without error against the E4.2 fixture for that type; output has no `<no value>`, no `{{`, is non-empty and ≤ 200 characters.
- [x] `narration.Basic` picker (described in Context) so E2.8 is not blocked on E4.1/E4.3.
- [x] Coverage test over a simulated game: every event of 100 headless games gets non-empty narration.

## Out of scope

- Rich, varied lines: E4b.1–E4b.6.
- Loader/selector mechanics: [E4.2](E4-02-template-loader-validator.md), [E4.3](E4-03-selector.md).

## Technical notes

- **Packages / files:** `content/narration/fallback.yaml`, `content/narration/baseline.yaml` (M1 sub-variant lines), `internal/narration/fallback_test.go`.
- **Fields available:** see `TemplateData` in E4.2 (`.Batter`, `.Pitcher`, `.Fielder`, `.Runner`, `.Player`, `.Pitch.Kind`, `.Pitch.Mph`, `.Count`, `.Inning`, `.Half`, `.Outs`, `.Score`, `.ZoneText`, `.Runs`, `.Payload`, …) and helpers `ordinal`, `mph`, `pitchName`, `possessive`, `inningText`, `outsText`, `posName`, `zoneText`, `plural`.
- **Example lines:**
  ```yaml
  - key: fallback.inning_end
    text: ["That's the end of the {{inningText .Half .Inning}}. {{.Away.Abbrev}} {{.Score.Away}}, {{.Home.Abbrev}} {{.Score.Home}}."]
  - key: hit.double
    text: ["{{.Batter.Last}} doubles to {{.ZoneText}}."]
  - key: fallback.custom
    text: ["A brief pause in the action here."]
  ```
- **Gotchas:** fallbacks must only use fields guaranteed for their type (the E4.2 fixture check enforces this). Keep them neutral; no superlatives, since they fire for any situation.

## Acceptance criteria

- [x] Coverage test passes: every catalog type has a valid fallback (adding a new type to `events.Catalog` without a fallback fails CI).
- [x] Every M1 sub-variant key listed above has at least one line.
- [x] 100 headless games (MVP engine) produce no empty narration and no last-resort text (E4.3).
- [x] `simcli --seed 1` prints a readable full game using only E4.2 + E4.4 content.

## Test plan

- `go test ./internal/narration -run Fallback`.
- Headless coverage test using the runner's headless mode (E3.3) or the engine directly.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
