# Hooks

Hooks are how abilities (E9), the wind and flavor events (E10) plug into a game without editing the engine (D6, plan §8, [ADR 0006](adr/0006-hooks-and-modifiers.md)). Package: `internal/hooks` (E8.1).

## A hook

```go
type Hook interface {
    ID() string             // unique in the game; names its RNG stream and flags
    Phases() []Phase        // where it runs
    Priority() int          // lower runs first; ties by ID
    Handle(hc *Context) error
}
```

A hook with `PhaseOnEvent` also implements `EventFilter { EventTypes() []string }`: event types such as `home_run`, `custom` for every custom event, or `custom:<subtype>` for one subtype.

The runner builds the hooks for each game and passes them in `engine.Setup.Hooks`. E8.5 will store the set with the game.

## Phases

In the order they happen (§8.1):

| Phase | When | Actors |
|---|---|---|
| `GameStart` | before `game_start` | — |
| `InningStart` | before each `inning_start` (each half) | batter due up, pitcher |
| `PlateAppearanceStart` | before `plate_appearance_start` | batter, pitcher |
| `BeforePitch` | before each pitch is resolved | batter, pitcher |
| `PitchResolved` | after the `pitch` event | batter, pitcher |
| `ContactMade` | a fair ball, before its outcome is resolved. With the real resolver (E10.3) the ball off the bat is already generated: `hc.Event` is a pending `ball_in_play` with `exitVelo`, `launchAngle`, `spray`, `hitType` and `quality` (no `zone` or `fielderId` yet), and modifiers added here (the wind's `bip.carry_ft`) apply to its flight. Modifiers meant to change the ball itself (Power) belong in an earlier phase | batter, pitcher |
| `BallInPlay` | outcome known, before `ball_in_play` | + fielder |
| `FieldingAttempt` | after `ball_in_play`, once for the fielder who made the play. The fielder race (E2b.3) runs inside the resolver before it, so modifiers meant to change the race belong at `ContactMade` | + fielder |
| `PlayResolved` | after the outcome event, before runners move | + fielder |
| `RunScored` | before each `run_scored` | + runner |
| `PlateAppearanceEnd` | after the outcome, before the next batter | batter, pitcher |
| `InningEnd` | before `inning_end` | — |
| `GameEnd` | before `game_end` | — |
| `OnEvent(type)` | after each event of that type, once it has its `seq` and post-state | from the event |

`Actors.Batting` (`state.Away` or `state.Home`) is always set.

## The Context

| Field / method | |
|---|---|
| `Phase`, `Actors` | where and who |
| `State` | a **copy** of `state.GameState`: changing it changes nothing |
| `Event` | the triggering event (OnEvent), a copy |
| `RNG` | the hook's own stream, `hook:<ID>`: drawing from it never shifts another roll |
| `SetFlag(key, v)` | a game-long value under `State.Flags["<ID>/<key>"]`, JSON values only (numbers read back as float64) |
| `AddModifier(m)`, `RemoveModifier(id)` | temporary changes to attributes and sim parameters ([abilities.md](abilities.md#modifiers)); a hook can only remove its own |
| `Emit(e)` | a narrated custom event (type `custom`, the hook's subtype and fields), emitted right after the call, before the next engine event ([events.md](events.md#custom)) |
| `Interrupt(i)` | a pause: a custom event shown for `DelayMs` (subtype `delay` unless named, with the interruption's `Tags`); never changes the state |
| `SetWind(w)` | the wind (E10.1), only at `GameStart`, `InningStart` and `InningEnd`, so never mid plate appearance. The engine refuses (and reports) a wind outside 0..40 mph, one that isn't `calm` exactly under 3 mph, and any wind under a dome. When it applies, the engine emits a `weather_report` from the hook (at `GameStart`, after `lineups_announced`) |
| `ActiveModifiers()` | the IDs of this hook's modifiers still in force at the start of the call (E10.4), so a hook can tell when its modifiers have expired; the call's own requests don't show yet |
| `Override(o) bool` | change the pending outcome (E8.4): see [Outcome overrides](#outcome-overrides). Returns `false`, changing nothing, unless the hook is an `Overrider` and the request is allowed |
| `Pending` | the outcome this call may override (`Kind`, `Result`), or `nil` outside an override window. Read-only |

## Rules

1. **No direct changes.** Hooks ask; the engine applies the requests after `Handle` returns, in call order, and validates them. A hook that runs later in the same phase sees the flags earlier hooks set.
2. **Deterministic order:** `(Priority, ID)`, never map order or the order of `Setup.Hooks`.
3. **Failures don't stop the game.**
   - A returned error discards that call's requests; the hook keeps running.
   - A panic discards them and disables the hook for the rest of the game.
   - An invalid `SetFlag` fails the call like an error.
   - Each failure becomes a `hooks.Diagnostic` (`engine.Game.Diagnostics`), which the runner logs (`hook failed`: an error for a panic, a warning for an error).
4. **Limits** (`config/sim.yaml`, `hooks:`; overrides have their own, below): at most `maxEmitsPerInvocation` custom events per call (the rest are dropped and reported), and `maxCustomEventDepth` for chains of hooks reacting to custom events (deeper events are still emitted, but their OnEvent hooks are skipped and reported). A custom payload is at most 2 KB.
5. **Source:** a hook's events and modifiers have the source `hook:<ID>`, or whatever its `Source()` returns if it implements `SourceHook` (abilities: `ability:<id>`).
6. **Purity:** hooks run inside the engine. No I/O, clocks or global randomness.

## Outcome overrides

The most powerful capability, so it is guarded (E8.4). Modifiers shift probabilities; an override replaces a result that was already rolled.

1. **Opt-in.** The hook implements `hooks.Overrider` (`CanOverride() bool`, true). For every other hook `Override` returns `false`.
2. **Phase-bound.** A hook can only override the outcome pending in its own phase, and `OutcomeOverride.Kind` must match. Outside these windows `Pending` is `nil` and `Override` returns `false`:

   | Kind | Phase | `hc.Pending.Result` is | Window |
   |---|---|---|---|
   | `OverridePitchCall` | `PitchResolved` | `ball`, `called_strike` | a taken pitch. The window comes *before* the pitch is applied: `hc.Event` is the pending `pitch` and `hc.State` the state before it |
   | `OverrideContactResult` | `ContactMade` | `in_play` | a fair ball. The `pitch` event waits until the window closes |
   | `OverrideBipResult` | `FieldingAttempt` | `single`, `double`, `triple`, `out`, `home_run` | after `ball_in_play`, before the catch, hit or out is told. A home run opens it too, with the outfielder it would be robbed by in `Actors.Fielder` |

   The windows only open when some hook at that phase is an `Overrider` and overrides are on, so games without one run in the usual order. When one does open, `PitchResolved` (pitch call) and `ContactMade` run before the `pitch` event, so a custom event emitted there comes first.
3. **Allow-listed transitions** (`overrideRules` in `internal/engine/override.go`):

   | From → to | Extra guard |
   |---|---|
   | `ball` ↔ `called_strike` | |
   | `in_play` → `foul` | the ball is never put in play; `foul` → `in_play` isn't allowed |
   | `single` → `out`, `double` → `out`, `triple` → `out` | needs a fielder. A fly ball, line drive or pop-up is a catch (a dive) and runners hold; a grounder is a throw-out at first with forced runners moving up |
   | `out` → `single` | runners advance by the single's rules (this takes the four rolls of the running stream, like any play) |
   | `double` → `triple`, `triple` → `double` | |
   | `home_run` → `out` | only if the ball cleared the fence by at most `hooks.robberyMaxOverFenceFt` (5 ft) |

   Anything else is refused: a hit from a home run, `foul` → `in_play`, a change of score, outs, inning or count, an error result.
4. **One per outcome.** The first accepted override, in dispatch order, wins; later calls return `false`.
5. **Atomic.** `Override` answers at once, but the change is only applied when `Handle` returns without an error or panic. A failed call gives the override back, so a later hook may make one.
6. **The engine recomputes the rules.** The hook names the new result; the engine builds the runner moves, outs and scoring with its normal code (the `bip.TableResolver` implements `engine.OutcomeReplacer`), so the invariants hold.
7. **Limits** (`hooks:` in `config/sim.yaml`): `overridesEnabled` (the kill switch: off, every call is refused; calibration runs use it) and `maxOverridesPerHookPerGame` (3).

The event that tells the outcome carries `overriddenBy` (the hook's source), `overriddenFrom` (the earlier result) and the tag `overridden` ([events.md](events.md)). `Game.Overrides()` lists the applied overrides with their `Reason` and `NarrationKey`.

## Example

```go
// A hook that counts home runs in the flags.
type hrCounter struct{}

func (hrCounter) ID() string                 { return "hr_counter" }
func (hrCounter) Phases() []hooks.Phase      { return []hooks.Phase{hooks.PhaseOnEvent} }
func (hrCounter) EventTypes() []string       { return []string{"home_run"} }
func (hrCounter) Priority() int              { return 100 }
func (hrCounter) Handle(hc *hooks.Context) error {
    n, _ := hc.State.Flags["hr_counter/n"].(float64)
    hc.SetFlag("n", n+1)
    return nil
}
```

## Cost

A game with no hooks pays nothing: no state copies, no dispatch. That was measured against the pre-E8.1 engine: allocations identical, time within about 3%. With hooks, each call copies the state. Ten no-op hooks on every phase make a game about 6× slower, which is far more hook calls than real abilities make (`BenchmarkGameTenNoopHooks`).

## Stored with the game

A game's hooks are stored as **specs**, never as live objects, and hooks are always built from specs (`hooks.BuildAll`), for a new game as well as for its recovery or replay, so both take the same path (E8.5).

```json
{"formatVersion": 1, "hooks": [
  {"id": "weather", "kind": "global", "factory": "gameevents.weather", "version": "1", "priority": 10,
   "params": {"meanMph": 7, "sdMph": 4, "dome": false}},
  {"id": "ability:clutch_gene:p_1042", "kind": "ability", "factory": "abilities.data", "version": "3",
   "priority": 100, "definition": "ability:clutch_gene", "definitionHash": "sha256:9f2c…"}
]}
```

- **Where:** `games.hooks`. The definitions specs name (an ability's YAML, the flavor events) are copied into `setup_snapshot.definitions`, so editing a content file never changes a replay. `setup_snapshot.hookSetHash` fingerprints the set, and the service logs it (`game hooks`) when a game starts.
- **Gear** (E20.1, [gear.md](gear.md#how-gear-reaches-a-game)): `setup_snapshot.gear` lists every piece in play by holder (left out when nobody carries gear). The snapshot's players already carry the bonuses, and a Prototype ability the holder can use is already in their `abilities`, so it plans a hook like a player ability (`ability:<id>:<player>`); a dormant one plans none. Gear is applied once, when a new game is built, never on replay.
- **Factories:** a package registers how to build its hooks with `hooks.Register(name, version, fn)` from `init`. A factory must be pure: it reads only the spec and the stored definitions. Bump its version whenever what its hooks do changes.
- **Planning:** `games.Builder.Planner` decides a new game's hooks: the global ones (`games.GlobalEvents`: the weather hook, E10.1, the wind hook, E10.3, and the flavor hook when `content/flavor` has events, E10.4 and [flavor.md](flavor.md); both on for every game until E10.5 makes them configurable), then the roster's abilities (E9). Once stored, the specs are the truth. `run` uses the stored set; a `replay` of a failed game plans again.
- **Recovery** rebuilds the stored set and marks the game `failed` with `hook_set_mismatch: …` if it can't be rebuilt exactly:
  - a factory is gone;
  - a factory's version differs (v1 needs an exact match);
  - a definition's hash differs;
  - a built hook's ID, priority or version differs from its spec.
- **Kinds:** `global` (the weather, the wind, flavor events), `ability` (a player's ability), `debug` (exhibitions only), `gear` (E20.3: the gear moments hook, planned by `games.GearMoments` only for a game with Custom or Prototype gear; [gear.md](gear.md#gear-moments-e203)) and `team` (E21.3: a team's ability for the season, `team:<id>:<team>`, planned by `games.TeamAbilities` from the snapshot's `teamAbilities`; announced at the top of the 1st's `InningStart`, after the weather report and before `inning_start`; [abilities.md](abilities.md#team-abilities-e213)). `NewManifest` refuses any other.
- **API:** `GET /api/v1/games/{id}` lists each hook's `id`, `kind` and `version`.

## The weather hook (E10.1)

`internal/gameevents/weather.go`, factory `gameevents.weather`, ID `weather`, priority 10 (before any other `GameStart` hook, so they all see the wind). Its params are the home park's wind exposure (`meanMph`, `sdMph`, optional `prevailing`, `dome`), stored with the game, so a replay uses the park as it was.

At `GameStart` it draws the wind on its stream `hook:weather` (`gameevents.GenerateWind`) and calls `SetWind`:
- **Dome:** calm, with no draws.
- **Speed:** a normal around `meanMph` with `sdMph`, redrawn until it's within 0..30, rounded to 1 mph. Under 3 mph the wind is `calm` and nothing more is drawn.
- **Direction:** the park's `prevailing` one half of the time, if it has one; otherwise uniform over the eight directions.

The engine then emits `weather_report` (`source: hook:weather`) right after `lineups_announced`, and every later envelope carries `state.wind`. Conditions see `state.Wind.Mph`, `state.Wind.Dir` and `state.Park.Dome` from the start. Parks get their exposure from the generator: dome (10%), sheltered 4 ± 2 mph (25%), open 7 ± 4 (40%), gusty 10 ± 5 (20%, often with a prevailing direction) and exposed 15 ± 6 (5%). The wind hook (below) turns it into carry on balls in the air.


## The wind hook (E10.3)

`internal/gameevents/wind.go`, factory `gameevents.wind`, ID `wind`, priority 30, phase `ContactMade`. Its params are `ftPerMph` (default 3) and `minLaDeg` (10); E10.5 makes them per season. It draws no random numbers.

On every ball hit at `minLaDeg` or higher, it reads the wind **now** (`state.Wind`, so a wind shift, E10.6, counts from the next ball) and adds a modifier on the sim parameter `bip.carry_ft`: `ftPerMph × mph × WindDir.Toward(spray)`, op add, duration `ThisPitch`, source `wind`. `Toward` is the share of the wind along the ball's path (`domain.WindDir`): 1 straight behind it, −1 straight into it, 0 across. Out to left and right blow along the foul lines (±45°). 15 mph straight out adds 45 ft to a fly to center; straight in takes 45 ft off. The trajectory adds the param to the ball's distance before the fence check (E2b.2), clamped to ±60 ft.

Calm, a dome (always calm) and grounders get nothing. Events the carry changed are tagged `wind_active`, and with debug modifiers the `ball_in_play` lists it. Over 5,000 games in an open park, 15 mph out to center takes HR/PA from 3.5% to 7.7%, and in from center to 1.3%. Across a generated league, where each park has its own winds, the wind adds about 0.2 points of HR/PA: a tailwind helps more than a headwind hurts.