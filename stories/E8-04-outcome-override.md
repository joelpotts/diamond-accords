# E8.4 — Outcome override capability (guarded)

| Field | Value |
|---|---|
| **Epic** | E8 — Hooks & Modifiers |
| **Milestone** | M3 |
| **Points** | 3 |
| **Depends on** | E8.1, E2.3, E2.4 |
| **Blocks** | — |
| **Plan refs** | §5.4, §5.5, §6.2, §6.4, §7.1, §8.1, §8.2 |
| **Area** | engine |
| **Status** | Done |

## User story

As a code-ability author, I want a narrow, validated way to change a pending outcome (for example, turn a borderline ball into a called strike, or a would-be hit into a spectacular catch) so that special abilities can create memorable moments without being able to break the rules of baseball.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Types live in `hooks`, not `engine`.** `engine` imports `hooks`, so `hooks.OutcomeOverride{Kind, To, Reason, NarrationKey}`, `hooks.OverrideKind` (`OverridePitchCall`, `OverrideContactResult`, `OverrideBipResult`) and `hooks.Overrider` are in `internal/hooks`. The rules table (`overrideRules`) and the windows are in `internal/engine/override.go`. `OutcomeOverride` gained `Kind`; the request must match the phase's kind.
- **`hc.Pending`.** `Context.Pending` (`Kind`, `Result`) tells a hook which outcome is up for override (`ball`, `in_play`, `single`, `home_run`, ...), since `hc.Event` alone doesn't carry the BIP result. It is `nil` outside a window.
- **Windows.** A window opens only when a hook at that phase is an `Overrider` and the switch is on, so games without one are untouched. The pitch call window runs `PitchResolved` *before* the pitch is applied and told (`hc.Event` is the pending `pitch`, `hc.State` is before it); the contact window runs `ContactMade` before the `pitch` event, which waits. So with such a hook, a custom event emitted there comes before the `pitch` event. The BIP window is the `FieldingAttempt` dispatch (after `ball_in_play`, before the catch/hit/out events). A home run opens `FieldingAttempt` too, but only for an overrider, with the outfielder by spray (LF < -15°, RF > 15°, else CF) as `Actors.Fielder`.
- **Config** keys are camelCase like the rest of `sim.yaml`, all under `hooks:`: `overridesEnabled`, `maxOverridesPerHookPerGame` (3) and `robberyMaxOverFenceFt` (5), not a separate `override:` section. "Over the fence" is the flight's landing distance minus the fence distance (`PlayOutcome.OverFenceFt`).
- **Rebuilding a play** is `engine.OutcomeReplacer` (`ReplaceOutcome`), implemented by `bip.TableResolver` in `internal/engine/bip/replace.go`; a BIP resolver without it can't be overridden. Choices: hit → out on a fly ball, line drive or pop-up is a dive-and-catch with runners holding; on a grounder it is a throw-out at first with forced runners moving up (no double play). Out → single/double uses the table's advancement rules with the running stream's four rolls; triple clears the bases with no draws. Rolls for an override that is dropped are never drawn.
- **Trace.** `overriddenBy` and `overriddenFrom` (plus tag `overridden`) are on the `pitch` event of a changed pitch call or contact, and on the `strikeout`, `walk`, `hit`, `out` or `sacrifice` it leads to. `Reason` and `NarrationKey` aren't in the payload; they are in `Game.Overrides()` (a log for tests and analysis). Narration doesn't read `NarrationKey` yet.
- **Atomic.** `Dispatcher.Run` gives the override back (`Call.Discard`) when the call errors or panics, so a later hook may override and the per-hook count is refunded.
- **Not done:** `foul` → `in_play` and the HBP rules in the table are covered by "not on the allow-list" (HBP isn't a pitch call here). The `engine.OutcomeOverride` name in the Scope is `hooks.OutcomeOverride`.
- The new keys change the constants hash, so the engine version and the golden files, the web fixture and `docs/events.md` were regenerated (only the version string differs in the goldens).

The last capability on `hooks.Context` (§8.2) is:

```go
Override func(engine.OutcomeOverride) bool   // limited, validated outcome changes
```

The plan's rule (§8.2) is that hooks cannot mutate state directly, and the engine validates every request: "cannot set outs to 4". Modifiers (E8.2) shift *probabilities*. Overrides replace a *rolled result*, which makes them much more powerful and easier to abuse. This story keeps them **guarded**:

1. **Opt-in.** Only hooks that declare the capability can use it. Everyone else gets `false`.
2. **Phase-bound.** An override is accepted only while the outcome is pending, before the engine applies it.
3. **Allow-listed transitions.** Only the changes in the table below are possible.
4. **One per outcome.** The first accepted override (in dispatch order, E8.1) wins. Later calls for the same pending outcome return `false`.
5. **Rules recomputed by the engine.** The hook names the new outcome. The engine computes the consequences (count, outs, forces, runner advancement, scoring) with its normal rules code, so invariants (§17) always hold.

### Allowed transitions (proposal; the plan doesn't list them)

| Kind | Phase | From → To | Notes |
|---|---|---|---|
| `PitchCall` | `PitchResolved` (taken pitch only) | `ball` ↔ `called_strike` | Framing-style calls. Not allowed for HBP or when it would turn ball 4 into an HBP. |
| `ContactResult` | `ContactMade` | `foul` → `in_play` is **not** allowed. `in_play` → `foul` is allowed (ball hooks foul). | Changes the event type. The engine re-runs the count logic. |
| `BipResult` | `FieldingAttempt` / before `PlayResolved` | `single`/`double`/`triple` → `out` (catch or robbery) | Needs a fielder in the `Actors`. The engine picks the out type from the hit type (fly or liner → catch; grounder → throw-out at 1B). |
| `BipResult` | same | `out` → `single` (seeing-eye or bloop) | Runners advance with the standard single-advancement rules. |
| `BipResult` | same | `double` → `triple`, `triple` → `double` | Extra-base adjustments. |
| `BipResult` | same | `home_run` → `out` (wall-climbing robbery) | Only if the trajectory was within `override.robbery_max_over_fence_ft` (proposal: 5 ft) of the fence (E2b.2). Otherwise rejected. |

Not allowed: changing the score, outs, inning or count directly; overriding `home_run` into a hit; creating runs; any override in `GameStart`, `InningStart` or `InningEnd`.

### Event trace

The resulting outcome event carries `overriddenBy: "<source>"` (e.g. `ability:human_vacuum`) and `overriddenFrom: "<original result>"` in its payload, plus tag `overridden`. That keeps analysis honest (§7.1 `source` philosophy).

## Scope

- [x] Type `engine.OutcomeOverride{Kind OverrideKind; To string; Reason string; NarrationKey string}`.
- [x] Optional interface `hooks.Overrider { CanOverride() bool }`. `Override` returns `false` without side effects for hooks that don't implement it or return `false`.
- [x] The engine tracks the pending outcome per phase (the pitch call at `PitchResolved`, the contact result at `ContactMade`, the BIP result at `FieldingAttempt`/pre-`PlayResolved`) and exposes it to hooks read-only via `hc.Event` and `hc.State`.
- [x] Validation table as above, kept in one place (`overrideRules`). A request is accepted only if the kind matches the current phase and pending outcome, the transition is allow-listed, and nothing has been accepted yet for this outcome.
- [x] Override decisions are made synchronously so the bool return is meaningful. Unlike `Emit` and `AddModifier`, an accepted override is applied when the hook returns. If the hook then returns an error or panics, the override is rolled back (atomic invocation, E8.1).
- [x] Apply: re-run the downstream rules (count, BIP advancement, scoring) with the new outcome. No extra RNG draws from engine streams unless the replacement outcome naturally needs them (e.g. runner advancement on an `out → single`). Draws come from the normal subsystem streams in the normal order for that outcome.
- [x] Payload fields `overriddenBy`, `overriddenFrom` and tag `overridden` on the affected outcome event. Document them in `docs/events.md`.
- [x] Config `hooks.overrides_enabled: true` in `sim.yaml` (a global kill switch for calibration runs).
- [x] Rate guard (proposal): at most `hooks.max_overrides_per_hook_per_game` (default 3). Further calls return `false`.

## Out of scope

- Any starter ability or flavor event that uses overrides. The nine starter abilities (E9.3), the first catalog batch (E9.6) and the flavor events (E10.6) use modifiers, emits and actions only. Override is an engine capability for future code abilities.
- Balance analysis of override-using abilities: E13.4.

## Technical notes

- **Packages / files:** `internal/engine/override.go`, `internal/hooks/context.go`. Hook into `internal/engine/pitch` (call) and `internal/engine/bip` (result).
- **Interfaces / types:**
  ```go
  type OverrideKind int // PitchCall, ContactResult, BipResult
  type Overrider interface{ CanOverride() bool }
  ```
- **Gotchas:**
  - Invariant tests (E2.9) must run with a fuzzing override hook that randomly requests allowed and disallowed overrides. The invariants still hold over 10k games.
  - An `out → single` override must not double-count the batter's PA or the pitcher's batters faced. Event emission happens once, after the override.
  - Calibration (E13.1) runs with `overrides_enabled: false` unless it is measuring the abilities.

## Acceptance criteria

- [x] A hook that does not implement `Overrider` always gets `false`, and the outcome is unchanged.
- [x] `PitchCall ball → called_strike` on a 3-1 taken pitch yields a 3-2 count. On a 3-2 taken pitch it yields a strikeout, and the `strikeout` event carries `overriddenBy`.
- [x] `BipResult single → out` with runner on 1st and 0 outs yields 1 out and the runner holds (fly or liner) or is forced per the rules (grounder). Invariants hold.
- [x] `BipResult home_run → out` is rejected when the ball cleared the fence by more than the threshold, and accepted within it.
- [x] Disallowed requests (wrong phase, a transition not in the table, a second override on the same outcome, over the per-game limit, kill switch off) return `false` and change nothing.
- [x] Two hooks overriding the same outcome: only the lower-priority-number hook's override is applied (ties broken by ID).
- [x] A hook that overrides and then panics leaves the original outcome in place.
- [x] Invariants (outs 0..3, no runner on two bases, runs = Σ `run_scored`) hold over 10k games with the fuzzing override hook.
- [x] Determinism: the same seed and the same override hook give an identical stream.

## Test plan

- Table-driven validation tests for every row of the allow-list and the forbidden cases.
- Engine integration tests with scripted override hooks per kind.
- A property test (E2.9 invariant harness) with a fuzz override hook over 10k games (`-short` skips it).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
