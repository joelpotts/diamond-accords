# The simulation engine

`internal/engine` simulates a baseball game pitch by pitch. Given two teams and a seed, it produces a stream of structured events: every pitch, swing, batted ball, runner move and run, each carrying the full game state after it. Everything else in the system (storage, live streaming, narration, stats, the UI) consumes that stream.

This document explains how the engine is put together and how each part works. It's meant for anyone changing the engine or building on it.

- [Principles](#principles)
- [Package map](#package-map)
- [Running a game](#running-a-game)
- [The game loop](#the-game-loop)
- [State and the rules](#state-and-the-rules)
- [The pitch model](#the-pitch-model)
- [The ball-in-play model](#the-ball-in-play-model)
- [Probabilities](#probabilities)
- [Randomness](#randomness)
- [Constants and the engine version](#constants-and-the-engine-version)
- [Events](#events)
- [Calibration](#calibration)
- [Testing and guarantees](#testing-and-guarantees)
- [Extending the engine](#extending-the-engine)
- [Current limitations](#current-limitations)

## Principles

Four rules shape everything in the engine:

1. **Pure.** The engine does no I/O, reads no clock and uses no global randomness. It doesn't log, touch the database or know about HTTP. Callers hand it everything it needs (teams, constants, models) and take events back. This is enforced by lint (`.golangci.yml`, rule `engine-purity`) and by `TestEngineIsPure`.
2. **Deterministic.** The same setup (teams, seed, rules, constants) always produces the same events, byte for byte. That's what makes replays, crash recovery by fast-forward, golden tests and reproducible bug reports possible.
3. **Event-sourced.** The game *is* its event log (plan decision D3). Each event carries the state after it, so a client joining mid-game needs no history, and state can always be rebuilt by folding the events.
4. **Rules apart from models.** The rules of baseball (counts, force plays, the third-out rule, walk-offs) live in one package. The *models* that decide what happens on a pitch or a batted ball live behind two small interfaces and can be replaced without touching the rules.

The game is meant to be goofy and unpredictable rather than realistic in its management. Each team is nine players with a fixed batting order. One pitcher pitches every inning and also bats (there is no DH), and there is no manager AI, no substitutions and no fatigue.

## Package map

| Package | Role |
|---|---|
| `internal/engine` | The game: `Setup`, `New`, `Next`, `State`, the beat loop, constants and versioning. |
| `internal/engine/state` | The game state and the rules that change it. Pure functions, table-tested. |
| `internal/engine/pitch` | The pitch model (E2.3): selection, location, swing, contact, foul, HBP, framing. |
| `internal/engine/bip` | The ball-in-play model (E2.4): batted-ball type and quality, zone, outcome table, fielding, errors, runner advancement. |
| `internal/engine/events` | The event envelope, payloads, catalog, importance rules and emitter: the contract with everything downstream. |
| `internal/engine/rng` | Named, independently seeded random streams. |
| `internal/engine/prob` | The probability toolkit: logistic adjustments, Log5, samplers, weighted choice. |
| `internal/engine/enginetest` | Test support: random setups, the invariant checker, a stub and a scripted resolver, stats. |

Outside the engine:

| Package | Role |
|---|---|
| `internal/config/simcfg` | Loads and validates `config/sim.yaml` into `engine.Constants`. |
| `internal/domain`, `internal/domain/gen` | Players, teams, attributes, and the random generators. |
| `internal/narration` | Turns events into play-by-play text. |
| `cmd/simcli` | Runs games from the command line ([README](../../cmd/simcli/README.md)). |

Dependencies point one way: the engine imports `domain`. The runner, store, API and narration import the engine, never the reverse.

## Running a game

```go
constants, err := simcfg.Load("config/sim.yaml")         // outside the engine: it reads a file
away, _ := engine.NewTeamSnapshot(awayTeam, awayPlayers) // deep copies, validated
home, _ := engine.NewTeamSnapshot(homeTeam, homePlayers)

g, err := engine.New(engine.Setup{
    GameID:    "2026-S1-G0457",
    Seed:      42,
    Away:      away,
    Home:      home,
    Rules:     engine.DefaultRules(),         // 9 innings, no automatic runner
    Version:   engine.Version(constants),     // recorded with the game
    Constants: constants,
    Pitch:     pitch.NewResolver(constants.Pitch),
    BIP:       bip.NewTableResolver(constants.BIP),
})

for {
    evs, err := g.Next()
    if errors.Is(err, engine.ErrGameOver) {
        break
    }
    if err != nil {
        return err // a model produced an impossible play: always a bug
    }
    for _, ev := range evs {
        // store, stream, narrate, count stats...
    }
}
```

- `New` validates everything: a non-empty game ID, two valid teams (nine players, every position once, a pitcher at P), positive innings, both models, valid constants, and `Version` matching `Constants`. If the version doesn't match, the error wraps `ErrVersionMismatch`. That stops a replay from silently running with different constants than the original game.
- `Next` advances one *beat* and returns its events: always at least one, never an empty batch. After `game_end` it returns `ErrGameOver` on every call.
- `State()` returns a deep copy of the current `state.GameState`.
- **Team snapshots** are copies taken at game start (D10), so roster or rating changes after the game starts never affect it or its replay.
- **Supplying the models:** the engine can't construct them itself (that would be an import cycle), so the caller passes them in. Tests can pass `enginetest.Stub{}` or a scripted resolver instead.
- **One goroutine per game:** a `Game` is not safe for concurrent use. Run many games in parallel, each on its own goroutine; they share nothing.

## The game loop

A game advances one beat per `Next` call. A beat is one game-flow step or one pitch with all its consequences:

```mermaid
flowchart TD
  GS[game start<br/>game_start, lineups_announced] --> HS
  HS[half start<br/>inning_start] --> PA
  PA[plate appearance start<br/>plate_appearance_start] --> P
  P[one pitch<br/>pitch + outcome + runner moves + runs] -->|PA continues| P
  P -->|PA over, fewer than 3 outs| PA
  P -->|third out| HE
  P -->|walk-off| GE
  HE[half end<br/>inning_end] -->|game continues| HS
  HE -->|game over| GE
  GE[game end<br/>game_end]
```

A pitch beat runs like this:

1. Build a `PitchView` (count, outs, bases, batter, pitcher, catcher, batting side, players) and ask the pitch model to resolve it.
2. Apply the result to the count (`state.ApplyPitch`) and emit `pitch`.
3. If the plate appearance ended:
   - **Strikeout:** record the out, emit `strikeout`.
   - **Walk or hit by pitch:** emit `walk`/`hit_by_pitch`, then force runners along (`state.ForcedMoves`).
   - **In play:** ask the ball-in-play model for an outcome, then emit `ball_in_play`, `fielded`/`error` where they apply, the outcome (`hit`, `home_run`, `out`, `sacrifice`), and a `runner_advance` per move with a `run_scored` after each run.
4. Close the plate appearance: the next batter is up, and the count resets.

Every event is emitted **after** the state change it describes, so its snapshot is the state after it.

### Hook points

`Game.dispatch(phase)` runs the hooks in `Setup.Hooks` at each point of the plan's hook pipeline (§8.1): `GameStart`, `InningStart`, `PlateAppearanceStart`, `BeforePitch`, `PitchResolved`, `ContactMade`, `BallInPlay`, `FieldingAttempt`, `PlayResolved`, `RunScored`, `PlateAppearanceEnd`, `InningEnd` and `GameEnd`, plus `OnEvent` after each emitted event (E8.1). Hooks see a copy of the state and ask for changes. Flags work now; modifiers and custom events come with E8.2 and E8.3. Hook failures are collected in `Game.Diagnostics()`. See [docs/hooks.md](../../docs/hooks.md). A hook that implements `hooks.Overrider` can change a pending outcome through `Context.Override` (E8.4): `override.go` holds the allow-list and the windows. Without hooks, dispatch costs nothing.

## State and the rules

`state.GameState` is the whole game at one moment:

| Field | Meaning |
|---|---|
| `Inning`, `Half`, `Outs`, `Balls`, `Strikes`, `PitchOfPA` | Where we are. |
| `Bases [3]RunnerRef` | Runners on first, second and third, each with the pitcher charged if he scores. A value array: copies never share memory. |
| `Score`, `Hits`, `Errors`, `LineScore` | Per team (index 0 away, 1 home). |
| `HalfRuns`, `HalfHits`, `HalfErrors` | The current half-inning, for `inning_end`. |
| `Lineups`, `BatterIdx` | Fixed batting orders and who's due up. |
| `Defense [2]Alignment` | Position → player, per team; fixed for the game. |
| `Pitcher [2]PitcherState` | Each team's one pitcher: pitch count, batters faced, outs, runs. Display and stats only; there is no fatigue. |
| `Over`, `WalkOff`, `Seq` | Game over, how, and the next event number. |

All rules are pure functions in `internal/engine/state`, with table tests.

### The count

`ApplyPitch` updates balls and strikes. Ball four and strike three end the plate appearance, and the count stays at 4 balls or 3 strikes until the next one starts, so the `walk`/`strikeout` snapshot shows the deciding count. A foul with two strikes changes nothing. A walk or HBP puts the batter on first, and **only forced runners** advance (`ForcedMoves`).

### Plays

A play is an ordered list of runner moves. Each move takes the batter (`From: 0`) or a runner (`From: 1..3`) to a base (`To: 1..3`) or home (`4`), possibly out. Applying a play happens in two steps:

1. **`PlanPlay` validates and works out the outcome without changing anything.** It rejects impossible plays: a runner who isn't there, a runner moving twice, two runners on one base, more than three outs. Then it applies, in this order:
   1. **Moves after the third out don't happen.**
   2. **Third-out rule.** If the third out is the batter before reaching first, or a force out, no run on the play counts. The inning is over, so only the outs are applied, and everyone else stays where they were.
   3. **Walk-off.** In the bottom of the last regulation inning or later, the play stops the moment the home team leads, so only the runs needed to win count. On a home run, everyone scores.

   The order matters. With two outs in a tied bottom of the 9th, a runner crossing home on a groundout to first must *not* win the game.
2. **The engine applies the plan move by move** (`ApplyMove`, then `ScoreRun`), emitting events in between, so each `runner_advance` and `run_scored` carries the right snapshot.

An invalid plan is an error before anything is emitted. The state is unchanged, and `Next` returns the error. Models are expected never to produce one.

### Innings and the end of the game

After the third out, `EndHalf` writes the half's runs into the line score, clears the bases and reports runners left on base. The game ends:

- after the top of the last regulation inning or later, if the home team leads (the bottom half isn't played);
- after any later bottom half that leaves a team ahead;
- immediately on a walk-off.

Ties continue into extra innings. `RuleSet.ExtraInningRunner` (off by default) puts the batter who was due up last on second at the start of each extra half-inning, charged to no pitcher, so his run is unearned. `RuleSet.MaxInnings` is a safety cap for broken models (`ErrInningCap`); real games never reach it.

### One pitcher, no DH, no substitutions

Each team's pitcher (its player at position P) pitches the whole game and bats in his lineup slot like everyone else. The lineup never changes. Switch hitters bat from the side opposite the pitcher's throwing hand (`state.BattingSide`).

## The pitch model

`internal/engine/pitch` (E2.3) decides each pitch in five steps. Every probability is a small pure function in `probs.go`, and the resolver feeds them **effective** attributes through `PlayerSource.Eff` (today the base rating; modifiers apply there with E8.2).

1. **Selection.** A weighted choice over the pitcher's repertoire: each pitch's `Usage`, times `selection.aheadBreaking` for breaking pitches when the pitcher is ahead in the count, or `selection.behindFastball` for fastballs when behind.
2. **Location.** First, is the pitch in the zone?

   ```
   P(zone) = LogisticAdjust(zoneRate.base, zoneRate.kControl, Control − 50)
             shifted in log-odds by perBall × balls + perStrike × strikes
   ```

   Pitchers come in when behind and work the edges when ahead. The location is then drawn to match, in zone units (|x|, |z| ≤ 1 is the strike zone). Misses fall outside by a half-normal distance (`location.outOfZoneSD`): inside (toward the batter, `location.insideShare`), outside, high or low. Locations are reported in feet. The `intent` label (`zone`, `edge`, `chase`) describes where the pitch ended up.
3. **Velocity.** The pitcher's Velocity rating maps linearly onto the `velocity.min`..`max` band, plus the pitch's `VeloOff` (negative for off-speed) and a little noise.
4. **Swing?** Two logistic curves, one for strikes and one for balls:

   ```
   P(swing) = LogisticAdjust(base, kEye, Eye − (Movement + Grade)/2)
   ```

   A good eye swings more at strikes (`swingInZone.kEye` > 0) and chases less (`swingOutZone.kEye` < 0). Batters protect the plate with two strikes, take on 3-0, and aggressive hitters (`Traits.Aggressiveness`) swing more.
5. **The result.**
   - **A take:** a strike if in the zone. Otherwise, an inside ball can hit the batter (`hbp`, fewer with better Control), and a borderline ball can be framed into a strike (`framing`, by the catcher's Framing). Everything else is a ball.
   - **A swing:**

     ```
     P(contact) = LogisticAdjust(base, kContact, Contact − (Movement + Velocity + Grade)/3 + platoon)
     ```

     The platoon term adds the batter's split against the pitcher's hand (`VsLHP`/`VsRHP`), minus a penalty for same-side matchups (a bonus for opposite sides). No contact is a swinging strike. Contact goes foul with `foulShare` (higher with two strikes, more so for batters with high `AvoidK`); otherwise the ball is in play.

   - **Contact quality:** fair contact gets a quality score from 0 to 1 for the ball-in-play model:

     ```
     0.5 + noise + kDiff × (Contact − (Movement + Grade)/2)/50
         − locationPenalty × (distance from the middle of the zone − 0.8)
     ```

**Rattled (E24.2).** Each pitcher has a hidden rattle level `R` (engine state in `Game.rattle`, never in events, snapshots or hook contexts; no randomness, so a replay rebuilds it). It starts at 0 and moves after every engine event (`Game.emit` → `observeRattle`) for the pitcher of the fielding team, clamped to `[0, max]`:

| Event | Change to `R` (`pitch.rattle`) |
|---|---|
| `hit` (single, double, triple) | `+hit` (1.0) |
| `home_run` | `+homeRun` (2.5); its runs add `+run` each through `run_scored` |
| `walk`, `hit_by_pitch` | `+walk` (1.0) |
| `error` (always the fielding team's) | `+error` (0.5) |
| `run_scored` (earned or not) | `+run` (1.0) |
| each out recorded (the `OutsRecorded` counter, so a double play is two) | `−outRelief` (0.75) |
| the end of a half-inning they pitched | `R × inningCarry` (0.5) |

Wild pitches, passed balls and steals don't move `R` themselves (a run scoring on one does). On each pitch the load is `L = min(R + risp × [runner on 2nd or 3rd], max)` and the pitcher's effective Control and Movement both move by

```
shield = clamp((100 − Composure) / 50, 0, 2)    // effective Composure: 50 -> 1, 80 -> 0.4, 100 -> 0
shift  = calmBonus − k × L × shield             // k 1.5, calmBonus 2.3
```

added after `Eff`, unclamped and unrounded (`PitchView.PitcherShift`, set only on the view handed to the pitch model, so a Composure modifier is active on pitches, not on pickoffs or steals). More Composure never lowers the shift; more load never raises it; Composure 100 always gets `calmBonus`. `calmBonus` is measured so the average pitcher's mean shift is about 0 (`TestRattleNeutralOnAverage`, `docs/calibration.md`). This replaced the old runners-in-scoring-position Composure rule (`composureK`).

At the start of each plate appearance, before the `PlateAppearanceStart` hooks, the engine compares the felt load `F = L × shield` with two thresholds: `F ≥ rattledAt` (4.0) emits `pitcher_rattled` and marks the pitcher; a marked pitcher with `F ≤ settledAt` (2.0) emits `pitcher_settled`. The events carry only `pitcherId`, alternate per pitcher, and come right before the `plate_appearance_start` (only that PA's hook events between). The check reads Composure with `Roster.Peek`, so it never tags an event as ability-active. Abilities can't read `R` (no `actor.IsRattled` yet).

**Daily form (E24.3).** Each lineup player gets one form offset per game, drawn in `engine.New` before any roll (`form.go`): `f = round(clamp(z × sd, ±clampSDs × sd))` with `z ~ N(0, 1)` and `sd = form.maxSD × (1 − Consistency/100)` (`maxSD` 5, `clampSDs` 2: Consistency 50 gives sd 2.5 and offsets within ±5; 90 gives 0.5; 100 none). Consistency comes from the setup (gear bonuses included, E20.1), read once: the only direct attribute read in the engine; modifiers on it are rejected. The offset is added to the player's base value of the 22 engine-read attributes on the 1-100 scale (`formAttrs`: Contact, Power, Eye, AvoidK, Gap, Bunting, Clutch, Speed, BaseRunning, Stealing, Range, Reaction, Hands, ArmStrength, ArmAccuracy, Framing, Blocking, Velocity, Movement, Control, Composure, Holding), clamped to the range, before modifiers (`rosterEntry.base`, used by `Roster.Eff` and `Peek`). Not to the platoon splits (−15..15), Consistency, or Leadership, Stamina and Durability (ability-only). The draws come from the `form` stream, one normal per player, away slots 1-9 then home 1-9, always 18 (even at sd 0), so no other stream moves and one player's Consistency changes only their own offset; `form.maxSD: 0` plays exactly the previous engine. Hidden and derived: never in events, snapshots, the API or the export, and never stored (a replay draws the same offsets). Developers see it with `Game.Form()` and `simcli game --form`.

**Pressure (E24.1).** A plate appearance is a pressure PA when it starts in the 7th inning or later with the score within one run (extra innings included), or with two outs and a runner on second or third. It's decided once, in `paStart` before the `PlateAppearanceStart` hooks (`GameState.Pressure`, `GameState.IsPressure`; conditions read `state.Pressure`), and holds for the whole PA even if a steal or a wild pitch changes the state; it's false between PAs. In a pressure PA the batter's effective Contact, Power and Eye move by `(effective Clutch − 50) × pressure.clutchK` (0.30: Clutch 100 gives +15), added after `Eff`, unclamped and unrounded like the Rattled shift. The engine computes it per pitch (`PitchView.ClutchShift`, copied to `PlayView`), so a `ThisPitch` Clutch modifier counts; resolvers read those three attributes through `view.BatterEff`. Clutch is symmetric around 50, so the all-average league is unchanged; no event carries a pressure flag (narration derives `late_close`, `risp` and `two_outs` from the state).

## The running game (E2b.5, E2b.6)

`internal/engine/chaos` (an `engine.ChaosResolver` on the setup; nil in tests with stub models) rolls the chaos around each pitch. Nobody decides any of it: there's no manager (README assumption 4). Attempts read only the players' attributes and which bases are taken, never the score, inning, count, outs or batter; a runner may steal third with a ten-run lead in the ninth.

1. **Before the pitch** (after the `BeforePitch` hooks, so their modifiers count), always four `chaos` draws: the lead eligible runner's steal (next base open; home only with `chaos.steal.allowHome`), the next runner's, a throw over to the runner nearest first (if nobody goes), and the batter squaring around (unless a runner goes). Chances: `chaos.steal` (Stealing, Speed against the catcher's ArmStrength and the pitcher's Holding), `chaos.pickoff` (the runner's lead, the pitcher's Holding), `chaos.bunt` (Bunting, a little Speed).
2. **A pickoff** happens before the pitch and isn't one: out by Holding against BaseRunning (`running` stream), a wild throw by chance (`fielding`). A pickoff for the third out ends the half-inning; the batter leads off next time with a fresh count.
3. **A steal**: the batter takes the pitch. After it, the race: the runner's jump (Stealing, against Holding) and run (Speed) against the delivery (Holding), the catcher's pop (ArmStrength, Hands) and the tag, with a little luck (`running`). A wild throw (ArmAccuracy, `fielding`) gives him another base. After strike three it's a strike-'em-out-throw-'em-out chance; on ball four or a hit batsman there's no steal.
4. **A wild pitch or passed ball**: a pitch not swung at with runners on gets away by the pitch kind, how far out of the zone it was and the catcher's Blocking (`chaos.wpPb`, one `fielding` draw). In the dirt or well wide it's a wild pitch, else a passed ball (runs unearned). Everyone moves up one.
5. **A bunt** (E2b.6): squared around, the batter still takes a ball out of the zone `pullBack` of the time (by Eye); otherwise the pitch resolver bunts at it with the contact stream's draws: a miss, a foul (with two strikes, strike three), a pop-up or a fair bunt, by Bunting against the pitch. A bunt in play is a slow ball (`chaos.bunt.ev`, `la`, `popLa`, `sprayMax`) through the same races, with the fielders a step late (`fieldDelayS`) and the batter a step early (`headStartS`). A bunt out that moves a runner up is a `sacrifice{kind: bunt}`; a popped-up bunt caught on the infield can double off a runner who broke.

## The ball-in-play model

`internal/engine/bip` turns fair contact into a play. The ball off the bat is generated as a physical triple (exit velocity, launch angle, spray; E2b.1), flown or rolled (E2b.2), checked against the park's fence, and placed in a zone. Then `bip.model` decides the outcome:
- **`physics`** (the default since E2b.2): a ball over the fence is a home run; anything else goes to the fielder race (E2b.3, below).
- **`table`**: the E2.4 outcome table decides everything (E2b.1); the flight only sets the zone and distance.

The runner race (E2b.4, below) decides every runner in physics mode; the E2.4 advancement rules remain for table mode.

1. **The batted ball** (`battedball.go`, `bip.battedBall`; plan §6.4). Three draws from the `battedball` stream, always, each an inverse-CDF truncated normal (`prob.TruncNormalInv`), so no value or constant shifts later rolls:
   - **Exit velocity**, mph, in `[ev.min, ev.max]`: `ev.base + ev.powerK × (Power − 50)/50 + ev.contactK × (contact quality − 0.5) − ev.pitchK × (pitch grade − 50)/50`. The contact quality (above) carries Contact, the pitcher's stuff and the location.
   - **Launch angle**, degrees, in `[la.min, la.max]`: mean `la.base + la.tendencyK × ((1 − GroundBallPct) − 0.5)`, plus `la.pitchKind` (sinkers lower) and `la.highK` per foot above the zone's middle. The spread `la.sd` widens for weak contact (`la.weakWiden`) and narrows for gap hitters (`la.gapK`).
   - **Spray**, degrees in `[−45, 45]`: mean `side × spray.pullK × PullPct − side × spray.lateK × (1 − contact quality)`, side −1 for a right-handed batter (pulls to left field) and +1 for a left (switch hitters bat opposite the pitcher).
2. **Classification** (`Classify`): the hit type by launch angle (`hitType`: ground ball < 10°, line drive < 25°, fly ball ≤ 50°, pop-up above), and the quality by exit velocity and launch angle, checked in order (`quality`): barrel (98+ mph in a launch window that widens with speed), solid (95+ mph, 8–40°), flare (75–95 mph, 10–30°), under (above 30°), topped (below 10°), else weak. `DirectionOf` gives pull, center (within 15°) or opposite field.
3. **Flight** (`internal/engine/trajectory`, `flight.go`; plan §6.4 steps 3–5). Line drives, fly balls and pop-ups are looked up in a table of distance, hang time, apex and height along the way, over exit velocity (30–125 mph) × launch angle (−30..85°), interpolated bilinearly. The table is generated by a drag-and-lift projectile model (`go generate ./internal/engine/trajectory`) and committed, so games are identical on every CPU, and its hash is part of the engine version. The distance is then `× (1 + trajectory.parkK × (HRFactor − 1)) + bip.carry_ft` (the park, and the wind from E10.3). Grounders get a `GroundPath` instead: they leave the first bounce at `trajectory.groundSpeedK` × their horizontal speed and slow by `groundDecelFtS2` (for E2b.3).
4. **Fence.** The park's `FenceProfile` gives the wall's distance and height at the spray angle (interpolated between its points; an empty profile is the standard 330/375/400 ft park). A home run lands past the fence and is higher than the wall when it gets there; a ball that reaches the fence lower than that plays off the wall.
5. **Zone** (`Zone`, plan §9.2):
   - **Ground balls:** an infield zone by spray, routine or "through the hole". The chance of a hole is `zones.groundHoleShare` at the mean exit velocity, more for harder-hit balls (`zones.holeEVK`, log-odds per 10 mph). Slow rollers (`zones.infieldInEV`, `infieldInFt`) stay on the grass: `infield_in`.
   - **Air balls** landing short of `zones.infieldAirFt` stay on the infield: a liner is at an infielder, a fly or pop-up is `infield_in`. The rest land in an outfield band (`zones.outfield`: lines, left and right field, the gaps, center). Within `zones.warningTrackFt` of the fence (or off it) the zone is `warning_track`; a home run more than `zones.upperDeckFt` past it is in the `upper_deck`.

   The stream then draws the hole roll and the outcome roll: five draws per ball in play. The flight is a lookup, with no draws.
6. **The fielder race** (physics mode; `fielding.go`, `groundball.go`, `bip.fielding`; plan §6.4 steps 6–7). Fielders start every play at `fielding.positions` (nobody moves them). Each gets anywhere in `reaction` seconds (by Reaction), then accelerates (`accelFtS2`: infielders' first step is quicker) to a top speed by Range and Speed (`infield`, `outfield`). Effective attributes, so abilities count (Human Vacuum boosts its owner at `ContactMade`).
   - **In the air:** each fielder's margin is the hang time minus his time to the landing point. An infielder may also take a liner where it passes him under `reachFt`. With two or more comfortable (`comfortMargin`), the call-off order decides (CF, the corners, SS, 2B, 3B, 1B, P, C); otherwise the most time to spare. The catch chance falls with the margin (`catch`: routine, at zero, diving) and rises with Hands. A routine ball dropped is an error; a running or diving miss falls in. Off the wall it's never caught: it comes back after `caromS`.
   - **On the ground:** the ball's path is sampled every 0.05 s (in the air to its first bounce, then rolling and slowing, `trajectory.ground*`). The first infielder who can be at a point by then fields it; one who'd be up to `diveWindow` late may dive (a diving stop, `catch.diveStop`). Past `infieldDepthFt` it's through, and an outfielder runs it down. Fielded cleanly (else a fielding error by Hands, `errors`), it's thrown to first: `transfer` (by Hands) plus the throw (by ArmStrength) against the batter's time to first (`homeToFirst`, by Speed). The batter beating it is an infield single; a throw that would have got him may go wild (ArmAccuracy, longer throws more).
   - **Hits:** whoever gets to the ball first picks it up (`pickupS`); a ball nobody reached in time has rolled on toward the wall (`rollFtS`). The batter takes each extra base he reaches (`baseS` per base, `extraBaseMarginS` to spare) before the throw there would.
   - **The infield fly** (E2b.7, `Rules.InfieldFly`, `bip.infieldFly`): with fewer than two outs and runners on first and second, a fly or pop-up (not a liner, not a bunt) taken by an infielder (or within `infieldFlyFt`) with `comfortMargin` to spare is an out, caught or not; dropped, nobody is forced and nobody moves. `IsInfieldFly` is pure. In table mode the same rule covers pop-ups to the infield.
   - **Draws:** three from the fielding stream, always: the catch (or diving stop), the fielding error and the throwing error. The events are `ball_in_play` (the fielder), `diving_play` on a dive, `catch` or `fielded` (with `diving` and `margin`), `error`, then the outcome.
7. **Outcome (table mode).** The `bip.outcomes` table gives P(single, double, triple, home run) for each hit type × quality. The rest is an out. Then three adjustments:
   - non-home-run hits are multiplied by the zone class (`zones`: holes and gaps up, routine down) and the park's `HitFactor`;
   - in table mode, home runs are multiplied by the park's `HRFactor` (in physics mode the park's carry is already in the flight, and the row's hits are scaled by 1/(1 − hr): the chances given it stayed in the park);
   - the fielder's Range (plus Hands on grounders) shifts outs against hits (`fielding`).

   In table mode home runs come only from solid or barreled line drives and fly balls. A home run's `distance` is its flight's (at least a few feet past the fence in table mode). A fly out's depth for a sacrifice fly is its distance (`advance.sacFly.mediumFt`, `deepFt`).
8. **Errors (table mode).** A would-be out becomes an error with `errors.base`, adjusted by the fielder's Hands (fielding errors) or ArmAccuracy (throwing errors on grounders). The batter reaches, every runner moves up one base, and those runs are unearned.
9. **The runner race** (physics mode; `runners.go`, `bip.running`; plan §6.4 steps 8–9). Every runner decides for himself, lead runner first: nobody coaches the bases, so the decision reads only the race, the outs and the base he's going to, never the score or the inning.
   - **Timing:** base to base `running.baseS`, by Speed (`speedK`), and the turns by BaseRunning (`turnK`). On a hit a runner has a lead (`jumpS`); on a grounder he reads it off the bat first (`groundJumpS`), except with two outs; on a fly with fewer than two outs he's only part way when it lands.
   - **Throws:** the fielder's transfer (infield, or an outfielder's crow hop) and throw by ArmStrength; longer than `relayFt` through the cutoff man (`relayS`).
   - **The read:** a runner goes when he reads the throw arriving `goSecond`/`goThird`/`goHome` (by outs) after him. His read is wrong by up to `readSD` (less for good baserunners), and he reads only `armRead` of the real arm, so strong arms catch runners who test them.
   - **Hits:** runners must take what the batter forces and can't pass the runner ahead. The fielder throws at the lead runner going for an extra base, a tag play; an outfielder who gets him has an assist.
   - **Grounders:** forced runners run, the others go if they read it. The fielder takes the lead runner when his throw beats him by `leadRunnerMargin` (a force, or a tag), and on a force the pivot (`pivotS`, by Hands) relays to first for the double play. Otherwise the sure out at first, or nobody if the batter beats it.
   - **Caught balls:** with fewer than two outs, runners tag up (`tagUpS`) and race the throw (a run from third on a fly is a sacrifice fly). A liner an infielder catches may double a runner off (`returnS`).
   - **Third outs:** moves are listed in the order they happen. When a tag out is the third out, only the runs that crossed before it count (a timing play); a force out or the batter out before first cancels them all (the rules core).
   - The events: `throw` for each throw with a runner at stake (`receiverId`, `out`, `assist`, `relay`, `margin`), then the outcome and the runner moves.
10. **Runner advancement in table mode** (`advance.go`, moves listed lead runner first):

   | Result | What happens |
   |---|---|
   | Single | From third: scores. From second: scores with `singleScoreFrom2nd` (higher in gaps and for fast runners), else third. From first: reaches third with `singleFirstToThird` when it's free, else second. |
   | Double | From second and third: score. From first: scores with `doubleScoreFrom1st`, else third. |
   | Triple / home run | Everyone scores. |
   | Ground out, runner on first, fewer than 2 outs | A double play (`doublePlay`, by the fielder's Hands and ArmStrength against the batter's Speed). Otherwise a force at second with the batter safe (`forceAtSecond`), or the out at first with forced runners moving up. |
   | Ground out, otherwise | The batter is out at first. With fewer than 2 outs, a runner on third may score (`groundScoreFrom3rd`) and one on second may take third. |
   | Fly out | The catch. With fewer than 2 outs, a runner on third tags and scores by depth (`sacFly`), which is a sacrifice fly. A runner on second may tag to third on a deep fly. |
   | Line out | The catch; now and then the lead runner is doubled off (`lineDoubledOff`). |
   | Pop-up | The catch; nobody moves. |

   Runner speed `(Speed + BaseRunning)/2 − 50` shifts every chance through `advance.kSpeed`.

## Probabilities

All models build on `internal/engine/prob`.

**`LogisticAdjust(base, k, diff)`** is the workhorse:

```
p = sigmoid(logit(base) + k × diff / 50)
```

- `diff` is a rating difference on the 1–100 scale. Each use documents its sign; usually it's offense minus defense.
- A 50-point gap moves the log-odds by `k`.
- With `diff = 0` (average players) the result is **exactly** `base`.

That last property is what makes tuning tractable: league averages are set through the `base` values, and the `k` values set how much ratings matter, independently.

The rest of the toolkit:

- **`Log5`:** combines matchup rates.
- **`Bernoulli`:** always draws exactly one number.
- **`Normal`, `TruncNormal`:** samplers; `TruncNormal` uses up to 32 rejection tries, then clamps.
- **`WeightedIndex` / `WeightedChoice`:** one draw, a linear scan, zero weights never chosen.

## Randomness

All randomness comes from `rng.RNG`, one per game, seeded with the game seed. It hands out **named streams**, each a `math/rand/v2` PCG generator with its own seed:

```
seed1 = SplitMix64(root ^ FNV1a64(name))
seed2 = SplitMix64(seed1 ^ 0x9E3779B97F4A7C15)
```

| Stream | Used for |
|---|---|
| `pitch` | Pitch selection, location, velocity. |
| `swing` | The swing decision, HBP, framing. |
| `contact` | Contact, foul, contact quality. |
| `battedball` | Hit type, direction, spray, launch angle, exit velocity, outcome. |
| `fielding` | Errors. |
| `running` | Runner advancement, double plays, sac flies. |
| `chaos` | Random steals, pickoffs, bunts (E2b.5/E2b.6). |
| `narration` | Narration choices (outside the engine, E4.3). |
| `hook:<id>` | One per hook (E8.1). |

Streams are independent: drawing more from one never shifts another. Each model also draws a **fixed number of values per step**, whatever happens:

| Model | Draws per step |
|---|---|
| Pitch | 8 pitch, 3 swing and 3 contact draws per pitch |
| Ball in play | 7 batted-ball, 3 fielding and 4 running draws per ball in play |

Together these mean a change to one model (say, the swing curve) doesn't reshuffle the others' rolls. A test checks exactly that.

`rng.Hash64(seed, labels...)` derives child seeds the same way, e.g. a game seed from a season seed and game ID (E11.3). The generators use the same building blocks. The derivation and stream names are frozen: changing them changes every game, so a golden test pins their output.

## Constants and the engine version

Every tunable number lives in `config/sim.yaml`, with comments explaining each one. `internal/config/simcfg` loads it into `engine.Constants`; the engine never reads the file itself. The loader is strict: an unknown key, a missing key or an out-of-range value fails with its full path, e.g. `bip.outcomes[17]: fly_ball/barrel: probability -0.003 outside [0, 1]`.

The **engine version** identifies exactly which engine played a game:

```
engine.Version(c) = CodeVersion + "+" + first 12 hex digits of sha256(JSON of the constants)
                  = "0.2.0+2b8d6a3774eb"
```

- **It covers values, not formatting.** The hash is over the parsed values, so comments, spacing and key order don't affect it, but any value does. A test changes every constant in turn (found by reflection) to prove it.
- **Bump `CodeVersion`** (`version.go`) whenever a code change alters what games produce for the same seed and constants.
- **It's stored with every game**, and `engine.New` refuses a setup whose version doesn't match its constants.

## Events

Every event is an `events.Event` envelope:

| Field | Meaning |
|---|---|
| `gameId`, `seq` | `seq` starts at 1 and has no gaps; it's also the SSE `id`. |
| `type`, `category` | E.g. `pitch` / `pitch`, `home_run` / `outcome`. |
| `importance` | 0 (routine pitch) to 3 (home run, game end); drives pacing and highlighting. |
| `simTime` | Inning, half, pitch of the plate appearance. |
| `payload` | Typed per event type. |
| `state` | The game state **after** the event. |
| `source` | `engine`, `hook:<id>` or `ability:<id>`. |
| `narration`, `displayMs` | Filled in later by the narrator and runner; the engine leaves them empty. |

The full catalog, with every payload field, is generated into [docs/events.md](../../docs/events.md). The TypeScript types (`web/src/types/events.ts`) are generated from the same Go code: run `make generate` after changing `internal/engine/events`. Tests fail if either is stale.

A few behaviors worth knowing when you consume events:

- **The batter's own out is a `runner_advance`** (from 0, out). The `out` event comes first, so its snapshot still shows the outs from *before* the play; the `runner_advance` that follows carries the new count. (A `strikeout`'s snapshot already includes its out.)
- **Every base change is a `runner_advance`,** and every run a `run_scored` right after the move that scored it. Summing `run_scored` events per team always equals the score.
- **A walk-off ends without an `inning_end`;** `game_end` follows directly.
- **Importance:** each type's default comes from the catalog. It's raised to 2 for doubles, triples, double plays and anything that changes who leads, and to 3 for walk-offs.

## Calibration

With an average league (every player 50, neutral parks), 2,000 games currently produce:

| Metric | Engine | Target |
|---|---|---|
| K% / BB% | 22.4 / 8.7 | 22 / 8.5 |
| Pitches per PA / per game | 3.71 / 289 | 3.9 / 290–300 |
| BA / OBP / SLG | .245 / .318 / .412 | .245 / .315 / .405 |
| BABIP / HR per PA | .291 / 3.24% | .290 / 3.0% |
| Runs per team per game | 4.42 | 4.4–4.7 |
| Errors per game / GIDP rate | 0.56 / 9.2% | 0.55 / 8–14% |

Ratings matter too:

- **Contact:** a lineup of 90-Contact batters hits about .357 and one of 30-Contact batters about .200.
- **Power:** 90-Power hitters homer about 3.4× as often as 30-Power hitters.
- **Control:** walks are 3.3% against a 90-Control pitcher and 12% against a 30-Control one.

`TestCalibrationSmoke` and `TestRatingSpread` (`sim_test.go`) check these against the story tolerances. To tune, change `config/sim.yaml` and rerun them, or use `simcli games --mode average`. The full calibration harness is E13.1.

## Testing and guarantees

| Guarantee | How it's checked |
|---|---|
| **Purity** | golangci-lint `engine-purity` (depguard and forbidigo) and `TestEngineIsPure`. |
| **Determinism** | `TestDeterminism`: 100 seeds, each played twice, plus once from a setup restored from JSON; same bytes. `TestDeterminismIgnoresGOMAXPROCS`. |
| **No silent changes** | `TestGolden`: five stored games in `testdata/golden/`. Update intentionally with `-update` (see [docs/testing.md](../../docs/testing.md)). |
| **The rules hold** | `TestInvariants`: 10,000 random games with `enginetest.Checker` on every event. |
| **The rules are right** | Table tests in `state` and scripted scenarios in `game_test.go` (walk-offs, extra innings, double plays, ...). |
| **The models behave** | Monotonicity, "average equals base", separate streams, scenario and consistency tests in `pitch` and `bip`, plus the calibration tests. |

**`enginetest.Checker`** is the most important of these. It keeps its own copy of the game state, folded straight from the event payloads without using any code from `state`, and compares it with every event's snapshot. It also checks:

- outs, the count and seq numbering;
- batting order and the one pitcher;
- line scores, and that the game ends legally.

Because it's independent, a bug in the rules shows up as a disagreement. Its first run found one: an inning-ending double play with the bases loaded could drop a runner.

Useful test helpers:

- **`enginetest.RandomSetup(seed, constants, opts...)`:** a random but reproducible game.
- **`enginetest.Stub{}`:** random but always-valid outcomes.
- **`enginetest.Scripted`:** fixed outcomes for scenarios, with a `Fallback` to finish the game.
- **`Game.Edit` (tests only):** jumps straight to a situation.

## Extending the engine

**Add a tunable constant.**
1. Add the field (with `yaml` and `json` tags) to the right struct in `constants.go`.
2. Validate it in `Constants.Validate`, using its key path.
3. Add it, with a comment, to `config/sim.yaml`.

The loader then requires the key, the version picks it up automatically, and the golden files change (regenerate them).

**Change a model's behavior.**
1. Change the code.
2. Run the calibration tests.
3. Bump `CodeVersion`.
4. Regenerate the goldens and review the diff.

If the model draws random numbers, keep the number of draws per step fixed.

**Add an event type.**
1. Add the `Type` constant, the payload struct (every field with a `doc` tag) and a `Catalog` entry with an example in `internal/engine/events`.
2. Run `make generate`.
3. Add a `fallback.<type>` line to `content/narration/fallback.yaml`. A test fails until it exists.

**Replace a model.** Implement `engine.PitchResolver` or `engine.BIPResolver` and pass it in the `Setup`. The engine validates every play a model returns, so a wrong model fails loudly rather than corrupting a game. Read ratings only through `PlayerSource.Eff`, and draw only from named streams.

**Hooks and abilities (E8, E9).** Hooks are in place (E8.1, `internal/hooks`); modifiers go through `PlayerSource.Eff` (E8.2). Custom events use the reserved `custom` type and a hook source.

## Current limitations

- **Models and narration:** the ball-in-play model is the lookup-table MVP; physics, fielder races and throws come with E2b. Narration is the basic M1 narrator (E4.2/E4.4); the full narrator with tags and variety is E4.3.
- **Missing features:** steals, pickoffs, wild pitches and bunts (E2b.5, E2b.6), the infield fly rule (E2b.7), the wind and flavor events (E10), modifiers, custom events and abilities (E8.2–E8.4, E9). Their event types are reserved in the catalog.
- **No fielder's-choice result:** a force out at second is an `out` (kind `force`) with the batter safe at first.
- **By design:** there are no manager decisions, substitutions, intentional walks, DH or fatigue, and no rain: every game is played to a finish.
