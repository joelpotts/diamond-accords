# E24.1 — Clutch in pressure situations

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

As a fan, I want a player's Clutch to matter in the big moments (late in a close game, or two outs with a runner in scoring position) so that clutch hitters come through more often, and the Clutch boosts from items, gear, flavor events and team abilities do something on the field.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **Built as specified:** `GameState.Pressure` and `IsPressure`, set in `paStart` before the PA-start hooks and cleared in `endPA` and `halfEnd`; `CondState.Pressure`; `pressure.clutchK: 0.30`; `PitchView`/`PlayView` `Pressure` and `ClutchShift` with `BatterEff`; the four reads (Eye twice, Contact, Power) through it. Also a pure `engine.ClutchShift(clutch, k)` the game uses, so the arithmetic is testable. `engine.CodeVersion` 0.9.0.
- **"A Clutch +10 modifier moves the shift by exactly 1.0"** assumed `clutchK` 0.10; at the decided 0.30 it's 3.0, and the test checks 3.0 (`TestBatterEff`).
- **"OBP and SLG in pressure PAs"** are measured per pressure PA (on-base events and total bases per PA, not per AB), paired per game: +0.145 ± 0.005 on-base and +0.367 ± 0.012 total bases (4,000 average-league games, Clutch 100 vs 1).
- **Goldens:** engine seeds 1 and 4 changed only the engine version; seeds 2, 3 and 34 first differ inside a pressure PA (seq 127, 252 and 110), never before the game's first pressure PA (seed 3's first pressure PA, at seq 25, changed no roll). The web game fixture changed only the version (box score identical). The narration golden's game first differs at event 342 (a double became a single). `internal/games/testdata/gearless.golden` changed its event stream (690 to 691 events, snapshot and hooks unchanged): that game has a pressure PA. `simcfg`'s committed version is `0.9.0+70de07fa6c4b`.
- **Calibration:** `make calibrate-smoke` prints the same metrics as `main`. The generated league (20,000 games) is unchanged at three decimals. Recorded in `docs/calibration.md`.
- **A/B:** Moonshot fires about 0.002 times a game, so its report doesn't move. Chant War's and Lighter Vigil's "active" counts (events their modifiers fed into a roll) rose from 0.00 to 1.51 and from 3.35 to 12.97 a game; `docs/flavor.md` updated.
- **The missing-key test** misspells the key (`pressure.clutchK: missing`): removing the section's only line leaves an empty `pressure:`, which is reported at the section's path.

The engine reads 22 of the 28 hidden attributes today. Clutch is one of the six it never reads, so every Clutch modifier in the game is decoration. M5 hands out Clutch through offseason items (E19.2), gear (E20.1) and team abilities (E21.4, E21.5). This story makes Clutch a real, small batting mechanic. It must land **before** item tuning (E22.2).

### Product decisions (already made, 2026-11-26)

- **Pressure PA.** A plate appearance is a pressure PA when:
  - the inning is 7 or later **and** the batting team's score margin is between −1 and +1 (tied, up one or down one), **or**
  - there are **2 outs and a runner in scoring position** (on second or third).
- **The effect.** In a pressure PA the batter's effective **Contact, Power and Eye** each move by `(Clutch − 50) × ClutchK`. `ClutchK` lives in `config/sim.yaml`, value **0.30**: ±15 at the extremes (Clutch 100 gives +15, Clutch 1 gives −14.7). Decided 2026-11-26: at 0.10 the Clutch boons were too small to notice (the Grudge's Clutch +6 would be worth +0.6). E22.2 tunes it from here.
- **Symmetric around 50.** Generated Clutch has mean 50 (SD about 12, `internal/domain/gen/player_test.go:102`), so the league average doesn't move.
- **Through effective values.** The shift uses the batter's **effective** Clutch, so Clutch modifiers from abilities, flavor and team abilities now count. Moonshot's crowd frenzy (Clutch +5 for the team, the half-inning) does nothing today; after this story it adds +0.5 to Contact, Power and Eye in that team's pressure PAs.
- Composure is **not** changed here (E24.2 is being designed separately). Clutch is a **batter** attribute only: it never touches the pitcher.

### How it works today

- **Effective values.** `PlayerSource` (`internal/engine/resolver.go:88-102`): every roll reads attributes through `Eff(id, attr)`, never `Player(id).Attrs`. `Roster.Eff` (`resolver.go:128-139`) returns the base value, or `mods.Table.Attr` (`internal/engine/mods/table.go:308-331`) when the game has hooks: base plus active modifiers, clamped to the attribute's range, **unrounded** ("Values aren't rounded: the probability formulas take floats", `docs/abilities.md`, "Effective values").
- **The one situational shift that exists**, Composure (`internal/engine/pitch/resolver.go:52-58`):

  ```go
  control, movement := eff(v.PitcherID, domain.Control), eff(v.PitcherID, domain.Movement)
  if v.Bases[1] != "" || v.Bases[2] != "" { // runners in scoring position
      adj := (eff(v.PitcherID, domain.Composure) - 50) * c.ComposureK
      control += adj
      movement += adj
  }
  ```

  It's added after `Eff`, unclamped and unrounded. `ComposureK` is `pitch.composureK: 0.2` (`config/sim.yaml:48-49`; `PitchConstants.ComposureK`, `internal/engine/constants.go:93-95`; validated at `constants.go:592`).
- **Where the batter's Contact, Power and Eye are read** (every non-test read in `internal/engine`):
  - `pitch/resolver.go:76`: Eye, in `SwingProb` (swing or take).
  - `pitch/resolver.go:93`: Eye, in the bunt pull-back when the batter squared around.
  - `pitch/resolver.go:120`: Contact, for the contact roll and contact quality.
  - `bip/resolver.go:74` (`BIPInput`): Power (and Gap) for the batted ball's exit velocity.
- **The views.** `PitchView` (`resolver.go:151-167`) and `PlayView` (`resolver.go:200-212`) are what the resolvers see. The engine builds them in `Game.pitchView` (`internal/engine/game.go:666-678`, once per pitch) and `Game.contactMade` (`game.go:986-992`, from the pitch's view).
- **Plate appearance boundaries.** `Game.paStart` (`game.go:623-630`) dispatches `PlateAppearanceStart` and emits `plate_appearance_start`. `Game.endPA` (`game.go:942`) and `Game.halfEnd` (`game.go:632`, for a PA cut short by a third out on the bases) end it.
- **The state.** `state.GameState` (`internal/engine/state/state.go:65-104`) has the inning, half, outs, bases and score. It is not the event contract: events carry `events.StateSnapshot` (built in `Game.snapshot`, `game.go:562`).
- **Conditions.** `mods.CondState` (`internal/engine/mods/cond.go:22-33`) already has `IsLateAndClose` (`cond.go:81`: inning ≥ 7 and the margin within one run) and `RunnersInScoringPosition`. Abilities and flavor conditions use the same struct (`effects.Env`).
- **Narration.** The tagger already derives `late_close`, `risp` and `two_outs` from each event's state (`internal/narration/tagger.go:222-262`).
- **Constants and version.** `config/sim.yaml` is loaded strictly by `internal/config/simcfg` (an unknown or missing key fails). `engine.Version` (`internal/engine/version.go`) hashes the parsed constants, so a new key changes the version by itself. `engine.CodeVersion` is `"0.8.0"` (`version.go:13`).
- **Who reads Clutch today:** nothing in `internal/engine`. Clutch modifiers exist in content: Moonshot (`content/abilities/starter.yaml`, team Clutch +5), and the flavor events Chant War and Lighter Vigil (`content/flavor/starter.yaml:68` and `:91`, Clutch +5 for the half-inning). `docs/flavor.md:117` says they "barely matter until the engine reads them".

### Decisions

- **Decision: pressure is decided once, when the PA starts, and holds for the whole PA.** The product definition is about a plate appearance, not a pitch. A steal, wild pitch or pickoff can change the outs, bases or score mid-PA; the PA keeps its status anyway. The engine stores it in a new `GameState.Pressure` field, set in `paStart` **before** the `PlateAppearanceStart` hooks run and cleared in `endPA` and `halfEnd`. Hooks and conditions see the same value the engine uses.
- **Decision: the shift is added after `Eff`, unclamped and unrounded, exactly like Composure.** There is no rounding in the effective-value code to copy (values stay floats). Contact 98 with Clutch 100 reads 103 in a pressure PA. The probability formulas are logistic or linear and handle it, as they already do for Composure.
- **Decision: the engine computes the shift; resolvers only add it.** `pitchView` computes `ClutchShift = (Eff(batter, Clutch) − 50) × ClutchK` when `GameState.Pressure` is set (else 0) and puts it in the view, so a `ThisPitch` Clutch modifier counts on that pitch. The resolvers don't need the constant. `PlayView` copies the pitch view's value.
- **Decision: `pressure.clutchK` gets its own section in `sim.yaml`**, not `pitch.`, because it also moves Power in the ball-in-play model.
- **Decision: no `pressure` flag on events.** Every event carries its state, and the narration tagger already derives `late_close`, `risp` and `two_outs` from it. A flag would duplicate state in the event contract, change `docs/events.md`, the generated TypeScript types and every golden, and give narration nothing it can't already see. If narration wants a `pressure` tag later, the tagger can derive it from the state in a few lines (out of scope here).

## Scope

### 1. The pressure state

- [x] `internal/engine/state/state.go`: add to `GameState`

  ```go
  // Pressure: the current plate appearance is a pressure PA (E24.1), decided
  // when it starts: the 7th inning or later with the score within one run,
  // or two outs with a runner on second or third. False between PAs.
  Pressure bool
  ```

  and a method that decides it from the state:

  ```go
  // IsPressure reports whether a plate appearance starting now is a
  // pressure PA (E24.1).
  func (s *GameState) IsPressure() bool {
      margin := s.Score[Home] - s.Score[Away]
      late := s.Inning >= 7 && margin >= -1 && margin <= 1
      risp := !s.Bases[1].Empty() || !s.Bases[2].Empty()
      return late || (s.Outs == 2 && risp)
  }
  ```

  The margin is symmetric, so "the batting team's margin between −1 and +1" is the same as `|home − away| ≤ 1`. Extra innings count (inning ≥ 7). `Pressure` is not added to `events.StateSnapshot`: the event contract doesn't change.
- [x] `internal/engine/game.go`: `paStart` sets `g.s.Pressure = g.s.IsPressure()` before `g.dispatch(hooks.PhasePlateAppearanceStart)`. `endPA` and `halfEnd` set it to false.
- [x] `internal/engine/mods/cond.go`: add `Pressure bool` to `CondState` (comment: "the current plate appearance is a pressure PA (E24.1); false between plate appearances"), filled from `s.Pressure` in `NewCondEnv`. Abilities, flavor and team abilities can now write `state.Pressure`. Add it to the condition tables in `docs/abilities.md` (both) and `docs/flavor.md`.

### 2. The constant

- [x] `config/sim.yaml`, a new top-level section after `chaos:`:

  ```yaml
  pressure: # E24.1
    # A pressure PA: the 7th inning or later with the score within one run,
    # or two outs with a runner in scoring position. In one, the batter's
    # Contact, Power and Eye move by (Clutch - 50) x clutchK (Clutch 100: +15).
    clutchK: 0.30
  ```

- [x] `internal/engine/constants.go`: `Pressure PressureConstants \`yaml:"pressure" json:"pressure"\`` in `Constants` (after `Chaos`), with `type PressureConstants struct { ClutchK float64 \`yaml:"clutchK" json:"clutchK"\` }`. `Validate`: `pressure.clutchK` finite and `>= 0` (0 turns the mechanic off). The constants hash picks it up, so the engine version changes by itself.

### 3. The shift in the views

- [x] `internal/engine/resolver.go`: add to both `PitchView` and `PlayView`

  ```go
  // Pressure: this is a pressure plate appearance (E24.1).
  Pressure bool
  // ClutchShift is added to the batter's effective Contact, Power and Eye:
  // (effective Clutch - 50) x pressure.clutchK in a pressure PA, else 0.
  ClutchShift float64
  ```

  and one method on each view, the only way resolvers read those three attributes for the batter:

  ```go
  // BatterEff is the batter's effective attribute with the pressure shift:
  // Contact, Power and Eye get ClutchShift; any other attribute is Eff.
  func (v PitchView) BatterEff(attr domain.AttrID) float64
  ```

  (and the same on `PlayView`).
- [x] `Game.pitchView` fills `Pressure` from `g.s.Pressure` and computes `ClutchShift` from `g.roster.Eff(batter, domain.Clutch)` and `g.setup.Constants.Pressure.ClutchK`. `Game.contactMade` copies both into the `PlayView`.
- [x] `internal/engine/pitch/resolver.go`: the four reads above use `v.BatterEff(...)` instead of `eff(v.BatterID, ...)` for Eye (lines 76 and 93) and Contact (line 120). Platoon (`VsLHP`/`VsRHP`), AvoidK, Bunting and every pitcher or fielder read stay as they are.
- [x] `internal/engine/bip/resolver.go:74`: `Power: v.BatterEff(domain.Power)`. Gap stays `Eff`.
- [x] No new random draws anywhere: each stream gets the same number of draws per pitch as before.

#### Worked example

Bottom of the 8th, home team down 3–4, one out, runner on first. The margin is −1 and the inning is 8, so `paStart` sets `Pressure = true`. The batter has base Clutch 78 and Contact 60, Power 55, Eye 48, and Lighter Vigil gave the team Clutch +5 this half-inning, so effective Clutch is 83. `ClutchShift = (83 − 50) × 0.30 = 9.9`. The resolvers read Contact 69.9, Power 64.9, Eye 57.9 on every pitch of this PA. A steal of second with the next pitch doesn't change anything (pressure was decided at the start). The next batter comes up with two outs and the runner on second: still a pressure PA.

Top of the 3rd, tied 0–0, two outs, bases empty: not a pressure PA. The shift is 0 whatever the batter's Clutch.

### 4. Version, goldens and calibration

- [x] Bump `engine.CodeVersion` to the next minor (`0.9.0` if this is the first E24 story to land, else one past the current), with a line in its comment: `Clutch in pressure PAs (E24.1)`.
- [x] Regenerate the engine goldens on purpose (`go test ./internal/engine -run Golden -update`) and review the diff: events differ only from the first pressure PA of each golden game on, never before it. Then any other golden that plays games (`internal/games` `TestWebFixture -update`, `internal/narration`, `internal/realtime`, `internal/calibration` testdata) with the same review.
- [x] **Calibration.** The average league (every attribute 50) has Clutch 50 everywhere, so the shift is exactly 0 and its games are bit-identical: `make calibrate-smoke` must print the same metrics as before this story (only the engine version in the header changes). Then measure the generated league before and after (`go run ./cmd/simcli calibrate --league generated --games 20000`) and record both lines in `docs/calibration.md`: BA, OBP and SLG should move by less than .006 (Clutch is symmetric; the bound is wider because `clutchK` is 0.30). A bigger move is a bug to find, not a number to tune.
- [x] **A/B.** `go run ./cmd/simcli abilities-report --abilities moonshot --games 4000` before and after: record Moonshot's numbers in `docs/abilities.md` (its Clutch part now counts, so its team deltas may grow slightly). `go run ./cmd/simcli flavor --n 2000`: update the paragraph in `docs/flavor.md:117` (Chant War's and Lighter Vigil's Clutch now count in pressure PAs).

### 5. Docs

- [x] `internal/engine/README.md`: a "Pressure (E24.1)" paragraph next to the Composure line (`README.md:219`): the definition, the shift, `pressure.clutchK`, decided at PA start.
- [x] `docs/abilities.md` "Effective values": the batter's Contact, Power and Eye get the pressure shift on top of `Eff` in pressure PAs; Clutch modifiers matter there.
- [x] `internal/domain/attributes.go:97`: Clutch's description becomes `"Contact, Power and Eye in pressure plate appearances (late and close, or two outs with RISP)"`. Check nothing golden prints descriptions; update it if something does.

## Out of scope

- Composure for pitchers or batters (E24.2, being designed). This story leaves `pitch.composureK` and its rule alone.
- Consistency and daily form (E24.3).
- Leadership, Stamina and Durability (E24.4).
- A `pressure` tag or new narration lines for pressure PAs (possible later; the tagger can derive it from the state).
- Tuning the Clutch amounts of the Grudge, Rally Caps, items or gear (E21.4, E21.5, E19.2, E20.1, then E22.2).

## Technical notes

- **Packages / files:** `internal/engine/state/state.go`, `internal/engine/game.go`, `internal/engine/resolver.go`, `internal/engine/constants.go`, `internal/engine/version.go`, `internal/engine/mods/cond.go`, `internal/engine/pitch/resolver.go`, `internal/engine/bip/resolver.go`, `config/sim.yaml`, `internal/domain/attributes.go`, docs above.
- **Determinism:** no new draws, no new streams. The same seed gives the same game. Games that never reach a pressure PA, and every event before a game's first pressure PA, are unchanged.
- **Purity:** everything stays in `internal/engine/**`; no new imports.
- **Replays:** pressure comes only from the game state; nothing new is stored. Old games replay with the engine version they were played with (D10), as for every version bump.
- **Hidden attributes:** no attribute value reaches an event or the API. The shift changes only probabilities.
- **The stub test** that proves the pitch resolver reads attributes only through `Eff` (`TestEveryReadGoesThroughEff`, `internal/engine/pitch/pitch_test.go:161`, with `fakePlayers`) must keep passing: `BatterEff` calls `Eff`.
- **Size of the effect:** Clutch has SD about 12, so a typical batter moves by about ±1.2 points in pressure PAs; Clutch 90 gives +4. Boosts of +6 (the Grudge) or +10 (Rally Caps) add only 0.6 or 1.0. That is the decided scale; E22.2 reports whether the team abilities need bigger Clutch amounts.

## Acceptance criteria

- [x] `GameState.IsPressure` returns true for (inning 7, home 3, away 4), (inning 9, tied), (inning 12, home up 1), (inning 2, 2 outs, runner on second), (inning 5, 2 outs, runner on third), and false for (inning 6, tied, 0 outs, bases empty), (inning 8, up 2, 1 out, runner on second), (inning 4, 2 outs, runner on first only). Table-driven test.
- [x] `GameState.Pressure` is set before the `PlateAppearanceStart` hooks run (a test hook reads `state.Pressure` in a condition), stays the same through the PA even after a steal changes the bases, and is false at `InningStart`.
- [x] **Monotonicity, unit:** for a fixed state and stub players, `PitchView.BatterEff(Contact|Power|Eye)` is non-decreasing in the batter's effective Clutch (1 to 100) in a pressure PA, and equal to `Eff` for every Clutch value outside one. `BatterEff` of any other attribute always equals `Eff`. A Clutch modifier (`ThisPitch`, +10) moves the shift by exactly 1.0.
- [x] **Monotonicity, resolver:** the per-pitch probabilities the resolver uses (contact on a swing, swing at a pitch outside the zone, mean exit velocity) move the right way as `ClutchShift` grows: contact and exit velocity non-decreasing, chases non-increasing.
- [x] **Nothing outside pressure:** two runs of the same seeded game, with every batter at Clutch 1 and then at Clutch 100, produce identical events up to the first pitch of the first pressure PA (compared event by event, `engineVersion` aside).
- [x] **More Clutch never hurts:** over 4,000 average-league games on the same seeds, with every batter at Clutch 100 versus Clutch 1, OBP and SLG **in pressure PAs** are higher with Clutch 100, the 95% CI of the paired difference excluding 0.
- [x] `config/sim.yaml` has `pressure.clutchK: 0.30`; removing it fails the load with the key's path; a negative value fails validation.
- [x] `engine.CodeVersion` is bumped; the goldens are regenerated and the diff reviewed.
- [x] `make calibrate-smoke` passes with the same metrics as before (average league); the generated-league before/after numbers are in `docs/calibration.md` and BA, OBP, SLG moved less than .006.
- [x] Determinism and invariants pass (`Determinism|Golden|Invariants`).

## Test plan

- `go test ./internal/engine/... -count=1` (new tests in `state`, `pitch`, `bip` and the engine package).
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- `go test ./internal/engine -run Golden -update`, then review; `go test ./internal/games -run TestWebFixture -update`; `go test ./internal/narration -count=1` (golden; `-update` on purpose).
- `make calibrate-smoke`; `go run ./cmd/simcli calibrate --league generated --games 20000` before and after.
- `go run ./cmd/simcli abilities-report --abilities moonshot --games 4000`; `go run ./cmd/simcli flavor --n 2000`.
- `make abilities-check`, `make flavor-check` (the new `state.Pressure` field compiles in conditions).
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
