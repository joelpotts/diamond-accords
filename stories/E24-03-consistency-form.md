# E24.3 — Consistency: daily form

| Field | Value |
|---|---|
| **Epic** | E24 — Pressure & Form |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | — |
| **Blocks** | E19.2, E21.4, E22.2 |
| **Plan refs** | M5 plan §1 (Unread attributes), §8.1, §8.4, §15 |
| **Area** | engine |
| **Status** | Done |

## User story

As a fan, I want players to have good days and bad days, with steady players varying less than streaky ones, so that the same nine don't play exactly the same every game and a player's Consistency means something.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **Built as specified:** `form:` (`maxSD` 5, `clampSDs` 2) after `pressure:`, `FormConstants` validated, `rng.Form`, `internal/engine/form.go` (`PlayerForm` with `Side` and `Slot` added for the debug view, `formOffset`, `formAttrs`, `Game.drawForm`, `Game.Form`), 18 draws away then home, `rosterEntry.form`, `mods.ErrConsistencyModifier` in `mods.Table` and `effects`, `simcli game --form`, `engine.CodeVersion` 0.11.0.
- **Form goes into the base through `rosterEntry.base`,** which both `Roster.Eff` and E24.2's `Roster.Peek` use, so the rattled check sees a pitcher's Composure with form too.
- **The `maxSD: 0` check:** all five engine goldens identical to the previous engine's apart from the version (done once, before regenerating).
- **Goldens:** seeds 2, 3 and 4 first differ at the first pitch (seq 5), seed 1 at seq 21. **Seed 34 no longer goes to extra innings,** so the extras golden is now seed 12 (10 innings). Web fixture, gearless and narration goldens regenerated; `committedVersion` `0.11.0+1a762f013a9a`.
- **The lint rule ST1005** (no capitalised error strings) is silenced on `ErrConsistencyModifier` with a reason: the message is the story's and starts with the attribute's name.
- **Tests the new games exposed:** `TestOffseasonStats` (`internal/store`) plays 40 games instead of 24 (24 no longer held a walk-off loss for its non-vacuity check); `TestNoRepeatInASimulatedGame` (narration) guards against a vacuous check by the total over 20 games (≥ 400, about 670) and at least one per game, instead of 10 per game (seed 13 used 9); E21.4's `TestGrudgeInGames` probe compares with the setup's values, so it plays with `form.maxSD: 0`.
- **The web replay tally** (`web/src/game/tally.ts`) disagreed with the server box score on the new fixture game: it counted a plate appearance cut short by the third out on a steal, and missed the out of a walk-off groundout (the state never shows it). It now mirrors `internal/stats/rules.go` for both (a separate `fix(web)` commit).
- **Measured:** offset SDs 4.29, 2.39, 0.56 and 0 at Consistency 10, 50, 90, 100 (means within ±0.03); average league BA .245 → .246, SLG .405 → .407, HR/PA 3.0 → 3.1%, R/G 4.48 → 4.50; generated league R/G 4.22 → 4.25; three ability flags changed at their thresholds (Strikeout Artist strong, Captain weak, Bases-Loaded Calm no longer weak). All in `docs/calibration.md`.

> **Revised 2026-12-04 (note):** since E24.2 Composure is read through Rattled (`Game.pitcherShift`, the pitcher's effective Composure on every pitch; `Roster.Peek` for the broadcast check), not with runners in scoring position: a daily-form change to Composure counts there.

Consistency ("Day-to-day variance", `internal/domain/attributes.go:115`) is never read by the engine. M5 hands it out through offseason items (E19.2: Sleep Study, Premium Coverage, Matching Jackets) and gear (E20.1: Grandfather's Wooden Bat), so it needs an effect before item tuning (E22.2).

### Product decisions (already made, 2026-11-26)

- **One form offset per player per game.** At game start each player gets `f ~ N(0, sd)`, **clamped to ±2·sd and rounded** to a whole number.
- **The spread:** `sd = FormMaxSD × (1 − Consistency/100)`, with `FormMaxSD = 5`. Consistency 50 gives sd 2.5; 90 gives 0.5; 10 gives 4.5; 100 gives 0 (no form at all).
- **What it touches:** the offset is added to **every engine-read attribute** of that player, for the whole game.
- **Randomness:** drawn from a **new named stream, `form`**, in a fixed player order, so no other draw moves.
- **Hidden:** the offset is never in public events or the API. An admin or debug view may show it.
- Mean zero, so league averages barely move; variance rises a little, so the calibration gate is checked.

### How it works today

- **Effective values.** `Roster.Eff` (`internal/engine/resolver.go:128-139`):

  ```go
  base := e.p.Attrs.Get(attr)
  if r.mods == nil {
      return float64(base)
  }
  return r.mods.Attr(mods.Ref{ID: id, Side: e.side, Slot: e.slot}, attr, base)
  ```

  `mods.Table.Attr` (`internal/engine/mods/table.go:308-331`) applies the active modifiers to `base` and clamps the result to the attribute's range. Every roll reads attributes through `Eff` (`PlayerSource`, `resolver.go:88-102`); `TestEveryReadGoesThroughEff` (`internal/engine/pitch/pitch_test.go:161`) checks the pitch resolver.
- **The roster** is built in `engine.New` (`internal/engine/game.go:73-123`): `players` maps each player to a `rosterEntry{p, side, slot}` (`resolver.go:112-116`), away lineup slots 0-8 then home 9-17 (`game.go:87-99`). `g.rng = rng.New(setup.Seed)` (`game.go:79`).
- **Streams.** `internal/engine/rng/rng.go:21-30` lists the well-known names (`pitch`, `swing`, `contact`, `battedball`, `fielding`, `running`, `chaos`, `narration`). Each stream's seed is derived from (root, name), so a new stream never shifts another.
- **Which attributes the engine reads.** Every non-test read in `internal/engine`: Contact, Power, Eye, AvoidK, Gap, VsLHP, VsRHP, Bunting, Speed, BaseRunning, Stealing, Range, Reaction, Hands, ArmStrength, ArmAccuracy, Framing, Blocking, Velocity, Movement, Control, Holding and Composure (the pitcher's, with runners in scoring position). E24.1 adds Clutch. Never read: Consistency, Leadership, Stamina, Durability (the last three are ability-only, E24.4).
- **Ranges.** All attributes are 1-100 except the platoon splits `VsLHP` and `VsRHP`, which are −15..15 (`attributes.go:74-84`).
- **The average league** used by calibration and the ability A/B runs gives every player every attribute 50 (`docs/abilities.md`, "The A/B experiment"), so Consistency 50 and sd 2.5 for everyone.
- **Calibration gate:** `make calibrate-smoke` (2,000 games, seed 20260101, `--fail-on-tolerance`); `make calibrate` for 20,000.
- **Constants:** `config/sim.yaml`, loaded strictly by `internal/config/simcfg`; `engine.Version` hashes the parsed constants (`internal/engine/version.go`); `engine.CodeVersion` is `"0.8.0"` (`version.go:13`).
- **Debug output:** the `DebugModifiers` rule (`internal/engine/setup.go:44-47`) adds applied modifiers to event payloads, "never stored". `simcli game` (`cmd/simcli/game.go`) has flags like `--box` (line 80).

### Decisions

- **Decision: which attributes get form.** The offset applies to the **22 attributes on the 1-100 scale that the engine reads**: Contact, Power, Eye, AvoidK, Gap, Bunting, Clutch, Speed, BaseRunning, Stealing, Range, Reaction, Hands, ArmStrength, ArmAccuracy, Framing, Blocking, Velocity, Movement, Control, Composure, Holding. Not to:
  - `VsLHP`, `VsRHP`: their range is −15..15, so a ±5 offset would be a third of the scale and swamp the platoon term.
  - `Consistency`: it sets the spread.
  - `Leadership`, `Stamina`, `Durability`: never read by the engine (E24.4); abilities scale with their game-start values.

  The list is an explicit allow-list in the engine (`formAttrs`), not derived from groups, so adding an attribute later is a deliberate choice.
- **Decision: form changes the base value, before modifiers.** `base' = clamp(base + f, Min, Max)`, then modifiers apply to `base'` as today. A player at Contact 99 with +3 form reads 100, not 102.
- **Decision: Consistency is read once, from the setup.** The offset is drawn in `engine.New` from the player's Consistency in the setup snapshot (which already includes gear bonuses, E20.1). A modifier can't change it: `mods.Table` and `effects` validation **reject modifiers on Consistency** ("Consistency is read once at game start; a modifier on it would do nothing"). No shipped content has one (checked: `content/abilities`, `content/flavor`).
- **Decision: hidden, derived, not stored.** The offsets come from the game seed and the setup, so a replay or a recovery draws exactly the same ones with no new column or snapshot field. They are visible only to developers and admins through `Game.Form()` and `simcli game --form`. No HTTP endpoint in this story: an admin view can later rebuild them by calling `engine.New` on the stored setup snapshot (the same path a replay takes).
- **Decision: always 18 draws.** The `form` stream draws one normal per lineup player, away slots 1-9 then home slots 1-9, even when sd is 0 (Consistency 100). The draws never depend on attribute values, so changing one player's Consistency changes only that player's offset.

## Scope

### 1. Config and stream

- [ ] `config/sim.yaml`, a new top-level section (after `pressure:` if E24.1 has landed, else after `chaos:`):

  ```yaml
  form: # E24.3: daily form
    # Each player gets one offset per game, added to every engine-read
    # attribute on the 1-100 scale: f ~ N(0, sd), clamped to +-clampSDs x sd,
    # rounded. sd = maxSD x (1 - Consistency/100): 50 -> 2.5, 90 -> 0.5.
    maxSD: 5
    clampSDs: 2
  ```

- [ ] `internal/engine/constants.go`: `Form FormConstants \`yaml:"form" json:"form"\`` in `Constants`, with `MaxSD` and `ClampSDs` (float64). `Validate`: both finite, `maxSD >= 0` (0 turns form off), `clampSDs > 0`.
- [ ] `internal/engine/rng/rng.go`: add `Form = "form" // daily form offsets, drawn once at game start (E24.3)` to the well-known names.

### 2. Drawing the offsets

- [ ] `internal/engine/form.go` (new):

  ```go
  // PlayerForm is one player's daily form in a game (E24.3). Hidden: it is
  // never in events or the API.
  type PlayerForm struct {
      PlayerID    domain.PlayerID
      Consistency int     // from the setup
      SD          float64 // maxSD x (1 - Consistency/100)
      Offset      int     // added to every attribute in formAttrs
  }

  // formOffset turns a standard normal draw into an offset.
  func formOffset(z, maxSD, clampSDs float64, consistency int) (sd float64, off int) {
      sd = maxSD * (1 - float64(consistency)/100)
      f := min(max(z*sd, -clampSDs*sd), clampSDs*sd)
      return sd, int(math.Round(f))
  }

  // formAttrs are the attributes the offset applies to.
  var formAttrs = [domain.NumAttrs]bool{ domain.Contact: true, /* … the 22 above … */ }
  ```

- [ ] `engine.New`: after building `players`, walk the away lineup then the home lineup in batting order, draw `z := g.rng.Stream(rng.Form).NormFloat64()` for each player (18 draws, always), and store the offset on `rosterEntry` (new field `form int`) and the `PlayerForm` on the game. Consistency comes from `ts.Players[id].Attrs.Get(domain.Consistency)`: the only direct attribute read in the engine, and it's at setup, before any roll.
- [ ] `Roster.Eff`: for an attribute in `formAttrs`, `base = attr.Def().Clamp(base + e.form)` before the `r.mods == nil` check and before `mods.Attr`. Other attributes are unchanged.
- [ ] `func (g *Game) Form() []PlayerForm`: a copy, away lineup order then home.

#### Worked example

`maxSD` 5, `clampSDs` 2.

| Player | Consistency | sd | z (form stream) | z·sd | clamp ±2sd | Offset |
|---|---|---|---|---|---|---|
| Away #1 | 50 | 2.5 | 0.84 | 2.10 | 2.10 | **+2** |
| Away #2 | 50 | 2.5 | −2.60 | −6.50 | −5.00 | **−5** |
| Away #3 | 90 | 0.5 | 0.84 | 0.42 | 0.42 | **0** |
| Away #4 | 10 | 4.5 | 1.30 | 5.85 | 5.85 | **+6** |
| Away #5 | 100 | 0 | −1.10 | 0 | 0 | **0** |

Away #1 has Contact 62, Power 55, Speed 40, VsRHP +3. For the whole game the engine reads Contact 64, Power 57, Speed 42, and VsRHP +3 (platoon splits get no form). A Night Owl `+8 Contact` modifier in the 7th then gives 72. Away #4, Contact 97, reads 100 (clamped), not 103.

### 3. Rejecting Consistency modifiers

- [ ] `internal/engine/mods/table.go` `resolve` (line 154): a modifier whose attribute is `domain.Consistency` is an error: `Consistency is read once at game start (daily form, E24.3): a modifier on it would do nothing`.
- [ ] `internal/effects/effects.go` `ModifierEffect.validate` (line 244): the same error at load time, so `make abilities-check` and `make flavor-check` catch it with a line number. A test for each.

### 4. Debug view

- [ ] `simcli game --form`: after the game (and the box score if `--box`), print a block headed `form (hidden; E24.3)` with one line per player in lineup order: side, slot, name, Consistency, sd (one decimal) and offset. Text output only; never in `--format ndjson|json`. Document it in `cmd/simcli/README.md` ("simcli game").
- [ ] Nothing else prints, stores or serves the offsets: not events (the `DebugModifiers` payloads list modifiers only; form is not a modifier), not `setup_snapshot`, not the API, not the Parquet export.

### 5. Version, goldens and calibration

- [ ] Bump `engine.CodeVersion` to the next minor, with `daily form (E24.3)` in its comment.
- [ ] **Before regenerating goldens**, run the engine goldens once with `form.maxSD: 0` (a temporary edit or `--set`-style override in the test) and confirm they match the current goldens exactly apart from the engine version: proof that the new stream moved nothing else. Note the result in the PR. Then put `maxSD` back to 5 and regenerate on purpose (`go test ./internal/engine -run Golden -update`), plus `go test ./internal/games -run TestWebFixture -update` and the other game-playing goldens, reviewing each diff.
- [ ] **Calibration.** Run `make calibrate` (20,000) and `make calibrate-smoke` before and after. Every metric's change goes in `docs/calibration.md` with a sentence on why (mean-zero offsets on an average league; any shift comes from the formulas' curvature). `make calibrate-smoke` must pass. If a metric fails, don't change tolerances or the seed: first check the offsets (mean ≈ 0, bounds), then retune that metric's `base` in `sim.yaml` the E13.2 way (`docs/calibration.md`) in this story, and record it. `form.maxSD` stays 5 unless the product owner agrees to change it.
- [ ] Also record the generated league before and after (`go run ./cmd/simcli calibrate --league generated --games 20000`).
- [ ] `go run ./cmd/simcli abilities-report --games 4000`: the A/B pairs still pair (form draws from its own stream, the same with and without an ability). Spot-check that no ability's flag changed; note any that did.

### 6. Docs

- [ ] `internal/engine/README.md`: a "Daily form (E24.3)" section: the formula, the attribute list and its exclusions, the stream and draw order, read once at setup, hidden, how to see it (`Game.Form()`, `simcli game --form`).
- [ ] `docs/abilities.md` "Effective values": the pipeline becomes `v = clamp(base + form)`, then `(v + Σ add) × Π multiply`, set, clamp. Add a line that modifiers on Consistency are rejected.
- [ ] `internal/domain/attributes.go:115`: Consistency's description becomes `"Spread of the per-game form offset: higher is steadier"`.
- [ ] `docs/calibration.md`: the before/after numbers.

## Out of scope

- Clutch (E24.1), Composure (E24.2), Leadership, Stamina and Durability (E24.4).
- Showing form anywhere public, or narrating it ("looks sharp today"): form is hidden.
- An admin HTTP endpoint for form (possible later: rebuild it from the stored setup with `engine.New`).
- Form that changes during a game, or streaks across games: one offset per game, independent between games.

## Technical notes

- **Packages / files:** `internal/engine/form.go` (new), `internal/engine/game.go`, `internal/engine/resolver.go`, `internal/engine/constants.go`, `internal/engine/version.go`, `internal/engine/rng/rng.go`, `internal/engine/mods/table.go`, `internal/effects/effects.go`, `config/sim.yaml`, `cmd/simcli/game.go`, `internal/domain/attributes.go`, docs above.
- **Determinism:** one new stream with exactly 18 draws at game start. Every other stream's draws are unchanged, so with `maxSD: 0` games are identical to the previous engine. Same seed, same offsets, same game.
- **Purity:** all in `internal/engine/**`; `math` is already used.
- **Replays and recovery:** a recovery replays from the start with `engine.New` on the stored setup and seed, so the offsets come back the same. Nothing new is stored.
- **Cost:** one array lookup and an add per `Eff` call. The modifier cache (`mods.Table` keyed by slot and attribute) still works, because `base` is fixed for the game.
- **The A/B runs** (`simcli abilities-report`, E21.4's `team-abilities`) stay paired: the same seed gives the same offsets with and without the ability.
- **Items:** a Consistency boost from items is small by design: Matching Jackets' +2 lowers sd by 0.1, Sleep Study's +6 by 0.3. E22.2 measures whether that's enough.

## Acceptance criteria

- [ ] `formOffset` matches the worked example's table exactly (table-driven test), and returns 0 for Consistency 100 whatever `z`.
- [ ] **Spread:** over 20,000 `engine.New` calls (seeds 1..20,000) with one player at Consistency 10, 50, 90 and 100, the sample SD of that player's offset strictly decreases from 10 to 90 and is 0 at 100; each mean is within ±0.05 of 0; no offset exceeds `round(2·sd)` in size.
- [ ] **Independence:** two setups that differ only in one player's Consistency give identical offsets for the other 17 players and identical draws on every other stream (compare a game's events up to the first roll that player's attributes affect, or compare `Form()` plus a `maxSD: 0` game).
- [ ] With `form.maxSD: 0`, every offset is 0 and the engine goldens are identical to the goldens before this story (checked once, noted in the PR).
- [ ] `Roster.Eff` adds the offset to the 22 listed attributes and to none of `VsLHP`, `VsRHP`, `Consistency`, `Leadership`, `Stamina`, `Durability` (test over all `domain.AllAttrs()`); the result is clamped to the attribute's range before modifiers.
- [ ] A modifier on Consistency fails `mods.Table.Add` and `effects` validation with the message above.
- [ ] `simcli game --seed 42 --form` prints the 18 offsets; `--format ndjson` output has no form anywhere; a test greps a game's events and the game API response for `form`/`offset` keys and finds none.
- [ ] `engine.CodeVersion` is bumped; goldens regenerated and reviewed; determinism and invariants pass.
- [ ] `make calibrate-smoke` passes; before/after numbers are in `docs/calibration.md`.

## Test plan

- `go test ./internal/engine/... -count=1` (new `form_test.go` in `internal/engine`).
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- `go test ./internal/engine -run Golden -update` (after the `maxSD: 0` check), review; `go test ./internal/games -run TestWebFixture -update`; `go test ./internal/narration -count=1`.
- `go test ./internal/effects ./internal/abilities ./internal/flavor -count=1`; `make abilities-check`; `make flavor-check`.
- `make calibrate-smoke`; `make calibrate`; `go run ./cmd/simcli calibrate --league generated --games 20000`.
- `go run ./cmd/simcli abilities-report --games 4000`.
- `go run ./cmd/simcli game --seed 42 --box --form`, read the block.
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
