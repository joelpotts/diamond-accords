# E4.1 — Tagger

| Field | Value |
|---|---|
| **Epic** | E4 — Narration Engine |
| **Milestone** | M1 (basic tags); extended in M3 |
| **Points** | 3 |
| **Depends on** | E2.5, E2.4 |
| **Blocks** | E4.3, E4b.1, E4b.2, E4b.3, E4b.4, E4b.5, E4b.6 |
| **Plan refs** | §7.1 (tags), §9.1, §9.2, §9.3, §15.3, D4 |
| **Area** | backend |
| **Status** | Done |

## User story

As a narration author, I want every event annotated with context tags (hit type, quality, direction, zone, count, situation, milestone, margin, weather), so that templates can pick the right line for the moment with simple `when` filters.

## Context

D4: the engine emits structured events; a separate narrator (`internal/narration`, outside the engine) turns them into text. The narrator's input (§9.1) is "domain event + state + actor info (names, nicknames, handedness) + context tags". This story computes the **context tags**. It is pure and uses **no RNG**.

§9.2, context tags computed by the narrator:

> `hit_type` (grounder, liner, fly, popup), `quality` (weak, topped, flare, solid, barrel), `direction` (pull/center/oppo), `zone`, `count` (`0-2`, `3-2`, …), `situation` (`bases_loaded`, `risp`, `two_outs`, `late_close`, `walkoff_chance`), `milestone` (first hit, 3rd K of inning), `margin` (diving play, close play at plate), `weather`.
>
> **Field zones from spray angle + distance:** `left_line`, `left_field`, `left_center_gap`, `center`, `right_center_gap`, `right_field`, `right_line`, `third_base_hole`, `shortstop_hole`, `up_the_middle`, `second_base_hole`, `first_base_line`, `infield_in`, `warning_track`, `deep`, `upper_deck`, etc.

Templates filter on these tags (§9.3):

```yaml
- key: hit.double
  when: { quality: [solid, barrel], zone: [left_center_gap, right_center_gap] }
- key: pitch.called_strike
  when: { count_after: ["0-2", "1-2", "2-2", "3-2"] }
```

Inputs available (E2.5): the envelope (`type`, `payload`, post-event `state`, `importance`, `source`, engine `tags`) and the previous envelope's state (pre-event). Payload values: `hitType` ∈ `ground_ball|line_drive|fly_ball|popup`; `quality` ∈ `weak|topped|under|flare|solid|barrel`; `zone`; `spray` (negative = left field); `distance` on `home_run`; pitch `pitchKind`, `result`, `countBefore`, `countAfter`; out `kind` ∈ `ground|fly|line|pop|force|tag|dp`; hit `kind` ∈ `single|double|triple`; `strikeout.swinging`.

The envelope's `tags` field (§7.1 example: `["rbi_opportunity", "two_strikes"]`) receives the flattened `situation`, `milestone` and `margin` values, merged with any tags the engine already set (for example E9.4's `ability`, `ability:<id>`), sorted and deduped.

**M1 scope:** with the MVP table engine, every tag except `margin` and `weather` can already be computed. `margin` and `weather` produce values once E2b.3/E2b.4 and E10.x emit the needed payload fields. The tag *keys* exist from day one so templates validate.

**Implemented 2026-11-09.** Differences from the scope below:
- **`Tags` is shared with E4.2's templates.** It is now `map[string][]string`, and `Entry.Matches` accepts an event when, for each filtered tag, any of its values is allowed. `TagSchema()` replaces E4.2's M1 subset:
  - `hit_type` values are now `grounder`/`liner`/`fly`/`popup`;
  - E4.2's `result` tag is gone (pitch results are in the keys, `pitch.<result>`).
- **Events after `ball_in_play` inherit the ball's tags.** `fielded`, `hit`, `out`, `home_run`, `error`, `sacrifice`, runner moves and runs carry its `hit_type`, `quality`, `zone` and `direction` (from `GameContext`), so `hit.double when quality: solid` works. The story's payloads don't put these on the outcome events.
- **Count:** once a pitch ends the plate appearance, the rest of it keeps that pitch's count before (the engine's state shows 3 strikes or 4 balls until the next PA). `count_after` is absent for walk and strikeout counts.
- **Result tags land on the `run_scored` that changes who leads.** Runs score one event at a time, so no single event goes from behind to ahead. The comparison uses the score when the plate appearance began: a two-run double from one down tags `game_tying` then `go_ahead` + `lead_change`. `walk_off` is a go-ahead run in the bottom of the 9th or later.
- **`rbi_opportunity` equals `risp`.** The story's definition ("runner on 2B/3B, < 2 outs or any RISP") reduces to it.
- **`weather` values are `dome`, `windy_out` and `windy_in`.** There are no heat effects (decided 2026-11-06), so no `hot`/`cold` tags. `weather`, `margin` and `subtype` are in the schema but reserved until E10, E2b and E8.3 add the payload fields.
- **What 1,000 simulated games show:** every produced value is in the schema, and tagging is deterministic. Never produced: `distance_band` `short` and `medium` (only home runs carry a distance until E2b) and the rare `upper_deck` zone.
- **Merging into the envelope:** `Tags.ApplyTo(&event)` merges the flattened situation, milestone and margin values into the envelope's tags. The narrator or runner calls it (E4.3, E3.1). `narration.Basic` still ignores tags; E4.3's selector uses the tagger.
- **Docs:** `docs/narration.md` documents templates, keys, fields, helpers and every tag. A test fails if a schema key is missing from it.

## Scope

- [x] `narration.Tags` type: `map[string][]string` with helpers `Has(key, value)`, `Values(key)`, `Flatten() []string`.
- [x] `narration.GameContext`: a per-game fold updated by `Observe(env)` after each event. It tracks hits and strikeouts per team, per player and per half-inning, the last lead holder, pitch count per pitcher, and the lineup/bench directory. It feeds milestone and situation tags.
- [x] Tagger `Tag(env events.Envelope, prev events.StateSnapshot, gc *GameContext) Tags`, built from a **registry of tag functions** (`[]TagFunc`) so later stories (E4b.5, E10.x, E9.4) add tags without touching the core.
- [x] Tag keys and value enums (the validator, E4.2, rejects unknown keys and values):

  | Key | Values | Source |
  |---|---|---|
  | `hit_type` | `grounder`, `liner`, `fly`, `popup` | payload `hitType` mapped (`ground_ball`→`grounder`, `line_drive`→`liner`, `fly_ball`→`fly`) |
  | `quality` | `weak`, `topped`, `under`, `flare`, `solid`, `barrel` | payload |
  | `direction` | `pull`, `center`, `oppo` | spray + batter's effective side (switch hitters vs pitcher's hand); \|spray\| < 15° = center |
  | `zone` | the E2.5 zone enum | payload `zone` |
  | `distance_band` | `short` (< 200 ft), `medium` (200–329), `deep` (330–399), `very_deep` (400–439), `moonshot` (≥ 440) | payload `distance` when present |
  | `count` / `count_after` | `"0-0"` … `"3-2"` | pitch `countBefore` / `countAfter`, else pre/post state |
  | `pitch_kind` | `four_seam`, `sinker`, `cutter`, `slider`, `curve`, `changeup`, `splitter`, `knuckle` | pitch payload |
  | `outs` / `outs_after` | `"0"`–`"3"` | pre/post state |
  | `runners_on` | `"0"`–`"3"` | pre-event bases |
  | `half` / `inning_phase` | `top`/`bottom`; `early` (1–3), `middle` (4–6), `late` (7–9), `extras` | post state |
  | `situation` (multi) | `bases_empty`, `runners_on`, `risp`, `bases_loaded`, `two_outs`, `two_strikes`, `full_count`, `late_close` (inning ≥ 7, \|margin\| ≤ 1), `walkoff_chance` (bottom ≥ 9th, home not ahead, winning run on base or at bat), `rbi_opportunity` (runner on 2B/3B, < 2 outs or any RISP), `inning_over` (outs_after = 3), `lead_change`, `go_ahead`, `game_tying`, `walk_off` (home team takes the lead in the bottom of the 9th or later), `blowout` (margin ≥ 7) | pre/post state, GameContext |
  | `milestone` (multi) | `first_hit_of_game` (first hit by either team), `team_first_hit`, `player_first_hit` (player's first hit today), `third_k_of_inning`, `k_count_<n>` for a pitcher's 5th/10th/15th K | GameContext |
  | `margin` (multi) | `diving`, `close_play`, `close_play_at_plate`, `off_wall`, `infield_fly` | payload flags (E2b.2–E2b.4, E2b.7) |
  | `weather` (multi) | `dome`, `hot`, `cold`, `windy_out`, `windy_in` | `state.weather` (E10.1–E10.3) |
  | `end_reason` | `regulation`, `walk_off`, `extra_innings` | `game_end` payload |
  | `subtype` | custom subtypes | `custom` payload `subtype` |

  Situation tags describe the situation **when the event happened** (pre-event state), except `inning_over`, `lead_change`, `go_ahead`, `game_tying` and `walk_off`, which describe the result.
- [x] `Tags.Flatten()` emits `situation`, `milestone` and `margin` values for the envelope `tags` field.
- [x] Export `narration.TagSchema()` (keys → allowed values) for the validator (E4.2) and docs.
- [x] Document every tag in `docs/narration.md` (or a section in `docs/events.md`).

## Out of scope

- Template filtering and selection: [E4.3](E4-03-selector.md).
- Extra milestone detectors (immaculate inning, no-hitter through N, cycle watch): [E4b.5](E4b-05-situational-color-milestones.md).
- Producing `margin`/`distance`/`weather` payload fields: E2b.2–E2b.4, E10.1–E10.3.

## Technical notes

- **Packages / files:** `internal/narration/tags.go`, `internal/narration/tagger.go`, `internal/narration/gamecontext.go`, `internal/narration/tagschema.go`, `internal/narration/tagger_test.go`.
- **Interfaces / types:**
  ```go
  type Tags map[string][]string
  type TagFunc func(env events.Envelope, prev events.StateSnapshot, gc *GameContext, t Tags)
  type Tagger struct { funcs []TagFunc }
  func NewTagger(extra ...TagFunc) *Tagger
  func (tg *Tagger) Tag(env events.Envelope, prev events.StateSnapshot, gc *GameContext) Tags
  func NewGameContext(dir Directory) *GameContext
  func (gc *GameContext) Observe(env events.Envelope)   // call AFTER tagging the same event
  ```
- **Gotchas:**
  - Order matters: tag with the context **before** the event, then `Observe` it. Otherwise "first hit" never fires.
  - Payload access: decode via the typed payload from `events.Decode` / type switch, not via `map[string]any`.
  - Must be deterministic and allocation-light (runs for every event, also during E3.4 fast-forward). Value slices are sorted.
  - The narration package must not import `engine` internals beyond `internal/engine/events` and `internal/domain`.

## Acceptance criteria

- [x] Table-driven tests for every tag key with hand-built envelopes (at least one positive and one negative case per value).
- [x] `ball_in_play` with `hitType: line_drive`, `quality: solid`, spray −22.5 for a right-handed batter yields `hit_type: liner`, `quality: solid`, `direction: pull`.
- [x] A 1-1 called strike yields `count: "1-1"`, `count_after: "1-2"`, and `situation` contains `two_strikes` only when the pre-event count already had two strikes. A strike three on 1-2 yields `count: "1-2"` on both the `pitch` and the `strikeout` event; `count_after` never contains a 3-strike or 4-ball count.
- [x] The first `hit` of a game gets `milestone: first_hit_of_game`; the second does not. The third strikeout in one half-inning gets `third_k_of_inning`.
- [x] Bottom of the 9th, tie game, runner on 2B: `walkoff_chance`, `risp`, `late_close` are present.
- [x] Envelope `tags` contain the flattened values merged with engine tags, sorted and deduped.
- [x] Running the tagger over a full simulated game twice gives identical tags (no RNG, no map-order dependence).
- [x] `TagSchema()` lists every key/value the tagger can produce (test: tag 1,000 simulated games and assert every produced value is in the schema).

## Test plan

- Unit tests per tag function; GameContext tests feeding scripted event sequences.
- Property test over simulated games (headless engine, E2.8/E3.3): schema conformance and determinism.
- `go test ./internal/narration -run Tag`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
