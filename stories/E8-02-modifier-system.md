# E8.2 — Modifier system & effective attributes

| Field | Value |
|---|---|
| **Epic** | E8 — Hooks & Modifiers |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E8.1, E1.1, E2.3, E2.4, E2.10 |
| **Blocks** | E9.1, E9.2, E9.3, E9.4, E9.6, E10.3, E10.4, E13.4 |
| **Plan refs** | §5.1, §5.4, §6.3, §6.5, §8.2, §8.3 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** `Eff` adds the daily form offset (E24.3). Modifiers on Consistency, Leadership, Stamina and Durability are rejected. Condition state gains `Pressure` and `RunnerOnFirst/Second/Third` (E24.1, E24.4).

## User story

As an ability or flavor-event author, I want to apply temporary, stackable, auto-expiring modifiers to player attributes so that effects like "+12 Contact this PA", "everyone's Hands −8 this half-inning" or "the wind carries this fly ball 30 ft farther" change the simulation without me touching the engine's probability code.

## Context

**Revised 2026-11-11 (implemented):** differences from the text below.
- **Package:** `internal/engine/mods`, a leaf of the engine (types, validation, stacking, expiry, the effective-value math, conditions). `hooks.Modifier` is now an alias of `mods.Modifier`, the move ADR 0012 allowed for. Targets are `mods.Player(id)`, `mods.Side(state.Home)` and `mods.All()`; `Target.Attr` is a string (an attribute key or a param key).
- **`PlayerSource.Eff` returns `float64`** (unrounded) and `Param(key)` is new. Both resolvers already converted to float, so games without modifiers are unchanged. The roster looks each player's team and slot up once. The guard that no roll bypasses `Eff` is the existing `pitch.TestEveryReadGoesThroughEff`.
- **Clamp:** to each attribute's own range from the registry (1..100, and −15..15 for the platoon splits), not 1..100 for all.
- **Boundaries:**
  - `ThisPitch` ends after the pitch and its play are resolved, before `PlateAppearanceEnd`.
  - `ThisPA` ends just before the `PlateAppearanceEnd` hooks, and `ThisInning` just before the `InningEnd` hooks. So "added in the phase where it would end, lasts until the next boundary" falls out of the order.
  - `NEvents(n)` counts events emitted after the modifier was added.
  - `RemoveModifier` removes only the calling hook's modifiers.
- **Conditions:**
  - Compiled against `mods.CondEnv{state, actor}` (fields in `docs/abilities.md`), which E9.1 extends.
  - The time builtins (`now`, `date`, `duration`, `timezone`) are disabled for determinism.
  - A condition that fails at run time doesn't apply. It's reported once per modifier as a hook diagnostic (`ModifierID` set, and `Phase` the last phase dispatched). The runner logs it.
  - Uses `github.com/expr-lang/expr` v1.17.8 (needs Go 1.18; `go.mod` stays at 1.23).
- **Debug mode:** a per-game rule, `RuleSet.DebugModifiers`, rather than a `sim.yaml` flag, so it isn't part of the engine version. The list goes on the **envelope** (`debug.modifiers`, omitted when empty) rather than inside each payload: one place, the same for every event type. It isn't stored, and it doesn't change the game (tested).
- **Params** (`config/sim.yaml`, `params:`, starting with `bip.carry_ft`) are part of the engine version. It changed (`500af99fb39c` → `990c8001d96a`). The five golden games were checked identical apart from that string, then updated with the version pins, the generated docs and the web fixture. `TestEveryConstantIsInTheVersion` now walks maps too.
- **"Contact 1 for everyone gives K% > 50%" doesn't hold in this model.** Over 200 games, K% rises from 22.9% to 32.9%: the contact roll averages Contact with the pitcher's stuff on a moderate slope. The test asserts a clear rise (at least 5 points), which is what shows every roll reads modifiers.
- **Performance** (Apple M1; `BenchmarkGameTenModifiers` uses neutral modifiers, multiply by 1, so the games are identical and only the overhead differs):
  - with no hooks, 667 µs a game (690 before);
  - with an idle hook, +3%;
  - with ten active modifiers on every player, **+7%** (713 µs), within the 10% budget.
  - The first version was 52% slower. Getting there took:
    - not copying events on the hook path (`events.Emitter.Last`);
    - an array cache by player slot and attribute;
    - invalidating the cache on state changes only while a conditional modifier exists;
    - building the applied list only when tracking.
- **Docs:** `docs/abilities.md` (modifier semantics; E9.1 adds the ability format), plus `docs/hooks.md`.

**Revised 2026-11-11:** modifiers now come from three sources: abilities (`ability:<id>`), the wind (`wind`, E10.3) and flavor events (`flavor:<eventId>`, E10.4). Flavor-event modifiers always target `All`. `RemoveModifier` is limited to modifiers **the calling hook added**, so the single `flavor` hook can clear the active flavor event's modifiers. Abilities are boons only for now ([ability-catalog.md](../ability-catalog.md)), but `Add` with a negative amount stays valid: hindrances and abilities that penalize an opponent (Grudge Holder) use it.

Hooks never change state directly (E8.1). For stat effects they call `hc.AddModifier(engine.Modifier)`. The engine keeps a list of active modifiers in `GameState.Modifiers []ActiveModifier` (§5.4) and computes **effective attributes** whenever a roll needs an attribute. **Every roll reads effective attributes, never raw ones** (§8.3).

### Modifier struct (§8.3)

```go
type Modifier struct {
    ID        string
    Target    Target        // {Who: PlayerID | TeamSide | All, Attr: "Contact"}
    Op        Op            // Add, Multiply, Set (clamped 1..100)
    Amount    float64
    Duration  Duration      // ThisPitch, ThisPA, ThisInning, ThisGame, UntilRemoved, NEvents(n)
    Condition string        // optional expr evaluated each time it would apply
    Source    string        // "ability:clutch_gene", "wind", "flavor:brownout"
    Stacking  StackRule     // Stack, Replace, Max
}
```

### Effective attribute computation (§8.3)

`base attribute → apply active modifiers in order: all Add, then all Multiply, then Set → clamp to 1..100`.

```
v = base + Σ add.Amount
v = v × Π mul.Amount
if any Set applies: v = last-applied Set.Amount   (see ordering below)
effective = clamp(v, 1, 100)
```

There is no fatigue layer (README assumption 4): the base value is the player's attribute, and modifiers are the only thing that changes it during a game.

Attributes are integers 1–100 (§5.1, 50 = average). Effective values are `float64` and are not rounded. The probability toolkit (§6.3, E2.10) accepts floats.

### Simulation parameters (proposal; the plan is silent)

Some §8.5 effects don't target a player attribute: the wind changes fly-ball **carry**. (There are no heat effects, decided 2026-11-06.) Proposal: the same modifier machinery also targets a small registry of named **sim parameters**. Each has its own neutral value and clamp range instead of 1..100.

| Param key | Neutral | Clamp | Read by |
|---|---|---|---|
| `bip.carry_ft` | 0 | −60..+60 ft | trajectory distance (E2b.2); MVP proxy in E2.4 (see E10.3) |

`Target.Attr` is either an attribute name from the E1.1 registry or a param key. Unknown names are rejected at `AddModifier` time.

## Scope

- [x] Types `Modifier`, `Target{Who, Attr}`, `Who` (`PlayerID`, `TeamSide` Away/Home, `All`), `Op`, `Duration` (including `NEvents(n)`), `StackRule`, `ActiveModifier{Modifier, AddedSeq, AddedOrder, Remaining int}`.
- [x] `AddModifier` capability (wired into the E8.1 Context): validate `Attr` (registry or param), `Op`, finite `Amount`, `Multiply` amount > 0, and a `Condition` that compiles. The engine assigns `AddedSeq` (event seq when added) and a monotonic `AddedOrder`.
- [x] Proposed capability `RemoveModifier(id string)`, needed for `UntilRemoved` and for the flavor `clear` action (the plan lists the duration but no removal capability). It only removes modifiers the calling hook added.
- [x] Stacking, keyed by `(ID, Target)`:
  - `Stack`: every instance applies.
  - `Replace`: a new instance replaces the existing one.
  - `Max`: keep the instance with the largest `|Amount − neutral|` (neutral is 0 for Add, 1 for Multiply). Ties go to the newer instance.
- [x] Effective-value function used by **all** engine rolls: `eff := mods.Attr(playerID, "Contact")` and `mods.Param("bip.carry_ft")`. Refactor E2.3 and E2.4 call sites so no raw attribute is read in a roll path. Add a lint or test guard for this.
- [x] Target resolution: a `TeamSide` modifier applies to every player on that side (the 9 in the lineup, pitcher included; there is no bench). `All` applies to all 18 players (flavor events). Pitcher-only attributes apply only where they are read.
- [x] Set ordering: if several `Set` modifiers apply, the one with the highest `AddedOrder` wins.
- [x] Duration expiry hooks into the state machine:
  - `ThisPitch`: removed after the pitch and its consequences resolve, after `PlayResolved` or `PitchResolved` for non-contact pitches. A modifier added during `BallInPlay`, `ContactMade` or `FieldingAttempt` covers the rest of that play.
  - `ThisPA`: removed at `PlateAppearanceEnd`.
  - `ThisInning`: removed at the end of the current **half-inning** (`InningEnd` for that half). This is a proposal; the plan doesn't say half or full.
  - `ThisGame`: never expires during the game.
  - `UntilRemoved`: expires only through `RemoveModifier`.
  - `NEvents(n)`: decremented once for each event emitted after the one during which it was added, custom events included. Removed when it reaches 0.
  - A modifier added in the same phase in which its duration would expire survives until the *next* boundary. For example, `ThisPA` added at `PlateAppearanceEnd` covers the next PA.
- [x] `Condition` (expr, via `github.com/expr-lang/expr`) is evaluated each time the modifier would apply, against `{state, actor}`, where `actor` is the player being evaluated. Compiled programs are cached by string. A runtime eval error means the modifier does not apply and a diagnostic is recorded.
- [x] Debug mode (`Setup.Rules.Debug` or a `sim.yaml` flag): roll-bearing event payloads get `debug.modifiers: [{id, source, attr, op, amount}]` for every modifier that affected that event. This is off by default.
- [x] Unit tests for every op, stacking rule and duration.

## Out of scope

- Ability YAML that produces modifiers: E9.1.
- Wind modifiers: E10.3. Flavor-event modifiers: E10.4.
- Blocking or ignoring other modifiers (catalog code abilities such as Firewall and Windreader): a later extension if those abilities are picked.
- `ability_active:<id>` analytics tags derived from applied modifiers: E9.4.

## Technical notes

- **Packages / files:** `internal/engine/mods` (types, effective computation, expiry) or `internal/hooks/modifiers.go` per §16. Keep the computation in an engine-side leaf package so roll code doesn't import `hooks`. Expiry is driven from `internal/engine/state`.
- **Interfaces / types:**
  ```go
  type Op int        // OpAdd, OpMultiply, OpSet
  type StackRule int // Stack, Replace, Max
  type Duration struct { Kind DurationKind; N int } // N for NEvents
  func NEvents(n int) Duration
  type Table interface {
      Attr(p domain.PlayerID, attr domain.AttrID) float64
      Param(key string) float64
  }
  ```
- **Config:** `config/sim.yaml` → `params:` with neutral/clamp per param key, plus `debug.modifiers_in_payload: false`.
- **Gotchas:**
  - Cost: effective attributes are computed per roll. Cache per `(player, attr)` and invalidate whenever the modifier list or the active players change. Benchmark target: ≤ 10% slowdown of a full game with 10 active modifiers.
  - Expiry order must be deterministic: iterate the slice in `AddedOrder`, never a map.
  - Clamp only once, at the end. Intermediate values can go outside 1..100. For example, `base 95 + 20 = 115`, `× 0.8 = 92` → effective 92, not 80.

## Acceptance criteria

- [x] With base Contact 50, `Add +12` → 62. `Add +12` with `Multiply 1.5` → 93. Adding `Set 30` → 30. `Add +80` → 100 (clamped). `Multiply 0.01` → 1 (clamped).
- [x] Two `Stack` modifiers with the same ID both apply. Two `Replace` modifiers with the same ID: only the newer applies. `Max` (+5 then +12, or +12 then +5) → +12 applies.
- [x] Each duration expires exactly at its boundary in a scripted game:
  - `ThisPitch`: gone on the next pitch.
  - `ThisPA`: gone for the next batter.
  - `ThisInning`: gone at the next half-inning.
  - `ThisGame`: present at `GameEnd`.
  - `UntilRemoved`: present until `RemoveModifier`.
  - `NEvents(3)`: affects exactly the 3 following events.
- [x] A modifier whose `Condition` is false does not affect the roll. A modifier with an invalid `Condition` is rejected at `AddModifier`.
- [x] Unknown attribute or param names are rejected, and nothing else in the game changes.
- [x] Every roll path reads through the effective table. A test hook that sets Contact to 1 for every batter (`Set`, `All`, `ThisGame`) produces a K% far above baseline (> 50%) over 200 games. *K% 22.9% → 32.9% (this model can't reach 50% through Contact alone); asserted as a clear rise, see the Revised note.*
- [x] `bip.carry_ft` is a no-op until read by E2b.2 or E10.3.
- [x] Determinism: same seed and same modifiers ⇒ identical stream. A game with no modifiers is byte-identical to the pre-change golden files. *Apart from the engine version string (new `params`).*
- [x] Debug mode payloads list the applied modifiers. Non-debug payloads contain no `debug` key.

## Test plan

- Table-driven unit tests for computation, stacking and the expiry state machine (`go test ./internal/engine/mods`).
- An engine integration test with a scripted hook that adds one modifier of each duration and asserts presence per event.
- A statistical smoke test (200–500 seeded games, run under `-short=false`) for the "every roll reads effective attributes" guarantee.
- A benchmark comparing 0 and 10 modifiers.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). Also document the modifier semantics in `docs/abilities.md`.
