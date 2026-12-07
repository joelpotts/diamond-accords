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
| `limit` | optional | fires at most this many times a game (≥ 1). At most one of `limit` and `limit_from` ([scaling](#scaling-with-an-attribute-e244)) |
| `limit_from` | optional | a per-game limit that scales with the owner's Leadership, Stamina or Durability: `{attr, per, min, max}` |
| `arm` | optional | `{on: <event>, when: <expr>}`: the event arms the ability, its trigger fires it only while armed, and firing disarms it ("after X, next time Y") |

**Owners.** `batter`: the owner is at the plate. `pitcher`: the owner is pitching. `runner`: the owner is on base (or the runner of the event). `fielder`: the owner's team is in the field and the owner is the fielder of the play, if there is one. `any`: the owner is any of those.

**Effects.**
- `modifier: {target, attr, op, amount, duration, stacking, condition}`: a modifier (below). Instead of `amount`, `amount_from: {attr, above, per, min, max}` scales it with the owner's Leadership, Stamina or Durability (only with `op: add`; [scaling](#scaling-with-an-attribute-e244)). A non-zero `amount` or an `amount_from`, exactly one. `target` is `self` (default), `team` (the owner's nine), `opponent` or `all`. `stacking` defaults to `replace`, so a second proc doesn't pile up. A modifier's `condition` is checked at each roll, with the modifier conditions' environment (state and actor only).
- `emit: {subtype, narration_key, importance, payload}`: a custom event ([events.md](events.md#custom)).

**Announcements** are `ability_triggered` custom events with the source `ability:<id>`, tags `ability` and `ability:<id>`, and the ability, its owner and its effects in the payload (E9.4 makes the payload official).

**Conditions** see the game from the owner's point of view:

| | Fields |
|---|---|
| `state.` | `Inning`, `Half`, `Outs`, `Balls`, `Strikes`, `RunnersOn`, `RunnersInScoringPosition`, `BasesLoaded`, `RunnerOnFirst`, `RunnerOnSecond`, `RunnerOnThird` (E24.4), `ScoreDiff` (the owner's team minus the other), `IsLateAndClose`, `Pressure` (the current plate appearance is a pressure PA, E24.1; false between PAs), `Wind.Mph`, `Wind.Dir` (`calm`, `out_to_lf`/`cf`/`rf`, `in_from_lf`/`cf`/`rf`, `l_to_r`, `r_to_l`), `Park.Dome` (the weather hook sets the wind at game start, E10.1; calm and open without it) |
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

func newGrudgeHolder(owner domain.PlayerID, side int, params map[string]any, scaled kit.Scaled) (abilities.CodeHook, error) {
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
  - `kit.Announce(hc, kit.Announcement{...})`: `ability_triggered`;
  - for scaling (E24.4): `scaled` (the factory's last argument, the owner's `kit.Scaled` at game start, zero unless `Meta.ScalesWith` names attributes), `kit.ScaledOf`, `kit.AmountFrom{...}.Amount(scaled)`, `kit.LimitFrom{...}.Limit(scaled)` and `kit.Limiter` (`Take()` counts a fire, false once used up). Set `Meta.ScalesWith` (a subset of `kit.ScalingAttrs`) so E19.2 and E20.1 know.
- Add the ID to `code.Shipped`; a test checks the registry has exactly those.
- Don't end a file name in a GOOS or GOARCH: `cannon_arm.go` would only build for `GOARCH=arm`, so Cannon Arm lives in `cannonarm.go`.

## Scaling with an attribute (E24.4)

**Leadership, Stamina and Durability are ability-only.** The engine never reads them (`internal/engine/abilityonly_test.go` fails on any `domain.Leadership`, `domain.Stamina`, `domain.Durability` or a string naming one in the engine), and a modifier on one is rejected when the file loads and by the modifier table: an ability reads them once, at game start, so a modifier would do nothing. Only abilities scale with them: how big an effect is, or how many times a game it fires. `domain.AbilityOnlyAttrs()` lists them; `Registry.ScalesWith(id)` says what an ability scales with.

| Field | Formula | Rules |
|---|---|---|
| `amount_from: {attr, above, per, min, max}` | `clamp(floor((value − above) / per), min, max)` | `above` defaults to 50; `per` ≥ 1; `min` ≥ 1 (the generator draws abilities without looking at attributes, so no owner gets a dud); `max` from `min` to 20; only with `op: add` |
| `limit_from: {attr, per, min, max}` | `clamp(floor(value / per), min, max)` | `per` ≥ 1; `min` ≥ 1 (default 1); `max` optional |
| `limit: N` | N | N ≥ 1; not with `limit_from` |
| `arm: {on, when}` | | `on` an event key (like `announce.on`), `when` an optional condition, checked from the owner's point of view |

`attr` is `Leadership`, `Stamina` or `Durability`; anything else fails to load. A limit counts fires (the condition held, the proc passed, the effects went on); once used up the ability stops checking for the game, so it draws nothing more. An event that arms an ability can't also fire it.

**The values come from the setup**, not the hook spec: `hooks.BuildEnv.Attrs` carries the players' attributes from `setup_snapshot` (admin only), so `games.hooks` (public, and in the default Parquet export) never holds them, and a replay or recovery builds the same amounts. **Announcements hide scaled amounts:** a modifier whose amount came from `amount_from` appears in the `ability_triggered` payload with `scaled: true` and no `amount` (it would reveal a band of a hidden attribute); fixed amounts are shown as before. Narration for a scaled ability never prints an amount.

**The four** (`content/abilities/scaled.yaml`):

| Ability | Owner | What | Scales | Values |
|---|---|---|---|---|
| Captain | runner | while the owner is on base, the batter gets Contact for the plate appearance | Leadership: amount, `above 50, per 5, min 2, max 8` | 1-64 → +2, 65-69 → +3, 70-74 → +4, 80 → +6, 90+ → +8 |
| Workhorse | pitcher | +8 Control in a plate appearance that starts with a runner on third | Stamina: limit, `per 20` | 1-39 → 1, 40 → 2, 60 → 3, 80 → 4, 100 → 5 a game |
| Second Wind | batter | +8 Contact in the plate appearance after a strikeout (`arm: strikeout`) | Durability: limit, `per 25` | 1-49 → 1, 50 → 2, 75 → 3, 100 → 4 a game |
| Huddle Up | pitcher | after a home run off the owner, the fielders get Range and Hands until the half-inning ends | Leadership: amount `above 50, per 5, min 3, max 10`, limit `per 30` | 1-69 → +3, 70-74 → +4, 80 → +6, 100 → +10; once a game, twice from 60, three times from 90 |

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

## Balancing (E13.4)

`simcli abilities-report` says how often each ability fires and how much it matters. It reports; it never changes an ability and nothing gates on it. Balance changes are content PRs (`content/abilities`) informed by it.

```sh
go run ./cmd/simcli abilities-report                        # A/B, 4,000 games per ability, all abilities (about 70 s on an M1)
go run ./cmd/simcli abilities-report --abilities clutch_gene,speed_demon --games 10000
go run ./cmd/simcli abilities-report --mode log --season 2026-S1      # a stored season (SQLite, read-only)
go run ./cmd/simcli abilities-report --mode log --season 2026-S1 --parquet out   # the same from a cmd/export directory
go run ./cmd/simcli abilities-report --build-we             # regenerate config/win_expectancy.json
```

### The A/B experiment (`--mode ab`)

For each ability the average league ([calibration.md](calibration.md): every attribute 50, neutral parks) plays N games **with** the ability on one player and the **same N games without it**: the same seeds, teams and holder, so the only difference is the ability (the engine draws each hook's randomness from its own stream, so an ability changes only its own rolls and what follows from them). The pairing removes most of the variance: an ability that changes nothing gives identical games and every delta is exactly 0, and the result is the same for any `--workers`.

- **Who holds it.** A pitching ability goes to the team's pitcher; a batting one to the third batter (`owner: any` is tested as a batter, and an ability only pitchers are drawn, like Two-Way Threat, goes to the pitcher, who bats); a runner's to the leadoff man; a fielder's to the right fielder, or to the position named in `placements` in `config/ability_balance.yaml` (Human Vacuum is an infielder's ability, so it's at shortstop). The holder is on the home team in odd games and the away team in even ones.
- **Rates, with a 95% CI**, with the ability minus without it, by role: a batter's BA, OBP, SLG, K%, BB% and HR/PA; a pitcher's K%, BB%, opponents' BA and runs per 9; a fielder's errors and outs per ball hit toward them (home runs aren't chances) and outfield assists per game; a runner's steal attempts per game and SB%. Rates are pooled (total hits over total at-bats) and the CI is the delta method over games, paired.
- **Team impact**: the holder's team's runs per game and win%, as paired differences with CIs.
- **Proc rate**: `procs/g` counts the ability's `ability_triggered` announcements, which an ability that doesn't announce (`announce: none`) never makes, so `active/g` is also shown: the plate appearances per game in which an event carried the ability's `ability_active` tag or the ability announced itself. The JSON also has procs per opportunity (plate appearances for a batter or runner, batters faced for a pitcher, balls hit toward a fielder).
- **Grudge Holder** also reports `cursed_ops`: the OPS of the batters it cursed in their plate appearances after the curse minus their plate appearances before it, in the same game (the plate appearance with the home run is in neither). A negative number is the curse working.
- **WPA** (win probability added) is the holder's team's win probability gained over the plate appearances where the ability was active, per game. A plate appearance is the unit because an event's own state can lag the play it describes (a home run's state still has the old score until its `run_scored` events), while the state a plate appearance starts in is settled. The sum over all plate appearances of a game is the whole swing from its first state to the result.

### The win expectancy table

`config/win_expectancy.json` is the home team's win probability by situation: `(inning capped at 10, half, outs, base-state bitmask, run differential clamped to ±6)`. `--build-we` plays `--we-games` (20,000) average-league games, counts the state each plate appearance starts in against the game's result, and writes the table, stamped with the engine version and seed. A thin cell is pulled toward its inning-half-score situation, then toward the score alone, then toward the home win rate; then each row is made monotonic in the run differential, so a bigger lead is never worse. In the bottom of the 9th or later with the home team ahead the game is over, so it is 1.

It describes the engine it was built with. The report says when its version differs from the current engine's (`stale`); rebuild it (about 10 s) after a change that moves scoring, with the calibration run.

### Flags

Thresholds are in `config/ability_balance.yaml` and are in every JSON report (`thresholds`). In this order:

| Flag | Meaning |
|---|---|
| `unexpected_sign` | A boon that hurts its holder, or a `negative` ability that helps: the win% change or a headline rate with a good direction (K% is good for a pitcher and bad for a batter) moved against its polarity by at least `signZ` standard errors. Every shipped ability is a boon. |
| `strong` | \|win% delta\| above `winPctStrong` (3 points), or a headline rate moved by more than its `thresholds` entry (for example .030 BA, 3 points K%) with a CI that excludes 0. |
| `weak` | It almost never fires (`procs/g` and `active/g` both under `minProcsPerGame`), or nothing it changes is significant. |

A flag is a prompt to look, not a verdict: a `weak` ability that fires rarely may be a rare-moment ability on purpose, and a `strong` one may be the point.

### The log mode (`--mode log`)

Reads the stored events of a season, streamed a game at a time (the database is opened read-only, so a running server is fine; a long season never sits in memory), and reports every ability that announced itself: the announcement count in every game of the season (the number the SQL in [Queries](#queries) gives, and the same from a Parquet export), the procs and active plate appearances per game, WPA, and for batting and pitching abilities the holder's rates in plate appearances where the ability was active minus their other plate appearances.

It is **observational and confounded**, and the report says so. An ability that needs two strikes is compared with plate appearances that never had them; Clutch Gene fires only late with runners in scoring position. The rate differences say where an ability fires, not what it does, so the log mode flags only `weak`. Fielders and runners get proc rates and WPA only. Use the A/B run for the effect, and the log to check that abilities fire in a real season about as often as they do in the experiment.

### The starters, at 4,000 games (engine 0.8.0)

```
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
bases_loaded_calm    pitcher     0.38    0.70  BB% -0.0±0.0 pts               +0.2±0.3 pts        -0.010
cannon_arm           fielder     0.01    0.01  err/chance +0.0±0.0 pts        +0.0±0.0 pts        +0.001  weak
clutch_gene          batter      0.32    0.32  SLG +.006±.002                 +0.2±0.2 pts        +0.004
code_of_honor        batter      0.67    0.67  SLG +.011±.004                 +0.4±0.3 pts        +0.002
grudge_holder        pitcher     0.87    1.94  opp BA -.003±.001              +1.1±0.7 pts        +0.012
high_voltage         pitcher     1.00   12.44  K% +0.2±0.1 pts                +0.7±0.6 pts        +0.016
home_cooking         batter      0.00    2.09  SLG +.022±.005                 +0.0±0.5 pts        +0.002
human_vacuum         fielder     2.78   11.57  outs/chance +0.3±0.2 pts       +0.7±0.6 pts        +0.046
hydraulic_swing      batter      1.00    1.61  HR/PA +0.3±0.1 pts             +0.4±0.4 pts        +0.006
moonshot             batter      0.00    0.00  BA +.000±.000                  +0.0±0.0 pts        +0.000  weak
night_owl            batter      0.98    1.37  SLG +.029±.005                 +0.4±0.5 pts        +0.005
overclocked          pitcher     1.00   12.56  K% +0.3±0.1 pts                +1.6±1.3 pts        +0.013
pack_mentality       batter      0.56    0.56  SLG +.016±.005                 +0.3±0.4 pts        +0.007
seventh_heaven       batter      0.68    0.68  HR/PA +0.1±0.1 pts            +0.1±0.2 pts        +0.001
sewer_rat            batter      0.95    2.02  SLG +.012±.006                 +0.3±0.7 pts        -0.004
showboat             batter      2.04    2.04  SLG +.021±.005                 +0.6±0.5 pts        +0.004
speed_demon          runner      0.00    2.46  SB att/g +.082±.010            -0.2±0.6 pts        +0.003
strikeout_artist     pitcher     3.72   20.17  K% +0.8±0.1 pts                +2.1±1.3 pts        +0.125
sugar_rush           batter      1.68    1.68  SLG +.035±.008                 +1.1±0.8 pts        +0.007
third_eye            batter      0.92    1.99  BB% +0.5±0.1 pts               +0.5±0.4 pts        +0.006
two_way_threat       batter      0.00    4.05  SLG +.159±.014                 +2.5±1.1 pts        +0.025  strong
```

Reading it: every boon helps its holder or does nothing, and none is `unexpected_sign`. Two-Way Threat is the one `strong` ability: +10 Contact and +10 Power on every plate appearance of the pitcher, +.159 SLG and +2.5 points of win%, the biggest swing per plate appearance in the catalogue. Cannon Arm and Moonshot are `weak`. Moonshot announces only after a home run, and then 25% of the time, so about twice in 1,000 games. Cannon Arm announces only on an outfield assist, and its modifiers changed a roll in 0.01 plate appearances a game: it is close to inert in an average league, which is worth a look at the ability or at how often outfielders get to throw. `speed_demon` and `home_cooking` show 0.00 `procs/g` because they announce on a steal and not at all, so read their `active/g`.

## Scaled abilities (E24.4)

`simcli abilities-report --abilities captain,workhorse,second_wind,huddle_up --games 4000` (engine 0.8.0, seed 1), with the holder's Leadership, Stamina and Durability at 50 (the default), 90 and 10 (`--holder-attr`):

**At 50**

```
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
captain              runner      0.79    2.85  SB att/g -.003±.003            +0.1±0.4 pts        +0.007  weak
workhorse            pitcher     1.61    1.61  BB% -0.1±0.0 pts               +0.1±0.5 pts        -0.010
second_wind          batter      0.74    0.74  SLG +.009±.003                 -0.2±0.4 pts        +0.002
huddle_up            pitcher     0.69    2.04  BB% +0.0±0.0 pts               -0.1±0.1 pts        -0.096  weak
```

**At 90**

```
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
captain              runner      0.79    2.80  SB% -1.3±1.8 pts               +2.0±0.8 pts        +0.016
workhorse            pitcher     2.58    2.58  BB% -0.1±0.0 pts               +0.1±0.6 pts        -0.018
second_wind          batter      0.76    0.76  SLG +.009±.003                 -0.2±0.4 pts        +0.002
huddle_up            pitcher     1.13    3.13  opp BA -0.00±0.00              -0.1±0.2 pts        -0.153
```

**At 10**

```
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
captain              runner      0.79    2.85  SB att/g -.003±.003            +0.1±0.4 pts        +0.007  weak
workhorse            pitcher     0.88    0.88  BB% -0.0±0.0 pts               +0.2±0.4 pts        -0.008
second_wind          batter      0.57    0.57  SLG +.007±.003                 -0.1±0.3 pts        +0.000
huddle_up            pitcher     0.69    2.04  BB% +0.0±0.0 pts               -0.1±0.1 pts        -0.096  weak
```

Reading them:

- **No ability is `strong` or `unexpected_sign`** at any level. Every win% delta is positive or within its CI of 0.
- **Captain** is the one with a clear effect at 90: +2.0±0.8 points (Contact +8 for a teammate's plate appearance, about three a game). At 50 and 10 it gives +2 (the minimum), so those two runs are identical, and too small to measure (`weak`).
- **Workhorse** fires more with Stamina (0.88, 1.61, 2.58 a game at 10, 50, 90), as designed; +8 Control for one plate appearance moves BB% by a tenth of a point, too little to show in win%.
- **Second Wind** is limited by strikeouts, not Durability (about 0.75 fires a game whether the limit is 2 or 3); +8 Contact in that one plate appearance shows in SLG (+.009) and not in win%.
- **Huddle Up** is `weak`: Range and Hands for the rest of the inning after a home run change almost nothing. Its negative WPA/g is a measurement artifact, not harm: it announces during the home run's plate appearance, so the report counts that plate appearance (the home run against the holder) as active. The paired win% delta, which has no such bias, is −0.1 with a CI reaching 0, and doesn't grow with Leadership.
- So "bigger at 90 than at 10" holds for the fire counts and for Captain's win%; for the other three the effect on win% is within noise at every level. Their numbers stay as shipped (the starting points from E24.4); E24.5 and E22.2 can raise them.

In a generated league (`simcli abilities --n 1000`, one owner a side, per owner per game): Captain announces 0.74 times (once a game at most) and is active in 12.8 plate appearances; Workhorse 1.31 (max 2); Second Wind 0.66 (max 3); Huddle Up 0.79 (max 2).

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

Every roll reads attributes through `PlayerSource.Eff`, which adds the player's daily form (E24.3) and applies the active modifiers:

```
v = clamp(base + form)                (the 22 form attributes; others: v = base)
v = (v + Σ add) × Π multiply
if any set applies: v = the latest set's amount
clamp v to the attribute's range (1-100; -15..15 for the platoon splits)
```

Only the form step and the result are clamped, never the modifier steps: base 95, +20, × 0.8 gives 92. Values aren't rounded: the probability formulas take floats. Form is a whole number for the game ([engine README](../internal/engine/README.md), "Daily form"). A modifier on **Consistency** is rejected (by `mods.Table.Add` and when content loads): Consistency sets the form's spread, read once at game start, so a modifier would do nothing.

In a pressure plate appearance (E24.1) the batter's Contact, Power and Eye also get `(effective Clutch − 50) × pressure.clutchK` on top of `Eff`, unclamped, so Clutch modifiers (Moonshot's crowd frenzy, Chant War, Lighter Vigil) count there. Moonshot fires about 0.002 times a game, so its A/B numbers don't move (`abilities-report --abilities moonshot --games 4000`: weak before and after).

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
| `RunnersOn`, `RunnersInScoringPosition`, `BasesLoaded`, `RunnerOnFirst`, `RunnerOnSecond`, `RunnerOnThird` | `IsBatter`, `IsPitcher`, `IsRunner`, `Base` (1-3), `IsFielder` |
| `ScoreDiff` (the actor's team minus the other), `IsLateAndClose`, `Pressure` (a pressure PA, E24.1) | |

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

## Scaled abilities, batch 1 (E24.5)

Twelve more data abilities that scale with Leadership, Stamina or Durability (`content/abilities/scaled-batch-1.yaml`): with E24.4's four, 6 Leadership, 5 Stamina and 5 Durability abilities are in the pool. Leadership ones mostly help teammates (Rally Cry, Field General, Victory Lap, Team First), Stamina ones have per-game uses (Diesel, Bottomless Refill, Full Tank, Overtime), Durability ones bounce back after something bad (Thick Skin, Short Memory, Dust Off, Back Up Again). Thick Skin reworks the catalog's Spicy, Overtime its Extra-Innings Blessing, Victory Lap Fan Favorite's team boost.

**Changed from the plan after the A/B:** Bottomless Refill gives **Contact +8**, not AvoidK +10, on two-strike pitches: AvoidK only turns two-strike contact into fouls (`FoulProb`), so alone it lengthens the plate appearance and raised the holder's K% (+0.5 ± 0.2 points, `unexpected_sign`, at every attribute value). Field General's Control scales 2/4/8 at Leadership 50/70/90 (planned 1/2/4): +1 Control didn't register.

**Fire rates** (`simcli abilities --n 1000`, engine 0.11.0, every ability on one player a side, generated league):

```
ability              owners announce    max   active  AVG active      AB
back_up_again          2000     0.02      2     0.11        .257      35
bottomless_refill      2000     0.95      1     5.02        .255    1711
diesel                 2000     1.00      1     7.93        .251    2123
dust_off               2000     0.05      2     0.26        .354      82
field_general          2000     0.99      1    73.93        .259   15595
full_tank              2000     0.10      2     8.70        .274    1968
overtime               2000     0.08      1     0.53        .310     168
rally_cry              2000     0.51      1     8.04        .311    2301
short_memory           2000     0.03      1     0.29        .380     100
team_first             2000     0.65      1     6.23        .296    1794
thick_skin             2000     0.86      2     5.80        .246    1565
victory_lap            2000     0.12      2     0.98        .349     458
```

**The A/B** (`simcli abilities-report --abilities <the twelve> --games 4000`, engine 0.11.0, seed 1), with the holder's Leadership, Stamina and Durability at 50 (the default), 90 and 10; Field General and Bottomless Refill rerun with their shipped effects:

**At 50**

```
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
rally_cry            batter      0.48    1.42  BA +.001±.001                  +0.3±0.3 pts        +0.002
field_general        fielder     0.99    9.15  OF assists/g +.002±.002        +0.5±0.6 pts        -0.042  weak
victory_lap          batter      0.15    0.42  OBP -0.00±0.00                 +0.0±0.1 pts        +0.021  weak
team_first           batter      0.63    1.08  SLG +.013±.004                 +0.3±0.4 pts        +0.002
diesel               pitcher     1.00    2.00  K% +0.0±0.0 pts                +0.1±0.2 pts        +0.004
bottomless_refill    batter      0.95    1.61  SLG +.015±.005                 +0.1±0.5 pts        -0.004
full_tank            runner      0.00    1.35  SB att/g +.015±.004            -0.1±0.3 pts        +0.004
overtime             batter      0.07    0.09  HR/PA +0.0±0.0 pts             +0.1±0.1 pts        +0.002
thick_skin           pitcher     0.99    0.99  BB% -0.0±0.0 pts               +0.1±0.4 pts        +0.000
short_memory         fielder     0.01    0.04  outs/chance +0.0±0.0 pts       +0.0±0.0 pts        -0.000  weak
dust_off             batter      0.07    0.07  BB% -0.0±0.0 pts               +0.0±0.1 pts        +0.000  weak
back_up_again        batter      0.04    0.04  OBP +0.00±0.00                 +0.0±0.1 pts        +0.000  weak
```

**At 90**

```
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
rally_cry            batter      0.48    1.45  OBP +.003±.001                 +0.9±0.5 pts        +0.006
field_general        fielder     0.99    9.06  outs/chance -0.4±0.4 pts       +0.7±1.0 pts        -0.037  weak
victory_lap          batter      0.15    0.42  OBP -0.00±.001                 +0.1±0.2 pts        +0.022  weak
team_first           batter      0.63    1.47  SLG +.016±.004                 +0.3±0.5 pts        +0.000
diesel               pitcher     1.00    3.00  K% +0.0±0.0 pts                +0.2±0.2 pts        +0.002
bottomless_refill    batter      0.95    1.92  SLG +.022±.006                 +0.2±0.6 pts        -0.004
full_tank            runner      0.00    2.10  SB att/g +.018±.005            -0.2±0.3 pts        +0.009
overtime             batter      0.07    0.09  HR/PA +0.0±0.0 pts             +0.1±0.1 pts        +0.002
thick_skin           pitcher     1.10    1.10  BB% -0.0±0.0 pts               +0.1±0.4 pts        +0.000
short_memory         fielder     0.01    0.04  outs/chance +0.0±0.0 pts       +0.0±0.0 pts        -0.000  weak
dust_off             batter      0.07    0.07  BB% -0.0±0.0 pts               +0.0±0.1 pts        +0.000  weak
back_up_again        batter      0.04    0.04  OBP +0.00±0.00                 +0.0±0.1 pts        +0.000  weak
```

**At 10**

```
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
rally_cry            batter      0.48    1.42  BA +.001±.001                  +0.3±0.3 pts        +0.002
field_general        fielder     0.99    9.15  OF assists/g +.002±.002        +0.5±0.6 pts        -0.042  weak
victory_lap          batter      0.15    0.42  OBP -0.00±0.00                 +0.0±0.1 pts        +0.021  weak
team_first           batter      0.63    1.08  SLG +.013±.004                 +0.3±0.4 pts        +0.002
diesel               pitcher     1.00    1.00  K% +0.0±0.0 pts                +0.1±0.1 pts        +0.001
bottomless_refill    batter      0.95    1.11  K% -0.4±0.1 pts                +0.1±0.4 pts        -0.004
full_tank            runner      0.00    0.75  SB att/g +.009±.003            +0.0±0.2 pts        +0.002
overtime             batter      0.07    0.07  HR/PA +0.0±0.0 pts             +0.0±0.1 pts        +0.001
thick_skin           pitcher     0.68    0.68  BB% -0.0±0.0 pts               -0.1±0.3 pts        +0.000
short_memory         fielder     0.01    0.04  outs/chance +0.0±0.0 pts       +0.0±0.0 pts        -0.000  weak
dust_off             batter      0.07    0.07  BB% -0.0±0.0 pts               +0.0±0.1 pts        +0.000  weak
back_up_again        batter      0.04    0.04  OBP +0.00±0.00                 +0.0±0.1 pts        +0.000  weak
```

Reading it:
- **No `strong` or `unexpected_sign`.** Each ability's win% at 90 is at least its win% at 10 within the interval (Rally Cry +0.9 vs +0.3, Field General +0.7 vs +0.5, Diesel +0.2 vs +0.1, Thick Skin +0.1 vs −0.1; Team First, Full Tank, Overtime equal within it).
- **`weak`:** Short Memory, Dust Off and Back Up Again fire a few times in a hundred games (errors, double plays and hit batters are rare), as the story expected; Victory Lap fires 0.15 times a game; Field General's effect is on its pitcher, which a fielder's metrics (outs per chance, assists) don't measure, and its win% (+0.5 to +0.7) is inside the interval at 4,000 games.
- **Full Tank** announces on the owner's stolen base (0.10 a game). Its announcement, and Speed Demon's, never fired before E24.5: `effects.NewEventView` had no `stolen_base` case, so `event.RunnerId` was empty; E24.5 added it (and `caught_stealing`, and `hit_by_pitch` for Back Up Again).

## Team abilities (E21.3)

A **team ability** is attached to a team for one season and applies to its nine players: a Grudge (E21.4), an Underdog's spark (E21.5), an Injunction (E21.2). They don't count toward the per-player cap. Code: `internal/teamabilities` (pure, like `hooks`).

- **Grants:** `teamabilities.Grant{AbilityID, TeamID, Params, Source}`. Awarders (`teamabilities.RegisterAwarder`) turn a closed season's results (champion, runner-up, last place) into grants for the next season, pure and each with its own stream of the next season's seed (`team_abilities:<name>`). `league.AwardTeamAbilities` runs them and inserts into `team_ability_grants`, idempotently; the Reveal calls it (so Sunday's page can list them) and the next-season step calls it again, then copies the season's grants into `SeasonConfig.TeamAbilities` (sorted by team, then ability; never public). `league.GrantTeamAbility` inserts one grant (E21.2's Injunction).
- **Games:** season games get the config's grants (`games.WithTeamAbilities`), stored in the setup snapshot (`teamAbilities`, left out when empty), and `games.TeamAbilities` plans one hook spec per grant whose team plays and whose `Meta.AppliesTo` passes for the opponent. Exhibitions get none. A replay that plans again plans the same hooks from the snapshot.
- **The contract:** `teamabilities.Register(id, Factory, Meta)`. A `TeamHook` gives its phases and `Handle`; the registry supplies the rest: ID `team:<id>:<team>`, kind `team`, factory `teamabilities.<id>`, source `team:<id>` (events its modifiers changed are tagged `team_active:<id>`), the Meta's version and priority (default 90, before player abilities). `Meta`: `Name`, `Description` (may hold `{opponent}`), `Family` (the badge), `Faction`/`Origin` (internal), `Version`, `Announce` (`pregame` or `first_trigger`), `NarrationKey` (default `team_ability.<id>.active`), `Importance`, `Priority`, `AppliesTo`.
- **Kit:** `TeamModifier` (a `ThisGame` modifier on a whole side, replace stacking, optional condition), `Announce` (the `team_ability_active` event, tags `team_ability` and `team_ability:<id>`), and `Base`: at the top of the 1st's `InningStart` it adds the ability's modifiers once and, for `pregame`, announces; a `first_trigger` ability also runs at `BeforePitch` and calls `Base.FirstTrigger(hc, holds)`, which announces the first time it holds (possibly one roll late).
- **The announcement:** before first pitch the order is `game_start`, `lineups_announced`, `weather_report` (none under a dome), `custom` `team_ability_active`, `inning_start` ([events.md](events.md)).

### The Grudge (E21.4)

Last season's runner-up, in its games against last season's champion (home and away), gets **Contact +6 and Clutch +6 for every batter and Composure +6 for the pitcher**, for the whole game (`internal/teamabilities/grudge.go`, `GrudgeContact`/`GrudgeClutch`/`GrudgeComposure`). A fixed boost, whatever the champion's crowns. Clutch counts only in pressure plate appearances (E24.1) and Composure through the rattle shield (E24.2), which fits a grudge match.

- **Award:** the `grudge` awarder grants `{abilityId: grudge, teamId: <runner-up>, params: {against: <champion>}, source: runner_up}` when both are known and differ; it draws nothing. Each season it moves to the new runner-up (or stays, if they're second again).
- **Games:** `AppliesTo` passes when the opponent is `params.against`; the hook (`team:grudge:<team>`) adds the three `TeamModifier`s (`actor.IsBatter` for Contact and Clutch, `actor.IsPitcher` for Composure) and announces before first pitch: `team_ability_active`, importance 2 (the Live Board ticker), narrated from `team_ability.grudge.active`. It follows the team ID, so a Hoppered champion still counts.
- **Tuning** (`simcli team-abilities --ability grudge --games 4000`, engine `0.10.0+0ecd84d060cb`): the holder's win% +9.2 ± 1.8 points (target +4 to +12: a real edge in about 12 games a season, not a sure thing), runs per game +0.96 ± 0.10, AVG +.021 ± .002, SLG +.057 ± .005; the pitcher's RA/9 −0.06 ± 0.09 (Composure +6 is small next to the batting boost). The amounts stay at +6.
- **Why Clutch, not Gap:** the story first swapped Clutch for Gap because the engine didn't read Clutch; the 2026-11-26 decision (E24.1 makes Clutch count) restored the plan's Contact, Clutch and Composure.

### The Injunction (E21.2)

A plaintiff whose Grievance was upheld may draw the **Injunction** Settlement ([offseason.md](offseason.md#settlements-e212)): next season, in its games against the defendant (home and away), its **pitcher gets Composure +6** (`internal/teamabilities/injunction.go`, `InjunctionComposure`).

- **Grant:** written by the Reveal, not an awarder: `{abilityId: injunction, teamId: <plaintiff>, params: {against: <defendant>}, source: settlement}` for the next season number (`league.GrantTeamAbility`). Only a numbered season's Settlement can grant it.
- **Games:** `AppliesTo` passes when the opponent is `params.against`; one `TeamModifier` (Composure +6, `actor.IsPitcher`), announced before first pitch (`team_ability_active`, importance 1, the pitcher's `playerId`), narrated from `team_ability.injunction.active`. Description: "Composure +6 for the pitcher in games against the {opponent}."
- **Shown** with the Settlement in the Reveal, not as the team's ability for next season; on the team page with its other team abilities.

### The Underdog (E21.5)

Last season's last-place team draws one of four abilities for the next season (`internal/teamabilities/underdog.go`). Each applies in every game of the team (`AppliesTo` nil), **only while it trails**: the modifiers (`ThisGame`, on the team's side, added at the top of the 1st) carry a condition, so a game the team never trails plays exactly as without the grant. Each announces the first time it holds in a game (`first_trigger`, checked at `BeforePitch`, importance 1), narrated from `team_ability.<id>.active`; if the team falls behind again later the boost comes back without another announcement.

| id | Name | Modifiers | Condition | Announces when |
|---|---|---|---|---|
| `nothing_to_lose` | Nothing to Lose | Eye +12, Contact +8 | `actor.IsBatter && state.ScoreDiff <= -3` | batting, down 3 or more |
| `rally_caps` | Rally Caps | Contact +6, Clutch +10 | `actor.IsBatter && state.Inning >= 7 && state.ScoreDiff < 0` | batting, the 7th on, trailing |
| `scrappy` | Scrappy | Speed +12, Stealing +12 | `state.ScoreDiff < 0` (the whole team) | batting, trailing, a runner on |
| `chip_on_the_shoulder` | Chip on the Shoulder | Control +10, Movement +10 | `actor.IsPitcher && state.ScoreDiff < 0` | fielding, trailing (`playerId` is the pitcher, so narration has `.Player`) |

- **Award:** the `underdog` awarder grants last place `UnderdogIDs[RNG.IntN(4)]` (sorted IDs, the awarder's own stream of the next season's seed), no params, source `last_place`. Uniform and independent of earlier seasons: a team last twice may draw the same one.
- **Why not Composure for Nothing to Lose:** Composure is a pitcher attribute, so batters get Eye (patience) with Contact. Rally Caps keeps the plan's Clutch (it counts in pressure plate appearances since E24.1) plus Contact +6, which always helps (the 2026-11-26 decision).
- **Tuning** (`simcli team-abilities --ability <id> --games 4000`, engine `0.10.0+0ecd84d060cb`; target: win% +1 to +6 points, since it only helps comebacks, and no `unexpected_sign`). As planned (Eye 10/Contact 5, Contact 6/Clutch 10, Speed 6/Stealing 8, Control 6/Movement 6): +0.75 ± 0.65, +2.75 ± 0.75, +0.70 ± 0.75, +0.70 ± 1.07. Rally Caps stays; the other three were raised: Nothing to Lose +1.65 ± 0.73 (runs per game +0.24), Scrappy +1.43 ± 0.92 (+0.10; at the +12 ceiling), Chip on the Shoulder +1.43 ± 1.24 (its pitcher's RA/9 −0.31 ± 0.07). No flags.

