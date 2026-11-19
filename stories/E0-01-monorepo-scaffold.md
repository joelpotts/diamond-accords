# E0.1 — Monorepo scaffold

| Field | Value |
|---|---|
| **Epic** | E0 — Project Foundation |
| **Milestone** | M1 |
| **Points** | 2 |
| **Depends on** | — |
| **Blocks** | E0.2, E0.3, E0.4, E0.5, E0.6, E0.7, E1.1, E2.1, E2.10, E7.10, E4.2, E7.0, E14.3 |
| **Plan refs** | §3, §16, §19.2 (E0.1), D9 |
| **Area** | infra |
| **Status** | Done |

## User story

As a developer, I want a single repository with the Go module, the server entry point, the Vue app and a Makefile so that I can run the whole system locally with one command and every later story has an agreed place to put its code.

## Context

The system is a **modular monolith** (D9): one Go binary with clear internal packages, plus a Vue 3 SPA. Everything lives in one repo. The plan's layout (§16) is the target structure. Create the directories now, even if most are empty, so later stories don't argue about placement:

```
baseball-sim/            (repo root; this repo)
├── cmd/
│   ├── server/          # API + SSE streams + scheduler + runners (main binary)
│   ├── simcli/          # headless: run N games, print box scores, calibration report
│   ├── seed/            # generate league, teams, players into DB
│   └── export/          # export events to Parquet
├── internal/
│   ├── domain/          # Player, Team, Attributes registry, visible ratings derivation
│   ├── engine/
│   │   ├── state/       # GameState, rules helpers (force, advance, scoring)
│   │   ├── pitch/       # pitch selection, location, swing, contact
│   │   ├── bip/         # batted ball, trajectory, fielding race, advancement
│   │   ├── manager/     # unused since 2026-11-05: no manager AI (README assumption 4); safe to delete
│   │   ├── prob/        # logistic, log5, samplers, weighted choice
│   │   ├── rng/         # seeded streams
│   │   └── events/      # event types & payloads
│   ├── hooks/  abilities/  gameevents/  narration/  runner/
│   ├── realtime/  league/  stats/  store/  api/  config/
├── content/{narration,abilities,names}/
├── config/              # sim.yaml (probability constants), ratings.yaml (visible rating weights)
├── migrations/          # goose migrations (E0.5)
├── queries/             # .sql for sqlc (E0.5)
├── web/                 # Vue 3 + Vite + TS app
├── docs/                # events.md, abilities.md, ADRs (E0.6)
├── deploy/              # Dockerfiles, docker-compose.yml (E0.2)
├── Makefile             # make dev, test, lint, sqlc, migrate, calibrate
└── go.mod
```

Technology choices (§3): **Go 1.23+** (generics, `math/rand/v2`, `log/slog`, method+path `net/http` routing). Frontend: **Vue 3** Composition API with `<script setup>`, **TypeScript**, **Vite**, **Vue Router 4**, **Pinia**, **Vitest**. Scaffold the frontend with `create-vue` and the TS, Router, Pinia and Vitest options. Tailwind, TanStack Query and Playwright are added by later frontend stories (E7.10), not here.

Standard library first. The codebase is also a Go learning project, so avoid frameworks.

## Scope

- [ ] `go mod init` at repo root (module path agreed with the team, e.g. `github.com/<org>/baseball-sim`), `go 1.23` directive.
- [ ] `cmd/server/main.go`: minimal `main` that starts an `http.Server` on `:8080` and serves a placeholder `GET /healthz` → `200 ok`. E0.4 adds real config and E0.7 adds the real router.
- [ ] Stub `main.go` for `cmd/simcli`, `cmd/seed`, `cmd/export` that print usage and exit 0, so `go build ./...` covers them.
- [ ] Create the §16 directory tree under `internal/`, `content/`, `config/`, `migrations/`, `queries/`, `docs/`, `deploy/`. Add a `doc.go` with a package comment to each Go package dir, describing its responsibility in one line, and a `.gitkeep` in each non-Go dir.
- [ ] `web/`: run `npm create vue@latest` with TypeScript, Vue Router, Pinia, Vitest and ESLint (+ Prettier). Configure Vite's dev server to proxy `/api` → `http://localhost:8080`, so the SPA and API share an origin in dev. This matters later for SSE.
- [ ] `Makefile` with these targets: `dev` (runs the Go server and the Vite dev server together and stops both on Ctrl-C), `build`, `test` (Go + Vitest), `lint` (placeholder that E0.3 fills in), `fmt`. Add placeholder targets `sqlc`, `migrate` and `calibrate` that print "not yet implemented (see E0.5 / E13.1)".
- [ ] Root `.gitignore` (Go binaries, `web/node_modules`, `web/dist`, `.env`), `.editorconfig`, and a short `README.md` covering prerequisites (Go 1.23+, Node 20+), `make dev` and the layout.

## Out of scope

- Docker Compose: E0.2.
- CI workflow and golangci-lint config: E0.3.
- Env config and slog: E0.4.
- Real router, error format and middleware: E0.7.
- goose/sqlc: E0.5.
- ADRs: E0.6.
- Frontend app shell, Tailwind and the API client: E7.10.

## Technical notes

- **Packages / files:** `go.mod`, `cmd/*/main.go`, `internal/**/doc.go`, `web/` (create-vue output), `Makefile`.
- **`make dev`:** a simple approach is `trap 'kill 0' INT; (go run ./cmd/server) & (cd web && npm run dev) & wait`. Don't add tools like `air` unless the team asks for them.
- **Gotchas:** `internal/engine/**` must never import I/O packages (DoD). E0.3 enforces this. Keep the engine `doc.go` files free of imports.
- Keep the Vite proxy config simple. The streaming endpoints (E5.3/E5.4) need it to avoid buffering. Vite's proxy passes SSE through by default.

## Acceptance criteria

- [ ] `make dev` starts both the Go server and the Vite dev server. `curl localhost:8080/healthz` returns 200, and the Vue welcome page loads at the Vite URL.
- [ ] `/api/*` requests from the Vite dev server are proxied to the Go server (verify with `curl <vite-url>/api/...` once E0.7 routes exist, or with a placeholder route).
- [ ] `go build ./...` and `go vet ./...` succeed. All four `cmd/*` binaries build.
- [ ] `make test` runs `go test ./...` and `npm --prefix web run test:unit -- --run`, and both pass (trivial sample tests are fine).
- [ ] The directory tree matches §16, and every Go package has a `doc.go` package comment.
- [ ] Ctrl-C on `make dev` leaves no orphan processes.

## Test plan

- Manual: `make dev`, hit both URLs, then Ctrl-C and check `ps` for leftovers.
- Automated: the scaffolded Vitest sample test, plus one Go test (e.g. a `cmd/server` handler test for `/healthz` with `httptest`).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
