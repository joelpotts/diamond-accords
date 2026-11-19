# 0009. Modular monolith

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D9), §3 (Infrastructure), §4.1, §16

## Context

The system has distinct parts (engine, runner, realtime hub, store, API, narration, league scheduling) but runs at small scale on one host (assumption 8), built by one developer who's learning Go. Services would add network calls, deployment and failure modes with nothing gained at this size.

## Decision

**One Go binary** (`cmd/server`) made of internal packages with clear boundaries (`internal/engine`, `runner`, `realtime`, `store`, `api`, `games`, `narration`, `stats`, …). Tools are separate small binaries over the same packages (`cmd/simcli`, `seed`, `migrate`, `export`, `recompute-stats`, `sseload`). In production the binary also serves the built Vue app embedded with `embed.FS` (E14.3). A separate worker binary stays an option for later.

## Consequences

- One artifact to build, run and deploy: a static binary in a small image (`deploy/Dockerfile.server`, 22 MB).
- Package boundaries are the architecture, so they're enforced, not just intended: the engine imports nothing server-side (depguard, `.golangci.yml`), and `internal/` keeps packages private to the module.
- Packages talk through Go interfaces and channels in-process, with no serialization between them (the hub hands viewers pre-encoded bytes).
- Splitting a package into a service later is possible, but it would mean adding the network boundary then (the SSE fan-out via NATS, §11.8).
- One process means one failure domain: a crash stops everything, so recovery on start matters (E3.4).

## Alternatives considered

- **Microservices** (simulation, streaming and API services): independent scaling the app doesn't need, plus much more operations work.
- **A separate simulation worker from the start:** useful only when games outgrow one machine's CPU. The engine is fast enough (ADR [0001](0001-separate-simulation-from-pacing.md)).
