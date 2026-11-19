# Walkthrough: from `engine.New` to the first pitch

This guide follows one real game through the code: `simcli game --seed 42`, from the moment the game is set up to the first pitch. Every number below comes from that game, and you can reproduce all of it.

Read it with the code open. Each section names the file and lines to look at. For the big picture (rules, models, guarantees), see [internal/engine/README.md](../../internal/engine/README.md); this guide is about the *flow*.

**The path we'll follow:**

```
cmd/simcli            build a Setup (teams, seed, constants, models)
  └─ engine.New       validate, build the Game and its initial state
       └─ g.Next()    beat 1: game_start, lineups_announced
       └─ g.Next()    beat 2: inning_start
       └─ g.Next()    beat 3: plate_appearance_start
       └─ g.Next()    beat 4: the first pitch → pitch (a ball)
```

To watch it yourself:

```sh
go run ./cmd/simcli game --seed 42 --format ndjson | head -5   # the first five events
go run ./cmd/simcli game --seed 42 --narrate=false | head -12  # the same, as plain text
```

---

## Step 0: before the engine, building a `Setup`

The engine doesn't load anything itself (it's pure: no files, no clock). Whoever runs a game builds an `engine.Setup` and hands it over. For simcli that happens in [cmd/simcli/game.go](../../cmd/simcli/game.go) (`cmdGame`) and [cmd/simcli/league.go](../../cmd/simcli/league.go):

1. **Constants.** `simcfg.Load("config/sim.yaml")` parses and validates the tunable numbers into an `engine.Constants`. `engine.Version(constants)` turns them into the version string `0.2.0+7c283f285aec`.
2. **Teams.** `gen.GenerateLeague` creates two random teams from `--league-seed 1`: the **Panama City Badgers** (away) and the **Prague Mariachis** (home).
3. **Snapshots.** `engine.NewTeamSnapshot(team, players)` deep-copies each team and its nine players and validates them ([setup.go:50](../../internal/engine/setup.go#L50)). A snapshot is a frozen copy, so nothing that happens to the "real" team later can affect this game.
4. **Models.** `pitch.NewResolver(c.Pitch)` and `bip.NewTableResolver(c.BIP)`: the pitch model and the ball-in-play model.

The result (`env.setup` in league.go):

```go
engine.Setup{
    GameID: "sim-42", Seed: 42,
    Away: badgers, Home: mariachis,
    Rules: engine.DefaultRules(),          // 9 innings, no extra-inning runner
    Version: "0.2.0+7c283f285aec", Constants: c,
    Pitch: pitch.NewResolver(c.Pitch),
    BIP:   bip.NewTableResolver(c.BIP),
}
```

The two lineups that matter for the first pitch:

| Slot | Badgers (away, batting first) | Mariachis (home, in the field) |
|---|---|---|
| 1 | **Fujimoto** (RF, bats R) | Park (2B) |
| … | … | … |
| 5 | McAllister (3B) | **Alvarado** (P, throws L) |
| 7 |  | **Lara** (C) |

> **Go note: `Pitch` and `BIP` are interfaces.** `engine.PitchResolver` is an interface with one method, `ResolvePitch`, defined in [resolver.go](../../internal/engine/resolver.go). `*pitch.Resolver` never says "I implement this". It just has a method with the right signature, and that's enough (Go interfaces are satisfied implicitly). That's why the engine can call the pitch model without importing the `pitch` package, and why tests can pass `enginetest.Stub{}` instead.

---

## Step 1: `engine.New` builds the game

[internal/engine/game.go:58](../../internal/engine/game.go#L58)

```go
func New(setup Setup) (*Game, error) {
    if err := setup.validate(); err != nil {
        return nil, fmt.Errorf("engine: %w", err)
    }
    g := &Game{
        setup: setup,
        rng:   rng.New(setup.Seed),
        teams: [2]TeamSnapshot{setup.Away, setup.Home},
        park:  setup.Park,
    }
    ...
```

It does five things.

**1. Validates the setup** ([setup.go:79](../../internal/engine/setup.go#L79)). It checks for:

- a game ID;
- two valid teams (nine players, every position once, a pitcher at P) that aren't the same team;
- at least one inning;
- both models;
- valid constants, and a version that matches them.

All the problems are collected and returned together (`errors.Join`), not just the first. If the version doesn't match the constants, the error wraps `ErrVersionMismatch`, which stops a replay from running with different numbers than the original game.

**2. Creates the random number generator.** `rng.New(42)` ([rng.go:42](../../internal/engine/rng/rng.go#L42)) stores the seed and an empty map of streams. No random numbers exist yet: streams are created the first time something asks for one (Step 6).

**3. Picks the park.** `setup.Park` is empty, so the home park is used: *Prague Stadium*.

**4. Builds the initial state.**

```go
players := make(map[domain.PlayerID]domain.Player, 2*domain.LineupSize)
g.s = state.GameState{Innings: setup.Rules.Innings, Inning: 1, Half: state.Top, Seq: 1}
for side, ts := range g.teams {
    for id, p := range ts.Players {
        players[id] = p                                      // one map of all 18 players
    }
    for i, slot := range ts.Lineup() {
        g.s.Lineups[side][i] = slot.PlayerID                  // batting order
        g.s.Defense[side][slot.Position] = slot.PlayerID      // position → player
    }
    g.s.Pitcher[side].ID = ts.Pitcher()                       // the player at P
    g.catcher[side] = g.s.Defense[side][domain.PosC]
}
g.roster = &Roster{players: players}
```

- `side` is 0 for the away team and 1 for the home team. Every two-team array in the state uses that convention (`state.Away = 0`, `state.Home = 1`).
- `Defense[side]` is an array indexed by position: `Defense[1][domain.PosP]` is the Mariachis' pitcher, Alvarado.
- The players go into one map (`Roster`), so the models can look anyone up by ID.

> **Go note: ranging over a map.** `for id, p := range ts.Players` ranges over a map, and Go deliberately randomizes map iteration order. That's fine here, because the loop only *copies* players into another map; the order can't affect anything. If the code drew a random number or emitted an event inside a map loop, the game would stop being deterministic. That rule shows up all over the engine (see "Common sources of nondeterminism" in E2.9).

**5. Creates the event emitter.**

```go
g.em = events.NewEmitter(setup.GameID, g.snapshot, g.simTime)
```

> **Go note: method values.** `g.snapshot` (no parentheses) isn't a call. It's a *method value*: a function bound to this particular `g`. The emitter stores it and calls it every time an event is emitted, so it always reads the game's *current* state without knowing anything about `Game`. It's like passing `self.snapshot` as a callback in Python.

After `New`, nothing has happened yet:

| Field | Value |
|---|---|
| `g.next` | `beatGameStart` (the zero value of the `beat` type) |
| `g.s` | inning 1, top, 0 outs, 0-0, empty bases, `BatterIdx [0 0]` |
| `g.rng` | seed 42, no streams yet |
| emitter | next seq = 1, empty buffer |

> **Go note: zero values and `iota`.** `beat` is declared as `type beat uint8` with constants `beatGameStart beat = iota`, `beatHalfStart`, … ([game.go:13](../../internal/engine/game.go#L13)). `iota` numbers them 0, 1, 2… and a new `Game` gets `next = 0 = beatGameStart` without anyone setting it. Go's zero values are designed to be useful starting states.

---

## Step 2: `Next` and the beat loop

The caller loops on `g.Next()` until it returns `engine.ErrGameOver`. [game.go:98](../../internal/engine/game.go#L98):

```go
func (g *Game) Next() ([]events.Event, error) {
    if g.next == beatDone {
        return nil, ErrGameOver
    }
    if err := g.step(); err != nil {
        g.em.Drain() // discard a half-emitted beat
        return nil, err
    }
    g.s.Seq = g.em.NextSeq()
    evs := g.em.Drain()
    ...
    return evs, nil
}
```

`step` ([game.go:114](../../internal/engine/game.go#L114)) is a small state machine: it switches on `g.next` and calls the matching method. Each of those does its work, emits events into the emitter's buffer, and sets `g.next` to whatever comes after it. `Next` then *drains* the buffer and returns that beat's events.

```
beatGameStart → beatHalfStart → beatPAStart → beatPitch ⟲ (until the PA ends)
                      ↑                ↑            │
                      │                └────────────┘ next batter
                      └── beatHalfEnd ←─────────────┘ third out
```

The engine itself never loops. The caller decides when to ask for the next beat. That's what lets the runner (E3.1) pause for a second between events while simcli calls `Next` as fast as it can.

---

## Step 3: beat 1, the game starts

`g.next == beatGameStart`, so `step` calls `gameStart` ([game.go:155](../../internal/engine/game.go#L155)):

```go
func (g *Game) gameStart() {
    g.dispatch(phaseGameStart)            // hook point: does nothing until E8.1
    g.emit(events.GameStart{...})         // seq 1
    g.emit(events.LineupsAnnounced{...})  // seq 2
    g.next = beatHalfStart
}
```

`dispatch` is an empty method today. It marks the places where hooks and abilities will run (E8.1), so that work only has to fill it in.

### What `emit` does

`g.emit(p)` calls `Emitter.Emit` ([emitter.go:45](../../internal/engine/events/emitter.go#L45)), the most important small function in the engine:

```go
info, ok := Lookup(p.EventType())          // catalog entry: type, category, importance
ev := Event{
    GameID: e.gameID, Seq: e.nextSeq,      // 1, then 2, 3, ... no gaps
    Type: info.Type, Category: info.Category,
    SimTime: e.simTime(),                  // calls g.simTime
    Payload: p,
    State:   e.snap(),                     // calls g.snapshot: the state *now*
    Source:  SourceEngine,
}
ev.Importance = Importance(ev, e.prev)
e.nextSeq++
e.prev = ev.State
e.buf = append(e.buf, ev)
```

Three things to notice:

- **The payload says how it's labeled.** It's an `events.Payload` interface. `GameStart`'s `EventType()` returns `"game_start"`, which the catalog maps to category `game` and importance 1.
- **The state is the state after the event.** `e.snap()` runs `g.snapshot()` at that moment ([game.go:137](../../internal/engine/game.go#L137)), which copies the relevant bits of `g.s` into an `events.StateSnapshot`. The rule everywhere in the engine is *change the state first, then emit*. That's why every event shows the game as it stands after it.
- **The snapshot can't change later.** It contains only values (no pointers or slices into `g.s`), so it's a true copy.

Beat 1 returns two events. Here's the first (trimmed):

```json
{"gameId":"sim-42","seq":1,"type":"game_start","category":"game","importance":1,
 "payload":{"awayTeamId":"t_1","homeTeamId":"t_2","parkName":"Prague Stadium","seed":"42","engineVersion":"0.2.0+7c283f285aec"},
 "state":{"inning":1,"half":"top","outs":0,"balls":0,"strikes":0,"bases":[null,null,null],
          "score":{"away":0,"home":0},"batterId":"p_9","pitcherId":"p_10","pitchCount":0}}
```

The state already names the leadoff batter (`p_9`, Fujimoto) and the pitcher facing him (`p_10`, Alvarado): `snapshot` computes them as "the batting team's next batter" and "the fielding team's pitcher".

---

## Step 4: beat 2, the top of the 1st

`halfStart` ([game.go:183](../../internal/engine/game.go#L183)) checks the safety cap on innings, emits `inning_start` (seq 3) and sets `next = beatPAStart`. The state was already "inning 1, top" from `New`, so there's nothing to change.

Later in the game the order is different. A half-inning *ends* in `halfEnd`, which calls `state.StartNextHalf` (switch halves, reset outs, maybe place the extra-inning runner), and only then does `halfStart` emit `inning_start` for the new half.

---

## Step 5: beat 3, Fujimoto steps in

`paStart` ([game.go:193](../../internal/engine/game.go#L193)):

```go
b := g.s.Batting()                                  // 0: the away team bats in the top
g.emit(events.PlateAppearanceStart{
    BatterID:   g.s.BatterID(),                     // Lineups[0][BatterIdx[0]] = Lineups[0][0] = p_9
    PitcherID:  g.s.PitcherID(),                    // Pitcher[Fielding()] = Pitcher[1] = p_10
    LineupSlot: g.s.BatterIdx[b] + 1,               // 1 (people count from 1)
})
g.next = beatPitch
```

The helpers live on `GameState` ([state/state.go](../../internal/engine/state/state.go)): `Batting()` is 0 in the top half and 1 in the bottom; `Fielding()` is the other one.

> **Go note: pointer receivers.** These helpers are declared `func (s *GameState) BatterID()`, with a *pointer* receiver, so calling them doesn't copy the whole `GameState` (two lineups, two alignments, and so on) every time. A side effect: you can't call them on a value that has no address, like the return value of `g.State()`. You have to put it in a variable first (`st := g.State(); st.Runners()`). We hit exactly that compile error while writing the tests.

---

## Step 6: beat 4, the first pitch

Now `step` calls `pitch()` ([game.go:244](../../internal/engine/game.go#L244)), which does three things:

1. ask the pitch model what happens;
2. apply the result to the game state and emit `pitch`;
3. if the plate appearance ended, handle the outcome.

### 6a. Build the view

```go
view := g.pitchView()
```

`pitchView` ([game.go:231](../../internal/engine/game.go#L231)) gives the model just what it needs:

- the count, outs and bases;
- batter `p_9`, pitcher `p_10`, catcher `p_11` (Lara);
- `BattingSide`;
- `Players`, the roster, typed as the `engine.PlayerSource` interface.

`BattingSide` comes from `state.BattingSide(bats, pitcherThrows)`. Fujimoto bats right, so it's simply `R`. (Only switch hitters depend on the pitcher's hand: they bat from the opposite side.)

### 6b. Hand it to the pitch model

```go
out := g.setup.Pitch.ResolvePitch(view, g.rng)
```

`g.rng` is a `*rng.RNG`, passed as the `engine.Streams` interface (`Stream(name string) *rand.Rand`). Implicit interfaces again: `rng` doesn't know `engine` exists.

We're now in [internal/engine/pitch/resolver.go:41](../../internal/engine/pitch/resolver.go#L41). Here are the inputs, from the generated players:

| Who | Ratings that matter |
|---|---|
| **Alvarado** (pitcher, throws L) | Control 35, Movement 41, Velocity 55. Repertoire: Sinker (grade 29), Slider (48), Curve (42), Splitter (60), Changeup (60) |
| **Fujimoto** (batter, bats R) | Eye 62, Contact 45, AvoidK 50, Aggressiveness 0.457 |
| **Lara** (catcher) | Framing 48 |

**Ratings go through `eff`.**

```go
eff := func(id domain.PlayerID, a domain.AttrID) float64 { return float64(v.Players.Eff(id, a)) }
```

This is a closure: a small function capturing `v`. Every rating the model reads goes through `Players.Eff`, never `player.Attrs` directly, because `Eff` is where temporary modifiers (abilities, wind) will apply later (E8.2).

**Runners in scoring position?** The bases are empty, so Composure doesn't come into it.

**The pitch stream** (8 draws per pitch):

```go
ps := streams.Stream(rng.Pitch)
```

This is the first time anything asks for the `"pitch"` stream, so `RNG.Stream` ([rng.go:52](../../internal/engine/rng/rng.go#L52)) creates it:

```
seed1 = SplitMix64(42 ^ FNV1a64("pitch"))
seed2 = SplitMix64(seed1 ^ 0x9E3779B97F4A7C15)
stream = rand.New(rand.NewPCG(seed1, seed2))
```

It stores the stream in its map, so every later pitch keeps drawing from the same sequence instead of starting over. Each named stream (`pitch`, `swing`, `contact`, …) has its own sequence, so drawing from one never shifts another.

**1. Pick a pitch.** `selectPitch` draws once (`prob.WeightedIndex`) over the repertoire's `Usage` weights: 0.21, 0.23, 0.23, 0.09, 0.24. At 0-0 the count multipliers don't apply (nobody is ahead). The draw lands on the **Curve** (grade 42, 10.8 mph slower than his fastball).

**2. Strike zone or not?**

```go
inZone := ps.Float64() < ZoneProb(c, control, v.Balls, v.Strikes)
```

`ZoneProb` ([probs.go:22](../../internal/engine/pitch/probs.go#L22)) uses `zoneRate: { base: 0.47, kControl: 0.6, perBall: 0.2, perStrike: -0.15 }`:

```
logit(0.47)                 = −0.120
+ kControl × (35 − 50)/50   = 0.6 × −0.30 = −0.180      (poor control: fewer strikes)
+ count shift at 0-0        = 0
sigmoid(−0.300)             = 0.4255
```

The draw is **0.5611**, which is not below 0.4255, so the pitch is **out of the zone**.

**3. Where?** `locate` ([resolver.go:139](../../internal/engine/pitch/resolver.go#L139)) always draws four uniform numbers and one normal number:

| Draw | Value | Used for |
|---|---|---|
| `a` | 0.3859 | ≥ `insideShare` 0.3, so not inside |
| `b` | 0.3156 | < 1/3, so it misses **outside** |
| `u1` | 0.9788 | position along that edge: `2 × u1 − 1` = 0.958 (high) |
| `u2` | 0.4277 | (only used for high or low misses) |
| `n` | −1.8995 | how far it misses: `1 + |n| × outOfZoneSD 0.35` = 1.665 zone units |

"Outside" for a right-handed batter means the first-base side, which is positive x. So the pitch crosses at (x, z) = (1.665, 0.958) in zone units, where ±1 is the edge of the zone. In feet, as the event reports it, that's x = 1.665 × 0.83 = **1.4 ft**, z = 2.5 + 0.958 = **3.5 ft**: well outside and up.

**4. How fast?** `Velocity` ([probs.go:92](../../internal/engine/pitch/probs.go#L92)), with `velocity: { min: 86, max: 101, sd: 0.8 }` and noise −1.5165:

```
86 + (101 − 86) × 55/100 = 94.25 mph    his fastball
+ veloOff                = −10.80       it's a curve
+ 0.8 × −1.5165          =  −1.21       pitch-to-pitch noise
                         = 82.24 mph
```

**The swing stream** (3 draws):

```go
swing := ss.Float64() < SwingProb(...)
hbpRoll, frameRoll := ss.Float64(), ss.Float64()
```

`SwingProb` ([probs.go:31](../../internal/engine/pitch/probs.go#L31)) uses the out-of-zone curve, `swingOutZone: { base: 0.28, kEye: -0.6 }`:

```
diff = Eye − (Movement + Grade)/2 = 62 − (41 + 42)/2 = 20.5   (a good eye vs mediocre stuff)
logit(0.28)                        = −0.945
+ kEye × 20.5/50 = −0.6 × 0.41     = −0.246   (a good eye chases less)
+ aggressiveness 2.0 × (0.457 − 0.5) = −0.086
sigmoid(−1.277)                    = 0.218
```

The draw is **0.8541**, so **no swing**: Fujimoto takes it.

**The contact stream** (3 draws, even though there was no swing):

```go
contactRoll, foulRoll, qualityNoise := cs.Float64(), cs.Float64(), cs.NormFloat64()
```

Why draw numbers we won't use? **Fixed draw counts.** Every pitch takes exactly 8 numbers from `pitch`, 3 from `swing` and 3 from `contact`, whatever happens. If a take skipped the contact draws, every later pitch's contact rolls would shift whenever the swing model changed. With fixed counts, tuning one step never reshuffles the others. A test (`TestSwingConstantsDontMovePitches`) checks exactly this.

**The take.** Back in `ResolvePitch`:

```go
if !swing {
    switch {
    case inZone:                                            // no
    case loc.inside && hbpRoll < HBPProb(c, control):       // not inside
    case loc.borderline(c) && frameRoll < FramingProb(...): // 0.665 outside the zone; borderline is 0.12, so no
    default:
        out.Result = events.ResultBall                      // ← here
    }
    return out
}
```

The model returns:

```go
engine.PitchOutcome{Kind: Curve, Intent: "chase", InZone: false, Velocity: 82.24,
                    Location: {X: 1.38, Z: 3.46}, Result: "ball", Contact: nil}
```

### 6c. Back in the engine: apply and emit

[game.go:252](../../internal/engine/game.go#L252):

```go
before := events.Count{Balls: g.s.Balls, Strikes: g.s.Strikes}    // 0-0
end, err := g.s.ApplyPitch(out.Result)                             // state/count.go
g.s.PitchOfPA++
g.s.Pitcher[g.s.Fielding()].PitchCount++                           // Alvarado: 1
g.emit(events.Pitch{..., Velocity: events.Round1(out.Velocity), ...})
```

`ApplyPitch` ([state/count.go:25](../../internal/engine/state/count.go#L25)) is where the rules of the count live:

```go
case events.ResultBall:
    s.Balls++
    if s.Balls == 4 {
        return PAWalk, nil
    }
...
return PAContinues, nil
```

That makes the count **1-0**, with the plate appearance still going. The model only *decided* "ball"; changing the count is the rules package's job. That split is the core design: models decide what happened, `state` applies the rules.

Then the event is emitted. As always, the state changed first, so the snapshot already shows 1-0 and a pitch count of 1:

```json
{"gameId":"sim-42","seq":5,"type":"pitch","category":"pitch","importance":0,
 "simTime":{"inning":1,"half":"top","pitchOfPA":1},
 "payload":{"batterId":"p_9","pitcherId":"p_10","pitchKind":"Curve","result":"ball","velocity":82.2,
            "inZone":false,"location":{"x":1.4,"z":3.5},
            "countBefore":{"balls":0,"strikes":0},"countAfter":{"balls":1,"strikes":0}},
 "state":{"inning":1,"half":"top","outs":0,"balls":1,"strikes":0,"bases":[null,null,null],
          "score":{"away":0,"home":0},"batterId":"p_9","pitcherId":"p_10","pitchCount":1}}
```

Measurements are rounded to 0.1 at the source (`events.Round1`) so the JSON stays short and stable. Importance is 0: a routine pitch.

### 6d. Did the plate appearance end?

```go
switch end {
case state.PAContinues:
    return nil            // ← the beat ends here; next stays beatPitch
...
```

Not this time. `g.next` is still `beatPitch`, so the next call to `Next` throws pitch two to the same batter at 1-0.

This beat's `Next` drains one event and returns `[pitch]`. In simcli that becomes "Ball. The curveball misses, 1-0." with narration, or `T1 1-0, 0 out: Curve 82.2 mph: ball` without.

---

## What would have happened otherwise

The same function handles every pitch. Different draws would have sent it down other branches:

| If… | Result | Then in `pitch()` |
|---|---|---|
| the draw was below P(zone) and he took it | `called_strike` | count 0-1, continue |
| he swung and missed (`contactRoll ≥ P(contact)`) | `swinging_strike` | count 0-1, continue |
| he made contact and it went foul | `foul` | count 0-1 (stays put at 2 strikes) |
| he made fair contact | `in_play`, with a `ContactInfo` quality score | `ApplyPitch` returns `PAInPlay` → `ballInPlay` asks the ball-in-play model for the result, validates it with `state.PlanPlay`, then emits `ball_in_play`, the outcome, and a `runner_advance`/`run_scored` per move |
| it was the 4th ball or the 3rd strike | `ball` / strike | `PAWalk` → force the runners along; `PAStrikeout` → record the out |
| any of those last three | the plate appearance is over | `endPA()` moves to the next batter and sets `next` to `beatPAStart`, or to `beatHalfEnd` after the third out, or to `beatGameEnd` on a walk-off |

---

## Recap

1. **The engine is handed everything.** simcli builds a `Setup` (frozen team snapshots, seed, constants, models), and `New` validates it before anything happens.
2. **`New` only prepares.** It sets the initial state, the lineups and positions, the roster map, a lazy RNG and an emitter wired to `g.snapshot` with a method value.
3. **`Next` advances one beat.** A small state machine (`g.next`) picks the step. Each step changes the state, emits events, and sets the next step. `Next` drains and returns the events.
4. **Emit after the change.** Every event carries a copy of the state as it stands after it.
5. **Models decide, `state` applies.** The pitch model turned ratings and random draws into "ball"; `ApplyPitch` turned "ball" into a 1-0 count.
6. **Randomness is named and fixed.** Each kind of decision has its own stream, created on first use and seeded from the game seed, and each pitch takes a fixed number of draws from each. That's why seed 42 produces this exact curveball every time.

**Go ideas used along the way:**
- **Implicit interfaces:** `PitchResolver`, `Streams`, `PlayerSource`, `Payload`.
- **Method values** used as callbacks (`g.snapshot`).
- **Closures** (`eff`).
- **`iota` enums and useful zero values** (`beat`).
- **Pointer receivers** to avoid copying large structs.
- **Map iteration order is random,** so it must never feed a random draw or an event.

## Try it yourself

- **Step through it in a debugger.** In VS Code (with the Go extension), add a launch configuration that runs simcli on this exact game, put a breakpoint at the start of `ResolvePitch` ([resolver.go:41](../../internal/engine/pitch/resolver.go#L41)), and press F5. The first time it stops is this pitch; inspect `control`, `inZone`, `loc` and `swing`.

  ```json
  {
    "name": "simcli seed 42",
    "type": "go",
    "request": "launch",
    "mode": "debug",
    "program": "${workspaceFolder}/cmd/simcli",
    "cwd": "${workspaceFolder}",
    "args": ["game", "--seed", "42", "--narrate=false"]
  }
  ```

  (`cwd` matters: simcli finds `config/` and `content/` relative to the repo root.)
- **Watch the rest of the at-bat.** `go run ./cmd/simcli game --seed 42 --narrate=false | head -12`. Fujimoto ends up singling on a topped grounder.
- **Change the seed.** `--seed 43` gives a completely different first pitch. Seed 42 always gives this one.
- **Small exercise.** In `ZoneProb`, what P(zone) would a 90-Control pitcher have at 3-0? Work it out from the constants (`logit(0.47) + 0.6 × 40/50 + 0.2 × 3`), then check it with a one-line test in `internal/engine/pitch/pitch_test.go`.
