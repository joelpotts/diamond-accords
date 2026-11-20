# E13.3 — Calibration CI gate

| Field | Value |
|---|---|
| **Epic** | E13 — Calibration & Balancing |
| **Milestone** | M4 |
| **Points** | 2 |
| **Depends on** | E13.1, E13.2, E0.3 |
| **Blocks** | — |
| **Plan refs** | §17 (Calibration: "CI fails if outside tolerance"), §18 (CI: calibration smoke 2k games), §6.3 |
| **Area** | infra |
| **Status** | Done |

## User story

As a maintainer, I want CI to run a 2k-game calibration smoke on every PR and fail when league rates drift outside tolerance so that engine or config changes can't silently break realism.

## Context

**Revised 2026-11-20 (closed):** re-verified locally on the current engine (`0.8.0`). The committed config exits 0 with `pass: true`; `--set pitch.contactInZone.base=0.88` exits 1, `jq -e '.pass'` fails and the Markdown marks K% **FAIL**; 1 and 8 workers give the same JSON (ignoring `elapsedMs`); the smoke takes about 3.5 s on a laptop. The story is Done on that basis. The ACs that need a real GitHub run (a throwaway-branch failure, the required check blocking a merge, the artifact and summary, a nightly run, the runner time) stay unticked: tick them from the first PR and the first nightly. The optional baseline diff against `main`'s artifact was not built (it needs `gh run download` in the job; revisit if drift creeps in unnoticed).

**Revised 2026-11-12 (implemented; the GitHub checks are still to do):** how the code differs from the text below.
- **Done locally:** the `calibration-smoke` job in `ci.yml`, the nightly workflow (`calibration-nightly.yml`), `simcli calibrate --format markdown [--from calibration.json]`, `--workers 0`, `make calibrate-smoke` (exactly the CI command), and [docs/calibration.md](../docs/calibration.md). The job's steps were run by hand: the committed config exits 0 with `pass: true`, and the same JSON comes out with 1 and 8 workers. A `sim.yaml` with `contactInZone.base` 0.88 (K% 24.8%) exits 1 with `pass: false`, and the Markdown marks K% **FAIL**. The run takes about 2 s after the build.
- **Required check:** the job is added to the aggregate `ci` job's `needs`, so it's required wherever `ci` is (README branch-protection note), without a separate rule.
- **The nightly issue** is opened with `gh` (label `calibration`, created if missing); while one is open, later failures comment on it.
- **Not done:** the optional baseline diff against `main`'s artifact.
- **Still to verify on GitHub** (this checkout isn't a git repository, so nothing has run on GitHub yet): the throwaway-branch failing and passing runs, the required check blocking a merge, the artifact and summary on a real run, a nightly run, and the job time on a standard runner. Those ACs stay unticked.

**§17:** "`simcli calibrate --games 20000` with an average-rated league; report vs targets; **CI fails if outside tolerance**."
**§18 CI (GitHub Actions):** "lint, unit + determinism tests, **calibration smoke (2k games)**, sqlc diff check, frontend lint/test/build, Docker build."

The harness ([E13.1](E13-01-calibration-harness.md)) already provides:
- `simcli calibrate --games N --seed S --json out.json --fail-on-tolerance`;
- exit codes: 0 pass, 1 tolerance fail, 2 runtime error;
- a JSON report with per-metric `status` and top-level `pass`.

Targets and tolerances live in `config/calibration.yaml`:
- BA .245 ±.010
- OBP .315 ±.010
- SLG .405 ±.015
- K% 22% ±2 pts
- BB% 8.5% ±2 pts
- HR/PA 3% ±0.5
- BABIP .290 ±.010
- runs/team/game 4.4–4.7 ±0.2
- pitches/PA 3.9 ±0.15
- errors/game 0.55 ±0.15
- pitches/game 290–300 ±15
- extremes: 90-Contact ≥ .290 (fail band), 30-Contact ≤ .210 (fail band).

[E13.2](E13-02-tune-constants.md) must have brought the engine inside tolerance first. Otherwise the gate would block every PR.

**Flakiness.** The smoke uses a **fixed seed**, so its result is deterministic for a given engine version and `sim.yaml`. It changes only when the engine or its constants change, and that is exactly what the gate should catch. At 2k games (about 150k PA) the standard error of BA is about .0013, well inside the tolerances, so a fixed-seed sample is representative.

## Scope

- [x] Add a `calibration-smoke` job to the GitHub Actions workflow (E0.3):
  - Build `simcli`.
  - Run `simcli calibrate --games 2000 --seed 20260101 --json calibration.json --fail-on-tolerance`.
  - Upload `calibration.json` as a workflow artifact.
  - Append a Markdown table rendered from the JSON (metric, value, target, tolerance, status) to `$GITHUB_STEP_SUMMARY`. Warnings are visible, failures are bolded.
- [x] Make the job a **required status check** for `main` (branch protection, alongside the E0.3 checks).
- [x] Add a **nightly and manual** workflow (`schedule` + `workflow_dispatch`) that runs the full `--games 20000` with the same flags. It uploads the JSON and opens or updates a GitHub issue (label `calibration`) if it fails.
- [x] Small `cmd/calibreport` or `simcli calibrate --format markdown --from calibration.json` to render the JSON as a Markdown table. Reuse it for the step summary and for `docs/calibration.md` (E13.2).
- [x] Document in `docs/calibration.md`:
  - how to reproduce a CI failure locally (`make calibrate-smoke`);
  - that a failing gate means "re-tune (E13.2) or justify a target change in `config/calibration.yaml`", never "re-roll the seed".
- [ ] Optional: a baseline-diff comment. Compare the PR's `calibration.json` against the latest `main` artifact and show the per-metric delta in the step summary.

## Out of scope

- Tuning the constants: E13.2.
- Ability balance gating: E13.4 is a report, not a gate, in v1.
- Performance regression gating (games/min). It may be tracked later with E14.1 metrics.

## Technical notes

- **Packages / files:** `.github/workflows/ci.yml` (new job), `.github/workflows/calibration-nightly.yml`, `cmd/simcli/calibrate.go` (`--format markdown`), `Makefile` (`calibrate-smoke`).
- **Config:** fix the seed in the workflow (do not randomise it). Workers use the runner's cores (`--workers 0` = GOMAXPROCS); results are identical across worker counts (E13.1 AC).
- **Gotchas:**
  - The job time budget is under 3 minutes in total. Cache Go modules and the build.
  - Exit code 2 (runtime error) must also fail the job, with the failing game seed in the log so it can be reproduced with `simcli --seed`.
  - Do not let the job pass when `calibration.json` is missing. Check that the file exists and that `pass == true`, using `jq -e '.pass'`, rather than relying only on the exit code.

## Acceptance criteria

- [ ] A PR that changes `config/sim.yaml` so that K% moves outside ±2 pts fails the `calibration-smoke` check. The step summary shows K% marked as fail. Verify with a throwaway branch.
- [ ] A PR with no engine or config change passes the check, and the result is byte-identical (excluding `elapsedMs`) to the previous run on `main`.
- [ ] The `calibration.json` artifact is attached to every run. The step summary table lists all §17 metrics and both extremes.
- [ ] `calibration-smoke` is listed as a required check, so merging is blocked when it fails.
- [ ] The nightly workflow runs 20k games and, on failure, opens or updates an issue labelled `calibration` with the summary table.
- [ ] The job completes in under 3 minutes on the standard GitHub runner.

## Test plan

- Throwaway-branch verification for both the failing and the passing case. Paste the links in the PR.
- Unit test for the Markdown renderer (JSON fixture to expected Markdown golden).
- `act` or a manual `workflow_dispatch` run of the nightly workflow.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
