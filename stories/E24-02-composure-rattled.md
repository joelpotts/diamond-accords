# E24.2 — Composure: Rattled

| Field | Value |
|---|---|
| **Epic** | E24 — Pressure & Form |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | — |
| **Blocks** | E19.2, E21.4, E21.5, E22.2, E24.5 |
| **Plan refs** | M5 plan §1 (Unread attributes), §8.1, §10, §15 |
| **Area** | engine |
| **Status** | Done |

## User story

As a fan, I want a pitcher who gets knocked around to come apart a little, and a composed pitcher to shrug it off, with the broadcast saying when a pitcher is rattled and when they settle down, so that Composure matters and a bad inning has a story.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **Built as specified:** `pitch.rattle` (composureK removed; an old `sim.yaml` with it fails with `pitch.composureK: unknown key`), `RattleConstants` validated as listed, `internal/engine/rattle.go` (`rattle.observe`, `load`, `halfEnd`, `rattleShift`, plus `shield` and `cross` for the thresholds), `Game.rattle [2]rattle`, `PitchView.PitcherShift`, the resolver adding it to Control and Movement with no Composure read, `pitcher_rattled`/`pitcher_settled` with `{pitcherId}`, `composure.yaml`, `engine.CodeVersion` 0.10.0.
- **calmBonus is 2.3,** not `k × mean load` rounded (2.25). At 2.25 the all-average league's mean shift was +0.033 but pitchers at Composure 45..55 in a normal league averaged −0.130, outside the ±0.1 criterion; 2.3 gives +0.086 and −0.079, both inside. Measurements in `docs/calibration.md`; `TestRattleNeutralOnAverage` checks both (±0.1 at `RATTLE_GAMES=20000`, ±0.25 at its default 2,000 games).
- **`observe` is called from `Game.emit`, not `Game.record`:** without hooks `emit` bypasses `record`. Same events, every engine event once.
- **`PitcherShift` is set in `Game.pitch`, right before `ResolvePitch`, not in `pitchView`:** `pitchView` also builds the pickoff, steal and wild-pitch views, and a Composure read there tagged `ability_active:bases_loaded_calm` on pickoffs and later pitches that the modifier didn't affect. Only the pitch model reads the shift.
- **The threshold check reads Composure with a new `Roster.Peek` / `mods.Table.Peek`** (Eff without marking the modifier as having changed a roll): it decides only the broadcast, so it mustn't tag `plate_appearance_start` as ability-active.
- **"Immediately before a `plate_appearance_start`"** means with only that PA's hook events between: the check runs before the PA-start hooks, as decided, so an ability announced at PA start comes after it (the ability report's extractor relies on the announcement being right before the PA start). `enginetest.Checker` enforces placement, the reset count and alternation over the 10,000-game invariant run.
- **Worked example:** the table's last row has B at +1.05; `1.8 − 0.6 × 1.875` is 0.675 (A's −1.0 is −1.0125 rounded). `TestRattleWorkedExample` checks the computed values.
- **Fallback lines** `fallback.pitcher_rattled` / `fallback.pitcher_settled` added (every type needs one); `internal/realtime` summary goldens and the `internal/engine/events` envelope goldens gained the two types (the existing goldens' seqs moved with the catalog).
- **Tests that the new games exposed, not caused:** the ability report's extractor missed a runner thrown out on a hit in a game's last PA (it now closes the last PA with `game_end`'s state); `TestGrudgeHolderInGames` treated a bunt (which reads Bunting) as a swing; `TestOutcomeNarrationInGames` didn't allow a go-ahead line to tell a grand slam; `TestFieldingSpread` at 150 games gave 1.47× errors against a 1.5× bound (1.60× over 1,500 games), now 300 games.
- **Results:** Composure 10 allows +0.48 ± 0.08 runs per 9 more than Composure 90 (4,000 paired games); about 3 rattled calls a game; `make calibrate` within half tolerance (BA .246 → .245, K% 22.1 → 22.1, BB% 8.4 → 8.3, R/G 4.43 → 4.48); Bases-Loaded Calm now flags *weak* in the A/B report.
- **Goldens:** every engine golden differs from the first ball in play (seq 6-8) and now has 1-4 `pitcher_rattled` each, each right before a `plate_appearance_start`; seed 34 still goes to extras. Web fixture, gearless golden (691 → 710 events), narration golden (`pitcher_rattled#0.4@composure.yaml` at event 143) and `committedVersion` `0.10.0+0ecd84d060cb` regenerated.

Composure is read today in one place: with runners in scoring position the pitcher's Control and Movement move by `(Composure − 50) × 0.2`. M5 hands out Composure to pitchers through items (E19.2), the Grudge (E21.4) and the Underdog's Chip on the Shoulder (E21.5). The product owner chose a new mechanic, **Rattled**, to replace that rule.

### Product decisions (already made, 2026-11-26)

- The pitcher has a hidden **per-game rattle level**: engine state, deterministic.
- It **rises** when things go wrong for the pitcher: a hit, a walk or HBP, a run scoring, an error behind them, and a home run (more).
- It **falls** with each out recorded, and **partly resets between innings**.
- While rattled, the pitcher's effective **Control and Movement drop**. High **Composure shrinks the drop**: low Composure spirals, high Composure shrugs it off.
- Today's runners-in-scoring-position rule is **replaced**: runners in scoring position become one input that raises the rattle **while they're on**.
- Constants in `config/sim.yaml`.
- Narration colour when a pitcher becomes rattled ("visibly rattled") and when they recover ("settles down"), visible in the play-by-play **without exposing hidden values**.
- The league line should barely move: tune so the **average pitcher's average effect is about neutral**.
- Composure stays a **pitcher-only** attribute.

### How it works today

- **The rule being replaced** (`internal/engine/pitch/resolver.go:52-58`):

  ```go
  control, movement := eff(v.PitcherID, domain.Control), eff(v.PitcherID, domain.Movement)
  if v.Bases[1] != "" || v.Bases[2] != "" { // runners in scoring position
      adj := (eff(v.PitcherID, domain.Composure) - 50) * c.ComposureK
      control += adj
      movement += adj
  }
  ```

  `control` feeds the zone rate and HBP; `movement` feeds the swing and contact terms (`ZoneProb`, `SwingProb`, `HBPProb`, the contact diff). These are the only reads of Control, Movement and Composure in `internal/engine` (non-test).
- **The constant:** `pitch.composureK: 0.2` (`config/sim.yaml:48-49`), `PitchConstants.ComposureK` (`internal/engine/constants.go:93-95`), validated at `constants.go:592`. Documented in `internal/engine/README.md:219`.
- **The views.** `PitchView` (`internal/engine/resolver.go:151-167`), built per pitch by `Game.pitchView` (`internal/engine/game.go:666-678`).
- **The pitcher's counters.** `state.PitcherState` (`internal/engine/state/state.go:53-61`): `ID, PitchCount, BattersFaced, OutsRecorded, RunsAllowed`, one pitcher a side for the whole game (README assumption 4: no subs).
- **Every engine event goes through `Game.record`** (`game.go:225-254`), which tags it and calls `g.em.Emit`. Hits are `hit` (single, double, triple; `events.Hit`, `internal/engine/events/payloads.go:315`), home runs `home_run` (`payloads.go:326`, not also a `hit`, `game.go:1154-1159`), plus `walk`, `hit_by_pitch`, `error`, `run_scored`, `out`, `strikeout`, `caught_stealing`, `pickoff_attempt`.
- **Plate appearances** start in `Game.paStart` (`game.go:623-630`): PA-start hooks, then `plate_appearance_start`. Half-innings end in `Game.halfEnd` (`game.go:632-649`).
- **Event types** live in `internal/engine/events/payloads.go:17-59`; `make generate` regenerates `docs/events.md` and `web/src/types/events*.ts`. `events.SchemaVersion = 1` (`internal/engine/events/event.go:25`): bumped only for incompatible payload changes. The web feed shows any event that has a narration line (`web/src/game/feedModel.ts:74-110`).
- **Narration:** templates keyed by event type (e.g. `content/narration/running.yaml`), with each type's template fields listed in `internal/narration/data.go` (e.g. `events.TypeWildPitch: {"Runner", "Catcher"}`, line 355).
- **Composure modifiers in content:** Bases-Loaded Calm (`content/abilities/starter.yaml`, Composure +12 and Control +5 with the bases loaded, `ThisPitch`), Lighter Vigil (flavor, Composure +5 for the half-inning). Planned: the Grudge (+6), Chip on the Shoulder (E21.5).

### Decisions

- **Decision: rattle level `R` and load `L`.** `R` is per pitcher, starts at 0, lives in the engine (`Game`, not `GameState`), never below 0, never above `max`. The **load** used on a pitch is `L = min(R + risp × [runner on 2nd or 3rd], max)`: runners in scoring position raise it only while they're on. No randomness at all.
- **Decision: what moves R.** Updated in `Game.record` after each engine event, for the pitcher of the team in the field:

  | Event | Change |
  |---|---|
  | `hit` (single, double, triple) | `+hit` (1.0) |
  | `home_run` | `+homeRun` (2.5), plus `+run` for each run it scores |
  | `walk`, `hit_by_pitch` | `+walk` (1.0) |
  | `error` by the fielding team | `+error` (0.5) |
  | `run_scored` (any run while they pitch, earned or not) | `+run` (1.0) |
  | each out recorded (from the `OutsRecorded` counter, so a double play is two) | `−outRelief` (0.75) |
  | the end of each half-inning the pitcher fielded | `R × inningCarry` (0.5) |

  Wild pitches, passed balls and steals don't move R by themselves (a run that scores on one still does). Outs come from the counter rather than event types so every way of getting an out (strikeouts, force plays, caught stealing, pickoffs) counts once.
- **Decision: the shift.** On every pitch the pitcher's effective Control and Movement both move by

  ```
  shield = clamp((100 − Composure) / 50, 0, 2)      // Composure 50 -> 1, 80 -> 0.4, 100 -> 0, 20 -> 1.6
  shift  = calmBonus − k × L × shield               // k = 1.5
  ```

  with effective Composure (so Composure modifiers count). `calmBonus` is a constant, the same for every pitcher, set so that an **average (Composure 50) pitcher's mean shift over a game is 0** (see Scope §5). Its consequences: a calm pitcher (L = 0) gets `+calmBonus`; a heavily rattled one loses up to `k × max × shield − calmBonus`. Composure only scales the drop, so **more Composure never lowers the shift**, and **more load never raises it**.
- **Decision: why a constant bonus rather than retuning the base rates.** The old rule was zero on average; the new one is a drop that's always there to some degree. A single, documented `calmBonus` cancels it on average for the average pitcher without touching the calibrated `base` values, and keeps both monotonicity properties.
- **Decision: the shift is added after `Eff`, unclamped and unrounded,** exactly as the Composure rule was. The engine computes it and passes it in the view (`PitchView.PitcherShift`); the resolver adds it to Control and Movement.
- **Decision: narration through two new engine events, `pitcher_rattled` and `pitcher_settled`,** with the payload `{pitcherId}` only. They're checked at the start of each plate appearance, before the PA-start hooks, on the **felt load** `F = L × shield` (so a high-Composure pitcher rarely looks rattled, and Composure 100 never does): when `F ≥ rattledAt` (4.0) and the pitcher isn't marked rattled, emit `pitcher_rattled` and mark them; when they're marked and `F ≤ settledAt` (2.0), emit `pitcher_settled` and unmark them. The gap between the two thresholds stops the broadcast flipping back and forth. A separate event (rather than a flag on `plate_appearance_start`) gets its own narration line in the play-by-play and only appears on a change. No number is ever in an event: the events say only that a threshold was crossed. Additive event types don't need a `SchemaVersion` bump.
- **Decision: not exposed to hooks or conditions in this story.** `R` stays engine-private; abilities can't read it yet. A later story can add `actor.IsRattled` if content wants it.

## Scope

### 1. Constants

- [ ] `config/sim.yaml`: remove `composureK` and its comment from `pitch:`, add:

  ```yaml
    # Rattled (E24.2), replaces composureK. Each pitcher has a rattle level R
    # (0..max): hits, walks, HBP, errors behind them, runs and home runs raise
    # it, outs lower it, and it's multiplied by inningCarry after each
    # half-inning they pitch. The load L = min(R + risp if a runner is on 2nd
    # or 3rd, max). Control and Movement move by
    #   calmBonus - k x L x clamp((100 - Composure)/50, 0, 2).
    # calmBonus makes the average pitcher's mean shift 0 (measured, E24.2).
    # The broadcast calls a pitcher rattled when L x shield reaches rattledAt
    # and settled when it falls to settledAt.
    rattle:
      hit: 1.0
      homeRun: 2.5
      walk: 1.0        # walks and hit by pitch
      error: 0.5
      run: 1.0
      outRelief: 0.75
      inningCarry: 0.5
      risp: 1.0
      max: 6
      k: 1.5
      calmBonus: 1.8   # placeholder: set from the measurement in E24.2 §5
      rattledAt: 4.0
      settledAt: 2.0
  ```

- [ ] `internal/engine/constants.go`: drop `ComposureK`; add `Rattle RattleConstants \`yaml:"rattle" json:"rattle"\`` to `PitchConstants`. `Validate`: every value finite; `hit, homeRun, walk, error, run, outRelief, risp, k, calmBonus >= 0`; `0 <= inningCarry <= 1`; `max > 0`; `0 < settledAt < rattledAt <= max`.

### 2. The rattle state

- [ ] `internal/engine/rattle.go` (new):

  ```go
  // rattle is one pitcher's rattle level (E24.2). Hidden: never in events,
  // state snapshots or hook contexts.
  type rattle struct {
      level    float64 // R, 0..max
      rattled  bool    // pitcher_rattled emitted, pitcher_settled not yet
      outsSeen int     // PitcherState.OutsRecorded when last updated
  }

  // observe updates r after an event, for the pitcher of the fielding team.
  func (r *rattle) observe(c RattleConstants, p events.Payload, outsNow int)

  // load is L for the current bases.
  func (r *rattle) load(c RattleConstants, risp bool) float64

  // rattleShift is the Control and Movement shift for a load and an
  // effective Composure.
  func rattleShift(c RattleConstants, load, composure float64) float64
  ```

  `Game` gets `rattle [2]rattle`, indexed by the fielding side.
- [ ] `Game.record`: after `g.em.Emit`, call `g.rattle[g.s.Fielding()].observe(...)` with the payload and `g.s.Pitcher[g.s.Fielding()].OutsRecorded`. `observe` applies the table above, clamps to `[0, max]`, and counts outs as `outsNow − outsSeen`.
- [ ] `Game.halfEnd`: before `StartNextHalf`, multiply the fielding side's `level` by `inningCarry`.
- [ ] `Game.paStart`: before the `PlateAppearanceStart` dispatch, compute `L` and `F = L × shield` for the fielding pitcher; emit `pitcher_rattled` or `pitcher_settled` per the thresholds; update `rattled`.

### 3. The shift

- [ ] `PitchView` gains `PitcherShift float64 // added to the pitcher's effective Control and Movement (E24.2)`. `Game.pitchView` computes it with `rattleShift(c, load, g.roster.Eff(pitcher, domain.Composure))`.
- [ ] `pitch/resolver.go:52-58` becomes

  ```go
  control := eff(v.PitcherID, domain.Control) + v.PitcherShift
  movement := eff(v.PitcherID, domain.Movement) + v.PitcherShift
  ```

  and nothing else in the resolver reads Composure.

### 4. Events and narration

- [ ] `internal/engine/events/payloads.go`: `TypePitcherRattled Type = "pitcher_rattled"` and `TypePitcherSettled Type = "pitcher_settled"`, payloads `PitcherRattled{PitcherID}` and `PitcherSettled{PitcherID}` (`json:"pitcherId" doc:"the pitcher"`), importance 1. Doc strings: "the pitcher crossed the rattled threshold (E24.2); no values are exposed". `make generate`.
- [ ] `internal/narration/data.go`: both types use the field `Pitcher`.
- [ ] `content/narration/composure.yaml` (new):

  ```yaml
  # Style guide: README.md in this directory.
  #
  # A pitcher becoming rattled and settling down again (E24.2). Say only that
  # it happened; never why in numbers.

  - key: pitcher_rattled
    text:
      - "{{.Pitcher.Last}} is visibly rattled."
      - "{{.Pitcher.Last}} walks a slow circle around the mound."
      - "{{.Pitcher.Last}} looks shaken out there."
      - "That is not a comfortable look on {{.Pitcher.Last}}."
      - "{{.Pitcher.Last}} takes a long breath. It doesn't seem to help."
      - "The Arbiter hands over a new ball. {{.Pitcher.Last}} stares at it like it did something."

  - key: pitcher_settled
    text:
      - "{{.Pitcher.Last}} settles down."
      - "{{.Pitcher.Last}} looks composed again."
      - "Whatever was bothering {{.Pitcher.Last}}, it's gone now."
      - "{{.Pitcher.Last}} has found a rhythm again."
      - "{{.Pitcher.Last}} is breathing easy on the mound."
  ```

- [ ] Stats ignore both types: check that the box score (`internal/stats`), E18.1's counters if present, and the web replay tally don't count them (a test feeds them through the box score).

### 5. Neutral on average

- [ ] Add an internal measurement (a test helper or a `simcli calibrate` debug line, not a public stat) that averages `L × shield` over every pitch of an average-league run. Set `calmBonus = k × mean(L × shield)` for Composure 50 (shield 1), rounded to 0.05. Because the bonus changes outcomes, rerun once with the new value and keep the second number (record both in `docs/calibration.md`).
- [ ] Check: the average pitcher's mean `shift` over the 20,000-game run is within ±0.1 of 0.

#### Worked example (one half-inning)

`k` 1.5, `calmBonus` 1.8 (the placeholder), `risp` 1, `max` 6, thresholds 4 and 2. Two pitchers face the same events: A has Composure 50 (shield 1.0), B Composure 80 (shield 0.4).

The pitcher ended the 3rd at R 2.0; carried over, R = 1.0 at the top of the 4th.

| Moment | Event | R after | Bases | L at next PA | Shift A | Shift B | Broadcast |
|---|---|---|---|---|---|---|---|
| PA 1 starts | | 1.0 | empty | 1.0 | +0.3 | +1.2 | |
| | single | 2.0 | 1st | | | | |
| PA 2 starts | | 2.0 | 1st | 2.0 | −1.2 | +0.6 | |
| | walk | 3.0 | 1st, 2nd | | | | |
| PA 3 starts | | 3.0 | 1st, 2nd | 4.0 | −4.2 | −0.6 | A: `pitcher_rattled` (F = 4.0); B's F is 1.6, nothing |
| | double, two runs score | 6.0 (3.0 +1 +1 +1) | 2nd | | | | |
| PA 4 starts | | 6.0 | 2nd | 6 (capped) | −7.2 | −1.8 | |
| | strikeout | 5.25 | 2nd | | | | |
| PA 5 starts | | 5.25 | 2nd | 6 (capped) | −7.2 | −1.8 | |
| | groundout, runner to 3rd | 4.5 | 3rd | | | | |
| PA 6 starts | | 4.5 | 3rd | 5.5 | −6.45 | −1.5 | |
| | flyout, third out | 3.75 | | | | | |
| Half ends | × 0.5 | 1.875 | | | | | |
| Top 5th, PA 1 starts | | 1.875 | empty | 1.875 | −1.0 | +1.05 | A: `pitcher_settled` (F = 1.875) |

(Shift A = 1.8 − 1.5 × L; shift B = 1.8 − 0.6 × L. B's felt load peaks at 6 × 0.4 = 2.4, so the broadcast never calls B rattled.) Pitcher A was 7 points down on Control and Movement for three batters; B never lost more than 1.8. In practice A's worse pitches would also feed more hits and walks: that's the spiral.

### 6. Version, goldens, calibration, docs

- [ ] Bump `engine.CodeVersion` to the next minor, `Rattled replaces the Composure rule (E24.2)`.
- [ ] Regenerate engine goldens on purpose and review: games differ from the first pitch on (the calm bonus applies at once). Then `go test ./internal/games -run TestWebFixture -update`, the narration golden and any other game-playing golden.
- [ ] `make calibrate-smoke` must pass; record `make calibrate` before and after in `docs/calibration.md` (K%, BB%, BA, R/G should each move within half their tolerance). If one doesn't, adjust `calmBonus` first (it's the lever for "neutral"), never the tolerances or the seed.
- [ ] Rerun `simcli abilities-report --abilities bases_loaded_calm,strikeout_artist,grudge_holder --games 4000` and record: Bases-Loaded Calm's Composure +12 now shrinks the drop instead of adding a flat +2.4.
- [ ] Docs: `internal/engine/README.md` (replace the Composure line at 219 with a "Rattled (E24.2)" section: the table, the formula, the thresholds, the events); `docs/events.md` via `make generate`; `docs/narration.md` (the two new keys and their field); `docs/calibration.md`; `internal/domain/attributes.go:110`, Composure's description becomes `"Pitchers: how much a bad inning rattles them (high shrugs it off)"`.

## Out of scope

- Composure for batters: it stays a pitcher attribute (Clutch is the batter's, E24.1).
- Showing rattle levels anywhere (admin, API, UI): hidden. A debug print in `simcli` is allowed but not required.
- Exposing rattle to abilities' conditions (`actor.IsRattled`): a later story if content needs it.
- Clutch (E24.1), daily form (E24.3), scaled abilities (E24.4, E24.5).

## Technical notes

- **Packages / files:** `internal/engine/rattle.go` (new), `internal/engine/game.go`, `internal/engine/resolver.go`, `internal/engine/constants.go`, `internal/engine/version.go`, `internal/engine/pitch/resolver.go`, `internal/engine/events/payloads.go`, `internal/narration/data.go`, `content/narration/composure.yaml` (new), `config/sim.yaml`, `internal/domain/attributes.go`, docs.
- **Determinism:** no randomness; R depends only on the events, which depend on the seed. No new stream, no change to any stream's draw count. Same seed, same game.
- **Replays and recovery:** R is rebuilt by replaying from the start, like every other piece of engine state. Nothing is stored.
- **Hidden values:** R, L and the shift never reach events, `StateSnapshot`, hook contexts or the API. The two events carry only the pitcher's ID.
- **Purity:** all in `internal/engine/**`.
- **Interaction with E24.1 and E24.3:** independent. Daily form can move a pitcher's Composure for the game (E24.3); Clutch is batter-only (E24.1). If E24.1 has landed, keep `pressure:` and `rattle` separate; the "pressure PA" is not a rattle input.

## Acceptance criteria

- [ ] `rattleShift` is non-decreasing in Composure (1..100) for every load in 0..max, and non-increasing in load for every Composure (table and property test). Composure 100 gives `calmBonus` whatever the load.
- [ ] `observe` never lowers R on `hit`, `home_run`, `walk`, `hit_by_pitch`, `error` or `run_scored` (property test over random event sequences), never raises it on an out, and keeps it within `[0, max]`.
- [ ] A double play lowers R by `2 × outRelief`; a home run with two on raises it by `homeRun + 3 × run`.
- [ ] The worked example's table is reproduced by a test that feeds those events to `rattle` and computes the loads and shifts.
- [ ] A Composure-100 pitcher never gets `pitcher_rattled`; `pitcher_rattled` and `pitcher_settled` alternate (never two of the same in a row for one pitcher), appear only immediately before a `plate_appearance_start`, carry only `pitcherId`, and are narrated from the new keys.
- [ ] The resolver no longer reads Composure; `pitch.composureK` is gone (an old `sim.yaml` with it fails to load with the key's path).
- [ ] Over 4,000 paired average-league games, a pitcher at Composure 90 allows fewer runs per 9 than the same pitcher at Composure 10 (95% CI of the paired difference excludes 0).
- [ ] The average pitcher's mean shift is within ±0.1 of 0 over the calibration run; `make calibrate-smoke` passes.
- [ ] `engine.CodeVersion` bumped; goldens regenerated and reviewed; determinism and invariants pass.

## Test plan

- `go test ./internal/engine/... -count=1` (new `rattle_test.go`).
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- `go test ./internal/engine -run Golden -update`, review; `go test ./internal/games -run TestWebFixture -update`.
- `make generate` (event types), then `go test ./internal/narration -count=1` (golden, `-update` on purpose).
- `make calibrate-smoke`; `make calibrate`.
- `go run ./cmd/simcli abilities-report --abilities bases_loaded_calm,strikeout_artist,grudge_holder --games 4000`.
- `go run ./cmd/simcli game --seed 42` and read a game with a rattled pitcher.
- Web: `cd web && npm test` (the generated types and the feed fixture).
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
