# E24.5 — Abilities that scale with Leadership, Stamina and Durability

| Field | Value |
|---|---|
| **Epic** | E24 — Pressure & Form |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E24.4, E24.1, E24.2 |
| **Blocks** | E22.2 |
| **Plan refs** | M5 plan §1 (Unread attributes), §8.1, §8.2, §15; [lore.md](../lore.md) §0.3, §4-§5, §8.3; [ability-catalog.md](../ability-catalog.md) |
| **Area** | content |
| **Status** | Done |

## User story

As a fan, I want a dozen more abilities where a player's Leadership, Stamina or Durability decides how big or how often the effect is, so that those attributes show up across many rosters and the offseason boosts to them (E19.2) land somewhere.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **Built as specified:** the twelve abilities in `content/abilities/scaled-batch-1.yaml` and their narration (4 lines each) as written, except the two below; `draw_for` comes from each owner's default where the YAML has none.
- **Bottomless Refill gives Contact +8, not AvoidK +10,** on two-strike pitches. The A/B flagged AvoidK `unexpected_sign` at every attribute value (the holder's K% +0.3 to +0.6 points): in this engine AvoidK only turns two-strike contact into fouls (`pitch.FoulProb`), which lengthens the plate appearance and adds strikeouts. Lowering the amount can't fix a sign, so the effect changed; more contact still means more fouls, so the lines still fit. (AvoidK hurting a batter on its own is an engine modelling question, not this story's: Sewer Rat pairs it with Contact.)
- **Field General scales 2/4/8 at Leadership 50/70/90** (`per: 5, min: 2, max: 8`; planned `per: 10, min: 1, max: 5`): +1 Control registered as nothing. Still `weak`: a fielder's metrics don't see the pitcher's Control, and its win% (+0.5 to +0.7) is inside the interval.
- **Two Go changes, not one:** besides `hit_by_pitch`, `effects.NewEventView` gained `stolen_base` and `caught_stealing` (the runner). Full Tank's announcement (`on: stolen_base, when: event.RunnerId == actor.ID`) never fired without it, and nor had Speed Demon's since E9.3: now 0.10 and 0.15 a game. Announcements only; no roll changes.
- **Measured** (replacing the Expected table): fire rates per owner per game: Rally Cry 0.51 announcements, Field General 0.99 (74 events changed), Victory Lap 0.12, Team First 0.65, Diesel 1.00, Bottomless Refill 0.95, Full Tank 0.10 (8.7 events), Overtime 0.08, Thick Skin 0.86, Short Memory 0.03, Dust Off 0.05, Back Up Again 0.02. Win% at 50: Rally Cry +0.3, Field General +0.5, Victory Lap +0.0, Team First +0.3, Diesel +0.1, Bottomless Refill +0.1, Full Tank −0.1, Overtime +0.1, Thick Skin +0.1, the three rare ones +0.0 (all ± 0.1-0.6). At 90 vs 10, each is larger or equal within the interval. `weak`: the three rare ones, Victory Lap and Field General; no `strong` or `unexpected_sign`. Tables in `docs/abilities.md`.
- **The Glove Relic** (E19.3) needs a position decision for every fielder ability: Field General and Short Memory read no position, so both are in `items.GloveEveryPosition` (so a catcher can now learn one). `TestGloveRelic` gives the team those two for its original cases and adds one where the catcher learns one.
- **Tests:** `internal/abilities/scaledbatch1_test.go` (each in its situation and not outside it, the arming events, the scaled amounts at 10/50/90, every limit at 10/50/90 over 15 chances); E24.4's and E9.6's tests now count the twelve.

> **Revised 2026-12-04 (note):** E24.2 landed: Composure counts through the rattle shield (`shield = clamp((100 − Composure)/50, 0, 2)`, `calmBonus` 2.3, `k` 1.5); a Composure boost matters only while the pitcher carries a load.

E24.4 builds the mechanism (`amount_from`, `limit_from`, `limit`, `arm`, the kit helpers) and ships four abilities: Captain and Huddle Up (Leadership), Workhorse (Stamina), Second Wind (Durability). Four is too few for E19.2's `requires_scaled` items to find holders on most teams, and for the attributes to feel real. This is a content batch on top, like E9.6 (`stories/E9-06-catalog-abilities-batch-1.md`, `content/abilities/catalog-1.yaml`): data abilities only, YAML and narration, no Go.

### Product decisions (already made)

- **Boons only** (2026-11-11): no ability lowers its owner. Helping teammates is fine.
- **Leadership, Stamina, Durability are ability-only** (2026-11-26): the engine never reads them; abilities scale with the owner's value at game start (E24.4).
- **The shape of each kind** (coordinator brief, 2026-11-26): Leadership abilities usually help **teammates**; Stamina ones usually have **per-game uses**; Durability ones usually **bounce back after something bad**.
- **Effects may use** only attributes the engine reads, plus Clutch (batters, E24.1) and Composure (pitchers, E24.2).
- Faction and origin are internal. Narration references the lore, never explains it, never names lore characters; they/them for players.

### How it works today (after E24.4)

- **Fields** (`docs/abilities.md`, "Scaling with an attribute (E24.4)"): `amount_from: {attr, above, per, min, max}` gives `clamp(floor((value − above)/per), min, max)` (above defaults to 50, `min ≥ 1`, `max ≤ 20`, `op: add` only); `limit_from: {attr, per, min, max}` gives `clamp(floor(value/per), min, max)`; `limit: N`; `arm: {on, when}` (fires at the trigger only after the arming event; firing disarms). Only Leadership, Stamina, Durability are allowed in `attr`.
- **Owners** (`internal/abilities/kit/kit.go`, `OwnerIs`): `batter` at the plate; `pitcher` pitching; `runner` on base or the event's runner; `fielder` when the owner's team is in the field and either no play fielder is set (e.g. `BeforePitch`) or the owner is the play's fielder (e.g. `OnEvent(error)`); `any` is batter, pitcher, runner, the event's fielder, or on base. Note: `any` doesn't include "in the field before a pitch", so a fielding ability uses `owner: fielder`.
- **Conditions** (`mods.CondState`, `effects.Env`): `state.Inning`, `Outs`, `Strikes`, `ScoreDiff` (the owner's team minus the other), `RunnersInScoringPosition`, `RunnerOnFirst/Second/Third` (E24.4), `Pressure` (E24.1); `actor.IsBatter`, `IsPitcher`, `IsRunner`, `IsFielder`; `event.BatterId`, `PitcherId` (also on `home_run`), `FielderId` (on `error`), `RunnerId`, `Kind` (an out's: `dp` for a double play).
- **Modifier conditions** per effect (`modifier.condition`) let one `any` ability give a batter one thing and a pitcher another (Seventh Heaven does this, `content/abilities/catalog-1.yaml:200`).
- **Consistency can't be an effect:** E24.3 reads it once at game start and rejects modifiers on it. Decision: none of these abilities touch it.
- **Generator:** every drawable ability is in the pool (`abilities.Registry.Drawable`), filtered by `draw_for`.
- **Balance tooling:** `simcli abilities --n 1000` (fire rates, generated league), `simcli abilities-report` with E24.4's `--holder-attr Key=Value` (paired A/B on the average league).

### Decisions

- **Decision: 12 abilities, 4 per attribute.** With E24.4's four, that's 6 Leadership, 5 Stamina and 5 Durability abilities in the pool.
- **Decision: owners mix.** Batters 5, pitchers 2, fielders 2, runner 1, `any` 2.
- **Decision: one line of Go, no engine change.** Every ability uses fields and conditions that exist after E24.1, E24.2 and E24.4, except that `effects.NewEventView` has no case for `hit_by_pitch` (`internal/effects/effects.go:63-99`), so `event.BatterId` is empty on it. Back Up Again needs it: add the case (`v.BatterId, v.PitcherId = string(p.BatterID), string(p.PitcherID)`) with a test. It changes no existing ability (none reads `hit_by_pitch`). Anything else that would need new code is dropped from the batch rather than grow the story.
- **Decision: file** `content/abilities/scaled-batch-1.yaml`, next to E24.4's `scaled.yaml`.
- Reused ideas from `ability-catalog.md`: **Spicy** (after a home run allowed) becomes Thick Skin's arming event; **Extra-Innings Blessing** becomes Overtime; **Fan Favorite**'s team boost after the owner's big moment becomes Victory Lap. Mark them in the catalog.

## Scope

### 1. The abilities

`content/abilities/scaled-batch-1.yaml`:

```yaml
# Scaled abilities, batch 1 (story E24.5): each scales with Leadership,
# Stamina or Durability, the owner's value at game start (E24.4). All data,
# all boons. Format: docs/abilities.md ("Scaling with an attribute").
# Numbers are starting points for the A/B run.
#
# faction and origin are internal design data (lore.md): never shown,
# served or narrated outright.

# ---------------------------------------------------------------- Leadership

# Once a game, late and trailing: the rest of the inning hits behind them.
# Leadership 50 -> +3, 70 -> +4, 80 -> +6, 90 and up -> +8.
- id: rally_cry
  name: "Rally Cry"
  description: "Once a game, when this player bats in the 7th or later with the team behind, the whole lineup gets extra Contact for the inning. More with higher Leadership."
  faction: Bleacher Battalions
  origin: "Started the chants in the cheap seats before going pro. Still starts them, from the batter's box."
  version: 1
  polarity: positive
  owner: batter
  trigger: PlateAppearanceStart
  condition: "actor.IsBatter && state.Inning >= 7 && state.ScoreDiff < 0"
  effects:
    - modifier:
        target: team
        attr: Contact
        op: add
        amount_from: { attr: Leadership, above: 50, per: 5, min: 3, max: 8 }
        duration: ThisInning
  limit: 1
  proc_chance: 1.0
  narration_key: ability.rally_cry.trigger
  announce: always
  importance: 2

# Runners in scoring position: the pitcher gets Control on each pitch (team
# target; only the pitcher reads Control). Leadership 50 -> +1, 70 -> +2,
# 90 -> +4, 100 -> +5.
- id: field_general
  name: "Field General"
  description: "With runners in scoring position, this fielder steadies the pitcher: extra Control. More with higher Leadership."
  faction: Byte Knights
  origin: "Runs the defense like a tournament bracket. Honor in the code, signals in the glove."
  version: 1
  polarity: positive
  owner: fielder
  draw_for: [position]
  trigger: BeforePitch
  condition: "actor.IsFielder && !actor.IsPitcher && state.RunnersInScoringPosition"
  effects:
    - modifier:
        target: team
        attr: Control
        op: add
        amount_from: { attr: Leadership, above: 50, per: 10, min: 1, max: 5 }
        duration: ThisPitch
  proc_chance: 1.0
  narration_key: ability.field_general.trigger
  announce: once_per_game
  importance: 1

# After the owner's home run, everyone else gets Power for the inning.
# Leadership 50 -> +2, 70 -> +2, 80 -> +3, 100 -> +5.
- id: victory_lap
  name: "Victory Lap"
  description: "After this player homers, the rest of the lineup gets extra Power for the inning. More with higher Leadership."
  faction: NovaCast
  origin: "Media-trained to share the spotlight. Every home run is a group shot."
  version: 1
  polarity: positive
  owner: batter
  trigger: OnEvent(home_run)
  condition: "event.BatterId == actor.ID"
  effects:
    - modifier:
        target: team
        attr: Power
        op: add
        amount_from: { attr: Leadership, above: 50, per: 10, min: 2, max: 6 }
        duration: ThisInning
  proc_chance: 1.0
  narration_key: ability.victory_lap.trigger
  announce: always
  importance: 1

# Batting or pitching while behind: Clutch and Contact at the plate,
# Composure on the mound. Twice a game below Leadership 60, three times
# from 60, four from 80.
- id: team_first
  name: "Team First"
  description: "When the team is behind, extra Contact and Clutch at the plate or Composure on the mound, a few times a game. More times with higher Leadership."
  faction: Accord League
  origin: "Signed every page of the Accords handbook, including the one about team spirit. Read it twice."
  version: 1
  polarity: positive
  owner: any
  trigger: PlateAppearanceStart
  condition: "state.ScoreDiff < 0 && (actor.IsBatter || actor.IsPitcher)"
  effects:
    - modifier: { attr: Contact, op: add, amount: 4, duration: ThisPA, condition: "actor.IsBatter" }
    - modifier: { attr: Clutch, op: add, amount: 10, duration: ThisPA, condition: "actor.IsBatter" }
    - modifier: { attr: Composure, op: add, amount: 8, duration: ThisPA, condition: "actor.IsPitcher" }
  limit_from: { attr: Leadership, per: 20, min: 2, max: 4 }
  proc_chance: 1.0
  narration_key: ability.team_first.trigger
  announce: once_per_game
  importance: 1

# ---------------------------------------------------------------- Stamina

# Late innings: Velocity for a few batters. Stamina 25 -> 1, 50 -> 2,
# 75 -> 3, 100 -> 4.
- id: diesel
  name: "Diesel"
  description: "+8 Velocity for a few batters from the 7th inning on. More batters with higher Stamina."
  faction: OmniDyne
  origin: "OmniDyne Reinforced Chassis, rated for late innings. Warms up around the seventh."
  version: 1
  polarity: positive
  owner: pitcher
  trigger: PlateAppearanceStart
  condition: "actor.IsPitcher && state.Inning >= 7"
  effects:
    - modifier: { attr: Velocity, op: add, amount: 8, duration: ThisPA }
  limit_from: { attr: Stamina, per: 25, min: 1 }
  proc_chance: 1.0
  narration_key: ability.diesel.trigger
  announce: once_per_game
  importance: 1

# Two-strike pitches: AvoidK, for a budget of pitches. Stamina 20 -> 2,
# 50 -> 5, 100 -> 10.
- id: bottomless_refill
  name: "Bottomless Refill"
  description: "+10 AvoidK on two-strike pitches, for a number of pitches a game. More pitches with higher Stamina."
  faction: Gulp
  origin: "Carries a Gulp Bottomless Refill card in the back pocket. Keeps going back for more."
  version: 1
  polarity: positive
  owner: batter
  trigger: BeforePitch
  condition: "actor.IsBatter && state.Strikes == 2"
  effects:
    - modifier: { attr: AvoidK, op: add, amount: 10, duration: ThisPitch }
  limit_from: { attr: Stamina, per: 10, min: 2, max: 10 }
  proc_chance: 1.0
  narration_key: ability.bottomless_refill.trigger
  announce: once_per_game
  importance: 1

# On base: Speed and BaseRunning for the plate appearance, a few times a
# game. Stamina 20 -> 1, 60 -> 3, 100 -> 5.
- id: full_tank
  name: "Full Tank"
  description: "+10 Speed and +5 BaseRunning while on base, a few times a game. More times with higher Stamina."
  faction: Chrome Mongrels
  origin: "The tank's always full on the night runs. Somebody else pays for the gas."
  version: 1
  polarity: positive
  owner: runner
  draw_for: [position, pitcher]
  trigger: PlateAppearanceStart
  condition: "actor.IsRunner"
  effects:
    - modifier: { attr: Speed, op: add, amount: 10, duration: ThisPA }
    - modifier: { attr: BaseRunning, op: add, amount: 5, duration: ThisPA }
  limit_from: { attr: Stamina, per: 20, min: 1 }
  proc_chance: 1.0
  narration_key: ability.full_tank.trigger
  announce: { on: stolen_base, when: "event.RunnerId == actor.ID" }
  importance: 1

# Extra innings, either role. Stamina 20 -> 1, 60 -> 3, 100 -> 5 plate
# appearances.
- id: overtime
  name: "Overtime"
  description: "In extra innings, +8 Contact at the plate or +8 Control on the mound, a few times. More times with higher Stamina."
  faction: Church of the Infinite Inning
  origin: "Believes the tenth inning is where the game finally starts listening."
  version: 1
  polarity: positive
  owner: any
  trigger: PlateAppearanceStart
  condition: "state.Inning >= 10 && (actor.IsBatter || actor.IsPitcher)"
  effects:
    - modifier: { attr: Contact, op: add, amount: 8, duration: ThisPA, condition: "actor.IsBatter" }
    - modifier: { attr: Control, op: add, amount: 8, duration: ThisPA, condition: "actor.IsPitcher" }
  limit_from: { attr: Stamina, per: 20, min: 1 }
  proc_chance: 1.0
  narration_key: ability.overtime.trigger
  announce: once_per_game
  importance: 2

# ---------------------------------------------------------------- Durability

# A home run allowed arms it; the next batter faces a sharper pitcher.
# Durability 25 -> 1, 50 -> 2, 100 -> 4.
- id: thick_skin
  name: "Thick Skin"
  description: "After giving up a home run, +8 Movement and +4 Control against the next batter, a few times a game. More times with higher Durability."
  faction: Runoffs
  origin: "Grew up in the storm drains, where getting knocked down is the warm-up."
  version: 1
  polarity: positive
  owner: pitcher
  trigger: PlateAppearanceStart
  condition: "actor.IsPitcher"
  arm: { on: home_run, when: "event.PitcherId == actor.ID" }
  effects:
    - modifier: { attr: Movement, op: add, amount: 8, duration: ThisPA }
    - modifier: { attr: Control, op: add, amount: 4, duration: ThisPA }
  limit_from: { attr: Durability, per: 25, min: 1 }
  proc_chance: 1.0
  narration_key: ability.thick_skin.trigger
  announce: always
  importance: 1

# Their own error: Hands and Reaction for the rest of the inning.
# Durability below 66 -> once a game, 66-98 -> twice, 99 and up -> three times.
- id: short_memory
  name: "Short Memory"
  description: "After making an error, +10 Hands and +5 Reaction for the rest of the inning. More often with higher Durability."
  faction: Order of the Horsehide
  origin: "The monks teach that the last grounder is already in the past. So is the error."
  version: 1
  polarity: positive
  owner: fielder
  trigger: OnEvent(error)
  condition: "event.FielderId == actor.ID"
  effects:
    - modifier: { attr: Hands, op: add, amount: 10, duration: ThisInning }
    - modifier: { attr: Reaction, op: add, amount: 5, duration: ThisInning }
  limit_from: { attr: Durability, per: 33, min: 1 }
  proc_chance: 1.0
  narration_key: ability.short_memory.trigger
  announce: always
  importance: 1

# Grounding into a double play arms it; the next plate appearance gets
# Power and Contact. Durability 25 -> 1, 50 -> 2, 100 -> 4.
- id: dust_off
  name: "Dust Off"
  description: "After grounding into a double play, +8 Power and +4 Contact in the next plate appearance. More often with higher Durability."
  faction: Aurelian
  origin: "Fell off a Heights balcony once. Got up, dusted off, finished the drink."
  version: 1
  polarity: positive
  owner: batter
  trigger: PlateAppearanceStart
  condition: "actor.IsBatter"
  arm: { on: out, when: "event.BatterId == actor.ID && event.Kind == 'dp'" }
  effects:
    - modifier: { attr: Power, op: add, amount: 8, duration: ThisPA }
    - modifier: { attr: Contact, op: add, amount: 4, duration: ThisPA }
  limit_from: { attr: Durability, per: 25, min: 1 }
  proc_chance: 1.0
  narration_key: ability.dust_off.trigger
  announce: always
  importance: 1

# Being hit by a pitch arms it (needs the hit_by_pitch case in
# effects.NewEventView, E24.5). Durability 25 -> 1, 50 -> 2, 100 -> 4.
- id: back_up_again
  name: "Back Up Again"
  description: "After being hit by a pitch, +10 Contact in the next plate appearance. More often with higher Durability."
  faction: Synthexa
  origin: "Synthexa shock-absorbing padding, worn under the jersey. Warrantied against bruises, not pride."
  version: 1
  polarity: positive
  owner: batter
  trigger: PlateAppearanceStart
  condition: "actor.IsBatter"
  arm: { on: hit_by_pitch, when: "event.BatterId == actor.ID" }
  effects:
    - modifier: { attr: Contact, op: add, amount: 10, duration: ThisPA }
  limit_from: { attr: Durability, per: 25, min: 1 }
  proc_chance: 1.0
  narration_key: ability.back_up_again.trigger
  announce: always
  importance: 1
```

**Owners:** batters rally_cry, victory_lap, bottomless_refill, dust_off, back_up_again; pitchers diesel, thick_skin; fielders field_general, short_memory; runner full_tank; `any` team_first, overtime. **By attribute:** Leadership rally_cry, field_general, victory_lap, team_first; Stamina diesel, bottomless_refill, full_tank, overtime; Durability thick_skin, short_memory, dust_off, back_up_again.

**The one Go change:** the `hit_by_pitch` case in `effects.NewEventView` (Decisions), with a test that `event.BatterId` and `event.PitcherId` are set on it.

### 2. Narration

Append to `content/narration/abilities.yaml` (`{{.Player}}` is the owner):

```yaml
- key: ability.rally_cry.trigger
  text:
    - "{{.Player.Last}} turns to the dugout and yells something. The whole bench is on its feet."
    - "{{.Player.Last}} isn't having it. Neither is anyone else in that dugout now."
    - "Down late, and {{.Player.Last}} has the lineup believing."
    - "{{.Player.Last}} starts a chant from the batter's box. It catches on."

- key: ability.field_general.trigger
  text:
    - "{{.Player.Last}} jogs in for a word with the pitcher. Short and to the point."
    - "{{.Player.Last}} is waving the defense into place. Everybody listens."
    - "{{.Player.Last}} calls out the coverage, and the pitcher nods."
    - "Runners in scoring position, and {{.Player.Last}} is running the show from the field."

- key: ability.victory_lap.trigger
  text:
    - "{{.Player.Last}} high-fives the entire dugout. Every single hand."
    - "{{.Player.Last}} rounds third pointing at the bench. They're next."
    - "That home run lit up the whole dugout, not just {{.Player.Last}}."
    - "{{.Player.Last}} gets back to the bench and hands out the confidence."

- key: ability.team_first.trigger
  text:
    - "Behind, and {{.Player.Last}} isn't letting anyone hang their head."
    - "{{.Player.Last}} has seen this team come back before."
    - "{{.Player.Last}} plays like the scoreboard is a suggestion."
    - "Trailing, and {{.Player.Last}} digs in for the team."

- key: ability.diesel.trigger
  text:
    - "Late innings, and {{.Player.Last}} is only now warming up."
    - "{{.Player.Last}} finds another gear in the seventh."
    - "The radar gun is climbing. {{.Player.Last}} runs better late."
    - "{{.Player.Last}} has plenty left in the tank."

- key: ability.bottomless_refill.trigger
  text:
    - "Two strikes, and {{.Player.Last}} just keeps fouling them off."
    - "{{.Player.Last}} is in no hurry. Another foul ball."
    - "{{.Player.Last}} can do this all day, and might."
    - "Foul, foul, foul. {{.Player.Last}} keeps going back for more."

- key: ability.full_tank.trigger
  text:
    - "{{.Player.Last}} takes off and doesn't look back."
    - "{{.Player.Last}} still has plenty of gas on the basepaths."
    - "Another base for {{.Player.Last}}, who never seems to slow down."
    - "{{.Player.Last}} runs like the night is young."

- key: ability.overtime.trigger
  text:
    - "Extra innings, and {{.Player.Last}} looks like this is the part they came for."
    - "{{.Player.Last}} is just getting started. The game keeps going."
    - "Free baseball, and {{.Player.Last}} is fresh as the first inning."
    - "The game never ends, and {{.Player.Last}} doesn't mind."

- key: ability.thick_skin.trigger
  text:
    - "{{.Player.Last}} gave one up and doesn't care. Next batter."
    - "That home run bounced right off {{.Player.Last}}."
    - "{{.Player.Last}} gets a new ball and gets back to work."
    - "{{.Player.Last}} has been knocked down before. Back up already."

- key: ability.short_memory.trigger
  text:
    - "{{.Player.Last}} has already forgotten that error."
    - "{{.Player.Last}} pounds the glove. Hit it here again."
    - "{{.Player.Last}} shakes it off and gets set."
    - "Whatever that was, {{.Player.Last}} is past it."

- key: ability.dust_off.trigger
  text:
    - "{{.Player.Last}} hit into two outs last time. They've moved on."
    - "{{.Player.Last}} dusts off and steps back in."
    - "{{.Player.Last}} is back, and swinging bigger."
    - "Last time was a double play. {{.Player.Last}} would like a do-over."

- key: ability.back_up_again.trigger
  text:
    - "{{.Player.Last}} wore one last time. They're back at the plate like nothing happened."
    - "{{.Player.Last}} rubs the bruise once and digs in."
    - "Hit by a pitch earlier, and {{.Player.Last}} looks fine about it."
    - "{{.Player.Last}} is back up again. Naturally."
```

### 3. Expected effect sizes

Starting expectations, to be replaced by the measured numbers (fire rates from `simcli abilities` on a generated league; win% from the A/B at the default 50):

| Ability | Fires (per owner per game) | Expected effect | Expected win% delta |
|---|---|---|---|
| rally_cry | ~0.35 (late, trailing, ≤ 1) | team Contact +3..+8 for 1-4 PAs | +0.2 to +0.8 |
| field_general | 3-6 pitches with RISP | pitcher Control +1..+5 per pitch | +0.1 to +0.6 |
| victory_lap | ~0.1 | team Power +2..+5 for 0-4 PAs | +0.0 to +0.2 |
| team_first | 2-4 PAs when trailing | batter Contact +4, Clutch +10; pitcher Composure +8 | +0.2 to +0.6 |
| diesel | 1-4 batters from the 7th | Velocity +8 | +0.2 to +0.8 |
| bottomless_refill | 2-10 two-strike pitches | AvoidK +10 | +0.1 to +0.4 |
| full_tank | 1-5 PAs on base | Speed +10, BaseRunning +5 | +0.1 to +0.4 |
| overtime | ~0.1 (extra innings only) | Contact or Control +8 | +0.0 to +0.3 |
| thick_skin | ~0.9 (one per HR allowed, capped) | Movement +8, Control +4 for one batter | +0.1 to +0.3 |
| short_memory | ~0.08 (errors are rare) | Hands +10, Reaction +5 for the inning | ~0 (weak expected) |
| dust_off | ~0.1 | Power +8, Contact +4 for one PA | ~0 to +0.1 (weak expected) |
| back_up_again | ~0.03 (one per HBP) | Contact +10 for one PA | ~0 (weak expected) |

A `weak` flag is acceptable for the three rare ones: they're flavour with a real effect when they fire, like Cannon Arm and Moonshot. A `strong` or `unexpected_sign` flag is not: lower the amount, the `max` or the limit and rerun.

### 4. Balance runs and docs

- [ ] `make abilities-check` passes.
- [ ] `go run ./cmd/simcli abilities --n 1000`: record the 12 rows in `docs/abilities.md`.
- [ ] `go run ./cmd/simcli abilities-report --abilities rally_cry,field_general,victory_lap,team_first,diesel,bottomless_refill,full_tank,overtime,thick_skin,short_memory,dust_off,back_up_again --games 4000` at the default, with `--holder-attr Leadership=90 --holder-attr Stamina=90 --holder-attr Durability=90`, and the same at 10. Record the three tables in `docs/abilities.md` ("Scaled abilities, batch 1 (E24.5)"), replace the "Expected" columns above with the measured ones in the story's Revised note, and check each ability's delta is larger (or equal within the CI) at 90 than at 10.
- [ ] `ability-catalog.md`: add the 12 under their owner sections marked **shipped (E24.5)**, and mark Spicy, Extra-Innings Blessing and Fan Favorite as reworked into Thick Skin, Overtime and Victory Lap.
- [ ] `lore.md` §8.3: one line each with the in-world origin.

## Out of scope

- The mechanism (E24.4) and any new condition field or engine change (apart from the one `NewEventView` case above).
- Consistency as an effect (rejected by E24.3).
- Code abilities. A scaled code ability can come later with the kit helpers.
- Items that grant these abilities (E19.3) or raise the attributes (E19.2).

## Technical notes

- **Files:** `content/abilities/scaled-batch-1.yaml` (new), `content/narration/abilities.yaml`, `internal/effects/effects.go` (the `hit_by_pitch` case), `docs/abilities.md`, `ability-catalog.md`, `lore.md`.
- **Determinism:** every ability has `proc_chance: 1` and draws nothing; limits and arming are per-hook state rebuilt on replay. Games without these abilities are unchanged; `make calibrate-smoke` is unaffected (calibration plays no abilities).
- **The generator pool** grows by 12, so newly generated players draw from 16 more abilities than before E24.4, and each older ability is drawn less often. Note it in `docs/generation.md`.
- **Team-target modifiers:** Rally Cry, Field General and Victory Lap target `team`. A team Contact or Power boost reaches whoever bats; a team Control boost reaches only the pitcher. The owner is included in `team`, which is fine (boons).
- **Clutch and Composure** in Team First count through E24.1's pressure shift and E24.2's rattle shield. That's why this story depends on both: tune it on the final engine.

## Acceptance criteria

- [ ] `make abilities-check` passes; every ability has a faction from `abilities.Factions`, an origin, a narration key with at least 4 lines, and a `draw_for`.
- [ ] Each ability fires in a fixture game in its intended situation and not outside it (one table-driven test per ability, like `catalog1_test.go`): e.g. Rally Cry fires once at most even when the team trails all night; Dust Off fires in the PA right after the owner's double play and never otherwise; Short Memory only after the owner's own error.
- [ ] Each limit holds: with the owner's attribute at 10, 50 and 90, the ability fires at most `limit_from`'s count in a game built to give it more chances.
- [ ] `go test ./internal/narration -count=1` passes with the new keys (golden updated on purpose and reviewed against the style guide: present tense, ≤ 120 characters, they/them, no lore explanations or character names).
- [ ] The A/B tables are in `docs/abilities.md`; no ability is flagged `strong` or `unexpected_sign`.

## Test plan

- `make abilities-check`.
- `go test ./internal/abilities ./internal/effects -count=1` (new `scaledbatch1_test.go`; the `hit_by_pitch` event view test).
- `go test ./internal/narration -count=1` (`-update` on purpose, review).
- `go run ./cmd/simcli abilities --n 1000`.
- `go run ./cmd/simcli abilities-report --abilities <the 12> --games 4000`, at default, 90 and 10.
- `make calibrate-smoke` (unchanged).
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
