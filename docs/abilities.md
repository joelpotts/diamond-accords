# Abilities and modifiers

Abilities (E9) are built on hooks ([hooks.md](hooks.md)) and **modifiers**: temporary, stackable, self-expiring changes to players' attributes. The wind (E10.3) and flavor events (E10.4) use modifiers too. This page covers the ability format (E9.1, package `internal/abilities`) and modifiers (E8.2, package `internal/engine/mods`).

## Data abilities

An ability is a YAML entry in `content/abilities/*.yaml`. The server, `simcli` and `cmd/seed` load them all at start and refuse to start if any is invalid; `make abilities-check` does the same check in CI. `cmd/seed` writes them to the `abilities` table (`kind: data`, the canonical JSON definition).

```yaml
- id: clutch_gene
  name: "Clutch Gene"
  description: "+12 Contact with runners in scoring position after the 6th inning."
  faction: Synthexa
  origin: "A Synthexa gene-splice, usually the result of a free clinic visit."
  owner: batter
  trigger: PlateAppearanceStart
  condition: "state.Inning >= 7 && state.RunnersInScoringPosition && actor.IsBatter"
  effects:
    - modifier: { attr: Contact, op: add, amount: 12, duration: ThisPA }
  narration_key: ability.clutch_gene.trigger
```

| Field | | |
|---|---|---|
| `id` | required | `^[a-z][a-z0-9_]*$`, unique |
| `name`, `description` | required | shown to viewers (E9.5) |
| `faction`, `origin` | required | **internal only**: who made it in the lore and a straight-faced, in-world sentence about it. Never shown, served or narrated outright; they keep the content consistent ([lore.md](../lore.md), [ability-catalog.md](../ability-catalog.md)) |
| `owner` | required | `batter`, `pitcher`, `fielder`, `runner` or `any`: the role the player must be in for the ability to be checked |
| `trigger` | required | a phase (`PlateAppearanceStart`, `BeforePitch`, …; [hooks.md](hooks.md#phases)) or `OnEvent(<type>)`, `OnEvent(custom:<subtype>)` |
| `condition` | optional | an expr condition (below); missing means always |
| `proc_chance` | default 1 | 0 to 1. Rolled on the ability's own random stream, and only when the condition holds and the chance is between 0 and 1, so an ability that always or never fires draws nothing |
| `effects` | required | a list of `modifier:` or `emit:` (below) |
| `narration_key` | optional | the line for its announcement, `ability.<id>.trigger` |
| `announce` | default `always` with a `narration_key`, else `none` | `always`, `none`, `once_per_game`, or `{on: <event type>, when: <expr>}`: announce later, on a follow-up event (e.g. Speed Demon on the owner's stolen base) |
| `importance` | default 1 | of the announcement; 2 puts it in the big plays |
| `polarity` | default `positive` | abilities are boons only for now: the generator never draws a `negative` one |
| `draw_for` | from `owner` | who the generator may give it: `[position]`, `[pitcher]` or both. `pitcher` owners go to pitchers, `fielder` and `runner` to position players, `batter` and `any` to both (pitchers bat) |
| `version` | default 1 | bump it when the ability's behaviour changes |
| `priority` | default 100 | its hook's priority |

**Owners.** `batter`: the owner is at the plate. `pitcher`: the owner is pitching. `runner`: the owner is on base (or the runner of the event). `fielder`: the owner's team is in the field and the owner is the fielder of the play, if there is one. `any`: the owner is any of those.

**Effects.**
- `modifier: {target, attr, op, amount, duration, stacking, condition}`: a modifier (below). `target` is `self` (default), `team` (the owner's nine), `opponent` or `all`. `stacking` defaults to `replace`, so a second proc doesn't pile up. A modifier's `condition` is checked at each roll, with the modifier conditions' environment (state and actor only).
- `emit: {subtype, narration_key, importance, payload}`: a custom event ([events.md](events.md#custom)).

**Announcements** are `ability_triggered` custom events with the source `ability:<id>`, tags `ability` and `ability:<id>`, and the ability, its owner and its effects in the payload (E9.4 makes the payload official).

**Conditions** see the game from the owner's point of view:

| | Fields |
|---|---|
| `state.` | `Inning`, `Half`, `Outs`, `Balls`, `Strikes`, `RunnersOn`, `RunnersInScoringPosition`, `BasesLoaded`, `ScoreDiff` (the owner's team minus the other), `IsLateAndClose`, `Wind.Mph`, `Wind.Dir` (`calm`, `out_to_lf`/`cf`/`rf`, `in_from_lf`/`cf`/`rf`, `l_to_r`, `r_to_l`), `Park.Dome` (the weather hook sets the wind at game start, E10.1; calm and open without it) |
| `actor.` | `ID`, `Side`, `IsHome`, `Position`, `IsBatter`, `IsPitcher`, `IsRunner`, `Base`, `IsFielder`, `IsInfielder`, `IsOutfielder`, `PitchCount`, `PAsVsPitcher` (finished plate appearances this game; one pitcher a side) |
| `event.` | the triggering event, for `OnEvent` triggers and the ball-in-play phases: `Type`, `Subtype`, `EventId`, `Kind` (a flavor event's kind, or an out's: `ground`, `fly`, `line`, `pop`, `force`, `tag`, `dp`), `HitType`, `Quality`, `Zone`, `Distance` (home runs), `ExitVelo`, `FielderId`, `RunnerId`, `BatterId`, `PitcherId`, `Side` (the team at bat), `LeadChanged` (on `run_scored`). Fields an event doesn't have read as zero |
| `params.` | the player's ability params (`player_abilities.params`) |

A condition that names an unknown field, or isn't true-or-false, fails when the file loads. The time builtins are disabled.

**In a game** each player's ability is one hook, `ability:<id>:<player>`. It is built by the `abilities.data` factory from the definition stored with the game (E8.5), so editing a YAML file never changes a replay or a recovery.

## Code abilities

When an ability doesn't fit "trigger, condition, effects" (it targets an opponent picked from an event, keeps per-game bookkeeping, or computes amounts), write it in Go: one file in `internal/abilities/code`, registered from `init` (E9.2).

```go
func init() {
	abilities.Register("grudge_holder", newGrudgeHolder, abilities.Meta{
		Name: "Grudge Holder", Description: "Batters who homer off this pitcher struggle the rest of the game.",
		Faction: "unaffiliated", Origin: "Everyone in the Sprawl has a grudge from the Takeover Wars.",
		Version: "1", Owner: abilities.OwnerPitcher, NarrationKey: "ability.grudge_holder.trigger",
	})
}

func newGrudgeHolder(owner domain.PlayerID, side int, params map[string]any) (abilities.CodeHook, error) {
	return &grudgeHolder{owner: owner}, nil
}
```

- A code ability implements only `Phases()` and `Handle(hc)`, plus `EventTypes()` to use `OnEvent`. The registry gives it the rest: its hook ID `ability:<id>:<player>`, its source `ability:<id>`, and its version and priority from `Meta`.
- `Meta` has the same fields as a data ability (`Faction` and `Origin` required and internal only; `DrawFor` defaulting from `Owner`). A duplicate ID, or a bad `Meta`, panics at start. An ID used by both a data and a code ability stops the server.
- Keep per-game state in the hook the factory returns, never in package variables. Factories must be deterministic: a replay builds the ability again from its stored spec (`abilities.code.<id>`, at `Meta.Version`).
- `internal/abilities/kit` has the helpers data abilities use too:
  - `kit.OwnerIs(hc, owner, role)`: the owner pre-filter;
  - `kit.Proc(hc, p)`: rolls only when 0 < p < 1;
  - `kit.SelfModifier(...)`;
  - `kit.Announce(hc, kit.Announcement{...})`: `ability_triggered`.
- Add the ID to `code.Shipped`; a test checks the registry has exactly those.
- Don't end a file name in a GOOS or GOARCH: `cannon_arm.go` would only build for `GOARCH=arm`, so Cannon Arm lives in `cannonarm.go`.

## In a game

The server's `games.Builder` plans each new game's hooks from its rosters (`games.RosterAbilities`, over `abilities.Registry`): one hook per player ability, data or code. They're stored with the game and rebuilt from there on recovery (E8.5). An unknown ability on a roster fails the game's setup, naming the player. `simcli` builds the same hooks through the same specs. `cmd/seed` writes every ability to the `abilities` table: data abilities with their definition, code abilities with their `Meta` as JSON.

**Writing one.** Start from [ability-catalog.md](../ability-catalog.md): a faction that would make it, an origin told with a straight face, and a toy-commercial name. Make it a boon (penalizing an opponent is fine), and keep the numbers on the starters' scale (+5 to +15).

## The starters (E9.3)

Nine abilities ship with v1: seven data abilities in `content/abilities/starter.yaml` and two code abilities in `internal/abilities/code`. All are boons, `version: 1`, and announce with `ability.<id>.trigger` (lines in `content/narration/abilities.yaml`). The numbers are starting points for E13.2 and E13.4.

| Ability | Kind | Owner | Fires | Effect | Announces | Tuning knobs |
|---|---|---|---|---|---|---|
| Clutch Gene | data | batter | `PlateAppearanceStart`, 7th inning on, runner on 2nd or 3rd | Contact +12, `ThisPA` | always | amount, inning |
| Speed Demon | data | runner | `BeforePitch`, owner on 1st or 2nd | Stealing +15, BaseRunning +5, `ThisPitch` | on the owner's `stolen_base` | amounts |
| Human Vacuum | data | fielder | `ContactMade` (version 2, E2b.3), a ground ball, the owner an infielder | Range +15, Reaction +10, the play | on the owner's ground out (`event.Kind` ground, force or dp) | amounts |
| Cannon Arm | code | fielder | `BallInPlay`, a ball the owner fields in the outfield | owner ArmStrength +15, ArmAccuracy +10; BaseRunning −10 on each runner already on base; the play | on an outfield assist by the owner, importance 2 | `cannonArm*` constants |
| Strikeout Artist | data | pitcher | `BeforePitch`, two strikes | Movement +10, `ThisPitch` | on the owner's strikeout with runners on | amount; the `when` |
| Grudge Holder | code | pitcher | `OnEvent(home_run)`, off the owner | that batter: Contact −15, Power −10, `ThisGame`, `max` stacking | at the cursed batter's next plate appearance, once per batter | `grudge*` constants |
| Night Owl | data | batter | `PlateAppearanceStart`, 7th inning on | Contact +8, Power +5, `ThisPA` | once a game | amounts, inning |
| Bases-Loaded Calm | data | pitcher | `BeforePitch`, bases loaded | Composure +12, Control +5, `ThisPitch` | once a game | amounts |
| Moonshot | data | batter | `OnEvent(home_run)`, 440 ft or more, 25% | `crowd_frenzy`; Clutch +5 for the owner's team, `ThisInning` | always, importance 2 | distance, `proc_chance` |

**Waiting on the engine.** Human Vacuum works since the fielder race (E2b.3): version 2 triggers at `ContactMade`, before the race, and the race reads its owner's Range and Reaction (version 1 triggered at `BallInPlay`, after the play was decided). Cannon Arm's modifiers still change nothing until throws (E2b.4). Cannon Arm's only assist so far is a runner doubled off on a line drive. Speed Demon's BaseRunning counts on balls in play now; its Stealing and its announcement wait for steals (E2b.5). Moonshot works: home runs have a distance.

**Who gets one.** The player generator (`gen.Config.Abilities`) gives about 20% of players exactly one ability and about 3% two different ones, at random: no archetypes, no stat thresholds. Each is drawn uniformly from what the player may roll (`Registry.Drawable`, from `draw_for`): position players from batter, runner, fielder and `any` abilities, pitchers from pitcher, batter and `any` abilities. Negative abilities are never drawn. All-average (calibration) players get none. `cmd/seed` and `simcli` fill the pools from the registry; with empty pools (the default config) nobody gets one. Owner type is the only match, so an infielder can hold Cannon Arm (it never fires) and a catcher Human Vacuum: that's the fully random draw. `cmd/seed --dry-run` lists how many players hold each.

**Balance smoke test.** `simcli abilities` plays games with every ability on one player a side (abilities position players may roll go to different position players, rotating each game; pitcher-only ones to the pitcher) and reports, per owner per game, the announcements, the most in one game, the events whose rolls the ability changed (`ability_active`), and the batting average on those events. 1,000 games, seed 1 (2026-11-12):

| Ability | Announcements | Most in a game | Active events | AVG while active |
|---|---|---|---|---|
| Bases-Loaded Calm | 0.41 | 1 | 7.2 | .242 against |
| Cannon Arm | 0.00 | 1 | 0 | - |
| Clutch Gene | 0.30 | 3 | 1.7 | .270 |
| Grudge Holder | 0.90 | 5 | 10.0 | .242 (cursed batters) |
| Human Vacuum | 0.96 | 10 | 0 | - |
| Moonshot | 0.00 (rare) | 1 | 0.0 | - |
| Night Owl | 0.98 | 1 | 7.0 | .306 |
| Speed Demon | 0.00 | 0 | 7.0 | .311 |
| Strikeout Artist | 3.88 | 13 | 92.3 | .136 against (two-strike pitches) |

League AVG .237. These are smoke numbers, not targets: "AVG while active" counts only events the modifier changed, which selects situations (two strikes, late innings, batters who already homered). E13.4 formalises the balance report.

## Catalog batch 1 (E9.6)

Twelve more data abilities in `content/abilities/catalog-1.yaml`, all boons and `version: 1`, each with a faction and origin from [ability-catalog.md](../ability-catalog.md) (internal). They need no new engine work, so each fires as soon as it is drawn. With the starters there are 21 abilities in the pool, so each is rarer; the share of players with one stays about 20%.

| Ability | Faction | Owner | Fires | Effect | Announces |
|---|---|---|---|---|---|
| Hydraulic Swing | OmniDyne | batter | `BeforePitch`, count 0-0 | Power +12, `ThisPitch` | once a game |
| Third Eye | Synthexa | batter | `BeforePitch`, more balls than strikes | Eye +12, `ThisPitch` | once a game |
| Sewer Rat | Runoffs | batter | `BeforePitch`, two strikes | AvoidK +12, Contact +5, `ThisPitch` | once a game |
| Showboat | NovaCast | batter | `PlateAppearanceStart`, a runner on | Power +8, `ThisPA` | always |
| Pack Mentality | Chrome Mongrels | batter | `PlateAppearanceStart`, two or more on | Contact +8, Power +8, `ThisPA` | always |
| Code of Honor | Byte Knights | batter | `PlateAppearanceStart`, the owner's team trails by 3+ | Contact +8, Eye +5, `ThisPA` | always |
| Two-Way Threat | Accord League | batter | `PlateAppearanceStart`, the owner is the pitcher (`draw_for: [pitcher]`) | Contact +10, Power +10, `ThisPA` | never |
| Home Cooking | Bleacher Battalions | batter | `PlateAppearanceStart`, `actor.IsHome` | Contact +5, `ThisPA` | never |
| Sugar Rush | Gulp | batter | `PlateAppearanceStart`, innings 1-3 | Contact +10, Speed +5, `ThisPA` | always |
| High Voltage | Helios | pitcher | `BeforePitch`, two outs | Velocity +10, `ThisPitch` | once a game |
| Overclocked | OmniDyne | pitcher | `BeforePitch`, innings 1-3 | Velocity +10, Movement +5, `ThisPitch` | once a game |
| Seventh Heaven | Church of the Infinite Inning | any | `PlateAppearanceStart`, 7th inning | Contact +8 (`actor.IsBatter`), Control +8 (`actor.IsPitcher`), `ThisPA` | always |

- **Seventh Heaven** has owner `any`: its pre-filter passes when the owner is the plate appearance's batter or pitcher, and each effect's own condition picks the attribute. A pitcher who holds it gets both halves, and announces about 5 times a game, since it fires on every plate appearance of the 7th in both roles.
- **Two-Way Threat** and **Home Cooking** apply on nearly every plate appearance, so they never announce.
- Code of Honor reads `state.ScoreDiff` from the owner's side; a pitcher's own batting turns count too.

**Smoke numbers** (`simcli abilities --n 400`): trigger and announcement rates per owner per game, in the same table as the starters' (run it for the AVG column). Code of Honor 0.67 announcements, Pack Mentality 0.49, Showboat 1.78, Sugar Rush 1.40, Seventh Heaven 0.76 (a position player, not the pitcher); the once-a-game ones 0.9-1.0. High Voltage and Overclocked change about 90 events a game each. None averages more than 6 announcements a game (`TestCatalog1InGames` checks it over 1,000 games). These are smoke numbers; E13.4 tunes them.

## Announcements and tags

An ability says it fired with `kit.Announce` (data abilities do it from `announce:`). That's one `custom` event with `source: ability:<id>`, `subtype: ability_triggered` and the fields of `events.AbilityTriggered` ([events.md](events.md#subtype-ability_triggered-e94)): `abilityId`, `abilityName`, `abilityVersion` (a string), `playerId`, `side`, `polarity`, `trigger` and `effects`. Its importance is the ability's (default 1); 2 or more makes it a big play on the Live Board ticker, with an ability chip (the summary's `ab`). Its tags are `ability`, `ability:<id>` and, for a negative ability, `negative_ability`. Faction and origin are never in it. Box scores ignore custom events.

Separately, every event whose rolls read a value an ability's modifier changed is tagged `ability_active:<id>`, always, without debug mode. Wind modifiers tag `wind_active`, flavor events' `flavor_active:<id>`. The tags are sorted and deduped by source, never per player. A tag covers the beat that read the value: the pitch, its play, and the outcome. A plate appearance's start isn't tagged, and neither is a take the modifier didn't change (say, a take with a Contact boost).

### Queries

Triggers per ability per season (SQLite). Keep the `WHERE` as written, so SQLite uses the partial index `game_events_ability_triggered`:

```sql
SELECT g.season_id, json_extract(e.payload, '$.abilityId') AS ability, count(*) AS triggers
FROM game_events e JOIN games g ON g.id = e.game_id
WHERE e.type = 'custom' AND json_extract(e.payload, '$.subtype') = 'ability_triggered'
GROUP BY 1, 2 ORDER BY 3 DESC;
```

Outcomes while an ability was active:

```sql
SELECT e.type, count(*)
FROM game_events e, json_each(e.tags) t
WHERE t.value = 'ability_active:clutch_gene' AND e.type IN ('hit', 'home_run', 'out', 'strikeout', 'walk')
GROUP BY 1 ORDER BY 1;
```

The baseline is the same query without the tag condition, on the owner's other plate appearances (`state.batterId`). In DuckDB, over an export ([export.md](export.md)):

```sql
SELECT type, count(*) FILTER (WHERE list_contains(tags, 'ability_active:clutch_gene')) AS active,
       count(*) AS all_events
FROM 'out/season=S1/game_events.parquet'
WHERE type IN ('hit', 'home_run', 'out', 'strikeout', 'walk')
GROUP BY 1 ORDER BY 1;
```

Both SQLite queries are tested (`internal/games/abilities_test.go`).

## Modifiers

A hook asks for one with `hc.AddModifier(m)`:

```go
hc.AddModifier(mods.Modifier{
    ID:       "clutch_gene",
    Target:   mods.Target{Who: mods.Player(hc.Actors.Batter), Attr: "Contact"},
    Op:       mods.OpAdd,
    Amount:   12,
    Duration: mods.ThisPA,
    Stacking: mods.Replace,
    Source:   "ability:clutch_gene", // empty: "hook:<hook ID>"
})
```

| Field | |
|---|---|
| `ID` | with the target, the stacking key |
| `Target.Who` | `mods.Player(id)`, `mods.Side(state.Home)` (all nine on a team, the pitcher too) or `mods.All()` (all 18 players) |
| `Target.Attr` | an attribute key (`Contact`, `Power`, …, see `internal/domain/attributes.go`) or a sim parameter key (below) |
| `Op`, `Amount` | `OpAdd` (any finite number), `OpMultiply` (more than 0) or `OpSet` |
| `Duration` | below |
| `Condition` | optional, below |
| `Stacking` | `Stack` (both apply), `Replace` (the newer replaces the older) or `Max` (the larger change wins; a tie goes to the newer) |
| `Source` | who it's from, for analytics and debugging: `ability:<id>`, `wind`, `flavor:<id>` |

The engine checks a modifier when the hook's call returns. An unknown attribute, a bad number or a condition that doesn't compile is dropped and reported (`hook failed`); the call's other requests still apply.

### Effective values

Every roll reads attributes through `PlayerSource.Eff`, which applies the active modifiers:

```
v = (base + Σ add) × Π multiply
if any set applies: v = the latest set's amount
clamp v to the attribute's range (1-100; -15..15 for the platoon splits)
```

Only the result is clamped, never the steps: base 95, +20, × 0.8 gives 92. Values aren't rounded: the probability formulas take floats.

### Durations

| Duration | Ends |
|---|---|
| `mods.ThisPitch` | after the next pitch and its play are resolved |
| `mods.ThisPA` | when the plate appearance ends |
| `mods.ThisInning` | when the half-inning ends |
| `mods.ThisGame` | never |
| `mods.UntilRemoved` | when its hook calls `hc.RemoveModifier(id)` |
| `mods.NEvents(n)` | after the next n events, custom events included |

A modifier added in the phase where its duration ends lasts until the next such boundary. `ThisPA` added at `PlateAppearanceEnd` covers the next plate appearance; `ThisInning` added at `InningEnd`, the next half.

### Conditions

`Condition` is an [expr](https://expr-lang.org) expression, checked each time the modifier would apply, for the player being evaluated:

```
state.Inning >= 7 && state.RunnersInScoringPosition && actor.IsBatter
```

| `state.` | `actor.` |
|---|---|
| `Inning`, `Half` ("top"/"bottom"), `Outs`, `Balls`, `Strikes` | `ID`, `Side` ("away"/"home"), `IsHome` |
| `RunnersOn`, `RunnersInScoringPosition`, `BasesLoaded` | `IsBatter`, `IsPitcher`, `IsRunner`, `Base` (1-3), `IsFielder` |
| `ScoreDiff` (the actor's team minus the other), `IsLateAndClose` | |

A condition must be true or false; one that doesn't compile is rejected. The time builtins (`now()`, `date()`) are disabled, so replays match. A condition that fails while the game runs (say, a modulo by zero) doesn't apply, and is reported once. E9.1 adds more fields.

### Sim parameters

Some effects aren't player attributes. `config/sim.yaml` lists the parameters modifiers can target, each with a neutral value and a range:

| Key | Neutral | Range | Read by |
|---|---|---|---|
| `bip.carry_ft` | 0 | −60..60 ft | the trajectory (E2b.2); the wind adds to it (E10.3) |

Resolvers read them with `PlayerSource.Param(key)`.

### Debugging

With the per-game rule `RuleSet.DebugModifiers`, each event whose rolls a modifier changed lists them in its envelope's `debug.modifiers`: `{id, source, attr, op, amount}`. It's off by default. It isn't stored, and it doesn't change the game.

### Cost

Measured on an M1 (`BenchmarkGameTenModifiers`): ten active modifiers on every player make a game about 7% slower; a game with hooks but no modifiers, about 3%. Ten ability-sourced modifiers, which also add the `ability_active` tags, make it about 20% slower (`BenchmarkGameTenAbilityModifiers`); a real game has far fewer. Values are cached per player and attribute. Without conditional modifiers, the cache lasts until the modifiers change.
