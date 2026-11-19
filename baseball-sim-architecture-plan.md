# Real-Time Baseball Simulation — Architecture & Implementation Plan

> **Audience:** engineers and planning agents who will turn this document into epics, stories and tasks on a scrum board.
> **Stack:** Go (backend, simulation engine), Vue 3 (frontend), SQLite (storage), Server-Sent Events (live delivery).
>
> **Revision 2026-11-06:** storage moved from PostgreSQL to **SQLite** (a single database file, pure-Go `modernc.org/sqlite` driver, one writer connection). See D8 and the database rows in §3. Sections below that still describe Postgres (schema types, `COPY`, materialized views, partitioning, testcontainers, the Compose `postgres` service, managed Postgres) were not rewritten; where they differ, the stories in `stories/` are authoritative.
>
> **Revision 2026-11-11 (flavor events):** the weather is the wind alone (the world is always 72°F; see `lore.md` §7.6), and the §8.5 random and global events are **flavor events**: data-defined hindrances, boons and actions that affect every player in a game on both teams (stories E10.1–E10.6). Abilities are boons only for now (`ability-catalog.md`). Narration stays one neutral voice. Sections below that describe temperature, heat, sky, crowd surge or separate random-event hooks were not rewritten; the stories are authoritative.

> **Revision 2026-11-06 (no rain):** there is no rain for now. Weather may return later as conditions with in-game effects only; games are never delayed by rain, suspended, postponed or called, and there are no make-ups or doubleheaders. A game that breaks (engine error, replay mismatch) gets the status `failed`. Sections below that describe rain, `suspended`/`postponed` games, the rain hook or Rain Lover were not rewritten; the stories in `stories/` are authoritative.

---

## Table of Contents

1. [Vision & Goals](#1-vision--goals)
2. [Key Architectural Decisions](#2-key-architectural-decisions)
3. [Technology Recommendations](#3-technology-recommendations)
4. [System Architecture](#4-system-architecture)
5. [Domain Model](#5-domain-model)
6. [Simulation Engine](#6-simulation-engine)
7. [Event Model](#7-event-model)
8. [Hooks, Modifiers, Abilities & Random Events](#8-hooks-modifiers-abilities--random-events)
9. [Narration (Flavor Text) System](#9-narration-flavor-text-system)
10. [Game Runner & Pacing](#10-game-runner--pacing)
11. [Real-Time Delivery (Server-Sent Events)](#11-real-time-delivery-server-sent-events)
12. [Persistence & Game Logs](#12-persistence--game-logs)
13. [League & Season Scheduling](#13-league--season-scheduling)
14. [REST API](#14-rest-api)
15. [Frontend (Vue)](#15-frontend-vue)
16. [Repository Layout](#16-repository-layout)
17. [Testing, Calibration & Quality](#17-testing-calibration--quality)
18. [Observability & Operations](#18-observability--operations)
19. [Roadmap, Milestones & Backlog](#19-roadmap-milestones--backlog)
20. [Open Questions](#20-open-questions)
21. [Glossary](#21-glossary)

---

## 1. Vision & Goals

Build a baseball simulator that plays games **pitch by pitch** and streams them to a browser in near real time (about one event per second), with rich, varied play-by-play text. Players have visible ratings derived from many hidden attributes, plus special abilities. The engine is extensible through hooks so new random events (rain, crowd surges, ability procs) can be added without touching core code. A full season for a large league must complete within one week of wall-clock time, and every game's event log is stored for later analysis.

### Functional goals

- Simulate a complete 9-inning game (plus extra innings) following standard baseball rules.
- Stream each event live: who is batting, who is pitching, balls, strikes, outs, base runners, score.
- Show **all active games on a single page** (Live Board), each updating live, plus a detailed single-game view.
- Viewers are spectators only: they never send game input to the server.
- Describe actions with flavor: hit type, quality of contact, direction, fielder involved, situational color.
- Player model: hidden attributes → visible ratings (Batting, Pitching, Fielding/Catching, Running, …) + abilities.
- Team model: roster, batting lineup, defensive positions, pitching rotation, bullpen.
- Extensibility: hooks at every phase of a game; modifiers; data-driven abilities; random game events.
- Run an entire season (e.g. 30 teams × 162 games) across 7 days.
- Persist every game's full event log, plus box scores and aggregated stats.

### Non-functional goals

- **Deterministic:** the same seed + same rosters + same engine version ⇒ identical game. Enables replays, debugging, crash recovery and reproducible analysis.
- **Engine is pure:** no I/O, no clocks, no network in the simulation package. Pacing and broadcasting live outside it.
- **Scalable enough:** dozens of concurrent live games and hundreds of viewers on a single modest server; a path to horizontal scaling exists.
- **Learnable Go:** idiomatic, standard-library-first Go so the codebase doubles as a learning project.

### Out of scope for v1 (candidates for later)

Trades, free agency, player development/aging across seasons, injuries (stretch), user-controlled managing, betting, authentication beyond a simple admin token, mobile apps.

---

## 2. Key Architectural Decisions

| # | Decision | Rationale |
|---|----------|-----------|
| D1 | **Separate simulation from pacing.** The engine produces events as fast as the CPU allows; a *Runner* releases them at ~1/sec. | Engine is testable and fast (thousands of games/minute for calibration); live pacing is just a presentation concern. |
| D2 | **Pitch-by-pitch simulation** with a "physics-lite" batted-ball model (exit velocity, launch angle, spray angle → landing spot → fielder race). | Naturally produces the details narration needs (where the ball went, how hard, who fielded it). |
| D3 | **Event sourcing for games.** The game log is an ordered list of structured events; state at any point is a fold over the events. Each event also carries a state snapshot for convenience. | Perfect for storage, replay, analytics and late-joining viewers. |
| D4 | **Structured events + separate narration layer.** Engine emits machine-readable events; a Narrator turns them into text using templates. | Text can be improved/re-rendered without re-simulating; analytics use structured data. |
| D5 | **Seeded RNG with independent streams** (per subsystem/hook) using `math/rand/v2` PCG. | Determinism; adding a new hook does not reshuffle every other random roll. |
| D6 | **Hooks + Modifiers pipeline** for abilities and random events; simple abilities are data-driven (YAML + expression conditions), complex ones are Go code registered by ID. | Extensible without recompiling for common cases, still fully powerful in code. |
| D7 | **Server-Sent Events (SSE)** for live updates: one **multiplexed Live stream** carrying compact summaries of every active game (for the Live Board), plus a **per-game stream** with full event envelopes and resume via `Last-Event-ID`. | Data flows one way only (viewers never send input). SSE is plain HTTP, has reconnection built into the browser's `EventSource`, maps `seq` directly onto SSE `id`, and needs only Go's standard library. Multiplexing all games onto one connection avoids the browser's ~6-connections-per-domain HTTP/1.1 limit. |
| D8 | **SQLite** (one database file, WAL mode, single writer) as the single source of truth (event payloads as JSON in `TEXT`); optional export to Parquet/DuckDB for heavy analysis. *(Revised 2026-11-06; was PostgreSQL.)* | One file, no database server to run; ~2M events/season is small for SQLite. Single instance only: horizontal scaling would need a DB change. |
| D9 | **Modular monolith** — one Go binary with clear internal packages; optional separate worker binary later. | Simplest to build, deploy and learn; packages can be split into services later. |
| D10 | **Snapshot rosters at game start** and record `engine_version` + `seed` per game. | Replays remain exact even after player ratings change. |

---

## 3. Technology Recommendations

### Backend (Go)

| Concern | Recommendation | Notes / alternatives |
|---|---|---|
| Language | **Go 1.23+** | Generics, `math/rand/v2`, `log/slog`, enhanced `net/http` routing (1.22+). |
| HTTP routing | **`net/http` ServeMux** (method + path patterns) | Alternative: `go-chi/chi` if middleware ergonomics are wanted. Avoid heavy frameworks for learning value. |
| Live delivery | **Server-Sent Events via `net/http`** (`http.Flusher` / `http.ResponseController`) | No third-party library needed. Serve over **HTTP/2** (TLS) in production. WebSockets (`coder/websocket`) only if bidirectional real-time input is ever added. |
| Database driver | **`modernc.org/sqlite`** via `database/sql` *(revised 2026-11-06; was pgx)* | Pure Go, no CGO. One writer handle (`SetMaxOpenConns(1)`) plus a reader pool; WAL mode. Bulk event inserts use batched multi-row `INSERT` in one transaction. |
| SQL access | **`sqlc`** (generate type-safe Go from SQL) | Great for learning SQL + Go together. Alternative: `sqlx`. Avoid ORMs. |
| Migrations | **`pressly/goose`** | Alternative: `golang-migrate/migrate`. |
| Config | Environment variables via **`caarlos0/env`** or **`knadh/koanf`** | 12-factor style. |
| Logging | **`log/slog`** (stdlib) | JSON handler in prod. |
| Randomness | **`math/rand/v2`** with `rand.NewPCG(seed1, seed2)` | Never use the global RNG inside the engine. |
| Expressions (data-driven abilities) | **`github.com/expr-lang/expr`** | Safe, fast, sandboxed condition language. Alternative later: `gopher-lua` for fully scripted events. |
| YAML | **`gopkg.in/yaml.v3`** or `goccy/go-yaml` | Narration templates and ability definitions. |
| Fake data | **`github.com/brianvoe/gofakeit/v7`** | Player names, cities. |
| Scheduling | Custom scheduler on `time.Timer` + DB state | `robfig/cron/v3` optional for admin jobs. |
| Metrics | **`prometheus/client_golang`** | Plus `net/http/pprof` for profiling. |
| Testing | stdlib `testing`, **`stretchr/testify`**, golden files, temp-file SQLite DBs (`t.TempDir()`) for integration tests *(revised 2026-11-06; was testcontainers Postgres)* | No Docker needed to run tests. |
| Lint | **`golangci-lint`** | |
| API contract (optional) | OpenAPI spec + **`oapi-codegen`** | Generates TS client for frontend via `openapi-typescript`. |

### Frontend (Vue)

| Concern | Recommendation |
|---|---|
| Framework | **Vue 3** with Composition API + `<script setup>` |
| Language | **TypeScript** |
| Build | **Vite** |
| Routing | **Vue Router 4** |
| State | **Pinia** (live game stores), **TanStack Query for Vue** (REST data caching) |
| Live delivery | Native **`EventSource`** wrapped in composables (`useLiveStream`, `useGameStream`); optionally `@vueuse/core`'s `useEventSource` |
| UI | **Tailwind CSS** (+ optionally PrimeVue or Naive UI for tables/tabs) |
| Charts | **Apache ECharts** (`vue-echarts`) or Chart.js |
| Field graphics | Hand-built **SVG** components (diamond, base runners, spray chart) |
| Testing | **Vitest** + Vue Test Utils; **Playwright** for E2E |

### Infrastructure

- **Docker + Docker Compose** for local dev (postgres, server, web).
- Single production binary option: build Vue → embed `dist/` via `embed.FS` → one Go binary serves API, SSE streams and SPA.
- **Redis or NATS** only when scaling to multiple server instances (pub/sub fan-out). Not needed for v1.
- **k6** (or a small Go load generator) for SSE load testing.
- **HTTP/2** in production (TLS via the reverse proxy, e.g. Caddy or nginx, or Go's built-in TLS server) so SSE connections share one TCP connection.
- **DuckDB** (optional) for offline analysis over exported Parquet game logs.

---

## 4. System Architecture

### 4.1 Component overview

```mermaid
flowchart LR
  subgraph Browser["Vue SPA"]
    UI[Views & Components]
    SSEClient[EventSource: Live + Game streams]
    REST[API client]
  end

  subgraph Server["Go server (modular monolith)"]
    API[REST API]
    Hub[Realtime Hub - SSE]
    Sched[Season Scheduler]
    Runner[Game Runner / Pacer]
    Engine[Simulation Engine - pure]
    Hooks[Hook Registry + Abilities]
    Narr[Narrator]
    Store[Store - pgx/sqlc]
  end

  DB[(PostgreSQL)]

  UI --> REST --> API --> Store --> DB
  Hub -->|SSE: text/event-stream| SSEClient --> UI
  Sched -->|start game at slot| Runner
  Runner -->|step| Engine
  Engine <--> Hooks
  Runner -->|domain events| Narr
  Narr -->|narrated events| Runner
  Runner -->|persist batch| Store
  Runner -->|publish| Hub
```

### 4.2 Responsibilities

| Component | Responsibility | Depends on |
|---|---|---|
| **Engine** (`internal/engine`) | Rules of baseball, probability models, game state transitions. Input: `GameSetup` (rosters snapshot, park, seed, hooks). Output: ordered domain events via a `Step()`/iterator API. No I/O. | `hooks`, `rng` |
| **Hook Registry** (`internal/hooks`, `internal/abilities`, `internal/gameevents`) | Registers global hooks (weather), player abilities, and modifiers; invoked by engine at defined phases. | `engine` interfaces only |
| **Narrator** (`internal/narration`) | Maps domain events + context to flavor text via weighted templates. Deterministic (own RNG stream). | template content files |
| **Runner** (`internal/runner`) | Drives one game: pulls events from engine, narrates, assigns display delays, persists, publishes. Handles pause/resume/recovery and "fast mode". | engine, narration, store, realtime |
| **Realtime Hub** (`internal/realtime`) | Fans out events to SSE subscribers: the multiplexed **Live** topic (compact summaries of all active games) and **per-game** topics (full envelopes). Builds snapshots, keeps per-game ring buffers, pre-encodes each message once. | — |
| **Scheduler** (`internal/league`) | Generates season schedule, assigns wall-clock slots, starts runners, updates standings, manages pitcher rest. | runner, store |
| **Store** (`internal/store`) | All DB access (sqlc-generated + bulk COPY of events). | Postgres |
| **API** (`internal/api`) | REST handlers, admin endpoints, SSE stream handlers. | store, realtime, league |

### 4.3 Live game sequence

```mermaid
sequenceDiagram
  participant S as Scheduler
  participant R as Runner
  participant E as Engine
  participant N as Narrator
  participant DB as Postgres
  participant H as Realtime Hub (SSE)
  participant C as Vue client

  S->>R: StartGame(gameID) at slot time
  R->>DB: load rosters, snapshot, seed
  R->>E: NewGame(setup)
  loop until game over
    R->>E: Next()
    E-->>R: DomainEvent(s)
    R->>N: Narrate(event, state)
    N-->>R: text
    R->>DB: buffered insert (flush every N events / T secs)
    R->>H: Publish(gameID, envelope)
    H-->>C: SSE: full event (game stream) / summary (Live stream)
    R->>R: sleep(displayDelay(event))
  end
  R->>DB: write final box score & stats (transaction)
  R->>S: GameFinished(result)
```

---

## 5. Domain Model

### 5.1 Rating scale

All hidden attributes are integers **1–100** (50 = league average). Visible ratings are derived and also 1–100. Keep attribute definitions in one registry (`internal/domain/attributes.go`) so new hidden stats can be added in one place.

### 5.2 Player

```go
type Player struct {
    ID         PlayerID
    FirstName  string
    LastName   string
    Nickname   string            // used in narration occasionally
    Bats       Hand              // L, R, S (switch)
    Throws     Hand              // L, R
    Positions  []PositionRating  // eligible positions + proficiency 1-100
    Attrs      Attributes        // hidden attributes (below)
    Pitches    []PitchType       // repertoire for pitchers (below)
    Abilities  []AbilityRef      // IDs + params
    Traits     Traits            // tendencies, e.g. pull%, groundball%, aggressiveness
    Condition  Condition         // fatigue, morale; mutable across a season
}
```

#### Hidden attributes (initial set)

| Group | Attribute | Used for |
|---|---|---|
| **Hitting** | `Contact` | Probability of making contact when swinging |
| | `Power` | Exit velocity mean |
| | `Eye` (plate discipline) | Swing decisions on balls vs strikes |
| | `AvoidK` | Fouling off two-strike pitches |
| | `Gap` | Line-drive tendency / extra-base hit share |
| | `VsLHP`, `VsRHP` | Platoon split adjustment (-15..+15 range) |
| | `Bunting` | Sacrifice/bunt success |
| | `Clutch` | Small boost in high-leverage situations |
| **Running** | `Speed` | Home-to-first time, outfield coverage |
| | `BaseRunning` (instincts) | Extra-base decisions, tag-ups, avoiding outs |
| | `Stealing` | Jump and steal success |
| **Fielding** | `Range` | Fielder movement speed/coverage |
| | `Reaction` | Time before fielder starts moving |
| | `Hands` (glove) | Converting reachable balls into outs; error rate |
| | `ArmStrength` | Throw velocity |
| | `ArmAccuracy` | Throwing error rate, cut-down accuracy |
| | `Framing`, `Blocking` (catchers) | Stolen strikes; passed balls / wild pitches |
| **Pitching** | `Velocity` | Fastball speed band |
| | `Movement` | Weak contact, whiffs |
| | `Control` | Strike-zone rate, walk rate, HBP |
| | `Stamina` | Pitches before fatigue |
| | `Composure` | Performance with runners on / high leverage |
| | `Holding` | Holding runners, pickoff success |
| **General** | `Durability` | Fatigue recovery (and injuries later) |
| | `Consistency` | Variance of day-to-day performance |
| | `Leadership` | Team morale effects (hook-driven) |

#### Pitch repertoire

```go
type PitchType struct {
    Kind    PitchKind // FourSeam, Sinker, Cutter, Slider, Curve, Changeup, Splitter, Knuckle
    Grade   int       // 1-100 quality
    Usage   float64   // base selection weight
    VeloOff float64   // mph relative to fastball (e.g. -8 for changeup)
}
```

#### Visible ratings (derived)

Computed by `ratings.Derive(attrs)` with weights defined in config (YAML) so they can be tuned without code changes. Example:

| Visible | Formula (weights sum to 1) |
|---|---|
| **Batting** | 0.30·Contact + 0.25·Power + 0.20·Eye + 0.15·Gap + 0.10·AvoidK |
| **Power** | 0.80·Power + 0.20·Gap |
| **Running** | 0.50·Speed + 0.30·BaseRunning + 0.20·Stealing |
| **Fielding** | 0.30·Range + 0.20·Reaction + 0.30·Hands + 0.10·ArmStrength + 0.10·ArmAccuracy (position-weighted, e.g. SS weights Range higher) |
| **Catching** (C only) | 0.35·Framing + 0.30·Blocking + 0.20·ArmStrength + 0.15·ArmAccuracy |
| **Pitching** | 0.25·Velocity + 0.30·Movement + 0.30·Control + 0.15·best pitch grade |
| **Stamina** | Stamina |
| **Overall** | Position-specific blend |

Visible ratings are **display-only**; the engine always uses hidden attributes. The API never exposes hidden attributes to non-admin clients (enforced by separate DTOs).

### 5.3 Team

```go
type Team struct {
    ID           TeamID
    City, Name   string
    Abbrev       string        // "BCN"
    Colors       [2]string
    LeagueID, DivisionID
    Park         Park
    Roster       []PlayerID    // 26 active
    Lineups      Lineups       // VsRHP, VsLHP: 9 slots {PlayerID, Position}
    Rotation     []PlayerID    // 5 starters, rotation pointer persisted
    Bullpen      Bullpen       // Closer, Setup, Middle, Long
    Strategy     Strategy      // manager tendencies
}

type Park struct {
    Name                  string
    Dimensions            FenceProfile // distance & wall height by spray angle
    HRFactor, HitFactor   float64
    Climate               Climate      // base rain probability, temperature range
    Dome                  bool         // disables weather events
}

type Strategy struct {
    StealAggression   int // 1-100
    BuntTendency      int
    HookQuickness     int // how fast starter is pulled
    IntentionalWalks  bool
    DefensiveShift    int
}
```

### 5.4 Game state (inside the engine)

```go
type GameState struct {
    Inning     int
    Half       Half          // Top, Bottom
    Outs       int
    Balls, Strikes int
    Bases      [3]*RunnerRef // 1B, 2B, 3B (nil = empty); RunnerRef includes responsible pitcher
    Score      [2]int        // away, home
    LineScore  [2][]int
    BatterIdx  [2]int        // next lineup slot per team
    Defense    [2]Alignment  // position -> PlayerID
    Pitcher    [2]PitcherState // ID, pitch count, fatigue, batters faced
    Weather    Weather
    Modifiers  []ActiveModifier
    Flags      map[string]any  // hook-scoped state (e.g. "rainDelayCount")
    Seq        int64           // next event sequence number
}
```

### 5.5 Rules to support

**MVP:** 9 innings, extra innings, walk-off endings (home team doesn't bat in bottom 9th if leading), balls/strikes/fouls (foul with two strikes = no strike), walks, strikeouts, HBP, singles/doubles/triples/HRs, ground outs, fly outs, line outs, pop outs, force outs, runner advancement, sacrifice flies/tag-ups, double plays, errors, designated hitter (universal DH).
**Phase 2:** stolen bases & caught stealing, pickoffs, wild pitches/passed balls, bunts, intentional walks, pitching changes & pinch hitters, extra-inning automatic runner (configurable), infield fly rule, rain-shortened official games (5 innings).

---

## 6. Simulation Engine

### 6.1 API shape

```go
package engine

type Setup struct {
    GameID     string
    Seed       uint64
    Away, Home TeamSnapshot   // immutable copies taken at game start
    Park       Park
    Rules      RuleSet
    Hooks      []hooks.Hook   // global + ability hooks resolved by runner
    Version    string         // engine version, stored with the game
}

type Game struct { /* unexported state */ }

func New(setup Setup) (*Game, error)
// Next advances the simulation by one "beat" and returns the events produced.
// Returns io.EOF-like sentinel ErrGameOver when finished.
func (g *Game) Next() ([]Event, error)
func (g *Game) State() GameState // read-only copy
```

`Next()` producing a small batch (typically one pitch and its consequences) keeps the runner simple: it narrates and paces each event in the batch individually.

### 6.2 Resolution pipeline (one pitch)

```
BeforePitch hooks
 ├─ Pre-pitch actions: steal attempt? pickoff? mound visit? pitching change?
 ├─ Pitch selection: pitcher picks PitchKind (repertoire × count × batter) and intent (zone / edge / chase)
 ├─ Pitch execution: actual location = intent + noise(Control, fatigue)  →  in-zone? 
 ├─ Batter decision: swing probability = f(in-zone, Eye, count, aggressiveness)
 ├─ If no swing → Ball / CalledStrike (catcher Framing nudges borderline calls) / HBP
 ├─ If swing → contact? = f(Contact vs Movement+Velocity+PitchGrade, location)
 │     ├─ Whiff → SwingingStrike
 │     ├─ Foul (≈ 40–50% of contact, more for AvoidK on 2 strikes)
 │     └─ Fair → BattedBall{ExitVelo, LaunchAngle, SprayAngle}
 └─ AfterPitch hooks
If BattedBall → BallInPlay pipeline (6.4)
Update count → maybe PlateAppearanceEnd (K, BB, HBP, in-play result)
```

### 6.3 Probability toolkit (`internal/engine/prob`)

- **Logistic adjustments:** convert rating differences into probability shifts: `p = sigmoid(logit(base) + k·(batter − pitcher)/50)`. Keeps probabilities in (0,1) and makes league averages tunable via `base`.
- **Log5** (Bill James) for matchup-level rates when needed: `p = (B·P/L) / (B·P/L + (1−B)(1−P)/(1−L))`.
- **Normal / truncated normal** samplers for exit velocity, launch angle, spray.
- **Weighted choice** utility (pitch selection, narration).
- All tunable constants (base rates, k factors, SDs) live in `config/sim.yaml` and are part of the engine version hash.

### 6.4 Ball-in-play model ("physics-lite")

1. **Batted ball:** `ExitVelo ~ N(μ(Power, contact quality, pitch quality), σ)`, `LaunchAngle ~ N(μ(GB/FB tendency), ~25°)`, `Spray ~ N(pull tendency by handedness, σ)`.
2. **Classify:** ground ball (< 10°), line drive (10–25°), fly ball (25–50°), pop-up (> 50°). Contact quality bucket: weak / topped / under / flare / solid / barrel (based on EV + LA).
3. **Trajectory:** compute landing distance and hang time via a simple drag-adjusted projectile formula or a pre-computed lookup table (EV × LA → distance, hang time). Apply park factor & weather (wind, temperature).
4. **Home run check:** distance vs fence profile at that spray angle (+ wall height).
5. **Field coordinates:** home plate = (0,0), feet; landing point = polar(distance, spray).
6. **Fielder race:** for each fielder: `timeToReach = Reaction delay + distance / speed(Range, Speed)`. Fly/liner: catchable if `timeToReach ≤ hangTime + small margin`. Grounder: intercept along the ball path; then `fieldTime + throwTime(ArmStrength, distance to base)` vs runner's time to base (`Speed` → 3.9–4.7 s home-to-first).
7. **Catch/error:** `Hands` determines conversion; `ArmAccuracy` determines throwing errors. Diving/sliding plays flagged when margin is tight (great narration fodder).
8. **Runner advancement:** each runner decides to advance based on `BaseRunning`, outs, ball location, and fielder arm; contested advances resolved by a timing race (possible outfield assist).
9. **Result event(s):** Single/Double/Triple/HR/Out types, `FieldedBy`, `ThrownTo`, `Advance` events, `RunScored` events, `Error` events.

Start with a **simplified lookup-table** version of steps 3–8 for the MVP (zone grid × hit type → out/hit probabilities), then upgrade to the full fielder race. The event schema is identical in both, so the frontend and narration are unaffected.

### 6.5 Fatigue & substitutions

- Pitcher fatigue increases per pitch (more in high-stress innings); reduces Velocity/Control/Movement past a Stamina-based threshold.
- Manager AI (`internal/engine/manager`) decides pulling pitchers (pitch count, runs allowed, fatigue, `HookQuickness`), bullpen choice by role/leverage, pinch hitting (phase 2), intentional walks.
- Across games: starters need 4 game-days rest; relievers track recent appearances. This lives in the league layer and is passed in via `TeamSnapshot` availability flags.

### 6.6 RNG streams

```go
type RNG struct{ root uint64 }
func (r RNG) Stream(name string) *rand.Rand // PCG seeded with hash(root, name)
```

Streams: `pitch`, `swing`, `contact`, `battedball`, `fielding`, `running`, `manager`, `narration`, `hook:<hookID>`. Each hook gets its own stream so adding/removing a hook only changes its own rolls (though its *effects* may legitimately change downstream outcomes).

---

## 7. Event Model

### 7.1 Envelope (wire + storage format)

```json
{
  "gameId": "2026-S1-G0457",
  "seq": 183,
  "type": "ball_in_play",
  "category": "play",
  "importance": 2,
  "simTime": { "inning": 6, "half": "top", "pitchOfPA": 4 },
  "payload": {
    "batterId": "p_1042", "pitcherId": "p_2210",
    "exitVelo": 103.4, "launchAngle": 18.2, "spray": -22.5,
    "hitType": "line_drive", "quality": "solid",
    "zone": "left_center_gap", "fielderId": "p_3307"
  },
  "state": {
    "inning": 6, "half": "top", "outs": 1, "balls": 1, "strikes": 2,
    "bases": ["p_1001", null, null], "score": { "away": 3, "home": 2 },
    "batterId": "p_1042", "pitcherId": "p_2210"
  },
  "narration": "Rivera turns on a 1-2 slider and lines it hard into the left-center gap!",
  "displayMs": 2500,
  "source": "engine",
  "tags": ["rbi_opportunity", "two_strikes"]
}
```

- `source`: `engine`, `hook:<id>`, or `ability:<id>` — lets analysis isolate custom events.
- `importance`: 0 (routine pitch) … 3 (home run, game end) — drives pacing and UI highlighting.
- `state` is the state **after** the event → late joiners and replays never need to recompute.

### 7.2 Event type catalog (initial)

| Category | Types |
|---|---|
| Game flow | `game_start`, `lineups_announced`, `weather_report`, `inning_start`, `inning_end`, `game_end`, `game_suspended`, `game_resumed` |
| At-bat | `plate_appearance_start` (batter steps in), `pitching_change`, `defensive_change`, `pinch_hitter`, `mound_visit` |
| Pitch | `pitch` (with result: `ball`, `called_strike`, `swinging_strike`, `foul`, `in_play`, `hbp`), `pickoff_attempt` |
| Ball in play | `ball_in_play`, `fielded`, `throw`, `catch`, `error`, `diving_play` |
| Outcomes | `strikeout`, `walk`, `hit` (single/double/triple), `home_run`, `out` (ground/fly/line/pop/force/tag/DP), `sacrifice` |
| Running | `runner_advance`, `run_scored`, `stolen_base`, `caught_stealing`, `wild_pitch`, `passed_ball` |
| Custom | `custom` (with `subtype`, e.g. `rain_delay`, `crowd_roar`, `ability_triggered`) |

Each type has a Go struct implementing `Payload` and a JSON schema documented in `docs/events.md`. **Event schema changes are versioned** (`schemaVersion` on the game record).

---

## 8. Hooks, Modifiers, Abilities & Random Events

### 8.1 Phases

```
GameStart → InningStart → PlateAppearanceStart → BeforePitch → PitchResolved
→ ContactMade → BallInPlay → FieldingAttempt → PlayResolved → RunScored
→ PlateAppearanceEnd → InningEnd → GameEnd
```

Plus `OnEvent(type)` — fires after any event of a given type is emitted (useful for "every time X happens…").

### 8.2 Hook interface

```go
package hooks

type Phase int

type Hook interface {
    ID() string
    Phases() []Phase
    Priority() int                  // lower runs first; ties broken by ID (determinism)
    Handle(hc *Context) error
}

type Context struct {
    Phase    Phase
    State    engine.ReadOnlyState     // never mutate directly
    Event    *engine.Event            // event that triggered this (if any)
    Actors   Actors                   // batter, pitcher, fielder, runner involved
    RNG      *rand.Rand               // this hook's own stream
    // capabilities
    Emit        func(engine.CustomEvent)            // inject an event (narrated like any other)
    AddModifier func(engine.Modifier)               // temporary stat changes
    SetFlag     func(key string, v any)             // hook-scoped persistent state
    Interrupt   func(engine.Interruption)           // e.g. suspend game, rain delay
    Override    func(engine.OutcomeOverride) bool   // limited, validated outcome changes
}
```

Rules for hooks (enforced by engine):
- Hooks **cannot** mutate state directly; they request changes through capabilities, which the engine validates (e.g. cannot set outs to 4).
- Max injected events per phase invocation (guard against infinite loops); hooks triggered by custom events have a recursion depth limit.
- Hook panics are recovered, logged, and the hook disabled for the rest of the game (game continues).

### 8.3 Modifiers

```go
type Modifier struct {
    ID        string
    Target    Target        // {Who: PlayerID | TeamSide | All, Attr: "Contact"}
    Op        Op            // Add, Multiply, Set (clamped 1..100)
    Amount    float64
    Duration  Duration      // ThisPitch, ThisPA, ThisInning, ThisGame, UntilRemoved, NEvents(n)
    Condition string        // optional expr evaluated each time it would apply
    Source    string        // "ability:clutch", "weather:rain"
    Stacking  StackRule     // Stack, Replace, Max
}
```

Engine computes **effective attributes** = base attributes → apply active modifiers (ordered: Add, then Multiply, then Set; then clamp). Every roll reads effective attributes, never raw ones. The applied modifiers can be included in event payloads in debug mode for analysis.

### 8.4 Abilities

Two implementation styles, same registry:

**A) Data-driven (YAML + expr)** — for most abilities:

```yaml
- id: clutch_gene
  name: "Clutch Gene"
  description: "+12 Contact with runners in scoring position after the 6th inning."
  owner: batter
  trigger: PlateAppearanceStart
  condition: "state.Inning >= 7 && state.RunnersInScoringPosition && actor.IsBatter"
  effects:
    - modifier: { attr: Contact, op: add, amount: 12, duration: ThisPA }
  narration_key: ability.clutch_gene.trigger    # optional flavor line
  proc_chance: 1.0

- id: moonshot
  name: "Moonshot"
  owner: batter
  trigger: OnEvent(home_run)
  condition: "event.Distance >= 440"
  proc_chance: 0.25
  effects:
    - emit: { subtype: crowd_frenzy, narration_key: custom.crowd_frenzy }
    - modifier: { target: team, attr: Clutch, op: add, amount: 5, duration: ThisInning }
```

**B) Code abilities** — for complex logic, implemented in Go and registered by ID:

```go
func init() { abilities.Register("ice_veins", NewIceVeins) }
```

Ability examples to ship with v1: *Clutch Gene*, *Speed Demon* (better jumps on steals), *Human Vacuum* (infield range boost on grounders), *Cannon Arm* (outfield assists), *Strikeout Artist* (+Movement with 2 strikes), *Workhorse* (slower fatigue), *Rain Lover* (bonus during rain), *Rattled* (negative ability: −Control after an error behind him), *Moonshot*.

### 8.5 Random / global game events

Implemented as global hooks registered for all games (configurable per season):

| Event | Mechanic |
|---|---|
| **Rain** | At `GameStart`: probability from park climate (default 5%, 0% if dome). If triggered, choose start inning, intensity. Effects: −Hands/−ArmAccuracy modifiers, `rain_delay` custom events (pacing pauses), possible suspension; if ≥ 5 innings complete and rain persists → game called (official). |
| **Wind** | Carry modifier on fly-ball distance (in/out, by direction). |
| **Heat wave** | Faster pitcher fatigue. |
| **Crowd surge** | Home team small Clutch bonus after a lead change late in game. |
| **Animal on field / fan interference / power outage** | Flavor-only custom events with short delays (low probability). |

### 8.6 Hook lifecycle

The runner builds a game's hook list: global hooks (from season config) + ability hooks (from roster snapshot) + test/debug hooks. The list (IDs + versions) is stored on the game record so replays reconstruct the same set.

---
## 9. Narration (Flavor Text) System

### 9.1 Design

- **Input:** domain event + state + actor info (names, nicknames, handedness) + context tags.
- **Output:** one line of text (occasionally two: action + color commentary).
- **Deterministic:** uses the `narration` RNG stream; re-rendering a stored game with the same template version reproduces the text.
- **Lives outside the engine** so templates evolve independently. Stored narration is the text *as broadcast*; re-narration is possible later from structured payloads.

### 9.2 Context tags (computed by narrator)

`hit_type` (grounder, liner, fly, popup), `quality` (weak, topped, flare, solid, barrel), `direction` (pull/center/oppo), `zone` (see below), `count` (`0-2`, `3-2`, …), `situation` (`bases_loaded`, `risp`, `two_outs`, `late_close`, `walkoff_chance`), `milestone` (first hit, 3rd K of inning), `margin` (diving play, close play at plate), `weather`.

**Field zones from spray angle + distance:** `left_line`, `left_field`, `left_center_gap`, `center`, `right_center_gap`, `right_field`, `right_line`, `third_base_hole`, `shortstop_hole`, `up_the_middle`, `second_base_hole`, `first_base_line`, `infield_in`, `warning_track`, `deep`, `upper_deck`, etc.

### 9.3 Template format

```yaml
# content/narration/hits.yaml
- key: hit.double
  when: { quality: [solid, barrel], zone: [left_center_gap, right_center_gap] }
  weight: 3
  text:
    - "{{.Batter}} drives one into the {{.ZoneText}}! It rolls to the wall — {{.Batter.Last}} cruises into second."
    - "Smoked! {{.Batter.Last}} splits the outfielders and that's a stand-up double."
- key: out.flyout
  when: { quality: [weak, under], zone: [center] }
  text:
    - "{{.Batter.Last}} gets under it — a lazy fly to center. {{.Fielder.Last}} camps under it. One away."
    - "Routine fly ball to center, {{.Fielder.Last}} squeezes it."
- key: pitch.called_strike
  when: { count_after: ["0-2", "1-2", "2-2", "3-2"] }  # count after pitch has 2 strikes
  text:
    - "{{.Pitch.Kind}} on the black, {{.Batter.Last}} freezes — {{.Count}}."
```

### 9.4 Selection algorithm

1. Find all templates for the event key whose `when` filters match the tags.
2. Score by specificity (more matched filters = more specific); prefer the most specific tier.
3. Weighted random choice within the tier, **penalizing lines used in the last N (e.g. 20) events** of this game to avoid repetition.
4. Render with `text/template` and helper functions (`ordinal`, `mph`, `pitchName`, `possessive`).
5. Fallback generic template per event type (guaranteed coverage; a test asserts every event type has a fallback).

### 9.5 Content scope for v1

At least 5 variants for every common event (pitches, outs by type, each hit type), 10+ for home runs and strikeouts; commentator "color" lines on milestones (first hit of game, immaculate inning, no-hitter through 6). Templates in YAML under `content/narration/`, validated on startup (template parse + placeholder check), hot-reload in dev mode.

---

## 10. Game Runner & Pacing

### 10.1 Responsibilities

- Load game setup (rosters snapshot, seed, hooks) and create the engine.
- Loop: `engine.Next()` → narrate → assign `displayMs` → append to buffer → publish to hub → wait.
- Flush event buffer to Postgres every 20 events or 5 seconds, and at inning end (use `COPY`).
- On game end: persist final state, box score, player game lines, standings deltas in one transaction.
- Expose control: `Pause`, `Resume`, `SetSpeed(multiplier)`, `Abort`.

### 10.2 Pacing

`displayMs` per event, from config:

| Event | Default |
|---|---|
| pitch (ball/strike/foul) | 1000 ms |
| ball in play → result | 1500 ms + 1000 ms for importance ≥ 2 |
| home run, game end | 3000 ms |
| inning end / pitching change | 2500 ms |
| rain delay (custom) | as specified by hook |

The runner uses a `time.Timer` (not `time.Sleep`) so it stays responsive to context cancellation and control messages. Global speed multiplier per season (e.g. `1.0` live, `0` fast mode for backfills/tests).

### 10.3 Modes

- **Live:** paced, broadcast, persisted (default for season games).
- **Fast:** unpaced, persisted, not broadcast (backfills, catch-up after downtime, calibration with persistence).
- **Headless:** unpaced, not persisted — CLI (`simcli`) for testing and calibration.

### 10.4 Crash recovery

Because games are deterministic: on startup, the scheduler finds games with status `in_progress`, reads the last persisted `seq`, re-creates the engine from the stored setup and runs it in fast mode up to `seq` (verifying event types match — a mismatch flags a determinism bug), then continues live. Viewers' `EventSource` connections reconnect automatically and receive a fresh snapshot (Live stream) or resume from `Last-Event-ID` (game stream).

### 10.5 Concurrency model

One goroutine per live game. A `runner.Manager` owns all runners, keyed by game ID, with a bounded semaphore (`maxConcurrentGames`, e.g. 50). Runners communicate with the hub through a non-blocking publish (hub buffers per subscriber; slow clients are disconnected, not the game; their browser reconnects and gets a snapshot).

---

## 11. Real-Time Delivery (Server-Sent Events)

### 11.1 Why SSE

Viewers are spectators: data only flows from server to browser. SSE fits that exactly:

- Plain HTTP (`Content-Type: text/event-stream`); works through proxies and load balancers; testable with `curl -N`.
- The browser's `EventSource` reconnects automatically and sends `Last-Event-ID`, which maps directly onto the event `seq`.
- Go needs only the standard library (`http.Flusher` / `http.ResponseController`).
- Anything the browser needs to *ask* for (schedules, box scores, replays, admin actions) is a normal REST call.

Constraint to respect: over HTTP/1.1, browsers allow only ~6 concurrent connections per domain (shared across tabs). Therefore (a) **production serves HTTP/2**, and (b) the Live Board uses **one multiplexed stream for all games**, never one stream per game.

*Revisit only if* viewers later need high-frequency real-time input (e.g. managing a team pitch by pitch, chat). Even then, SSE for output + REST POST for commands is usually enough.

### 11.2 Endpoints

| Endpoint | Purpose | Payload | Reconnect behavior |
|---|---|---|---|
| `GET /api/v1/stream/live` | **Live Board**: every active game on one connection | Compact **summary** per event (11.4) | Fresh snapshot of all active games on every (re)connect; no `Last-Event-ID` resume |
| `GET /api/v1/stream/games/{id}` | **Single-game view**: one game in full detail | Full **envelope** (section 7.1) | SSE `id` = event `seq`; resumes from `Last-Event-ID` (ring buffer, DB fallback) |

Optional filter for later: `GET /api/v1/stream/live?games=a,b,c` (e.g. "my favorite teams" board). Same handler, filtered subscription.

### 11.3 SSE message types

| `event:` | Stream | Meaning |
|---|---|---|
| `snapshot` | both | Live: array of all active games (state + last ~5 narration lines each) plus upcoming slot info. Game: current state + last 50 full events. Always the first message after connecting. |
| `play` | both | One game event (summary on Live, full envelope on game stream). |
| `game_start` | both | A game went live: Live Board adds a tile (with lineups/starting pitchers summary). |
| `game_end` | both | Final state; Live Board marks the tile "Final". |
| `slot` | live | Next game-day slot info (start time, matchups) for the countdown between rounds. |
| *comment* `: keepalive` | both | Sent every ~20 s so proxies don't close idle connections. |

Each message also sets `retry: 3000` once at the start so browsers reconnect after ~3 s.

### 11.4 Live stream summary payload

Compact keys keep bandwidth low (~15 games × ~1 event/sec ≈ 15 messages/sec ≈ 4–6 KB/s per viewer):

```
event: play
data: {"g":"S1-G0457","seq":183,"t":"hit","imp":2,"txt":"Rivera lines one into the left-center gap!","s":{"inn":6,"half":"T","b":1,"st":2,"o":1,"bases":[1,0,0],"score":[3,2],"bat":"Rivera","pit":"Okafor","pc":78}}
```

| Key | Meaning |
|---|---|
| `g` | game ID |
| `seq` | per-game sequence (client dedupes per game) |
| `t` | event type |
| `imp` | importance 0–3 (drives tile highlight and "Around the League" ticker) |
| `txt` | narration |
| `s` | minimal state: inning, half, balls, strikes, outs, bases occupied, score [away, home], batter & pitcher display names, pitch count |

The summary is produced by a pure projection function `realtime.Summarize(Envelope) Summary`, unit-tested and versioned alongside the event schema. A TypeScript type mirrors it.

**Full game stream** messages use the full envelope from section 7.1 with `id: <seq>`.

### 11.5 Reconnect & ordering rules

- **Live stream:** no resume. Every (re)connect gets a full `snapshot` then live `play` events. Events for different games interleave; ordering is only guaranteed *within* a game. The client applies an event only if `seq > lastSeq[gameId]`, which also handles overlap between snapshot and live events.
- **Game stream:** server reads `Last-Event-ID`, replays from the game's in-memory ring buffer (last ~500 events) or falls back to the DB; if the gap is larger than the replay limit, it sends a `snapshot` instead.
- Client detects a gap (`seq > lastSeq + 1` on the game stream) → closes and reopens the `EventSource` to force a resume.

### 11.6 Hub design (Go)

```go
type Hub struct {
    mu     sync.RWMutex
    games  map[string]*GameTopic      // per-game: full envelopes
    live   *LiveTopic                 // all games: summaries
}

type GameTopic struct {
    subs  map[*Subscriber]struct{}
    ring  *ring.Buffer[[]byte]        // pre-encoded SSE frames, indexed by seq
    state GameState
}

type LiveTopic struct {
    subs   map[*Subscriber]struct{}
    latest map[string]LiveGameView    // gameID -> state + recent lines (for snapshots)
}

type Subscriber struct {
    C chan []byte                     // bounded (e.g. 256); full => disconnect
}

// Publish is called by runners. Each event is encoded ONCE per topic:
// the full frame for the game topic, the summary frame for the live topic.
// The same []byte is then sent to every subscriber.
func (h *Hub) Publish(env Envelope)
func (h *Hub) SubscribeGame(gameID string, lastSeq int64) (*Subscriber, [][]byte /*backlog or snapshot*/, error)
func (h *Hub) SubscribeLive(filter []string) (*Subscriber, []byte /*snapshot frame*/)
func (h *Hub) Unsubscribe(*Subscriber)
```

Handler sketch:

```go
func (a *API) streamLive(w http.ResponseWriter, r *http.Request) {
    rc := http.NewResponseController(w)
    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("X-Accel-Buffering", "no") // disable nginx buffering

    sub, snapshot := a.hub.SubscribeLive(splitGames(r.URL.Query().Get("games")))
    defer a.hub.Unsubscribe(sub)

    fmt.Fprint(w, "retry: 3000\n\n")
    w.Write(snapshot)
    rc.Flush()

    keepalive := time.NewTicker(20 * time.Second)
    defer keepalive.Stop()
    for {
        select {
        case <-r.Context().Done():
            return
        case frame, ok := <-sub.C:
            if !ok { return } // hub dropped a slow subscriber
            w.Write(frame)
            rc.Flush()
        case <-keepalive.C:
            fmt.Fprint(w, ": keepalive\n\n")
            rc.Flush()
        }
    }
}
```

Server settings: disable `WriteTimeout` for stream routes (use `http.ResponseController.SetWriteDeadline` per write instead), and make graceful shutdown close all subscriber channels.

### 11.7 Capacity

v1 target: 15 concurrent games, 500+ concurrent viewers on one instance. Per event: 2 encodes (full + summary) regardless of viewer count; fan-out is a byte-slice send per subscriber. Each SSE viewer costs one goroutine and one buffered channel.

### 11.8 Scaling path

v1: in-process hub. Later: runners publish to **NATS** (or Redis pub/sub) subjects `game.<id>`; each API instance runs its own hub fed from NATS and serves SSE to its own viewers. Game-stream resume falls back to the DB (or NATS JetStream). SSE also works behind a CDN/edge that supports streaming responses.

---

## 12. Persistence & Game Logs

### 12.1 Schema (PostgreSQL)

```sql
-- reference data
players(id PK, first_name, last_name, nickname, bats, throws, created_at)
player_attributes(player_id FK, version int, attrs jsonb, visible jsonb, valid_from timestamptz, PRIMARY KEY(player_id, version))
player_pitches(player_id FK, kind, grade, usage, velo_off)
abilities(id PK, name, description, kind 'data'|'code', definition jsonb, version)
player_abilities(player_id FK, ability_id FK, params jsonb)
leagues(id PK, name), divisions(id PK, league_id FK, name)
teams(id PK, city, name, abbrev, colors jsonb, division_id FK, park jsonb, strategy jsonb)
roster_entries(team_id FK, player_id FK, season_id FK, role, active bool)
lineups(team_id FK, season_id FK, vs_hand, slots jsonb)        -- [{player_id, position}]
rotations(team_id FK, season_id FK, order jsonb, next_index int)

-- seasons & games
seasons(id PK, name, config jsonb, status, starts_at, ends_at)
games(id PK, season_id FK, game_day int, away_team_id, home_team_id,
      scheduled_at timestamptz, status 'scheduled'|'in_progress'|'final'|'suspended'|'postponed',
      seed bigint, engine_version text, schema_version int, hooks jsonb,
      setup_snapshot jsonb,         -- full rosters/attributes/park used
      final_state jsonb, away_score int, home_score int, innings int,
      started_at, ended_at)

-- the game log (append-only)
game_events(game_id FK, seq int, type text, source text, importance smallint,
            inning smallint, half char(1), payload jsonb, state jsonb, narration text,
            created_at timestamptz, PRIMARY KEY (game_id, seq))
  PARTITION BY LIST (season_id) or RANGE(created_at)   -- optional; ~2M rows/season

-- derived stats (written at game end)
batting_lines(game_id, player_id, team_id, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf, …)
pitching_lines(game_id, player_id, team_id, outs, h, r, er, bb, so, hr, pitches, strikes, decision)
fielding_lines(game_id, player_id, position, po, a, e, dp)
standings(season_id, team_id, w, l, rs, ra, streak, last10 jsonb)    -- updated per game
-- season aggregates as materialized views refreshed periodically
mv_season_batting, mv_season_pitching
```

Indexes: `game_events(game_id, seq)` (PK), `game_events(type)` partial indexes for common analysis, GIN on `payload` only if needed, `games(season_id, scheduled_at)`, `games(status)`.

### 12.2 Volume estimate

~500–700 events/game × 2,430 games ≈ **1.2–1.7M events/season**, ~1–2 KB each ⇒ ~2–3 GB with indexes. Comfortable for a single Postgres instance.

### 12.3 Analysis exports

- `cmd/export`: dump a season's `game_events` to **Parquet** (via `parquet-go`) for DuckDB/pandas analysis.
- Stats are always recomputable from the event log (`cmd/recompute-stats`) — the event log is the source of truth.

---

## 13. League & Season Scheduling

### 13.1 Season math (default config)

- 30 teams, 2 leagues × 3 divisions, 162 games per team ⇒ **2,430 games**.
- Organize into **162 game-days**; each game-day has 15 games played concurrently.
- 7 days = 168 hours ⇒ **one game-day per hour** fits (162 slots + 6 hours buffer for rain-outs/doubleheaders).
- A paced game ≈ 450–650 events ≈ **10–15 minutes** live, leaving ~45 minutes between game-days for buffer, postponed games and standings recaps.
- Peak concurrency: 15 live games (trivial for Go). All values configurable: `teams`, `gamesPerTeam`, `seasonDuration`, `slotLength`, `paceMultiplier`.

### 13.2 Schedule generation (`internal/league/schedule`)

1. Generate series (2–4 games) between opponents with weights: division opponents most, league next, interleague least.
2. Balance home/away (81/81) and avoid >2 consecutive "off days" or very long road trips (soft constraints, greedy + repair or simulated annealing).
3. Assign series to game-days so each team plays exactly once per game-day (with optional off days if teams count/gamesPerTeam requires).
4. Assign `scheduled_at` = season start + gameDay × slotLength (+ small stagger, e.g. 0–5 min, so all 15 don't start in the same second).
5. Generate per-game seeds from season seed: `seed = hash(seasonSeed, gameID)`.

Validation tests: each team plays exactly `gamesPerTeam`, home/away balance within ±1, no team twice in a game-day.

### 13.3 Scheduler service

- Polls DB (every 10 s) or uses timers for next due games; starts runners for games whose time arrived (bounded concurrency).
- Before starting: picks starting pitcher (rotation pointer, skip if not rested), applies lineup vs pitcher handedness, records availability of relievers (fatigue from recent game-days), snapshots everything into `setup_snapshot`.
- After `game_end`: updates standings, rotation pointer, pitcher rest, player `Condition` (fatigue/morale); the hub emits `game_end` and, when a game-day finishes, a `slot` message announcing the next round.
- Rain-outs (`postponed`): reschedule into a buffer slot / doubleheader.
- Admin controls: start/pause season, adjust speed, force-run a game, run remaining games in fast mode.

### 13.4 Postseason (stretch)

Bracket generation from standings; same runner pipeline.

---

## 14. REST API

Base path `/api/v1`. JSON. Admin routes require `Authorization: Bearer <ADMIN_TOKEN>`.

| Method | Path | Description |
|---|---|---|
| GET | `/teams` | List teams (with visible summary) |
| GET | `/teams/{id}` | Team detail, roster with visible ratings, lineup, rotation |
| GET | `/players/{id}` | Player detail: visible ratings, abilities, season stats, game log |
| GET | `/players?team=&position=&sort=` | Search/filter players |
| GET | `/seasons` / `/seasons/{id}` | Season info & config |
| GET | `/seasons/{id}/schedule?date=&team=` | Schedule |
| GET | `/seasons/{id}/standings` | Standings |
| GET | `/seasons/{id}/leaders?stat=hr` | Stat leaders |
| GET | `/games/live` | Currently live games |
| GET | `/games/{id}` | Game metadata, final state, line score |
| GET | `/games/{id}/events?after=&limit=` | Paginated event log (replay) |
| GET | `/games/{id}/boxscore` | Box score |
| POST | `/admin/seasons` | Create season (generate league/schedule) |
| POST | `/admin/seasons/{id}/start` · `/pause` · `/resume` | Season control |
| POST | `/admin/games/{id}/run?mode=live|fast` | Run a single game |
| POST | `/admin/exhibition` | Ad-hoc game between two teams (great for dev/demo) |
| GET | `/admin/players/{id}/attributes` | Hidden attributes (admin only) |
| GET | `/healthz`, `/readyz`, `/metrics` | Ops |

Error format: `{ "error": { "code": "not_found", "message": "…" } }`. Pagination: cursor-based on `seq` for events, `limit/offset` elsewhere.

---

## 15. Frontend (Vue)

### 15.1 Views

| Route | View | Contents |
|---|---|---|
| `/` | **Live Board** | **All active games on one page**, fed by the single Live stream. A responsive grid of game tiles plus an "Around the League" ticker of big plays; between rounds shows finals and a countdown to the next slot; side panel with standings snippet and leaders. Click a tile → Live Game. (Details in 15.3.) |
| `/games/:id` | **Live Game** | Scorebug (teams, score, inning arrow, B-S-O lights), **base diamond SVG** with runners, current batter card (today's line, season AVG/HR, visible ratings), current pitcher card (pitch count, ERA), **play-by-play feed** (newest first, importance-based styling, inning separators), line score, toggle to box score, spray chart of balls in play. |
| `/games/:id/replay` | **Replay** | Same component in replay mode: load events via REST, play/pause, speed 1×/2×/5×/10×, scrub by inning. |
| `/schedule` | Schedule | By game-day / by team. |
| `/standings` | Standings | Divisions, GB, streak, last 10. |
| `/teams/:id` | Team | Roster with visible ratings, lineup, rotation, team stats. |
| `/players/:id` | Player | Bio, visible ratings (bars/radar), abilities with descriptions, season stats, game log. |
| `/leaders` | Leaders | Stat leaderboards. |
| `/admin` | Admin | Season controls, exhibition game launcher, runner status. |

### 15.2 Key frontend architecture

- `src/realtime/sse.ts` — thin wrapper around `EventSource`: typed listeners per `event:` name, connection status (`connecting` / `open` / `reconnecting`), JSON parsing, and closing on unmount.
- `useLiveStream()` composable → opens **one** `EventSource` to `/api/v1/stream/live` and feeds `useLiveBoardStore`. Only one instance per tab (shared via the store, not opened per tile).
- `useGameStream(gameId)` composable → opens `/api/v1/stream/games/{id}`; dedupes by `seq`, detects gaps and reopens the connection to force a `Last-Event-ID` resume.
- `useLiveBoardStore` (Pinia): `Map<gameId, TileState>` (state, last few narration lines, status `live`/`final`), a capped big-plays ticker list, and next-slot info. A reducer applies `snapshot` / `play` / `game_start` / `game_end` / `slot`, ignoring events with `seq <= lastSeq[gameId]`.
- `useGameStore` (Pinia) per game; **the same store powers live and replay** (replay feeds stored events through a client-side pacer).
- Components: `LiveBoard`, `GameTile`, `MiniDiamond`, `BigPlaysTicker`, `NextSlotCountdown`, `Scorebug`, `CountIndicator`, `BaseDiamond`, `PlayByPlayFeed`, `LineScore`, `BoxScore`, `PlayerCard`, `RatingBar`, `SprayChart`.
- Types generated from OpenAPI (`openapi-typescript`) and hand-written `events.ts` (full envelope) and `liveSummary.ts` (Live stream summary) mirroring the Go types.
- Animations: CSS transitions for runner movement and count lights; subtle highlight for importance ≥ 2 events.
- Accessibility: feed is an ARIA live region (polite), toggleable.

### 15.3 Live Board details

- **Tile contents:** team abbreviations/colors, score, inning + half arrow, balls/strikes/outs lights, mini base diamond, current batter and pitcher (with pitch count), latest 1–2 narration lines.
- **Rendering:** each `GameTile` is its own component reading only its own entry from the store, so an event re-renders only that tile. Vue's update batching handles ~15 updates/sec comfortably; avoid deep watchers over the whole map.
- **Big plays:** events with `imp >= 2` (home runs, lead changes, walk-offs, ability triggers) briefly highlight their tile and are appended to the "Around the League" ticker (capped, newest first).
- **Lifecycle:** `game_start` adds a tile; `game_end` turns it into a "Final" tile that stays until the next round starts. Between rounds, show the finals plus a countdown (`slot` message) to the next game-day.
- **Ordering & layout:** tiles sorted by scheduled start (stable, so tiles don't jump around); responsive grid (1 column on mobile, 3–5 on desktop). Optional "close games first" sort toggle.
- **Connection status:** small indicator showing "Live", "Reconnecting…"; on reconnect the snapshot rebuilds the board without a page refresh.
- **Staggered starts** (0–5 min, section 13.2) keep tiles from updating in lockstep.

---

## 16. Repository Layout

```
baseball-sim/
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
│   │   ├── manager/     # in-game AI decisions
│   │   ├── prob/        # logistic, log5, samplers, weighted choice
│   │   ├── rng/         # seeded streams
│   │   └── events/      # event types & payloads
│   ├── hooks/           # Hook interface, registry, Context, modifiers
│   ├── abilities/       # data-driven loader (YAML+expr) + code abilities
│   ├── gameevents/      # global random events: rain, wind, crowd…
│   ├── narration/       # template loader, tagger, selector, renderer
│   ├── runner/          # game runner, pacer, manager, recovery
│   ├── realtime/        # hub, topics, summary projection, SSE framing
│   ├── league/          # schedule generation, scheduler, standings, rest/fatigue
│   ├── stats/           # box score + stat lines from events
│   ├── store/           # sqlc queries, COPY writer, transactions
│   ├── api/             # HTTP handlers, DTOs, middleware
│   └── config/
├── content/
│   ├── narration/*.yaml
│   ├── abilities/*.yaml
│   └── names/*.txt
├── config/
│   ├── sim.yaml         # probability constants (versioned)
│   └── ratings.yaml     # visible rating weights
├── migrations/
├── queries/             # .sql for sqlc
├── web/                 # Vue 3 + Vite + TS app
├── docs/                # events.md, abilities.md, ADRs
├── deploy/              # Dockerfiles, docker-compose.yml
├── Makefile             # make dev, test, lint, sqlc, migrate, calibrate
└── go.mod
```

Dependency rule: `engine` imports nothing from `runner`, `store`, `realtime`, `api`. `hooks` defines interfaces the engine calls; `abilities`/`gameevents` implement them. Enforce with a `depguard`/`go-arch-lint` check in CI.

---

## 17. Testing, Calibration & Quality

| Kind | What |
|---|---|
| **Unit** | Probability helpers, rating derivation, base-running rules (force plays, tag-ups, DP), count logic, modifier stacking, schedule constraints. |
| **Determinism** | Same seed ⇒ byte-identical event stream (run twice, compare hashes). Run in CI for 100 seeds. |
| **Golden files** | Store event streams for a set of seeds; diffs show behavior changes on purpose (`-update` flag). |
| **Invariants / property tests** | After every event: 0 ≤ outs ≤ 3, balls ≤ 4, strikes ≤ 3, no runner on two bases, runs = Σ `run_scored`, lineup order respected, game ends only legally. Run over 10k random games. |
| **Calibration** | `simcli calibrate --games 20000` with an average-rated league; report vs targets; CI fails if outside tolerance. |
| **Narration** | Every event type has a fallback; every template parses and only uses known fields; no template repeats within N in a sample game. |
| **Integration** | testcontainers Postgres: run a fast-mode game end to end, verify events, box score, standings. |
| **Realtime (SSE)** | Hub tests with fake subscribers (snapshot contents, `Last-Event-ID` resume, ring-buffer fallback to DB, slow-subscriber disconnect, encode-once). `httptest` tests parse the `text/event-stream` output. `Summarize` projection unit tests. Load test: 500 viewers on the Live stream + 100 on game streams with 15 live games. |
| **Frontend** | Vitest for stores/composables (Live Board reducer incl. interleaved games & duplicate `seq`, game feed gap detection) with a mocked `EventSource`. Playwright E2E: open the Live Board, see multiple tiles update; open a game, see the count update; kill and restore the connection, board recovers. |

Calibration targets (MLB-like defaults, tunable): BA ≈ .245, OBP ≈ .315, SLG ≈ .405, K% ≈ 22%, BB% ≈ 8.5%, HR/PA ≈ 3%, BABIP ≈ .290, runs/team/game ≈ 4.4–4.7, pitches/PA ≈ 3.9, errors/game ≈ 0.55, game length ≈ 290–300 pitches. Also check that rating extremes produce sensible spreads (e.g. a 90-Contact hitter ≈ .300+, a 30-Contact ≈ .200).

---

## 18. Observability & Operations

- **Logging:** `slog` JSON with `game_id`, `season_id`, `seq` attributes.
- **Metrics (Prometheus):** live games, events/sec, SSE subscribers (live vs game streams), slow-subscriber disconnects, DB flush latency, engine step latency, games behind schedule.
- **Profiling:** `pprof` behind admin auth.
- **Health:** `/healthz` (process), `/readyz` (DB reachable, scheduler running).
- **Deploy:** Docker Compose (`postgres`, `server`, `web` via Vite dev or embedded build). Production: one container with embedded SPA + managed Postgres. Graceful shutdown: stop scheduler, flush runner buffers, mark in-progress games for recovery.
- **CI (GitHub Actions):** lint, unit + determinism tests, calibration smoke (2k games), sqlc diff check, frontend lint/test/build, Docker build.

---

## 19. Roadmap, Milestones & Backlog

### 19.1 Milestones

| Milestone | Outcome | Epics |
|---|---|---|
| **M1 — Headless game** | `simcli` plays a full game between two generated teams, prints play-by-play + box score; deterministic. | E0, E1, E2, E4 (basic) |
| **M2 — Live in browser** | Admin starts several exhibition games; the Live Board shows all of them updating on one page, and the single-game view shows the detailed paced feed; game log persisted. | E3, E5, E6, E7 |
| **M3 — Depth & flavor** | Full BIP physics-lite, base running, rich narration, hooks/modifiers, abilities, rain. | E2b, E4b, E8, E9, E10 |
| **M4 — Full season** | Generate 30-team league, schedule, run a week-long season with standings, stats, replays. | E11, E12, E13, E14 |

### 19.2 Epics & stories

Story points are rough (Fibonacci). "AC" = acceptance criteria.

#### E0 — Project Foundation
1. **Monorepo scaffold** (2): Go module, `cmd/server`, Vue app via `create-vue` (TS, Router, Pinia, Vitest), Makefile. AC: `make dev` runs both.
2. **Docker Compose** (2): Postgres 16, server, web. AC: `docker compose up` gives working stack.
3. **CI pipeline** (3): golangci-lint, go test, vitest, build. AC: PRs blocked on failure.
4. **Config & logging** (1): env config, slog setup.
5. **Migrations & sqlc setup** (2): goose + sqlc generate in Makefile; first migration.
6. **ADR folder** (1): record decisions D1–D10.

#### E1 — Domain Model & Data Generation
1. **Attribute registry & Player/Team types** (3). AC: attributes enumerated in one place; JSON round-trip.
2. **Visible rating derivation** (3): weights from `ratings.yaml`. AC: unit tests for each rating; position-weighted fielding.
3. **Player generator** (5): archetypes (power hitter, contact SS, ace, reliever…), normal distributions around 50, pitch repertoires, handedness ratios. AC: generated league distributions within expected ranges.
4. **Team generator** (3): 26-man roster with position coverage, lineups vs L/R, rotation, bullpen roles, park with dimensions/climate.
5. **Seed command** (2): `cmd/seed` writes league to DB; idempotent with a seed flag.
6. **DB schema for reference data** (3): players, attributes (versioned), teams, rosters, lineups, parks.

#### E2 — Core Engine (MVP)
1. **RNG streams** (2). AC: same seed ⇒ same sequences; streams independent.
2. **Game state & rules core** (5): innings, halves, outs, count, bases, scoring, walk-off, extra innings, DH. AC: invariant tests pass.
3. **Pitch resolution** (5): pitch selection, location/zone, swing decision, contact/whiff/foul, HBP. AC: calibration of K%, BB% within ±2 pts.
4. **Simplified ball-in-play table** (5): hit type + zone + quality → outcome & fielder; basic runner advancement & force outs; double plays. AC: BA/SLG within tolerance.
5. **Event emission** (3): typed payloads + envelope with post-state. AC: event catalog doc generated/updated.
6. **Basic manager AI** (3): pull starter on pitch count/fatigue, bullpen by role.
7. **Fatigue model** (2).
8. **simcli** (3): run one/N games, print feed + box score, `--seed`.

#### E2b — Engine Depth
1. **Batted-ball generation** (EV/LA/spray) (5).
2. **Trajectory & park fences** (5): lookup table or drag formula; HR detection by spray angle.
3. **Fielder race & catch/error model** (8): positioning, reaction, range, hands, diving flags.
4. **Throws & runner advancement race** (8): extra bases, tag-ups, assists, plays at plate.
5. **Stolen bases, pickoffs, WP/PB** (5).
6. **Bunts, intentional walks, pinch hitters** (5).
7. **Infield fly & rain-shortened official game rules** (3).

#### E3 — Game Runner
1. **Runner loop & pacing** (5): timer-based, `displayMs` by event, speed multiplier, pause/resume/abort. AC: 1 event/sec at 1×; cancellation within 100 ms.
2. **Runner manager & concurrency limit** (3).
3. **Modes: live/fast/headless** (2).
4. **Crash recovery via deterministic fast-forward** (5). AC: kill server mid-game, restart, game continues at same seq with identical events.

#### E4 — Narration
1. **Tagger** (3): zone/direction/quality/situation tags from events. *(M1 basic)*
2. **Template loader & validator** (3): YAML, `text/template`, startup validation.
3. **Selector** (3): specificity tiers, weights, anti-repetition.
4. **Fallback templates for every event type** (2). *(M1)*

#### E4b — Narration Content
1. **Pitch & count lines** (3), 2. **Outs by type/zone** (5), 3. **Hits by type/zone/quality** (5), 4. **HR & strikeout specials** (3), 5. **Situational color & milestones** (5), 6. **Custom event lines (weather, abilities)** (2).

#### E5 — Realtime (SSE)
1. **Hub core** (5): game topics + Live topic, bounded subscriber channels, slow-subscriber disconnect, encode each event once per topic. AC: publishing never blocks a runner; 1 encode per topic per event regardless of viewer count.
2. **Summary projection** (2): `Summarize(Envelope)` + TS type. AC: unit tests for every event type; payload ≤ 400 bytes typical.
3. **Live stream endpoint** `GET /stream/live` (5): snapshot of all active games on connect, `play`/`game_start`/`game_end`/`slot` events, keepalives, `retry`, optional `?games=` filter. AC: curl shows interleaved events from multiple games; reconnect yields full snapshot.
4. **Game stream endpoint** `GET /stream/games/{id}` (5): `id: seq`, `Last-Event-ID` resume from ring buffer with DB fallback, snapshot when gap too large. AC: disconnect/reconnect loses and duplicates no events.
5. **Server config for streaming** (2): no global `WriteTimeout` on stream routes, per-write deadlines, `X-Accel-Buffering`, graceful shutdown closes streams; HTTP/2 enabled behind TLS proxy.
6. **Load test** (2): 500 Live viewers + 100 game-stream viewers, 15 games; record CPU/memory and drop counts.

#### E6 — Persistence
1. **Games & game_events schema** (3).
2. **Buffered COPY event writer** (3). AC: ≥ 5k events/sec insert.
3. **Box score & stat lines from events** (5): pure function `stats.FromEvents`. AC: matches hand-scored sample games.
4. **End-of-game transaction** (3): final state, lines, standings.
5. **Event log REST pagination** (2).
6. **Parquet export command** (3).

#### E7 — Frontend Live Views
0. **Mock SSE fixture server** (2): replays a recorded multi-game event file at 1×/10× so frontend work can start before the engine is done.
1. **`sse.ts` wrapper + `useGameStream`** (3): typed listeners, status, dedupe, gap detection → reopen for resume.
1a. **`useLiveStream` + `useLiveBoardStore`** (5): single `EventSource`, reducer for snapshot/play/game_start/game_end/slot, per-game `seq` dedupe. AC: reducer tests with interleaved and duplicated events.
1b. **Live Board page** (5): responsive grid of `GameTile`s (score, inning, B-S-O, `MiniDiamond`, batter/pitcher, latest lines), per-tile re-rendering, connection status indicator. AC: 15 simulated games update smoothly; only the changed tile re-renders.
1c. **Big plays ticker & tile highlight** (2).
1d. **Between-rounds state** (2): finals + countdown to next slot.
2. **Scorebug + count/outs lights** (3).
3. **Base diamond SVG with runner animations** (3).
4. **Play-by-play feed** (3): importance styling, inning separators, live region.
5. **Batter/pitcher cards** (3).
6. **Line score & box score** (3).
7. **Admin exhibition launcher** (2).
8. **Replay mode** (5): client pacer, speed control, inning scrub.

#### E8 — Hooks & Modifiers
1. **Hook interface, registry, phase dispatch** (5). AC: priority ordering deterministic; panics isolated.
2. **Modifier system & effective attributes** (5). AC: stacking rules, durations expire correctly.
3. **Custom event injection & interruptions** (3): recursion limits, pacing for custom events.
4. **Outcome override capability (guarded)** (3).
5. **Hook set persistence on game record** (2).

#### E9 — Abilities
1. **YAML ability loader + expr conditions** (5). AC: invalid expressions fail at startup.
2. **Code ability registry** (2).
3. **Ship 9 starter abilities** (5) with narration lines.
4. **`ability_triggered` events & analytics tags** (2).
5. **Abilities in player UI** (2).

#### E10 — Random Game Events
1. **Weather generation at game start (rain/wind/heat)** (3), using park climate; domes exempt.
2. **Rain hook** (5): modifiers, delays, suspension, called game after 5 innings, postponement before start.
3. **Wind/heat modifiers** (2).
4. **Flavor random events** (2): crowd, animal on field.
5. **Season-level event config** (2): enable/disable and tune probabilities per season.

#### E11 — League & Season
1. **League structure & season config** (3).
2. **Schedule generator** (8). AC: constraints validated by tests.
3. **Slot assignment & seeds** (2).
4. **Scheduler service** (5): start due games, bounded concurrency, catch-up when behind.
5. **Between-game state** (5): rotation pointer, pitcher rest, fatigue/morale updates, lineup vs hand.
6. **Postponements & doubleheaders** (3).
7. **Admin season controls** (3).

#### E12 — Stats & League UI
1. **Standings & leaders queries/materialized views** (3).
2. **Live Board side panel** (2): standings snippet and league leaders next to the game grid.
3. **Schedule, standings, leaders views** (5).
4. **Team & player pages** (5): visible ratings, abilities, stats, game logs.
5. **Spray chart** (3).

#### E13 — Calibration & Balancing
1. **Calibration harness & report** (3).
2. **Tune constants to targets** (5, recurring).
3. **Calibration CI gate** (2).
4. **Ability balance report** (3): win-probability/rate impact per ability from event logs.

#### E14 — Ops & Hardening
1. **Metrics & dashboards** (3), 2. **Graceful shutdown** (2), 3. **Embedded SPA single binary** (2), 4. **Backup/restore notes** (1), 5. **Admin auth** (2).

### 19.3 Dependency outline

```mermaid
flowchart LR
  E0 --> E1 --> E2 --> E3 --> E5 --> E7
  E2 --> E4
  E2 --> E6
  E3 --> E6
  E2 --> E8 --> E9
  E8 --> E10
  E2 --> E2b
  E6 --> E11 --> E12
  E2 --> E13
  E7 --> E12
```

Parallelizable early: frontend scaffolding & components with mocked event streams (E7) can start once the event envelope (E2.5) is agreed — publish a **mock event stream fixture** early so frontend work isn't blocked.

### 19.4 Definition of Done (all stories)

Code reviewed; unit tests; determinism test still green; lint clean; docs updated (`docs/events.md`, `docs/abilities.md` when relevant); no engine package importing I/O packages.

---

## 20. Open Questions

1. **League size & season length:** confirm 30 teams × 162 games, or smaller (e.g. 12 teams × 60 games) for early seasons?
2. **Ratings visibility:** should users ever see hidden attributes (e.g. scouting reports with noise)?
3. **Player persistence across seasons:** aging/progression and transactions — in scope later?
4. **Rules variants:** universal DH, extra-innings automatic runner, pitch clock flavor?
5. **User interaction:** spectators only, or will users manage teams (lineups, strategy) — this affects API and auth.
6. **Narration tone:** single broadcaster voice or multiple personalities (play-by-play + color commentator)? Languages beyond English?
7. **Injuries:** add as hook-based random events with durations?
8. **Hosting target:** single VPS vs cloud managed services; expected concurrent viewers.

---

## 21. Glossary

| Term | Meaning |
|---|---|
| PA | Plate appearance — one batter's complete turn |
| Count | Balls–strikes, e.g. 3-2 |
| RISP | Runners in scoring position (2nd and/or 3rd base) |
| BIP | Ball in play |
| EV / LA / Spray | Exit velocity (mph), launch angle (degrees), horizontal direction (degrees, negative = left field) |
| BABIP | Batting average on balls in play |
| Log5 | Formula for estimating head-to-head probabilities from two rates and a league average |
| Game-day | One round of the schedule in which each team plays (at most) once |
| Hook | Engine extension point invoked at a phase |
| Modifier | Temporary adjustment to effective attributes |
| Ability | Player-bound hook/modifier bundle |
| Envelope | Standard wrapper of every emitted event (seq, type, payload, state, narration) |
