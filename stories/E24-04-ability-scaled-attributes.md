# E24.4 — Ability-scaled attributes: Leadership, Stamina, Durability

| Field | Value |
|---|---|
| **Epic** | E24 — Pressure & Form |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | — |
| **Blocks** | E19.1, E19.2, E19.3, E24.5 |
| **Plan refs** | M5 plan §1 (Unread attributes), §8.1, §8.4, §8.7, §15 |
| **Area** | engine / content |
| **Status** | Done |

## User story

As a fan, I want a captain's Leadership, a workhorse's Stamina and a tough player's Durability to show up in what their abilities do, so that those attributes mean something without the engine pretending to model fatigue or morale.

## Context

**Revised 2026-12-03 (implemented):** differences from the text below.
- **Built as specified:** `AttrDef.AbilityOnly` and `domain.AbilityOnlyAttrs()`, the engine guard test, the modifier rejection in `mods.Table` and `effects` (shared message, `mods.AbilityOnlyError`), `RunnerOnFirst/Second/Third`, `hooks.BuildEnv.Attrs` (filled from the setup in `games.Builder.Prepare` and `Registry.BuildRoster` through `abilities.RosterAttrs`), `kit/scale.go`, `amount_from`, `limit`, `limit_from`, `arm`, `Def.ScalesWith`, `Registry.ScalesWith`, `Meta.ScalesWith`, the new `Factory` signature, the four abilities and their narration (copied from this file), `--holder-attr`, the docs and `lore.md`.
- **`amount: 0` stays valid without `amount_from`:** the rule is "not both", not "a non-zero amount". `simcli`'s no-op test fixture (`noop_test`, `amount: 0`) depends on a modifier that changes nothing.
- **The payload hides scaled amounts with a `MarshalJSON` on `events.AbilityEffect`:** `amount` is written for every fixed amount (0 included, in the same key order as before) and left out only when `scaled: true`. Existing payloads are byte-for-byte the same (`TestAbilityEffectJSON`). The struct tag is `amount,omitempty`, so `make generate` marks `amount` optional and adds `scaled` in `docs/events.md` and `web/src/types/events.ts`; the web reads neither.
- **A used-up ability also stops arming**, and the limiter is counted before the effects go on (a fire is the condition held and the proc passed).
- **The engine guard test** lives in `internal/engine/abilityonly_test.go` as specified; its self-test writes a throwaway file to a temp directory to prove the check names the file and line. The `mods` rejection test is `internal/engine/mods/abilityonly_test.go`.
- **The test-only code ability** is `test_scaled` (in `internal/abilities/scaled_test.go`): Control scaled by Leadership, at most Stamina/20 times a game.
- **The stored-game test** (`internal/games/scaled_test.go`) gives a Captain Leadership 83, plays seed 2 (seed 77, the other ability test's, never puts the leadoff hitter on base with a teammate up), checks the payload has no `amount`, searches `games.hooks` for the value 83 anywhere, and replays from a crash to the same log.
- **Narration golden unchanged:** `go test ./internal/narration` passes without `-update` (its golden doesn't sample the new keys).
- **A/B results** (4,000 games, `docs/abilities.md`, "Scaled abilities (E24.4)"): none `strong` or `unexpected_sign`; Captain +2.0±0.8 win% at 90 and too small to measure at 50 and 10 (both +2 Contact, identical runs); Workhorse fires 0.88/1.61/2.58 a game at 10/50/90 but moves win% by noise; Second Wind is limited by strikeouts (about 0.75 a game at any Durability); Huddle Up is `weak`. **"Larger at 90 than at 10" holds only for the fire counts and Captain's win%**; the other three are within noise at every level. Numbers left as shipped; E24.5/E22.2 can raise them.
- **Huddle Up's negative WPA/g is a report artifact:** it announces inside the home run's plate appearance, so `simcli abilities-report` counts that plate appearance (the home run against the holder) as active. Its paired win% delta doesn't grow with Leadership. Not fixed here (it's the report's rule for every ability that announces mid-PA).
- **No `placements` entry** was needed: Captain fires 0.79 times a game on the leadoff hitter.

Leadership, Stamina and Durability are hidden attributes the engine never reads. M5's offseason items raise them, but only for players whose abilities use them (E19.2's `requires_scaled`), and gear may carry them on a Prototype whose ability scales with them (E20.1). This story gives abilities a way to scale with these three, ships four abilities that do, and makes "the engine never reads them" a tested rule.

### Product decisions (already made, 2026-11-26)

- **Leadership, Stamina and Durability are never read by the core engine.** They exist only for abilities to scale with: how big an effect is, or how many times a game it can fire.
- **Data abilities get two new fields:**
  - an amount that scales with an attribute, e.g. `amount_from: {attr: Leadership, per: 10, above: 50, max: 8}`;
  - a per-game limit that scales with an attribute, e.g. `limit_from: {attr: Stamina, per: 20, min: 1}`.
- **Code abilities** get kit helpers that do the same.
- **Validation** rejects any other attribute in those fields.
- **New abilities, boons only:** Captain (Leadership), Workhorse (Stamina, pitcher: Control +8 with a runner on third, up to `Stamina/20` times a game; the name of the starter swapped for Grudge Holder in 2026-11), Second Wind (Durability, batter: Contact +8 in the PA after a strikeout, up to `Durability/25` times a game), and one more Durability or Leadership ability.
- Abilities are boons only; faction and origin are internal; narration references the lore, never explains it.

### How it works today

- **The attribute registry** (`internal/domain/attributes.go:88-117`): every `AttrDef` has `ID, Key, Group, Min, Max, Default, Description`. Stamina is "Pitches before fatigue" (line 111), Durability "Fatigue recovery" (114), Leadership "Team morale (hook-driven)" (116). There is no fatigue (README assumption 4); E2.7 was cancelled.
- **What the engine reads:** a grep of `internal/engine` (non-test) finds no `domain.Leadership`, `domain.Stamina` or `domain.Durability`. The purity test (`internal/engine/purity_test.go`) parses the engine's files with `go/parser` to ban imports; nothing bans attribute reads.
- **Modifiers** can target any attribute (`mods.Table.resolve`, `internal/engine/mods/table.go:154-205`; `effects.ModifierEffect.validate`, `internal/effects/effects.go:244-277`). No shipped content modifies these three.
- **Data abilities** (E9.1):
  - `abilities.Def` (`internal/abilities/def.go:55-75`): `id, name, description, faction, origin, version, owner, draw_for, trigger, condition, proc_chance, effects, narration_key, announce, importance, polarity, priority`. No per-game limit exists; "once a game" today means `announce: once_per_game`, which limits the announcement, not the effect.
  - Strict YAML keys: `defKeys`, `modifierKeys` (`def.go:229-235`); `unknownKeys` reports others with line numbers.
  - `effects.ModifierEffect` (`effects.go:214-222`): `target, attr, op, amount, duration, stacking, condition`. `Modifier(id, source, owner, side)` (`effects.go:293-315`) turns it into a `mods.Modifier`.
  - The hook: `buildDataHook(s, env)` (`internal/abilities/datahook.go:31-45`) unmarshals the stored definition; `dataHook` (`datahook.go:52-62`) keeps per-game state (`announced`, `pending`); `fire` (`datahook.go:134-182`) runs the owner pre-filter (`kit.OwnerIs`), the condition, the proc roll (`kit.Proc`), the effects and the announcement; `announce` (`datahook.go:185-197`) puts each modifier's `Amount` in the `ability_triggered` payload.
  - `DataFactoryVersion = "1"` (`datahook.go:22-23`).
- **Code abilities** (E9.2): `type Factory func(owner domain.PlayerID, side int, params map[string]any) (CodeHook, error)` (`internal/abilities/registry.go:32`); `Meta` (`registry.go:35-45`); `codeAbility.build(s, _ hooks.BuildEnv)` (`registry.go:117-133`). Shipped: `cannon_arm` and `grudge_holder` (`internal/abilities/code/code.go:12`, `code.Shipped`).
- **Specs and build env.** `Registry.Spec(ref, owner, side)` (`registry.go:251-270`) and `Catalog.Spec(id, owner, params)` (`internal/abilities/loader.go:132`) make the hook spec; `PlanRoster(away, home)` (`registry.go:272-298`) walks both lineups. `hooks.BuildEnv` (`internal/hooks/factory.go:24-26`) holds only `Definitions`. It's built in `games.Builder.Prepare` (`internal/games/setup.go:106`, which has the setup `Snapshot` with `Away`/`Home` team snapshots, `setup.go:178-195`), `Registry.BuildRoster` (`registry.go:316`, simcli and calibration) and `cmd/simcli/league.go:130` (global hooks only).
- **What's public.** `games.hooks` (the spec manifest) is listed by the game API without parameters (`internal/api/dto/games.go:156-158`, `hookRefs` at 244-256) but is exported **with** parameters in the default Parquet export (`internal/export/export.go:401`, no `--include-setup` needed). `setup_snapshot` holds hidden attributes and is admin-only (exported only with `--include-setup`).
- **Conditions** (`mods.CondState`, `internal/engine/mods/cond.go:22-33`): `RunnersOn`, `RunnersInScoringPosition`, `BasesLoaded`, but nothing says which base is occupied, so "a runner on third" can't be written today.
- **Events in conditions:** `effects.NewEventView` (`effects.go:55-100`) fills `BatterId` on `strikeout` and `PitcherId` on `home_run` (from the state). `kit.OwnerIs` with role `pitcher` checks `hc.Actors.Pitcher`, which the engine always sets (`game.go:405-407`).
- **Narration:** `content/narration/abilities.yaml`, one `ability.<id>.trigger` key per ability; `{{.Player}}` is the owner, `{{.Batter}}` the batter (Grudge Holder's lines use it). Style guide: `content/narration/README.md`.
- **Balance tooling:** `simcli abilities` (fire rates on a generated league, `cmd/simcli/abilities.go`) and `simcli abilities-report` (paired A/B on the average league, where every attribute is 50: `cmd/simcli/abilities_report.go`, `internal/calibration/abilities/ab.go`).

### Decisions

- **Decision: abilities read these attributes from the setup, through the build env, not the hook spec.** `hooks.BuildEnv` gains the setup's players' attributes. A factory hands the owner's three scaling values to the ability once, at build. They are never written into `games.hooks`: that column goes into the default Parquet export with its parameters, and attribute values must stay hidden. `setup_snapshot` already stores them, and replays and recoveries build hooks from the stored snapshot (`Prepare`), so the values come back the same.
- **Decision: values at game start, never live.** An ability's scaling is fixed for the game, so modifiers on Leadership, Stamina or Durability would do nothing. `mods.Table` and `effects` validation reject them. Gear (E20.1) is applied to the setup attributes, so it counts.
- **Decision: the formulas.**
  - `amount_from: {attr, above, per, min, max}` gives `clamp(floor((value − above) / per), min, max)`. `above` defaults to 50, `per` ≥ 1, `min` ≥ 1, `max` ≥ `min` and ≤ 20. `min ≥ 1` means every owner gets something: the generator draws abilities without looking at attributes, so an ability must never be a dud for a low-attribute owner. Only with `op: add`. Exactly one of `amount` and `amount_from`.
  - `limit_from: {attr, per, min, max}` gives `clamp(floor(value / per), min, max)`. `per` ≥ 1, `min` ≥ 1 (default 1), `max` optional (≥ `min`).
  - `limit: N` (N ≥ 1), a fixed per-game limit, for symmetry and for E24.5. At most one of `limit` and `limit_from`.
  - A limit counts **fires**: the times the condition held, the proc passed and the effects were applied. Once reached, the ability stops checking for the rest of the game (its condition isn't evaluated, and no proc is rolled, so it draws nothing more).
- **Decision: `arm`, for "after X, next time Y".** Second Wind needs per-game memory (a strikeout, then the owner's next PA). Instead of a code ability, data abilities get `arm: {on: <event>, when: <expr>}`: the matching event arms the ability, and it fires at its trigger only while armed; firing disarms it. E24.5's Durability abilities ("bounce back after something bad") need the same thing, so it pays for itself. Code abilities still get the kit helpers (tested with a test-only code ability), and `Meta.ScalesWith` for E19.1/E19.2.
- **Decision: `DataFactoryVersion` stays `"1"`.** Every existing definition plays exactly as before; the new fields only appear in new definitions.
- **Decision (product owner, 2026-11-26): announcements hide scaled amounts.** The `ability_triggered` payload lists each modifier's amount (E9.4). For a modifier whose amount came from `amount_from`, the payload **omits** `amount` and sets `scaled: true` instead (a new optional field, documented in `docs/events.md` via `make generate`). Showing the applied amount (e.g. Captain's `+6`) would reveal a band of a hidden attribute (Leadership 80-84), and hidden attributes are admin-only (README working assumption 2). Fixed amounts are still shown as today. The modifier itself is applied with its resolved amount as before; only the public payload changes. The resolved amount stays available to admin tools through the setup snapshot plus the definition. Narration templates for scaled abilities must not print an amount.
- **Decision: the fourth ability is Huddle Up** (Leadership, pitcher): after a home run off the owner, the fielders get Range and Hands for the rest of the half-inning. It uses both new fields on one attribute, targets teammates in the field (Captain targets teammates at the plate), and fires about once a game.
- **Decision: Captain's trigger** is the start of each teammate's plate appearance while the owner is on base: the batter gets Contact `+2..+8` for that PA. It needs no new event wiring, and it's "teammates get a bonus" in its plainest form. No Composure.
- **Decision: new condition fields `RunnerOnFirst`, `RunnerOnSecond`, `RunnerOnThird`** in `CondState`, for Workhorse and later content. They don't change play.

## Scope

### 1. The rule: ability-only attributes

- [x] `internal/domain/attributes.go`: add `AbilityOnly bool` to `AttrDef` (comment: "never read by the engine; only abilities scale with it, from its game-start value (E24.4)"). Set it for Stamina, Durability and Leadership, and change their descriptions:
  - Stamina: `"Ability-only: how many times a game some pitcher abilities fire (Workhorse)"`, group Pitching unchanged.
  - Durability: `"Ability-only: how often some abilities bounce back (Second Wind)"`.
  - Leadership: `"Ability-only: how much some abilities help teammates (Captain, Huddle Up)"`.

  Add `func AbilityOnlyAttrs() []AttrDef` (registry order). E19.1, E19.2 and E20.1 use it instead of hard-coding the three.
- [x] `internal/engine/abilityonly_test.go` (new): parse every non-test `.go` file under `internal/engine` (skipping the `tools` generators, like `purity_test.go`) and fail on any selector `domain.Leadership`, `domain.Stamina`, `domain.Durability`, and on any string literal `"Leadership"`, `"Stamina"` or `"Durability"`, naming the file and line. A second case checks that every attribute with `AbilityOnly` is one the test bans, so a fourth one can't slip through.
- [x] `mods.Table.resolve` (`table.go:154`): a modifier on an `AbilityOnly` attribute is an error, `"<attr> is read only by abilities, at game start (E24.4): a modifier on it would do nothing"`. It uses `def.AbilityOnly`, so the engine still never names the three.
- [x] `effects.ModifierEffect.validate`: the same error at load time.

### 2. Getting the values to abilities

- [x] `internal/hooks/factory.go`: `BuildEnv` gains

  ```go
  // Attrs are the game's players' attributes from the setup (E24.4), for
  // abilities that scale with Leadership, Stamina or Durability. Never
  // stored in a spec.
  Attrs map[domain.PlayerID]domain.Attributes
  ```

- [x] `abilities.RosterAttrs(away, home engine.TeamSnapshot) map[domain.PlayerID]domain.Attributes`. Fill `Attrs` in `games.Builder.Prepare` (`setup.go:106`, from `snap.Away`/`snap.Home`) and `Registry.BuildRoster` (`registry.go:316`). `cmd/simcli/league.go:130` builds global hooks only and leaves it nil.
- [x] `internal/abilities/kit/scale.go` (new):

  ```go
  // ScalingAttrs are the attributes abilities may scale with.
  var ScalingAttrs = []string{"Leadership", "Stamina", "Durability"}

  // Scaled is an owner's ability-only attributes at game start.
  type Scaled struct{ Leadership, Stamina, Durability int }
  func ScaledOf(a domain.Attributes) Scaled
  func (s Scaled) Get(attr string) (int, error) // error for any other attribute

  type AmountFrom struct {
      Attr  string `yaml:"attr" json:"attr"`
      Above *int   `yaml:"above" json:"above,omitempty"` // default 50
      Per   int    `yaml:"per" json:"per"`
      Min   int    `yaml:"min" json:"min"`
      Max   int    `yaml:"max" json:"max"`
  }
  func (a AmountFrom) Validate() error
  func (a AmountFrom) Amount(s Scaled) int // clamp(floor((v-above)/per), min, max), floor by math.Floor

  type LimitFrom struct {
      Attr string `yaml:"attr" json:"attr"`
      Per  int    `yaml:"per" json:"per"`
      Min  int    `yaml:"min" json:"min"`           // default 1
      Max  int    `yaml:"max" json:"max,omitempty"` // 0: no cap
  }
  func (l LimitFrom) Validate() error
  func (l LimitFrom) Limit(s Scaled) int

  // Limiter counts fires against a per-game limit (0: unlimited).
  type Limiter struct{ Max, Used int }
  func (l *Limiter) Done() bool
  func (l *Limiter) Take() bool // false once Used == Max
  ```

  Validation errors name the field: `amount_from.attr "Contact": want Leadership, Stamina or Durability`.

### 3. Data abilities

- [x] `effects.ModifierEffect`: `AmountFrom *kit.AmountFrom \`yaml:"amount_from,omitempty" json:"amountFrom,omitempty"\``. `validate`: exactly one of `amount` (non-zero) and `amount_from`; `amount_from` only with `op: add`; `AmountFrom.Validate()`. (`effects` importing `kit` is fine: `kit` doesn't import `effects`.)
- [x] `abilities.Def`: `Limit int \`yaml:"limit" json:"limit,omitempty"\``, `LimitFrom *kit.LimitFrom \`yaml:"limit_from" json:"limitFrom,omitempty"\``, `Arm *Arm \`yaml:"arm" json:"arm,omitempty"\`` with `type Arm struct { On string; When string }` (YAML `{on, when}`, like `announce`). Validation: `limit >= 0`; not both `limit` and `limit_from`; `arm.on` a valid event key (`hooks.ValidEventKey`), `arm.when` compiles.
- [x] Keys: `defKeys` gains `limit`, `limit_from`, `arm`; `modifierKeys` gains `amount_from`; new key sets for `amount_from` (`attr, above, per, min, max`), `limit_from` (`attr, per, min, max`) and `arm` (`on, when`), checked by `unknownKeys`.
- [x] **Flavor rejects them.** `internal/flavor/def.go:257-262` has its own key lists, which don't get the new keys, so a flavor file with `amount_from` fails with "unknown key". Add a test. (Flavor events have no owner to scale with.)
- [x] `func (d *Def) ScalesWith() []string`: the attributes named by `limit_from` and every `amount_from`, sorted and unique.
- [x] **The hook** (`datahook.go`):
  - `buildDataHook` reads the owner's attributes from `env.Attrs`. If the definition scales and the owner isn't there, it fails: `"<id>: no setup attributes for <owner>"`.
  - `newDataHook` **resolves once**: it keeps a private copy of the definition's effects with each `amount_from` replaced by its integer amount (`Amount` set, `AmountFrom` nil), and a `kit.Limiter` with `Max` from `limit` or `limit_from` (0 when neither). `fire` and `announce` then work unchanged on the copy, so the payload shows the resolved amount.
  - `fire`: after the owner pre-filter, return if the limiter is done, or if `arm` is set and the hook isn't armed. Then the condition, the proc, the effects. On success: `Take()`, and disarm.
  - Arming: `Phases()` adds `PhaseOnEvent` and `EventTypes()` adds `arm.on` when `arm` is set. In `Handle`, an event matching `arm.on` whose `when` holds (evaluated with the owner's env, like `announce.when`) sets `armed`. Arming happens after the trigger check in the same call, so an event can't arm and fire at once.
  - `armed`, the limiter and the existing `announced`/`pending` are per-game state; a recovery rebuilds the hook and replays from the start, so they come back the same.
- [x] `mods.CondState`: `RunnerOnFirst`, `RunnerOnSecond`, `RunnerOnThird bool`, filled in `NewCondEnv`. Add them to the tables in `docs/abilities.md`.

### 4. Code abilities

- [x] `Factory` becomes `func(owner domain.PlayerID, side int, params map[string]any, scaled kit.Scaled) (CodeHook, error)`. `codeAbility.build` fills `scaled` from `env.Attrs[owner]` (zero `Scaled` if absent and `Meta.ScalesWith` is empty; an error if it isn't). Update `cannonarm.go` and `grudge_holder.go` (they ignore it) and the example in `docs/abilities.md`.
- [x] `Meta.ScalesWith []string`, validated as a subset of `kit.ScalingAttrs`.
- [x] `func (r *Registry) ScalesWith(id string) []string`: data from `Def.ScalesWith()`, code from `Meta.ScalesWith`. This is what E19.2's `requires_scaled` and E20.1's Prototype check call.
- [x] A test-only code ability (registered in a `_test.go` file under a test ID, not shipped) that uses `kit.AmountFrom`, `kit.LimitFrom` and `kit.Limiter` and fires at most `Stamina/20` times: proves the helpers and the build path.

### 5. The four abilities

New file `content/abilities/scaled.yaml`:

```yaml
# Abilities that scale with an ability-only attribute (story E24.4):
# Leadership, Stamina and Durability are never read by the engine, only by
# abilities like these, from the owner's values at game start. Format:
# docs/abilities.md ("Scaling with an attribute"). Numbers are starting
# points for the A/B run.
#
# faction and origin are internal design data (lore.md): never shown,
# served or narrated outright.

# Leadership 50 -> +2, 65 -> +3, 70 -> +4, 80 -> +6, 90 and up -> +8.
- id: captain
  name: "Captain"
  description: "While this player is on base, the batter gets extra Contact. More with higher Leadership."
  faction: Bleacher Battalions
  origin: "Led the chants from the top row long before anyone handed them a bat. Still leads them, from first base."
  version: 1
  polarity: positive
  owner: runner
  draw_for: [position, pitcher]
  trigger: PlateAppearanceStart
  condition: "actor.IsRunner"
  effects:
    - modifier:
        target: team
        attr: Contact
        op: add
        amount_from: { attr: Leadership, above: 50, per: 5, min: 2, max: 8 }
        duration: ThisPA
  proc_chance: 1.0
  narration_key: ability.captain.trigger
  announce: once_per_game
  importance: 1

# The v1 starter that was swapped for Grudge Holder (2026-11), back with a
# job to do. Stamina 10 -> once, 40 -> twice, 60 -> 3, 80 -> 4, 100 -> 5.
- id: workhorse
  name: "Workhorse"
  description: "+8 Control with a runner on third, a few times a game. More times with higher Stamina."
  faction: Gulp
  origin: "Learned to work on a Gulp fry line: double shifts, no breaks, and a runner on third is just another order up."
  version: 1
  polarity: positive
  owner: pitcher
  trigger: PlateAppearanceStart
  condition: "actor.IsPitcher && state.RunnerOnThird"
  effects:
    - modifier: { attr: Control, op: add, amount: 8, duration: ThisPA }
  limit_from: { attr: Stamina, per: 20, min: 1 }
  proc_chance: 1.0
  narration_key: ability.workhorse.trigger
  announce: always
  importance: 1

# Durability 10 -> once, 50 -> twice, 75 -> 3, 100 -> 4.
- id: second_wind
  name: "Second Wind"
  description: "+8 Contact in the plate appearance after a strikeout, a few times a game. More times with higher Durability."
  faction: Synthexa
  origin: "Synthexa recovery patches, worn under the sleeve. Bounces back from anything; side effects pending review."
  version: 1
  polarity: positive
  owner: batter
  trigger: PlateAppearanceStart
  condition: "actor.IsBatter"
  arm: { on: strikeout, when: "event.BatterId == actor.ID" }
  effects:
    - modifier: { attr: Contact, op: add, amount: 8, duration: ThisPA }
  limit_from: { attr: Durability, per: 25, min: 1 }
  proc_chance: 1.0
  narration_key: ability.second_wind.trigger
  announce: always
  importance: 1

# Leadership 50 -> +3, 70 -> +4, 80 -> +6, 100 -> +10; once a game below
# Leadership 60, twice from 60, three times from 90.
- id: huddle_up
  name: "Huddle Up"
  description: "After a home run off this pitcher, the fielders get extra Range and Hands for the rest of the inning. Bigger with higher Leadership."
  faction: Order of the Horsehide
  origin: "The monks circle up at the mound after every setback and say nothing at all. It helps."
  version: 1
  polarity: positive
  owner: pitcher
  trigger: OnEvent(home_run)
  condition: "event.PitcherId == actor.ID"
  effects:
    - modifier:
        target: team
        attr: Range
        op: add
        amount_from: { attr: Leadership, above: 50, per: 5, min: 3, max: 10 }
        duration: ThisInning
    - modifier:
        target: team
        attr: Hands
        op: add
        amount_from: { attr: Leadership, above: 50, per: 5, min: 3, max: 10 }
        duration: ThisInning
  limit_from: { attr: Leadership, per: 30, min: 1 }
  proc_chance: 1.0
  narration_key: ability.huddle_up.trigger
  announce: always
  importance: 1
```

Notes on the four:

- **Captain** targets `team` for `ThisPA`: the batter is the one who swings, so in effect the batter gets the Contact. It's re-added each PA while the owner is on base (`replace` stacking), and it ends with each PA. The owner at the plate is never on base, so the owner never boosts themself.
- **Workhorse** fires at the start of a PA, so a runner who reaches third mid-PA doesn't trigger it until the next batter. A use is one PA.
- **Second Wind**'s strikeout arms it; the owner's next PA fires it (nine batters later). A strikeout in that boosted PA arms it again, until the limit is used up.
- **Huddle Up**'s `ThisInning` modifiers last until the half-inning ends, which is when the owner's team stops fielding.

### 6. Narration

Add to `content/narration/abilities.yaml` (they/them for players; no factions or origins):

```yaml
- key: ability.captain.trigger
  text:
    - "{{.Player.Last}} is on base and hasn't stopped talking. {{.Batter.Last}} is listening."
    - "{{.Player.Last}} claps twice from the bag. {{.Batter.Last}} nods back."
    - "With {{.Player.Last}} aboard, the whole lineup stands a little taller."
    - "{{.Player.Last}} points at {{.Batter.Last}} from the basepaths. Message received."
    - "Somebody has to keep this lineup organized. {{.Player.Last}} has volunteered again."

- key: ability.workhorse.trigger
  text:
    - "Runner on third, and {{.Player.Last}} just keeps pounding the zone."
    - "{{.Player.Last}} doesn't blink with a runner ninety feet away."
    - "{{.Player.Last}} has worked through worse. Probably during a lunch rush."
    - "Ninety feet from a run, and {{.Player.Last}} treats it like any other order."
    - "{{.Player.Last}} clocks in. The runner on third can wait."

- key: ability.second_wind.trigger
  text:
    - "{{.Player.Last}} struck out last time. They don't look like they remember it."
    - "{{.Player.Last}} shakes off the last at-bat and digs in."
    - "Whatever happened last time, {{.Player.Last}} has bounced right back."
    - "{{.Player.Last}} steps in looking fresh. That strikeout is ancient history."
    - "Second look for {{.Player.Last}}, and they look ready for it."

- key: ability.huddle_up.trigger
  text:
    - "The infield gathers at the mound. Nobody says a word, and everybody gets the message."
    - "{{.Player.Last}} waves the fielders in. Whatever was said, they look sharper."
    - "After the home run, {{.Player.Last}} has a word with the defense. Gloves up."
    - "{{.Player.Last}} shrugs it off, and somehow the whole defense does too."
    - "A quick huddle on the mound. {{.Player.Last}} does the talking."
```

### 7. Balance numbers

- [x] `simcli abilities-report` gains `--holder-attr Key=Value` (repeatable; only `Leadership`, `Stamina`, `Durability`): the holder's attribute in both games of every pair. Without it the holder is all-50 like today. Document it in `cmd/simcli/README.md`.
- [x] Run `go run ./cmd/simcli abilities-report --abilities captain,workhorse,second_wind,huddle_up --games 4000` three times: default (50), `--holder-attr Leadership=90 --holder-attr Stamina=90 --holder-attr Durability=90`, and the same at 10. Record the table (procs/g, active/g, key rate, win% delta, WPA/g) for each in `docs/abilities.md`, in a new "Scaled abilities (E24.4)" section. Expected: every delta ≥ 0 within its CI, larger at 90 than at 10, and no ability flagged `strong` at the default (50) or at 90 (the strongest starters, Two-Way Threat and Strikeout Artist, add +2.5 and +2.1 win% points at 4,000 games, `docs/abilities.md`). If one is flagged, lower its `max` or amount and rerun.
- [x] `go run ./cmd/simcli abilities --n 1000`: the four fire in a generated league; record their rows.
- [x] Placement: Captain's owner is `runner`, so the A/B puts it on the leadoff hitter; the team runs/game and win% are its measure. Add a `placements` entry in `config/ability_balance.yaml` only if the default placement gives it no chance to fire.

### 8. Docs

- [x] `docs/abilities.md`:
  - a section "Scaling with an attribute (E24.4)": the rule (Leadership, Stamina, Durability are ability-only and read at game start; the engine never reads them, and a test enforces it; modifiers on them are rejected), the `amount_from`, `limit_from`, `limit` and `arm` fields with their formulas and defaults, a table of values for the shipped four, and the kit helpers;
  - the field table gains `limit`, `limit_from`, `arm`; the effects paragraph gains `amount_from`;
  - the condition tables gain `RunnerOnFirst`, `RunnerOnSecond`, `RunnerOnThird`;
  - "Code abilities": the new `Factory` signature, `Meta.ScalesWith`, `kit.ScaledOf`, `kit.AmountFrom`, `kit.LimitFrom`, `kit.Limiter`.
- [x] `lore.md` §8.3 already lists Workhorse; add Captain, Second Wind and Huddle Up with their in-world origins (the same sentences as the YAML).

## Out of scope

- More scaled abilities: E24.5 ships a batch of 10-12 on this mechanism.
- Items that raise these attributes (E19.2's `requires_scaled`) and gear that carries them (E20.1).
- Clutch (E24.1), Composure (E24.2), Consistency (E24.3).
- Scaling with any other attribute: only these three, by decision.
- Fatigue of any kind (README assumption 4).

## Technical notes

- **Packages / files:** `internal/domain/attributes.go`, `internal/engine/abilityonly_test.go` (new), `internal/engine/mods/table.go`, `internal/engine/mods/cond.go`, `internal/effects/effects.go`, `internal/hooks/factory.go`, `internal/abilities/{def.go,datahook.go,registry.go,loader.go}`, `internal/abilities/kit/scale.go` (new), `internal/abilities/code/{cannonarm.go,grudge_holder.go}`, `internal/games/setup.go`, `content/abilities/scaled.yaml` (new), `content/narration/abilities.yaml`, `cmd/simcli/abilities_report.go`, `internal/calibration/abilities`, `config/ability_balance.yaml` (if needed), docs.
- **Determinism:** the new abilities all have `proc_chance: 1`, so they draw nothing. Limits and arming are per-hook state rebuilt on replay. Players without these abilities play exactly as before: the engine, its constants and `CodeVersion` don't change (new `CondState` fields and the modifier rejection change no shipped game).
- **The generator pool grows** by four drawable abilities, so newly generated players can draw them. That changes what `cmd/seed` generates for a given seed (and E16.2's league), not any stored player. The generator's own tests use a fixed test pool (`internal/domain/gen/abilities_test.go:12`), so its goldens shouldn't change; if any golden that uses the real registry does, regenerate it on purpose and explain the diff.
- **Hidden values:** attribute values reach abilities only through `BuildEnv.Attrs` from the setup snapshot; never in `games.hooks`, events (scaled amounts are omitted from `ability_triggered`, see the decision), the API or the default export.
- **Purity:** `internal/hooks` stays pure (a map in a struct); `internal/engine` doesn't change apart from `mods` and the new test.

## Acceptance criteria

- [x] `internal/engine/abilityonly_test.go` passes on the current engine, and fails (naming file and line) when a line like `_ = domain.Stamina` or `AttrByKey("Leadership")` is added to any engine file.
- [x] A modifier on Leadership, Stamina or Durability fails `mods.Table.Add` and `effects` validation with the message above.
- [x] `kit.AmountFrom{Attr: "Leadership", Per: 5, Min: 2, Max: 8}` (above 50) gives 2, 2, 3, 4, 6, 8, 8 for Leadership 1, 50, 65, 70, 80, 90, 100; `kit.LimitFrom{Attr: "Stamina", Per: 20, Min: 1}` gives 1, 1, 2, 3, 5 for Stamina 1, 39, 40, 60, 100. Table-driven tests, including negative `value − above` (floor, not truncation).
- [x] Loading rejects, each with a clear message and line: `amount_from.attr: Contact`, `limit_from.attr: Clutch`, both `amount` and `amount_from`, `amount_from` with `op: multiply`, `min: 0`, `per: 0`, both `limit` and `limit_from`, an unknown key inside `amount_from`, an invalid `arm.on`. A flavor event with `amount_from` fails as an unknown key.
- [x] `make abilities-check` passes with `scaled.yaml`; `Registry.ScalesWith` returns `[Leadership]` for captain and huddle_up, `[Stamina]` for workhorse, `[Durability]` for second_wind, nothing for every other shipped ability.
- [x] In engine tests with fixture rosters: a Stamina-45 Workhorse pitcher fires exactly twice in a game with five PAs starting with a runner on third, and the third such PA has no Control modifier. A Second Wind batter with Durability 30 gets Contact +8 only in the PA right after their first strikeout, never after their second. A Captain with Leadership 80 on second gives the batter Contact +6 for that PA (read through the engine's modifier table), and the `ability_triggered` payload lists that modifier with `scaled: true` and **no** `amount`; a fixed-amount ability's payload is unchanged. Huddle Up's modifiers last until the half-inning ends.
- [x] Replaying a stored game (from `setup_snapshot` and `hooks`) gives identical events; `games.hooks` contains no attribute values (a test searches the stored JSON for the owner's Leadership value under any key).
- [x] `go test ./internal/narration -count=1` passes with the new keys (golden updated on purpose).
- [x] `make calibrate-smoke` output is unchanged (calibration plays no abilities), and the engine goldens are unchanged.
- [ ] The A/B tables at 10, 50 and 90 are in `docs/abilities.md` and meet the expectations in Scope §7. *(In the docs; partly met: nothing is `strong` and no delta is negative beyond its CI, but only Captain and the fire counts grow from 10 to 90. See the Revised note.)*

## Test plan

- `go test ./internal/domain ./internal/engine/... ./internal/effects ./internal/hooks ./internal/abilities/... ./internal/flavor ./internal/games -count=1`.
- `make abilities-check`; `make flavor-check`.
- `go test ./internal/narration -count=1` (`-update` on purpose, review).
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` (no golden changes expected).
- `make calibrate-smoke` (unchanged).
- `go run ./cmd/simcli abilities --n 1000`; `go run ./cmd/simcli abilities-report --abilities captain,workhorse,second_wind,huddle_up --games 4000` at default, 90 and 10.
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
