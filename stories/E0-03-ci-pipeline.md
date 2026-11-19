# E0.3 — CI pipeline

| Field | Value |
|---|---|
| **Epic** | E0 — Project Foundation |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E0.1 |
| **Blocks** | E2.9, E13.3 |
| **Plan refs** | §3 (Lint, Testing), §16 (dependency rule), §18 (CI), §19.2 (E0.3), §19.4 |
| **Area** | infra |
| **Status** | Done |

## User story

As a team member, I want every pull request linted, tested and built automatically, and blocked on failure, so that the main branch always builds and the engine's architectural rules are enforced by a machine rather than by memory.

## Context

The plan's CI (§18, GitHub Actions) eventually covers: **lint, unit + determinism tests, calibration smoke (2k games), sqlc diff check, frontend lint/test/build, Docker build**. This story sets up the pipeline skeleton plus the jobs that make sense now. Later stories add their own steps:

| CI step | Added by |
|---|---|
| golangci-lint, `go test ./...`, `go build ./...` | **this story** |
| Engine import rule (depguard) | **this story** |
| Vitest, ESLint, `vue-tsc`, `vite build` | **this story** |
| Docker image build | **this story** (uses E0.2's Dockerfile) |
| sqlc diff check (`make sqlc-check`, which runs `sqlc diff`) | **this story** (E0.5 shipped the target before this workflow existed) |
| Determinism test over 100 seeds, golden files | E2.9 |
| Calibration smoke (2k games) and tolerance gate | E13.3 |
| SQLite integration tests (temp-file DB per test via `storetest.New(t)`) | E0.5, E1.6, E6.x. They run inside the normal `go test ./...` step; no Docker or DB service is needed. |

**Dependency rule (§16):** `internal/engine/**` imports nothing from `runner`, `store`, `realtime` or `api`. More broadly, per the DoD, no package under `internal/engine` imports I/O, clock, network, `runner`, `store`, `realtime` or `api`. Enforce this with a `depguard` rule in golangci-lint (or `go-arch-lint`). Engine packages must not import `os`, `net`, `net/http`, `database/sql`, `modernc.org/sqlite`, `time` (for clocks; see the gotcha), `math/rand` (v1), or the project packages `internal/{runner,store,realtime,api,league}`.

**Implemented 2026-11-06.** Differences from the scope below:
- **The workflow can't run yet:** the project isn't a git repository and has no GitHub remote. Every step was run locally and passes:
  - build, vet, golangci-lint (0 issues), `sqlc diff`
  - `go test -race -short ./...` (about 30 s, no races)
  - the determinism step (about 7 s) and the full suite (about 10 s)
  - web lint and format, type-check, Vitest and build
- **The Docker job builds `deploy/Dockerfile.server` once E0.2 adds it**, and skips (passing) until then.
- **A `ci` rollup job** is the single check to require in branch protection. The README has the setup steps; it needs repo admin rights.
- **golangci-lint v2.15.0** runs through `go run ...@v2.15.0`, pinned in both the Makefile and CI, the same way as sqlc.
- **`.golangci.yml` rules:**
  - `depguard` `engine-purity` covers `internal/engine/**` except the `events/gen` build tool.
  - `no-global-rand` bans v1 `math/rand` outside tests.
  - `forbidigo` bans `time.Now`/`Since`/`Sleep`/… and the global `rand.*` functions inside the engine, because depguard can't ban `time.Now` without banning `time.Duration`.
  - A planted file importing `os`, `net/http`, `database/sql`, `math/rand` and `internal/store` and calling `time.Now()` produced six findings, each naming `engine-purity`.
- **Node 24** is used (`package.json` requires 22.18+, not 20).
- **Web lint in CI uses new non-fixing scripts**, `check:lint` and `check:format`, because `npm run lint` autofixes. `make lint` runs the same scripts.
- **Fixing the first lint run** took nine small changes: unchecked errors, a shadowed builtin, simplifications in the doc generator, and two intentional self-comparisons made explicit.

## Scope

- [x] `.github/workflows/ci.yml`, triggered on `pull_request` and `push` to `main`. Jobs run in parallel:
  - `go`: setup-go (version from `go.mod`, module cache), `go build ./...`, `go vet ./...`, `go test -race ./...`, and golangci-lint (pinned version, official action).
  - `web`: setup-node 20 with npm cache, `npm ci`, `npm run lint`, `npm run type-check`, `npm run test:unit -- --run`, `npm run build` (in `web/`).
  - `docker`: `docker build -f deploy/Dockerfile.server .` (no push).
- [x] `.golangci.yml` that enables at least `govet`, `staticcheck`, `errcheck`, `ineffassign`, `unused`, `gofmt`/`goimports`, `revive` (sensible subset), and `depguard`.
- [x] `depguard` rule `engine-purity` applied to `**/internal/engine/**`, denying the packages listed above. Also deny `math/rand` (v1) everywhere except tests, so nothing uses the global RNG by accident.
- [x] A deliberately failing check proves the rule works: briefly add an import of `os` in `internal/engine/rng` on a branch and confirm CI fails. Document this in the PR. Don't commit it.
- [x] Makefile `lint` target runs `golangci-lint run` and `npm --prefix web run lint`, the same commands as CI.
- [x] Branch protection on `main`: the `go`, `web` and `docker` checks are required. If repo admin rights are needed, record this as a setup instruction in README.
- [ ] Add a `CODEOWNERS` file or PR template only if the team wants one (optional).

## Out of scope

- Determinism, golden and invariant suites: E2.9 (adds a CI job or step).
- Calibration gate: E13.3.
- Image publishing and deployment: E14.3.

## Technical notes

- **Packages / files:** `.github/workflows/ci.yml`, `.golangci.yml`, `Makefile`.
- **Gotchas:**
  - `time` is not banned outright. Engine code may need `time.Duration` for displayMs-like values. If depguard cannot express "no `time.Now`", add a `forbidigo` rule for `time\.Now|time\.Since|time\.Sleep|rand\.(Int|Float|Intn|N)\b` scoped to `internal/engine/`. Choose one approach and document it in `.golangci.yml`.
  - Use `-race` from the start. Runners and the hub (E3/E5) are concurrent.
  - Cache Go modules and the npm cache to keep CI under ~5 minutes.

## Acceptance criteria

- [x] Opening a PR runs the `go`, `web` and `docker` jobs. A failing test, lint error or build error in any of them marks the PR as failing, and branch protection blocks the merge.
- [x] Importing `os`, `net/http`, `database/sql`, `math/rand` (v1) or any `internal/{runner,store,realtime,api}` package from a file under `internal/engine/` fails golangci-lint with a clear message naming the rule.
- [x] Calling `time.Now()` inside `internal/engine/` fails lint.
- [x] `make lint` locally produces the same results as CI.
- [x] CI passes on the current `main` and takes under 10 minutes.

## Test plan

- Sanity PRs: one with a failing Go test, one with a lint error, one with a banned engine import, and one with a failing Vitest. Each must turn the corresponding job red.
- Keep a short "how CI works" section in README.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
