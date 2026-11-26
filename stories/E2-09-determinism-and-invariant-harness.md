# E2.9 — Determinism, golden-file & invariant test harness *(added)*

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E0.3, E1.4, E2.1, E2.2, E2.5, E1.3 |
| **Blocks** | E3.4, E8.1, E13.1 |
| **Plan refs** | §17 (Determinism, Golden files, Invariants), §1 (Deterministic), §10.4, §18 (CI), §19.4, D3, D5, D10 |
| **Area** | engine / infra |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Every engine golden changes with E24.1–E24.3 (three `CodeVersion` bumps); the determinism and invariant harness covers the new state (pressure, rattle, form).

## User story

As an engine developer, I want automated determinism, golden-file and invariant suites run in CI so that any change that breaks reproducibility or the rules of baseball fails a pull request immediately, and intended behavior changes show up as a reviewable diff.

## Context

Determinism is a non-functional goal (§1): the same seed, rosters and engine version ⇒ an identical game. Replays, crash recovery by fast-forward (§10.4, E3.4: a mismatch flags a determinism bug), and the DoD ("determinism test still green") all depend on it. §17 defines three suites that this story builds:

| Kind | Plan requirement |
|---|---|
| **Determinism** | Same seed ⇒ byte-identical event stream (run twice, compare hashes). Run in CI for **100 seeds**. |
| **Golden files** | Store event streams for a set of seeds. Diffs show behavior changes on purpose (**`-update` flag**). |
| **Invariants / property tests** | After every event: 0 ≤ outs ≤ 3, balls ≤ 4, strikes ≤ 3, no runner on two bases, runs = Σ `run_scored`, lineup order respected, game ends only legally. Run over **10k random games**. |

E2.2 ships a basic invariant check. This story turns it into a reusable checker and the CI suites. The suites run against whatever resolvers exist: the stub resolver before E2.3/E2.4, then the real ones. Hooks (E8.1) and recovery (E3.4) reuse the checker.

**Implemented 2026-11-06.** Differences from the scope below:
- **`enginetest.Checker.Check(ev)`** folds its own state from the payloads and compares the whole snapshot on every event. It shares no code with `internal/engine/state`. On its first run it found a real engine bug: an inning-ending double play with the bases loaded let the runner from second land on third, where the cancelled runner still stood, so one runner vanished. Fixed in `state.PlanPlay` (when the third-out rule cancels the runs, only the outs apply), with a regression test.
- **`RandomSetup(seed, constants, opts...)` takes the constants** because the package is under the engine's purity rules and can't read `sim.yaml`. It uses built-in name lists for the same reason. `Play(setup)` is `RunGame` without a `testing.TB`.
- **The goldens are seeds 1, 2, 3, 4 (all-average league) and 12** (13 innings, asserted). That is about 1.7 MB of NDJSON. Changing a constant shows the first difference at `game_start`, because the recorded engine version changes.
- **Demonstrated failures** (all reverted):
  - Map iteration when picking a fielder failed `TestDeterminism` (seed 76).
  - A changed `foulShare` failed `TestGolden` with a first-diff message.
  - Allowing a fourth out was reported with seed, seq and reason.
- **Checker unit tests** take a valid game and break one invariant each, 14 cases in all.
- **`TestInvariantsWithExtraInningRunner`** covers the automatic-runner rule as well.
- **The suites run under `-race`** (the short subset) without races. `docs/testing.md` covers goldens and reproducing failures.

## Scope

- [x] Package `internal/engine/enginetest` (test-support; imported only by `_test.go` files and tools):
  ```go
  func RunGame(t testing.TB, setup engine.Setup) []events.Event         // until ErrGameOver, fails on error
  func Encode(evs []events.Event) []byte                                   // ndjson, E2.5 encoding
  func Hash(evs []events.Event) [32]byte                                   // sha256 of Encode
  func RandomSetup(seed uint64, opts ...SetupOpt) engine.Setup             // league via E1.4, random teams/parks/mode
  type Checker struct{ /* folds events, tracks expected state */ }
  func (c *Checker) Check(ev events.Event) error                          // returns first violation with seq + reason
  ```
- [x] **Invariant checker.** Fold over events and verify, after every event:
  - outs 0..3; balls ≤ 3 and strikes ≤ 2 between pitches (4/3 only on the walk/strikeout event); the count resets on a new PA
  - no player on two bases; no runner is the current batter; every base runner belongs to the batting team
  - score per team = Σ `run_scored` for that team; line-score sum = score; the score never decreases
  - batting order respected: each `plate_appearance_start` batter is the next slot of the team's fixed `Lineup` (there are no substitutions)
  - every pitch is thrown by the defending team's `Team.Pitcher()`, the same player all game; the pitcher bats in his own lineup slot (no DH)
  - `seq` contiguous from 1; `inning ≥ 1`; halves alternate top/bottom; `state` equals the checker's independently folded state (D3: state is a fold over events)
  - the game ends only legally: after ≥ 9 complete innings (or a bottom-half walk-off, or the home team leading after the top of the 9th+), with a winner, `game_end` last, and no events after it
- [x] **Determinism test** (`TestDeterminism`): for seeds 1..100, build a `RandomSetup`, run the game twice in fresh engines, and compare hashes. Also check that a setup → JSON → setup round-trip (D10 snapshot) yields the same hash, and that running with `GOMAXPROCS=1` vs the default doesn't matter (games run in parallel goroutines).
- [x] **Golden files** (`TestGolden`): about 5 fixed seeds (including one forced extra-inning game and one average league) stored as `internal/engine/testdata/golden/seed_<n>.ndjson`. `go test ./internal/engine -run Golden -update` rewrites them. On mismatch, the error prints the first differing seq and both event lines.
- [x] **Invariant suite** (`TestInvariants`): 10,000 random games (random seeds, generator modes, park factors) with the checker on every event, run in parallel subtests. Under `-short`, run 500 games for local runs.
- [x] CI (E0.3 workflow): a `determinism` step that runs `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`. Golden files must be committed. A stale golden fails CI.
- [x] `docs/testing.md` (short): how to update goldens intentionally (when the engine version must be bumped, see E2.10 `CodeVersion`) and how to reproduce a failing seed with `simcli game --seed` (E2.8).

## Out of scope

- Calibration statistics and gates: E13.1, E13.3.
- Recovery fast-forward verification: E3.4 (uses `enginetest.Hash`/`Checker`).
- Hook-specific determinism (adding a hook only changes its own stream): E8.1. Narration determinism: E4.3.

## Technical notes

- **Packages / files:** `internal/engine/enginetest/{run,checker,setup}.go`, `internal/engine/determinism_test.go`, `golden_test.go`, `invariants_test.go`, `internal/engine/testdata/golden/`.
- **Domain names:** `domain.LineupSize`, `domain.PosP`, `Team.Pitcher()`; setups built with E1.4 generators, cloned with `Team.Clone` / `Player.Clone`.
- **Gotchas:**
  - Common sources of nondeterminism to watch for: map iteration (including `GameState.Flags`), `sort.Slice` instability, shared `*rand.Rand` across goroutines, floating-point formatting, and `time.Now`. The checker should not mask them, so compare raw bytes.
  - Keep the 10k-game suite under ~2 minutes in CI with `t.Parallel()`. If it's slower, record it and move it to a nightly job, keeping 1k on PRs.
  - The independently folded state in the checker must not reuse engine code (`state.ApplyPlay`), or bugs would be invisible. Write it as a simple fold from event payloads.

## Acceptance criteria

- [x] `TestDeterminism` passes for 100 seeds in CI. A deliberately injected nondeterminism (e.g. iterating a map when picking a fielder) makes it fail (demonstrated on a branch).
- [x] `TestGolden` passes on clean checkout. Changing a constant in `sim.yaml` makes it fail with a readable first-diff message. `-update` regenerates the files, and the test then passes.
- [x] `TestInvariants` runs 10,000 games with zero violations. A deliberately broken rule (e.g. allowing a fourth out) is reported with the game seed, seq and reason.
- [x] Every checker invariant listed above has a unit test with a hand-built bad event sequence.
- [x] CI runs all three suites on every PR, and a failure blocks the merge.
- [x] The suites run with `-race` without races.

## Test plan

- The suites themselves, plus unit tests for `Checker` with handcrafted event sequences.
- Run locally with `go test ./internal/engine/... -run 'Determinism|Golden|Invariants'` (add `-short` for the quick subset).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
