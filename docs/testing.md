# Testing

`make test` runs the Go and web tests; `make lint` runs the same lint and
format checks as CI. CI (`.github/workflows/ci.yml`) runs everything below
on every pull request.

## The engine suites (E2.9)

Determinism is a core promise: the same seed, teams and engine version
produce the same game, byte for byte. Three suites guard it.

| Suite | What it checks | Run it |
|---|---|---|
| `TestDeterminism` | 100 seeds, each played twice in fresh engines and once from a setup restored from JSON: identical event streams (SHA-256). `TestDeterminismIgnoresGOMAXPROCS` checks parallel play doesn't matter. | `go test ./internal/engine -run Determinism` |
| `TestGolden` | Five stored games in `internal/engine/testdata/golden/` (one all-average league, one that goes to extra innings). Any change to what the engine produces shows up as a diff. | `go test ./internal/engine -run Golden` |
| `TestInvariants` | 10,000 random games (500 with `-short`) with `enginetest.Checker` on every event. | `go test ./internal/engine -run Invariants` |

`enginetest.Checker` keeps its own copy of the game state, folded straight
from the event payloads, and compares it with every event's snapshot. It
shares no code with the engine's rules (`internal/engine/state`), so a rules
bug shows up as a disagreement. (It found one on its first run: an
inning-ending double play with the bases loaded used to drop a runner.)

## Calibration (E13.1)

`simcli calibrate` plays an average-rated league (every attribute 50,
neutral parks, no abilities) and compares league-wide rates with the
targets in `config/calibration.yaml` (plan section 17): BA, OBP, SLG, K%,
BB%, HR/PA, BABIP, runs/team/game, pitches/PA, errors/game and
pitches/game; the batted balls' mean exit velocity, hit-type mix (GB, LD,
FB, PU%), barrel% and pull% (E2b.1); plus three extremes: one Contact-90
and one Contact-30 batter in otherwise average lineups, and how much
harder a Power-90 batter hits the ball than a Power-30 one.

```sh
make calibrate         # 20,000 games, about 10 s on an M1
make calibrate-smoke   # the CI gate: 2,000 games, seed 20260101
go run ./cmd/simcli calibrate --games 2000 --json out.json --fail-on-tolerance
```

Each metric is `PASS`, `WARN` (outside the warn band) or `FAIL` (outside
the fail tolerance). The targets aren't engine constants: editing them
doesn't change the engine version. The constants that move the numbers
are in `config/sim.yaml` (E13.2 tunes them). Exit codes: 0, or 1 with
`--fail-on-tolerance` when a metric fails; 2 on an engine error (with the
game to reproduce). The JSON (`--json`) is the same for any `--workers`
apart from `elapsedMs`; its shape is in
`internal/calibration/testdata/report.golden.json`. The flags are in the
[simcli README](../cmd/simcli/README.md#simcli-calibrate).

`internal/calibration` counts the events (`Accumulator`), computes the
rates and compares them (`Compare`). A test checks its counts against the
box scores (`stats.FromEvents`). The older `TestCalibrationSmoke` in
`internal/engine` checks wider bands over 2,000 games in `go test`, plus
the double-play rate. CI's `calibration-smoke` job is the gate (E13.3);
[calibration.md](calibration.md) covers the gate, how to tune, and each
tuning pass.

CI's `multiseason-smoke` job (E22.2) is the second gate: `simcli seasons`
plays ten seasons of `config/league.yaml` with the full offseason in a
temporary database and judges them with `config/multiseason.yaml`
(offense drift, spread, Hopper resets, item firing, the caps). It is
required by `ci`; the nightly workflow runs forty seasons. Reproduce it
with `make seasons-smoke`. Its tests: `internal/calibration/multiseason`
(the gate's rules, each threshold just inside and outside, and golden
text and Markdown with `-update`), `internal/league/multiseason` (a
4-season dev-league run, 1 and 4 workers giving the same JSON, the
baseline, a doctored cap violation; `BenchmarkSeason`) and
`cmd/simcli -run Seasons`. See
[calibration.md](calibration.md#multi-season-balance-e222).

## Updating golden files on purpose

A golden diff means the engine now plays differently. If that's intended:

1. If the change is in code (not just `config/sim.yaml`), bump
   `engine.CodeVersion` in `internal/engine/version.go`, so games recorded
   with the old engine can't be replayed with the new one by mistake.
   Changing `sim.yaml` changes the version by itself (its hash is part of it).
2. Regenerate: `go test ./internal/engine -run Golden -update`
3. Review the diff of `internal/engine/testdata/golden/` and commit it with
   the change that caused it.

If `TestGolden` says the extra-innings seed no longer goes to extras, pick
another seed in `golden_test.go` (any seed whose game lasts more than nine
innings).

Other generated files work the same way: `make generate` (event docs and
TypeScript types), `make sqlc` (store code). Their tests fail when they're
stale.

## Reproducing a failure

Every failure names a seed.

- Invariant or determinism failures name the `enginetest.RandomSetup` seed:
  write a test calling `enginetest.RunGame(t, enginetest.RandomSetup(seed, c))`
  to replay it under a debugger.
- To watch a game play out: `go run ./cmd/simcli game --seed <n> --box`
  (add `--narrate=false` for the plain one-line-per-event format, or
  `--format ndjson` for the raw event stream). simcli prints the seed to
  reproduce any engine error it hits.
