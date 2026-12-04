# Flavor events

Flavor events (E10.4) are things that happen to a whole game: the lights dim, nacho cheese floods the basepaths, two sections of the crowd start a chant war. They're data in `content/flavor/*.yaml`, run by one global hook, `flavor` (`internal/flavor`). The starter set (E10.6) is [below](#the-starters-e106); per-season tuning is E10.5.

**Fair by construction.** A hindrance or boon changes **every player in the game, on both teams** (`Who: All`). A flavor event never singles out a team or a player; abilities do that ([abilities.md](abilities.md)). The loader rejects any other target.

## Kinds

| Kind | Does | Rules |
|---|---|---|
| `hindrance` | modifiers that **lower** everyone's attributes for a while | `effects` only; `add` below 0 or `multiply` below 1 |
| `boon` | modifiers that **raise** them | `effects` only; `add` above 0 or `multiply` above 1 |
| `action` | something with no attribute change: `delay`, `wind_shift` or `clear` | `actions` only |

Durations are short: `ThisPA`, `ThisInning` (the half-inning) or `NEvents(n)`. Never `ThisGame`. `set` isn't allowed.

## Format

```yaml
- id: brownout
  name: "Brownout"
  faction: Helios          # internal: who caused it (lore §0: everything comes from somebody)
  origin: "Helios Power & Light reroutes the stadium's power to a 'priority customer.'"  # internal
  kind: hindrance
  trigger: random          # default; or a phase (InningStart, ...) or OnEvent(<type>)
  condition: ""            # optional expr, below
  weight: 1.0              # random moments: chance of being picked, relative to the others
  chance: 1.0              # phase and OnEvent triggers: proc chance per qualifying trigger
  importance: 2            # of the flavor_event; 2 puts it on the big-plays ticker
  effects:
    - modifier: { attr: Hands, op: add, amount: -8, duration: ThisInning }   # target is always all
  narration_key: flavor.brownout   # the default: flavor.<id>
```

| Field | | |
|---|---|---|
| `id` | required | `^[a-z][a-z0-9_]*$`, unique |
| `name` | required | shown in the payload |
| `faction`, `origin` | required | **internal only**, as for abilities: never in a payload or the API. Narration may hint at who's behind it |
| `kind` | required | `hindrance`, `boon` or `action` |
| `trigger` | default `random` | a random moment, a phase, or `OnEvent(<type>)` / `OnEvent(custom:<subtype>)` |
| `condition` | optional | an expr condition, checked when the event could happen |
| `weight` | default 1 | 0 or more |
| `chance` | default 1 | 0 to 1; rolled only when it's strictly between |
| `importance` | default 1 | 0-3 |
| `effects` | hindrance, boon | `modifier:` entries (`attr`, `op`, `amount`, `duration`, optional `stacking`, `condition`) |
| `actions` | action | a list of `delay: {ms, end_key}`, `wind_shift: {}` or `clear: {}` |
| `narration_key` | default `flavor.<id>` | the line for the event; `flavor.<id>.end` after a pause |
| `variants` | optional | payload fields picked at random when it fires: `{specimen: [a two-headed squirrel, a glowing raccoon]}`. One value per field (one draw each, in field order), sent as a string field of the payload and on the end event too; narration reads `{{.Payload.specimen}}`. Field names are `^[a-z][a-zA-Z0-9]*$` and can't be the payload's own (`kind`, `name`, ...) |

**Actions:**
- `delay: { ms: 20000, end_key: flavor.power_outage.end }`: a pause (E8.3 `Interrupt`). The start event is held for `ms` at 1× (up to 30,000, the runner's cap per event; delays also count toward its per-game cap), then a second `flavor_event` with `phase: end`. `end_key` defaults to `<narration_key>.end`.
- `wind_shift: {}`: a new wind from the park's exposure (E10.1's generator, on the flavor hook's stream), applied with `SetWind`. The wind only changes between half-innings, so a random moment that picks a wind shift waits for the end of that half-inning, and a triggered one must trigger at `InningStart` or `InningEnd`. The engine follows it with a `weather_report` from `hook:flavor`.
- `clear: {}`: ends the active hindrance or boon at once (its modifiers are removed). It only qualifies when one is running.

**Conditions** see the game, without an actor (a flavor event belongs to nobody):

| | |
|---|---|
| `state.` | the ability conditions' fields ([abilities.md](abilities.md#data-abilities)): `Inning`, `Half`, `Outs`, `RunnersOn`, `IsLateAndClose`, `Pressure` (E24.1), `Wind.Mph`, `Wind.Dir`, `Park.Dome`, ... (`ScoreDiff` is 0); `Tied` and `Margin` (runs between the teams, 0 or more); and `Flavor.Active` and `Flavor.Kind`, the running hindrance or boon's ID and kind, or `""` |
| `event.` | the triggering event, for `OnEvent` triggers: as for abilities (`event.LeadChanged`, `event.Kind`, ...) |

`actor.` fails when the file loads, like any unknown field.

## When they happen

- **Random moments** (`trigger: random`): at game start the hook rolls how many happen (Poisson with `ratePerGame`, capped at `maxPerGame` and the 18 regulation half-innings), which half-innings (all different), and which plate appearance in each (1st to 3rd). The plan is the flag `flavor/plan`. At each moment it picks one event by `weight` among those whose condition holds then; if none qualifies, nothing happens. A moment in a half-inning that isn't played (the bottom of the 9th with the home team ahead) never comes. The draws are the same whichever events are enabled: the count, a permutation of the half-innings, one per moment, then one pick per moment, so disabling an event doesn't reshuffle the plan.
- **Triggered** (a phase or `OnEvent`): checked every time the trigger fires, in ID order, then rolled with `chance`.
- **One at a time:** at most `maxActive` hindrances or boons run at once (default 1). While they do, events with modifiers don't qualify. Actions still happen. The hook knows when its modifiers have expired (`hooks.Context.ActiveModifiers`).

**Params** (the hook spec; the events config below sets them): `ratePerGame` (default 1), `maxPerGame` (3), `maxActive` (1), and `events: {<id>: {enabled, weight, chance}}` to override one event. The park's wind exposure rides along for wind shifts.

## Global events config (E10.5)

Which global hooks a game gets, and how they're tuned, is the `events` block. The defaults are `config/events.yaml` (embedded in the binary); an exhibition, and later a season (`seasons.config.events`, E11.1), gives only what it changes, in the same shape. The code is `internal/eventscfg`.

```yaml
events:
  weather: { enabled: true }                                  # the pregame wind (E10.1)
  wind:    { enabled: true, ft_per_mph: 3.0, min_la_deg: 10 }  # carry on fly balls (E10.3)
  flavor:
    enabled: true
    rate_per_game: 1.0       # random flavor moments per game (Poisson mean), 0..5
    max_per_game: 3          # 0..10
    max_active: 1            # hindrances and boons running at once, >= 1
    events:                  # by event ID; unknown IDs are rejected
      brownout:  { enabled: true, weight: 1.0 }
      chant_war: { chance: 0.5 }
```

- **Merge:** fields not given keep their default; `events.flavor.events` entries only change the fields they name. The string `"off"` (API) or `--events off` (simcli) turns everything off.
- **Validation:** unknown keys and bad values are errors that name their path (`events.flavor.events.brwonout`, `events.wnid`). `wind.enabled` needs `weather.enabled`. With the weather off, flavor events that shift the wind are switched off too.
- **Per game, not per engine version:** the resolved params are stored in `games.hooks` and the flavor definitions in the setup snapshot, so changing a config later never changes a played game's replay or recovery. The block isn't in the engine version hash.
- **Where it applies:** `POST /admin/exhibition` takes an optional `events` ([api.md](api.md#post-adminexhibition)); `simcli game|games|flavor --events=off|default|<file>`. `simcli calibrate` plays without flavor events and keeps the wind, as before. Seasons: E11.1 embeds the block in the season config and validates it with `Config.Merge` and `Validate`; an update applies only to games that haven't started (E11.7).

## The starters (E10.6)

`content/flavor/starter.yaml`, with lines in `content/narration/flavor.yaml` (at least 3 per key). All twelve are on by default (E10.5's defaults: `ratePerGame` 1, `maxPerGame` 3, `maxActive` 1). Their factions and origins are in the file, for writers.

| Event | Kind | When | Effect | Importance |
|---|---|---|---|---|
| `brownout` Brownout | hindrance | random | Hands −8, Reaction −8, the half-inning | 2 |
| `cheese_flood` Cheese Flood | hindrance | random | Speed −10, BaseRunning −5, the half-inning | 2 |
| `kazoo_anthem` Kazoo Anthem | hindrance | random | Control −8, Composure −5, the half-inning: in effect both pitchers | 2 |
| `hexed_equipment` Hexed Equipment | hindrance | random, weight 0.5 | Contact −6, Power −6, the half-inning | 2 |
| `chant_war` Chant War | boon | `OnEvent(run_scored)` with `event.LeadChanged`, 7th or later, chance 0.5 | Clutch +5, the half-inning | 2 |
| `vitality_mist` Vitality Mist | boon | random | Contact +5, Speed +5, the half-inning | 2 |
| `lighter_vigil` Lighter Vigil | boon | `InningStart`, 7th or later, tied, chance 0.4 | Composure +5, Clutch +5, the half-inning | 2 |
| `escaped_specimen` Escaped Specimen | action | random, open parks | an 8 s pause, `specimen` from six variants | 1 |
| `power_outage` Power Outage | action | random, weight 0.5 | a 20 s pause, then "power restored" | 2 |
| `hot_dog_cannon` Hot-Dog Cannon Misfire | action | random | a 6 s pause | 1 |
| `wind_experiment` Wind Experiment | action | random, open parks | a wind shift at the end of the half-inning | 1 |
| `scoreboard_restored` Scoreboard Restored | action | `PlateAppearanceEnd` while a **hindrance** runs and outs remain, chance 0.1 | clears it | 1 |

**Tuning knobs:** per event, `enabled`, `weight` (random ones) and `chance` (triggered ones) in the hook's params (E10.5); the amounts and durations in the file (E13.4 tunes them). The random weights add up to 7.5 in an open park, 6.5 in a dome.

**What a game sees** (`simcli flavor --n 2000`, a generated league): about 1.7 flavor events a game: 1 random (0.10–0.13 for each weight-1 event, half that for weight 0.5), 0.47 lighter vigils (tied late is common, and extra innings start tied), 0.14 chant wars and 0.09 scoreboard fixes. About 3 s of pauses a game at 1×. Runs a game and the home win rate are the same with and without them (9.07 and 0.498 vs 0.497 over 2,000 paired games; `TestStarterRates` checks the win rate over 10,000). Clutch (chant war, lighter vigil) counts in pressure plate appearances since E24.1: the events their modifiers fed into a roll rose from 0.00 to 1.51 a game (chant war) and from 3.35 to 12.97 (lighter vigil) in `simcli flavor --n 2000`. The fielding and running attributes (brownout, cheese flood) count since E2b.3 and E2b.4.

**Scoreboard Restored** is checked after each plate appearance, not at `InningStart` as first planned: every starter hindrance lasts the half-inning, so none is still running when the next one starts.

## The event

Every flavor event is one `custom` event, subtype `flavor_event`, source `hook:flavor`, tags `flavor`, `flavor:<id>` and `flavor_kind:<kind>` ([events.md](events.md#custom)):

```json
{ "type": "custom", "importance": 2, "source": "hook:flavor",
  "payload": { "subtype": "flavor_event", "narrationKey": "flavor.brownout", "eventId": "brownout", "name": "Brownout",
               "kind": "hindrance", "phase": "start",
               "effects": [ { "attr": "Hands", "op": "add", "amount": -8, "duration": "ThisInning" } ] },
  "tags": ["flavor", "flavor:brownout", "flavor_kind:hindrance"] }
```

A pause adds `delayMs` to the start and a second event with `phase: "end"`. A wind shift has `wind: {mph, dir}`; a clear, `cleared: "<id>"`. Events whose rolls read a flavor modifier are tagged `flavor_active:<id>`. Abilities can react with `OnEvent(custom:flavor_event)` and conditions on `event.EventId` and `event.Kind`.

Narration tries `flavor.<id>` (or `flavor.<id>.end`), then `custom.flavor_event`, whose generic lines use the `flavor_kind` and `flavor_phase` tags ([narration.md](narration.md)).

## Replays

Each game stores the definitions it was planned with (`setup_snapshot.definitions["flavor"]`, hashed in the hook spec, E8.5), so editing `content/flavor` changes new games, never a replay or a recovery.

## Checks

The server and `simcli` refuse to start on an invalid file, with `file:line id: message` for every problem. `make flavor-check` runs the same check. `simcli calibrate` plays without flavor events: they're game texture, not the engine's baseline.

## Writing one

Start from the lore ([lore.md](../lore.md) §11, §12): **who caused it, and how would the broadcast explain it?** Give it a faction, an origin told with a straight face, and a name a broadcaster would say. Keep it PG: nobody gets hurt, and no event ends or stops a game (the Static, lore §7.7, is a failed game, never a flavor event). Keep the numbers on the abilities' scale (±5 to ±15) and the durations short. Then add `flavor.<id>` lines (at least three) to `content/narration/`.
