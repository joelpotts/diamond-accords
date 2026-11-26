# E9.3 — Ship 9 starter abilities

| Field | Value |
|---|---|
| **Epic** | E9 — Abilities |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E9.1, E9.2, E9.4, E8.5, E1.3, E4.2 (soft: E2b.2, E2b.3, E2b.4, E2b.5; see below), E8.2 |
| **Blocks** | E9.5, E9.6, E13.4, E4b.6 |
| **Plan refs** | §5.2, §6.2, §6.4, §8.3, §8.4, §8.5, §9.3, §15.1, §15.3 |
| **Area** | content / engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: players can gain abilities after generation through offseason items, up to 3, the oldest forgotten (E19.1, E19.3).

> **Revised 2026-11-26 (planned, M5/E24):** Moonshot's Clutch +5 starts to count (E24.1). Bases-Loaded Calm's Composure now shrinks the rattle drop instead of adding a flat bonus (E24.2). The name Workhorse is reused by E24.4.

## User story

As a fan watching games, I want star players to have recognisable special abilities that visibly change games and are called out in the play-by-play, so that players feel distinct and games have memorable moments.

## Context

**Revised 2026-11-12 (implemented):** how the code differs from the text below.
- **Strikeout Artist** announces only on the owner's strikeouts **with runners on** (`when: "event.PitcherId == actor.ID && state.RunnersOn > 0"`). A pitcher strikes out about 8 a game, so announcing every K would break the anti-spam limit; with runners on it's about 3.9 per owner per game. The boost itself is unchanged.
- **Human Vacuum**'s announcement can't test `event.HitType` on an `out` (outs carry no hit type), so it uses the out's kind: `event.FielderId == actor.ID && event.Kind in ['ground', 'force', 'dp']`. `effects.NewEventView` now fills `event.Kind` for outs (`ground`, `fly`, `line`, `pop`, `force`, `tag`, `dp`).
- **Cannon Arm** lives in `internal/abilities/code/cannonarm.go`: Go reads a `_arm.go` suffix as a `GOARCH=arm` build constraint and skips the file on every other platform. An outfield assist is an `out` whose first fielder is the owner, with another fielder involved (E2b.4's throws) or a second out on the play (with the MVP table, a runner doubled off on a line drive; it's the only assist the MVP makes).
- **MVP ordering:** the MVP table decides a ball in play before `BallInPlay` runs, so Human Vacuum's and Cannon Arm's modifiers change no outcomes until E2b.3/E2b.4. Human Vacuum still announces its ground outs.
- **Generator:** `gen.Config.Abilities` (`One` 0.20, `Two` 0.03, and a `Pool` of IDs per kind of player). The default config has empty pools, so nobody gets an ability unless the caller fills them (`cmd/seed` and `simcli` do, from the new `abilities.Registry.Drawable(group)`, which leaves out negative abilities). All-average (calibration) players get none. Abilities are drawn on their own RNG stream (`abilities`), so existing generator goldens didn't change. `cmd/seed --dry-run` reports ability counts. There's no replacement-player code yet; when it comes it should use the same config.
- **Balance smoke test:** E13.1 isn't done, so it's a new `simcli abilities` command (every ability on one player a side; results in `docs/abilities.md`). `simcli game` and `games` give players random abilities by default (`--abilities=false` turns it off).
- **Anti-spam** is measured per owner per game (each ability on one player a side; a drawn league rarely has two owners in one game).
- **Tests:** `hooks.Context.Requests()` was added so the scenario tests can call a hook's `Handle` with a scripted context. Speed Demon's announcement can only be tested negatively until E2b.5 gives `stolen_base` a payload.
- **Narration:** the three extra `custom.crowd_frenzy` lines are in `content/narration/abilities.yaml` (E4b.6: don't duplicate them). The narration loader still warns that no ability uses `ability.*` keys, because it doesn't know the registry.

**Revised 2026-11-11:** changes from the lore ([lore.md](../lore.md) §8.3) and [ability-catalog.md](../ability-catalog.md).
- **Boons only:** *Rattled* (−Control after an error behind the pitcher) was the one drawback. It's parked with the catalog's other drawbacks and replaced by **Bases-Loaded Calm**, a pitcher boon from the catalog (Order of the Horsehide). Still nine starters: seven data, two code.
- **Faction and origin:** each ability now has the faction that made it and an in-world origin (E9.1 fields), from lore §8.3 and the catalog. They are internal design data, never shown to viewers.
- **Draw rules:** pitchers bat and run (Article IX), so a pitcher's ability is drawn from pitcher, batter and `any` abilities, not pitcher abilities only. Position players draw from batter, runner, fielder and `any` abilities.
- **More abilities:** the first catalog batch is E9.6.

§8.4 lists the abilities to ship with v1: *Clutch Gene*, *Speed Demon* (better jumps on steals), *Human Vacuum* (infield range boost on grounders), *Cannon Arm* (outfield assists), *Strikeout Artist* (+Movement with 2 strikes), *Workhorse* (slower fatigue), *Rain Lover* (bonus during rain), *Rattled* (negative ability: −Control after an error behind the pitcher) and *Moonshot*.

**Revised 2026-11-05:** *Workhorse* is replaced by **Grudge Holder**. There is no fatigue and every pitcher already throws every inning of every game (README assumption 4), so "slower fatigue" would do nothing. Grudge Holder is a pitcher code ability that fits the goofy tone, needs neither fatigue nor a manager, and matters precisely because the same pitcher faces every batter three or four times a game.

**Revised 2026-11-06:** *Rain Lover* (bonus during rain) is replaced by **Night Owl**. There is no rain for now (README working assumption 11), so Rain Lover could never trigger. A heat-based replacement was considered and rejected along with heat effects; Night Owl needs no weather at all: the batter who wakes up late in the game.

| Ability | Faction | Origin (in-world, internal only) |
|---|---|---|
| Clutch Gene | Synthexa | A Synthexa gene-splice, usually the result of a free clinic visit. |
| Speed Demon | Chrome Mongrels | Street-racer reflexes from the Chrome Mongrel night runs. |
| Human Vacuum | Gulp | Gulp industrial cleanup training: no crumb left behind. |
| Cannon Arm | OmniDyne | OmniDyne arm hardware. Technically, legally, not a weapon (Article VI). |
| Strikeout Artist | Order of the Horsehide | Taught by the monks to throw the pitch nobody can hit. |
| Grudge Holder | unaffiliated | Everyone in the Sprawl has a grudge from the Takeover Wars. This one never lets go. |
| Night Owl | Helios | Trained on the Gridwatch night shift. Wakes up when the lights come on. |
| Bases-Loaded Calm | Order of the Horsehide | Meditates between pitches. Three runners is just three more people to pray for. |
| Moonshot | Aurelian | An Aurelian specialty, named after the walk-off that won the moon. |

The plan gives full YAML for **Clutch Gene** and **Moonshot** only. Everything else below is a **proposal**: numbers are starting points to be tuned in E13.2 and E13.4. Seven are data abilities (E9.1) and two are code abilities (E9.2), which exercises both styles. Each ability is one hook instance per owning player. Modifiers use `Source: ability:<id>` and `stacking: replace` unless stated. Announcements emit `custom/ability_triggered` (E9.4) with narration key `ability.<id>.trigger`.

Some abilities only matter once deeper engine features exist. Until then they load and validate but rarely or never trigger, which is acceptable:

| Ability | Needs |
|---|---|
| Speed Demon | Steals (E2b.5) |
| Human Vacuum | Fielder race (E2b.3). With the MVP table it boosts the table's `Range` input |
| Cannon Arm | Throws and advancement race (E2b.4) |
| Moonshot | `Distance` from trajectory (E2b.2) |

## Ability definitions

### 1. Clutch Gene (data, plan §8.4, verbatim)
- **Owner/trigger:** batter, `PlateAppearanceStart`.
- **Condition:** `state.Inning >= 7 && state.RunnersInScoringPosition && actor.IsBatter`.
- **Effect:** `Contact +12, ThisPA`. Proc 1.0.
- **Announce:** `always`, importance 1, key `ability.clutch_gene.trigger`.

### 2. Speed Demon (data)
- **Owner/trigger:** runner, `BeforePitch`.
- **Condition:** `actor.IsRunner && (actor.Base == 1 || actor.Base == 2)`.
- **Effects:** `Stealing +15, ThisPitch` and `BaseRunning +5, ThisPitch`. This raises both the attempt rate and the jump in the E2b.5 steal model. Proc 1.0.
- **Announce:** `{ on: stolen_base, when: "event.RunnerId == actor.ID" }`, importance 1, key `ability.speed_demon.trigger`.

### 3. Human Vacuum (data)
- **Owner/trigger:** fielder, `BallInPlay`.
- **Condition:** `event.HitType == "ground_ball" && actor.IsInfielder`.
- **Effects:** `Range +15, ThisPitch` and `Reaction +10, ThisPitch` (lasts through the play, E8.2). Proc 1.0.
- **Announce:** `{ on: out, when: "event.FielderId == actor.ID && event.HitType == 'ground_ball'" }`, importance 1, key `ability.human_vacuum.trigger`.

### 4. Cannon Arm (code)
Code because it changes **opponents'** decisions:
- **Owner:** fielder (outfielder).
- **Phases:** `BallInPlay` and `OnEvent(out)`.
- **`BallInPlay`:** when the ball is fielded by the owner (an outfielder):
  - add `ArmStrength +15` and `ArmAccuracy +10` on the owner, `ThisPitch`;
  - add `BaseRunning −10` to every **runner on base** of the batting side (`Who` = each runner's PlayerID, `ThisPitch`), so runners take fewer extra bases. Proc 1.0.
- **`OnEvent(out)`:** if the out was an outfield assist by the owner (a throw from the owner put a runner out), announce with importance 2 (big play), key `ability.cannon_arm.trigger`.

### 5. Strikeout Artist (data)
- **Owner/trigger:** pitcher, `BeforePitch`.
- **Condition:** `actor.IsPitcher && state.Strikes == 2`.
- **Effect:** `Movement +10, ThisPitch`. Proc 1.0.
- **Announce:** `{ on: strikeout, when: "event.PitcherId == actor.ID" }`, importance 1, key `ability.strikeout_artist.trigger`. Proposal: the narration line set for this key includes "no line" variants, or the selector rate-limits it, so announcements don't fire on every K.

### 6. Grudge Holder (code)
The owner never forgets. A batter who takes them deep is cursed for the rest of the game.
- **Owner/trigger:** pitcher, `OnEvent(home_run)`.
- **Condition:** `event.PitcherId == actor.ID` (the home run was hit off the owner).
- **Effect:** add `Contact −15` and `Power −10` on **the batter who hit the home run** (`Who` = `event.BatterId`, resolved at add time), `ThisGame`, `stacking: max` (a second home run by the same batter doesn't deepen the curse, but other batters can be cursed too). Proc 1.0.
- **Announce:** at the cursed batter's next `PlateAppearanceStart` against the owner, once per cursed batter per game, importance 1, key `ability.grudge_holder.trigger` (e.g. "Okafor hasn't forgotten what Rivera did in the 2nd.").
- Code because it targets an **opposing** player chosen from the event, and its announcement needs per-batter once-per-game bookkeeping, neither of which the data format (E9.1) supports.

### 7. Night Owl (data)
- **Owner/trigger:** batter, `PlateAppearanceStart`.
- **Condition:** `state.Inning >= 7 && actor.IsBatter`.
- **Effects:** `Contact +8, ThisPA` and `Power +5, ThisPA`. Proc 1.0.
- **Announce:** `once_per_game`, importance 1, key `ability.night_owl.trigger`.
- Unlike Clutch Gene it doesn't need runners in scoring position, and its boost is smaller. A Night Owl with Clutch Gene stacks both (different sources).

### 8. Bases-Loaded Calm (data; replaces Rattled, 2026-11-11)
- **Owner/trigger:** pitcher, `BeforePitch`.
- **Condition:** `actor.IsPitcher && state.BasesLoaded`.
- **Effects:** `Composure +12, ThisPitch` and `Control +5, ThisPitch`. Proc 1.0.
- **Announce:** `once_per_game`, importance 1, key `ability.bases_loaded_calm.trigger` (the first bases-loaded pitch of the game).

### 9. Moonshot (data, plan §8.4, verbatim)
- **Owner/trigger:** batter, `OnEvent(home_run)`.
- **Condition:** `event.Distance >= 440`. Proc 0.25.
- **Effects:**
  - `emit: { subtype: crowd_frenzy, narration_key: custom.crowd_frenzy }`;
  - `modifier: { target: team, attr: Clutch, op: add, amount: 5, duration: ThisInning }`. Because the batter's side is batting, `ThisInning` covers the rest of that half-inning.
- **Announce:** `always`, importance 2, key `ability.moonshot.trigger`.

## Scope

- [x] `content/abilities/starter.yaml` with the 7 data abilities. Each has `id`, `name`, a user-facing `description`, `version: 1`, `polarity`, `owner`, `trigger`, `condition`, `effects`, `proc_chance`, `narration_key`, `announce` and `importance`.
- [x] `internal/abilities/code/cannon_arm.go` and `grudge_holder.go`, registered via E9.2 with `Meta`.
- [x] Narration in `content/narration/abilities.yaml`: at least 3 variants per `ability.<id>.trigger` key and for `custom.crowd_frenzy`, using `{{.Player.Last}}`-style placeholders validated by E4.2. E4b.6 owns the broader custom-event lines; coordinate there so keys aren't duplicated.
- [x] Player generator (E1.3) extension: assign abilities **at random**. Generation is fully random by product decision (see E1.3), so there are no archetypes and no stat thresholds. Proposed frequencies, configurable in the generator config:
  - about 20% of position players and 20% of pitchers get exactly one ability, about 3% get two (never the same one twice);
  - the ability is drawn uniformly from those the player may roll (E9.1 `draw_for`): position players from batter, runner, fielder and `any` abilities; pitchers from pitcher, batter and `any` abilities. This is structural, not tuning: a pitcher-only ability can't trigger for a position player;
  - `polarity: negative` abilities are never drawn (boons only);
  - replacement players added after a game (README: roster removal only after games) are generated the same way.
- [x] `docs/abilities.md`: a table of the nine abilities with mechanics and tuning knobs.
- [x] Balance smoke test via `simcli` (E13.1 harness if available). Report each ability's trigger rate per game and its headline effect (e.g. Clutch Gene owners' AVG with RISP late vs. without). No hard targets yet; E13.4 formalises them.

## Out of scope

- The UI badges and list: E9.5.
- The full balance report and tuning: E13.4, E13.2.
- Abilities using outcome overrides (E8.4). None of the nine do.
- Injuries and leadership/morale abilities: not in v1 (working assumption 7).

## Technical notes

- **Packages / files:** `content/abilities/starter.yaml`, `internal/abilities/code/{cannon_arm,grudge_holder}.go`, `content/narration/abilities.yaml`, the generator config from E1.3.
- **Gotchas:**
  - The proc roll only happens after the condition passes (E9.1), so abilities whose condition fails never consume RNG.
  - Cannon Arm's runner modifiers must resolve target IDs at add time (current runners), not "batting team", or the batter-runner gets penalised too.
  - Grudge Holder's curse lives on the batter, not on the owner: it must keep applying while that batter is at the plate, and it must not leak into other games (`ThisGame`).

## Acceptance criteria

- [x] All 9 abilities load at startup with no validation errors, each with a faction and an origin. The 2 code abilities are registered. `cmd/seed` writes 9 `abilities` rows (7 `data`, 2 `code`).
- [x] Per ability, a deterministic scripted-scenario test (fixed seed with a contrived state) shows the trigger firing under its condition and not otherwise, the expected modifier present for exactly its duration, and the announcement emitted per its policy.
- [x] Over 1,000 games, every ability whose engine dependency is present triggers at least once, and no ability announces more than 6 times per game on average (anti-spam).
- [x] Bases-Loaded Calm applies only on pitches with the bases loaded, by the owner, and announces at most once per game.
- [x] Grudge Holder: after a home run off the owner, that batter's effective Contact and Power are lowered for every later PA in the game (and only that batter), the announcement fires once at their next PA, and a home run off a different pitcher curses nobody.
- [x] Moonshot procs about 25% of qualifying home runs (± 5% over ≥ 400 qualifying HRs).
- [x] Night Owl never triggers before the 7th inning and announces at most once per game.
- [x] Generated leagues have ability frequencies within ± 3 percentage points of the configured shares. Pitchers hold batter abilities as well as pitcher ones, no player holds a negative ability, and no position player holds a pitcher-only ability.
- [x] Every `narration_key` used resolves to at least 3 template variants. The narration validator passes.
- [x] Determinism: a game with all nine abilities present is byte-identical across runs (100 seeds).

## Test plan

- Scenario tests in `internal/abilities/starter_test.go` with a fake game state and a fake `hooks.Context` that records requests.
- Engine integration over many seeds for rates (skipped under `-short`).
- Narration validation test (E4.2) over `abilities.yaml`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/abilities.md` updated.
