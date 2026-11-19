# E2b.6 — Random bunt attempts

| Field | Value |
|---|---|
| **Epic** | E2b — Engine Depth |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E2b.4, E2.2, E2.5 |
| **Blocks** | E13.2 |
| **Plan refs** | §5.2 (Bunting, Speed), §5.5 (Phase 2), §6.6, §7.2, README assumption 4 |
| **Area** | engine |
| **Status** | Done |

## User story

As a viewer, I want batters to square around and bunt at random, sometimes laying down a perfect sacrifice, sometimes beating it out, sometimes popping it straight up, so that any plate appearance can turn into a little moment of chaos.

## Context

**Revised 2026-11-13 (implemented):**
- **The attempt roll** is part of the running game's pre-pitch roll (`chaos.PrePitch`, the fourth `chaos` draw), skipped when a runner steals.
- **Execution:** the pitch resolver bunts (`pitch.Resolver.WithBunts`), using the contact stream's existing draws for a miss, foul, pop-up or fair bunt. The swing draw decides a pull-back on a ball out of the zone (by Eye). There's no separate `BuntOutcome` type.
- **Config:** one section, `chaos.bunt.*`, rather than `chaos.bunt`, `pitch.bunt` and `bip.bunt`. A pop-up bunt's launch angle is N(55, 10)°.
- **Fielding on a bunt:** fielders react a step late (`fieldDelayS` 0.6 s) and the batter gets a step out of the box (`headStartS` 0.3 s): nobody saw it coming, since there's no manager. That gives 13% bunt hits. Fair bunts go through `bip.GenerateBunt` and the same fielder and runner races.
- **Popped-up bunts:** caught on the infield, they can double off a runner who broke.
- **Sacrifices:** a bunt out (the batter at first) that moved a runner up and lost no runner is a `sacrifice{kind: bunt}`; otherwise an `out` with `bunt: true`. The box score gives a sacrifice's putout to the `ball_in_play` fielder, as for sacrifice flies.
- **Events:** `bunt: true` on `pitch`, `ball_in_play`, `out` and `hit`. A two-strike foul bunt is a `pitch` (foul, `bunt`) whose count goes to three strikes, then a `strikeout`.
- **Calibration:** the batted-ball metrics (exit velocity, the hit-type mix, barrels, pull) leave bunts out.

**Revised 2026-11-11 (note):** the file name is historical; story files never move (README). The catalog ability *Small Ball* ([ability-catalog.md](../ability-catalog.md), a later batch) raises `Bunting` and needs this story.

Phase 2 rules (§5.5) list "bunts, intentional walks, pitching changes & pinch hitters". **Revised 2026-11-05 (README assumption 4):** there is no manager AI, no `Strategy` and no bench. That removes intentional walks, pinch hitters and defensive changes entirely; only bunts remain, and nobody calls them. Before a pitch, the engine rolls whether the batter bunts, with odds shaped **only by the batter's own attributes** (`Bunting`, a little `Speed`). The roll is **situation-agnostic**: score, inning, outs, count and base state do not change it. A cleanup hitter may bunt with the bases empty and two outs; a pitcher may bunt on 3-0. That's the point.

Inputs:
- Batter `Bunting` (bunt attempt rate and execution), `Speed` (bunt hits, beating the throw).
- Pitch quality and location from E2.3 (harder to bunt a good pitch out of the zone).
- Fielders `Reaction`, `Range`, `Hands`, `ArmStrength`, `ArmAccuracy` via the existing race and throw models.
- Each team is its fixed 9-player lineup; the pitcher bats (no DH), so pitchers bunt too.

Bunts are low-velocity batted balls. They reuse the batted-ball → fielder race → throw/advance pipeline (E2b.1–E2b.4) rather than a separate outcome table.

**Outcomes** fall out of that pipeline:
- **Sacrifice:** batter out, at least one runner advances, no error → `sacrifice{kind: bunt}`; not an at-bat.
- **Bunt hit:** the batter beats the throw → `hit{kind: single, bunt: true}`.
- **Popped-up bunt:** caught in the air → `out{kind: pop, bunt: true}`; runners who broke may be doubled off.
- **Fielder's choice / force at the lead base, or an error**, from the normal race and throw rules.
- **Missed or foul bunt** → `pitch` result `swinging_strike` / `foul` with `bunt: true`. A foul bunt with two strikes is a strikeout.

**Events (§7.2):** the normal `pitch` / `ball_in_play` / `out` / `hit` / `sacrifice` / `runner_advance` events. Additive fields: `bunt: true` on `pitch`, `ball_in_play`, `out` and `hit`; `sacrifice.kind` (`bunt` or `fly`). Document them in `docs/events.md`. No new event types. There is no intentional-walk flag on `walk`, and no `pinch_hitter` or `defensive_change` event (E2.5).

**Determinism:** the attempt roll uses the `chaos` stream (E2.1); bunt execution uses `contact`/`battedball`; fielding and running use their own streams (§6.6).

## Scope

- [x] **Random bunt attempt** (before each pitch, `chaos` stream, after the E2b.5 steal/pickoff roll): `P(attempt) = sigmoid(logit(chaos.bunt.baseAttempt) + kB·(Bunting−50)/50 + kSpd·(Speed−50)/50)`. No situational terms. Once a batter squares around, they bunt at that pitch whatever its location (they may still take a ball if `chaos.bunt.pullBack` rolls, from `Eye`).
- [x] **Bunt execution:** the swing step becomes a bunt: `P(miss)`, `P(foul)`, `P(pop-up)`, `P(fair)` from `Bunting` vs pitch quality/location (`pitch.bunt.*`). A fair bunt is a `BattedBall` with EV ~ N(30, 8) mph, LA ~ N(−15, 10)°, spray within ±35°; a pop-up bunt has LA ~ N(50, 10)°. Feed both through E2b.3 (P, C, 1B, 3B charge) and E2b.4 (throw to the lead runner vs the sure out at first).
- [x] **Foul bunt with two strikes = strikeout** (official rule): emit `strikeout` with the correct kind.
- [x] **Scoring:** sacrifice (batter out, at least one runner advances, not an error, not a hit) → `sacrifice{kind: bunt}`, not an at-bat. With the bases empty there is no sacrifice: a bunt out is a normal out. A batter who reaches safely on a fair bunt with no error and no force on a lead runner gets a bunt single.
- [x] Constants in `sim.yaml` under `chaos.bunt.*`, `pitch.bunt.*`, `bip.bunt.{ev,la,popLa}` (E2.10).

## Out of scope

- Intentional walks, pinch hitters, pinch runners, defensive changes, double switches: not in the game (README assumption 4).
- Squeeze plays, slash/fake bunts: later.
- Box score rendering: [E6.3](E6-03-box-score-from-events.md) consumes the events; UI in [E7.6](E7-06-line-score-box-score.md).

## Technical notes

- **Packages / files:** `internal/engine/chaos/bunt.go` (attempt roll), `internal/engine/pitch/bunt.go` (execution), small additions to `internal/engine/bip` for pop-up bunts.
- **Interfaces / types:**
  ```go
  func RollBunt(batter domain.PlayerID, st ReadOnlyState, rc *rand.Rand, cfg ChaosConfig) bool // `chaos`; reads only batter attributes
  type BuntOutcome struct { Result BuntResult /* Miss|Foul|PopUp|Fair */; Ball *BattedBall }
  ```
- **Config:** `chaos.bunt.{baseAttempt,kB,kSpd,pullBack}`, `pitch.bunt.{miss,foul,pop}`, `bip.bunt.{ev,la,popLa}`.
- **Gotchas:**
  - Pre-pitch order: E2b.5 steal/pickoff roll, then the bunt roll. Keep the number of `chaos` draws per pitch fixed and documented (see E2b.5).
  - `RollBunt` must not read score, inning, outs, count or bases. A test guards this.
  - Attributes stay inside the engine; events never contain attribute values.

## Acceptance criteria

- [x] With default constants over 20,000 games (E13.1): bunt attempts 0.3–1.5 per team-game; of fair bunts, roughly 10–35% are bunt hits and 5–20% are popped up. (Loose bands: chaos, not realism. E13.2 may move them.)
- [x] Attempts are situation-agnostic: two states that differ only in score, inning, outs, count or base state give the same `P(attempt)` (table test). Bunts happen with the bases empty and with two outs.
- [x] A Bunting-90 batter attempts more often and gets more fair bunts than a Bunting-20 batter; a Speed-90 batter gets more bunt hits than a Speed-20 batter.
- [x] A two-strike foul bunt produces a `strikeout`.
- [x] A successful sacrifice bunt does not count as an at-bat in the E6.3 box score (integration test with a scripted game). A bunt hit counts as a single.
- [x] A popped-up bunt caught in the air with a runner who broke can produce a double play, and invariants hold.
- [x] Determinism test green; MVP payload fields unchanged (additive fields documented).

## Test plan

- Unit tests for `RollBunt` (attribute dependence, situation independence) and bunt execution with fixed RNG values.
- Scenario tests: runner on 1B, 0 outs, sacrifice moves the runner to 2B; bases empty, fast batter, bunt single; popped-up bunt doubling off the runner; two-strike foul bunt strikeout.
- Invariant suite and calibration report.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
