# E0.6 — ADR folder (D1–D10)

| Field | Value |
|---|---|
| **Epic** | E0 — Project Foundation |
| **Milestone** | M1 |
| **Points** | 1 |
| **Depends on** | E0.1 |
| **Blocks** | — |
| **Plan refs** | §2 (D1–D10), §16 (`docs/`), §19.2 (E0.6), §19.4 |
| **Area** | infra / docs |
| **Status** | Done |

## User story

As a new contributor, I want each key architectural decision recorded as a short ADR so that I can understand why the system is built this way and know where to record new decisions.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **ADR-0011 records twelve assumptions, not eight.** The stories README list has grown since this story was written: storage, no rain or heat, other product decisions, and the simple frontend. 0011 summarises them all and links to the README for detail.
- **Dates:** D1–D10 have no decision date in the plan, so each ADR says "recorded 2026-11-10 (decided in the plan)". 0008 records its 2026-11-06 revision from PostgreSQL in place, as an Accepted ADR with a dated revision rather than a superseding one; the ADR README allows this for a revision that keeps the decision.
- **Consequences point at current code** (lint rules, tests, packages, measured numbers). 0006 says the hooks pipeline isn't built yet (E8, E9).
- **Links:** checked by a shell loop over relative links; no link checker was added to CI.

The plan's §2 lists ten decisions. Each becomes one ADR in `docs/adr/`. The DoD (§19.4) says "docs updated (... ADRs)", so this folder is where later stories record decisions that change or extend these.

| # | Decision | Rationale (short) |
|---|---|---|
| D1 | Separate simulation from pacing. The engine produces events as fast as the CPU allows, and a Runner releases them at about 1 per second. | Testable, fast engine (thousands of games per minute for calibration). Pacing is presentation. |
| D2 | Pitch-by-pitch simulation with a "physics-lite" batted-ball model (EV, LA, spray → landing spot → fielder race). | Produces the details narration needs. |
| D3 | Event sourcing for games. The log is an ordered list of structured events, state is a fold over them, and each event also carries a state snapshot. | Storage, replay, analytics, late joiners. |
| D4 | Structured events plus a separate narration layer (templates). | Re-render text without re-simulating. Analytics use structured data. |
| D5 | Seeded RNG with independent streams (per subsystem or hook), using `math/rand/v2` PCG. | Determinism. Adding a hook doesn't reshuffle other rolls. |
| D6 | Hooks + Modifiers pipeline. Simple abilities are data-driven (YAML + expr), complex ones are Go code registered by ID. | Extensible without recompiling for common cases. |
| D7 | SSE for live updates: one multiplexed Live stream (summaries of all games) plus a per-game stream (full envelopes, `Last-Event-ID` resume). | One-way data flow, plain HTTP, built-in reconnect, avoids the ~6 connections per domain limit on HTTP/1.1. |
| D8 | SQLite (one file, WAL mode, single writer, `modernc.org/sqlite`) as the single source of truth (JSON payloads in `TEXT`), with optional Parquet/DuckDB export. Revised 2026-11-06 from PostgreSQL: the ADR records the change and its trade-off (single instance only). | One file and no DB server to run. About 2M events per season is small. |
| D9 | Modular monolith: one Go binary with internal packages, and an optional worker binary later. | Simplest to build, deploy and learn. |
| D10 | Snapshot rosters at game start, and record `engine_version` + `seed` per game. | Replays stay exact after ratings change. |

The "Working assumptions" in the README (9-player teams with a fixed lineup, no DH and no manager AI, auto-runner off by default, no injuries, single admin token, and so on) are product decisions. Record them as one ADR, "ADR-0011 v1 product assumptions", so they're visible and can be superseded when the product owner decides.

## Scope

- [x] `docs/adr/README.md`: explains the format, the numbering (`NNNN-kebab-title.md`), the statuses (`Proposed`, `Accepted`, `Superseded by NNNN`), and how to add one.
- [x] `docs/adr/0000-template.md` (Michael Nygard style): Title, Status, Date, Context, Decision, Consequences, Alternatives considered.
- [x] `docs/adr/0001-…` through `0010-…`: one per decision D1–D10. Each restates the decision, its rationale, and the alternatives the plan mentions (e.g. D7: WebSockets via `coder/websocket` only if bidirectional input is added; D8: Parquet/DuckDB for heavy analysis; §11.8 NATS/Redis scaling path). Each also lists concrete consequences for the codebase (e.g. D1/D5 → the engine must not import clocks or I/O and gets randomness only through `rng` streams, enforced by the E0.3 lint rule).
- [x] `docs/adr/0011-v1-product-assumptions.md`: the eight working assumptions from `stories/README.md`.
- [x] Link the ADR index from the root `README.md`.

## Out of scope

- `docs/events.md` (E2.5) and `docs/abilities.md` (E9.x).

## Technical notes

- **Packages / files:** `docs/adr/*.md`.
- Keep each ADR short (about 20–40 lines). The plan remains the long-form design doc. ADRs cite plan sections (`§x`).
- Status for D1–D10 is `Accepted`. ADR-0011 is `Accepted (provisional)`.

## Acceptance criteria

- [x] `docs/adr/` contains the README, the template, ADRs 0001–0010 matching D1–D10 one-to-one, and ADR 0011.
- [x] Each ADR has all template sections filled in, cites at least one plan section, and lists at least one consequence.
- [x] The root README links to the ADR index.
- [x] The markdown renders correctly on GitHub (all links resolve).

## Test plan

- Review only. Optionally add a markdown link checker to CI.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
