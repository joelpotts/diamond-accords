# Baseball Sim — Story Backlog

Stories derived from [`../baseball-sim-architecture-plan.md`](../baseball-sim-architecture-plan.md) (referred to as **"the plan"**; `§N` = plan section N).
Each story file is written to be picked up by an engineer or coding agent on its own: it restates the context it needs, names files/packages, and has testable acceptance criteria. When a story and the plan disagree, the plan wins. Raise the conflict and fix the story. **Exceptions:** the 2026-11-05 product decision (working assumption 4), the 2026-11-06 storage decision (working assumption 10) and the 2026-11-06 no-rain decision (working assumption 11) override the plan; stories revised for them are correct where they differ from the plan.

## Conventions

- **ID:** `E<epic>.<n>`, matching plan §19.2 (e.g. `E2.3`, `E2b.1`, `E7.1a`). Filename: `E<epic>-<nn>-<slug>.md`.
- **Added stories:** the plan's backlog leaves some work without a story (HTTP skeleton, probability toolkit, determinism harness, REST read endpoints, exhibition endpoint, frontend shell). These are numbered after the plan's stories in the same epic and marked **(added)** below.
- **Numbers do not imply order.** Use each story's `Depends on` field.
- **Points:** rough Fibonacci, taken from the plan where it gives them.
- **Template:** [`_TEMPLATE.md`](_TEMPLATE.md).

## Definition of Done (applies to every story, §19.4)

- Code reviewed; unit tests written and passing.
- Determinism test still green (same seed ⇒ identical event stream).
- `golangci-lint` / frontend lint clean.
- Docs updated where relevant (`docs/events.md`, `docs/abilities.md`, ADRs).
- No package under `internal/engine` imports I/O, clock, network, `runner`, `store`, `realtime` or `api` packages.
- Engine randomness only through seeded `rng` streams, never the global RNG or `time.Now()`.

## Working assumptions for open questions (§20)

These hold until the product owner decides otherwise. For M5 stories, the [persistent-league plan](../persistent-league-plan.md) is the source of truth, alongside the exceptions recorded below and in each story's Revised notes:

1. League size is configurable. The default is 20 teams × 114 games (decided 2026-11-19: 2 leagues × 2 divisions of 5); dev and test use smaller leagues (e.g. 6 teams × 20 games). The default season runs **Monday to Friday only**: no games on Saturday or Sunday (UTC, rest days are configurable, `restDays`). One game-day per hour, round the clock, so 120 playing slots, 114 used and 6 spare. All games of a game-day start together on the hour (no stagger). The weekend is the offseason (M5, [persistent-league-plan.md](../persistent-league-plan.md) §2): Friday's close locks the standings, Saturday 00:00 UTC is the Audit (stats unseal, awards, Grievance verdicts, candidates), Sunday 12:00 UTC the Reveal (every team's change at once), and the next season starts Monday 00:00 UTC. Times are configurable (E16.4).
2. Hidden attributes are admin-only. Users see only the visible ratings.
3. **The persistent league** (M5, decided 2026-11-26, [persistent-league-plan.md](../persistent-league-plan.md)): the same 20 teams from `config/league.yaml` play season after season. Teams change only through the weekly offseason: one item per team (boons for the receiver; items may take from teams that finished above), Settlements, gear, team abilities (the Grudge, the Underdog), with caps (+15 per attribute over generated, 3 abilities, 5 pitches). A third title sends a team into the Hopper (nine new players). There is still no aging, no injuries, no automatic removals and no player trades. Cumulative season stats are sealed until the Audit.
4. **Teams are 9 players with a fixed lineup** (decided 2026-11-05): the 8 fielders plus one pitcher who pitches every inning of every game and bats (no DH). There is no manager AI, no substitutions, no rotation and no bullpen. Generation is fully random (no archetypes, no optimised lineups); the goal is goofy and unpredictable, not grounded. The extra-innings automatic runner is a `RuleSet` flag, default **off**.
5. Viewers are spectators only. Admin uses a single bearer token.
6. Narration is a single English broadcaster voice. Color lines are optional second lines. Confirmed 2026-11-11 against the lore: the voice is neutral, with light references to the world ([lore.md](../lore.md)) but no named broadcast characters. The style guide is E4b.1.
7. There are no injuries in v1.
8. Hosting is a single VPS or container with the SQLite DB file on a persistent volume, with HTTP/2 via a reverse proxy.
9. Cancelled stories (E2.6, E2.7, E11.5, cancelled 2026-11-05 by assumption 4; E10.2, E11.6, cancelled 2026-11-06 by assumption 11; E7.3, cancelled 2026-11-10: no animations, the frontend stays simple like the Live Board; E7.0, cancelled 2026-11-10: replaced by `make demo`, the recorded game fixture and Playwright mocks) are kept as files for traceability. Each says why it was cancelled and where any surviving work went. No active story depends on them.
10. **Storage is SQLite, not PostgreSQL** (decided 2026-11-06; D8 revised). One database file is the source of truth, opened with the pure-Go `modernc.org/sqlite` driver through `database/sql` (no CGO). The store has a single writer connection (all writes go through it) plus a reader pool, in WAL mode with foreign keys on. Config is `DATABASE_PATH` (default `data/baseball.db`). JSON is stored as `TEXT` with `CHECK (json_valid(...))` and timestamps as RFC3339 UTC text. Bulk event writes are batched multi-row `INSERT`s, materialized views become summary tables, and there is no partitioning. Integration tests use a temp-file DB (`storetest.New(t)`), so no Docker is needed for development or tests; Docker Compose (E0.2) is optional. The app runs as a single instance; horizontal scaling would need a DB change.
11. **No rain for now** (decided 2026-11-06). Games are never suspended, postponed or called, so every game is played to a normal finish (a game that breaks is marked `failed` for an admin instead, see E3.1 and E6.4). There are **no heat effects**. **Revised 2026-11-11:** the weather is the **wind** alone. In the lore it never rains and it's always 72°F (lore §7.6). Each park has a wind exposure (E10.1), and the wind changes fly-ball carry (E10.3).
12. **Other product decisions (2026-11-06):** a single server instance is fine for v1 (SQLite's single writer; no scale-out path is planned). There are no defensive shifts. Stamina stays a derived rating but is hidden in the UI (no fatigue). The starter abilities include Grudge Holder (instead of Workhorse), Night Owl (instead of Rain Lover) and Bases-Loaded Calm (instead of Rattled, 2026-11-11).

13. **Flavor events, not weather events** (decided 2026-11-11). Random in-game happenings are **flavor events** (E10.4, E10.6): hindrances, boons, or special actions (a pause, a wind shift, clearing an effect). Hindrances and boons always affect **every player in the game, on both teams**, never one side. They're data (`content/flavor/`), each with a lore faction and in-world origin.
14. **Abilities are boons only for now** (decided 2026-11-11). No drawn ability lowers its owner's attributes; penalizing an opponent is fine (Grudge Holder). Drawbacks are parked in [ability-catalog.md](../ability-catalog.md). Pitchers draw from pitcher and batter abilities, since they bat.
15. **The world** (2026-11-11): [lore.md](../lore.md) is the world bible (the Sprawl, the Accord League, Article IX) and [ability-catalog.md](../ability-catalog.md) the pool of ability ideas. Abilities and flavor events record a faction and an in-world origin as behind-the-scenes design data, never sent to clients. **The game references the lore but never explains it** (2026-11-21, [lore.md §0.3](../lore.md)): copy and narration may name corpos, drop a slogan or make a context-free lore joke ("another day of perfect May weather"), and may state how things are ("the pitcher always bats"), but never the reason or the backstory ("...because of the Iron Arm Clause"). Narration stays one neutral voice (assumption 6). Generated names follow the lore too (E1.7, 2026-11-19): teams are `<prefix> <mascot>` of a megacorp or licensed independent sponsor (the sponsor itself stays behind the scenes), parks are named for the sponsor and their wind, and players sound like action figures ([docs/generation.md](../docs/generation.md)).

## Milestones

| Milestone | Outcome | Epics |
|---|---|---|
| **M1: Headless game** | `simcli` plays a full deterministic game and prints play-by-play and a box score | E0, E1, E2 (E2.6 and E2.7 cancelled), E4 (+ E13.1 recommended early) |
| **M2: Live in browser** | Admin starts exhibition games; the Live Board and single-game view update live; game log persisted | E3, E5, E6, E7 |
| **M3: Depth & flavor** | Physics-lite BIP, base running, rich narration, hooks, abilities, wind and flavor events | E2b, E4b, E8, E9, E10 |
| **M4: Full season** | 20-team league and a Monday-to-Friday season with standings, stats, replays | E11, E12, E13, E14 |
| **M5: The persistent league** | The same 20 teams play season after season: stats sealed until Saturday's Audit, items, gear, Settlements and team abilities revealed on Sunday, and a Hopper reset after a third title ([persistent-league-plan.md](../persistent-league-plan.md)) | E16, E17, E18, E19, E20, E21, E22, E23, E24 |

## Epic dependency outline (§19.3)

```mermaid
flowchart LR
  E0 --> E1 --> E2 --> E3 --> E5 --> E7
  E2 --> E4
  E2 --> E6
  E3 --> E6
  E2 --> E8 --> E9
  E8 --> E10
  E9 --> E10
  E2 --> E2b
  E6 --> E11 --> E12
  E2 --> E13
  E7 --> E12
  E11 --> E16 --> E17 --> E18 --> E19 --> E22
  E16 --> E20 --> E19
  E16 --> E21
  E19 --> E23
```

Sequencing notes:
- **E2.5 (event envelope) is the contract between back end and front end.** Agree it early. **E7.0** (mock SSE fixture server) was meant to let frontend work start before the engine was done. It was cancelled on 2026-11-10: the frontend was built against the real server (`make demo`), with a recorded game fixture and Playwright mocks for tests.
- E2.3 and E2.4 have calibration ACs. **E13.1** (calibration harness) should be pulled into M1 so those ACs can be measured.
- M2 admin endpoints use the simple token middleware from **E0.7**. **E14.5** hardens it later.
- **E0.5** (migrations, store, test helper) needs no running database or Docker (assumption 10), so DB work does not wait on **E0.2**.
- **M3 order (revised 2026-11-11):**
  - **E8.1** unblocks the hooks, abilities and flavor events;
  - **E9.1** comes before **E10.4**, because flavor events reuse its trigger, condition and effect parsing;
  - **E4b.1** ships the narration style guide that every later content story (E4b, E9.3, E9.6, E10.6) follows;
  - land **E13.1** (the calibration harness) before E2b, so each physics step can be measured.
- **M5 order (2026-11-26):** M5 is built from [persistent-league-plan.md](../persistent-league-plan.md) (the M5 plan), which wins over these stories when they disagree. E15 is skipped (it was reserved by the abandoned Vercel plan).
  - **E16.1** (the 20 teams) is reviewed with the product owner before anything depends on the team IDs;
  - **E16.4** (the weekly cycle) has injected steps, so E18.2 (close), E18.4 (Audit) and E19.6 (Reveal) plug in as they land;
  - **E24** (Clutch, Composure, Consistency and ability-scaled attributes, decided 2026-11-26) changes how every game plays: land it **before** tuning items with E22.2;
  - **E19.1** (the item registry) unblocks E19.2–E19.5, E20.2 and E21.2; **E22.2** (the multi-season report) is the balance gate for item sizes.

## Story index

**Status** is one of `To do`, `In progress`, `Done` or `Cancelled`. It is recorded in two places that must agree: the `Status` row of each story's header table and the Status column below. When a story is finished, set both to `Done` and tick its acceptance criteria. Story files never move: other stories and the guides link to them by path.

Progress (2026-11-09): 21 done (63 pts): E0.1, E0.3, E0.4, E0.5, E1.1, E1.2, E1.3, E1.4, E1.5, E1.6, E2.1, E2.2, E2.3, E2.4, E2.5, E2.8, E2.9, E2.10, E4.1, E4.2, E4.4. 5 cancelled (E2.6, E2.7, E10.2, E11.5, E11.6). 84 to do. The M1 deliverable works: `make sim` plays a narrated game with a box score.

### E0 — Project Foundation (M1)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E0.1 | Monorepo scaffold | 2 | Done | [E0-01-monorepo-scaffold.md](E0-01-monorepo-scaffold.md) |
| E0.2 | Docker Compose stack | 1 | Done | [E0-02-docker-compose.md](E0-02-docker-compose.md) |
| E0.3 | CI pipeline | 3 | Done | [E0-03-ci-pipeline.md](E0-03-ci-pipeline.md) |
| E0.4 | Config & logging | 1 | Done | [E0-04-config-and-logging.md](E0-04-config-and-logging.md) |
| E0.5 | Migrations & sqlc setup | 2 | Done | [E0-05-migrations-and-sqlc.md](E0-05-migrations-and-sqlc.md) |
| E0.6 | ADR folder (D1–D10) | 1 | Done | [E0-06-adr-folder.md](E0-06-adr-folder.md) |
| E0.7 | HTTP server skeleton, error format, health, admin token *(added)* | 2 | Done | [E0-07-http-server-skeleton.md](E0-07-http-server-skeleton.md) |

### E1 — Domain Model & Data Generation (M1)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E1.1 | Attribute registry & Player/Team types | 3 | Done | [E1-01-attribute-registry-and-domain-types.md](E1-01-attribute-registry-and-domain-types.md) |
| E1.2 | Visible rating derivation | 3 | Done | [E1-02-visible-rating-derivation.md](E1-02-visible-rating-derivation.md) |
| E1.3 | Player generator | 5 | Done | [E1-03-player-generator.md](E1-03-player-generator.md) |
| E1.4 | Team generator | 3 | Done | [E1-04-team-generator.md](E1-04-team-generator.md) |
| E1.5 | Seed command | 2 | Done | [E1-05-seed-command.md](E1-05-seed-command.md) |
| E1.6 | DB schema for reference data | 3 | Done | [E1-06-reference-data-schema.md](E1-06-reference-data-schema.md) |
| E1.7 | Lore-aligned generated names (teams, parks, leagues, players) *(added, M4)* | 5 | Done | [E1-07-lore-aligned-generation.md](E1-07-lore-aligned-generation.md) |

### E2 — Core Engine MVP (M1)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E2.1 | RNG streams | 2 | Done | [E2-01-rng-streams.md](E2-01-rng-streams.md) |
| E2.2 | Game state & rules core | 5 | Done | [E2-02-game-state-and-rules-core.md](E2-02-game-state-and-rules-core.md) |
| E2.3 | Pitch resolution | 5 | Done | [E2-03-pitch-resolution.md](E2-03-pitch-resolution.md) |
| E2.4 | Simplified ball-in-play table | 5 | Done | [E2-04-simplified-ball-in-play.md](E2-04-simplified-ball-in-play.md) |
| E2.5 | Event emission & envelope | 3 | Done | [E2-05-event-emission-and-envelope.md](E2-05-event-emission-and-envelope.md) |
| E2.6 | ~~Basic manager AI~~ (cancelled) | 3 | Cancelled | [E2-06-basic-manager-ai.md](E2-06-basic-manager-ai.md) |
| E2.7 | ~~Fatigue model~~ (cancelled) | 2 | Cancelled | [E2-07-fatigue-model.md](E2-07-fatigue-model.md) |
| E2.8 | simcli | 3 | Done | [E2-08-simcli.md](E2-08-simcli.md) |
| E2.9 | Determinism, golden-file & invariant test harness *(added)* | 3 | Done | [E2-09-determinism-and-invariant-harness.md](E2-09-determinism-and-invariant-harness.md) |
| E2.10 | Probability toolkit & `sim.yaml` config *(added)* | 3 | Done | [E2-10-probability-toolkit-and-sim-config.md](E2-10-probability-toolkit-and-sim-config.md) |

### E2b — Engine Depth (M3)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E2b.1 | Batted-ball generation (EV/LA/spray) | 5 | Done | [E2b-01-batted-ball-generation.md](E2b-01-batted-ball-generation.md) |
| E2b.2 | Trajectory & park fences | 5 | Done | [E2b-02-trajectory-and-park-fences.md](E2b-02-trajectory-and-park-fences.md) |
| E2b.3 | Fielder race & catch/error model | 8 | Done | [E2b-03-fielder-race-catch-error.md](E2b-03-fielder-race-catch-error.md) |
| E2b.4 | Throws & runner advancement race | 8 | Done | [E2b-04-throws-and-runner-advancement.md](E2b-04-throws-and-runner-advancement.md) |
| E2b.5 | Random stolen bases & pickoffs, WP/PB | 5 | Done | [E2b-05-stolen-bases-pickoffs-wp-pb.md](E2b-05-stolen-bases-pickoffs-wp-pb.md) |
| E2b.6 | Random bunt attempts | 5 | Done | [E2b-06-bunts-ibb-pinch-hitters.md](E2b-06-bunts-ibb-pinch-hitters.md) |
| E2b.7 | Infield fly rule | 2 | Done | [E2b-07-infield-fly-and-rain-shortened-rules.md](E2b-07-infield-fly-and-rain-shortened-rules.md) |

### E3 — Game Runner (M2)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E3.1 | Runner loop & pacing | 5 | Done | [E3-01-runner-loop-and-pacing.md](E3-01-runner-loop-and-pacing.md) |
| E3.2 | Runner manager & concurrency limit | 3 | Done | [E3-02-runner-manager-concurrency.md](E3-02-runner-manager-concurrency.md) |
| E3.3 | Modes: live / fast / headless | 2 | Done | [E3-03-run-modes.md](E3-03-run-modes.md) |
| E3.4 | Crash recovery via deterministic fast-forward | 5 | Done | [E3-04-crash-recovery.md](E3-04-crash-recovery.md) |
| E3.5 | Exhibition & run-game admin endpoints *(added)* | 3 | Done | [E3-05-exhibition-game-endpoint.md](E3-05-exhibition-game-endpoint.md) |

### E4 — Narration Engine (M1)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E4.1 | Tagger | 3 | Done | [E4-01-tagger.md](E4-01-tagger.md) |
| E4.2 | Template loader & validator | 3 | Done | [E4-02-template-loader-validator.md](E4-02-template-loader-validator.md) |
| E4.3 | Selector (specificity, weights, anti-repetition) | 3 | Done | [E4-03-selector.md](E4-03-selector.md) |
| E4.4 | Fallback templates for every event type | 2 | Done | [E4-04-fallback-templates.md](E4-04-fallback-templates.md) |

### E4b — Narration Content (M3)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E4b.1 | Pitch & count lines | 3 | Done | [E4b-01-pitch-and-count-lines.md](E4b-01-pitch-and-count-lines.md) |
| E4b.2 | Outs by type/zone | 5 | Done | [E4b-02-outs-lines.md](E4b-02-outs-lines.md) |
| E4b.3 | Hits by type/zone/quality | 5 | Done | [E4b-03-hits-lines.md](E4b-03-hits-lines.md) |
| E4b.4 | HR & strikeout specials | 3 | Done | [E4b-04-hr-and-strikeout-specials.md](E4b-04-hr-and-strikeout-specials.md) |
| E4b.5 | Situational color & milestones | 5 | Done | [E4b-05-situational-color-milestones.md](E4b-05-situational-color-milestones.md) |
| E4b.6 | Custom event lines (wind, flavor events, abilities) | 2 | Done | [E4b-06-custom-event-lines.md](E4b-06-custom-event-lines.md) |

### E5 — Realtime / SSE (M2)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E5.1 | Hub core | 5 | Done | [E5-01-hub-core.md](E5-01-hub-core.md) |
| E5.2 | Summary projection | 2 | Done | [E5-02-summary-projection.md](E5-02-summary-projection.md) |
| E5.3 | Live stream endpoint `GET /stream/live` | 5 | Done | [E5-03-live-stream-endpoint.md](E5-03-live-stream-endpoint.md) |
| E5.4 | Game stream endpoint `GET /stream/games/{id}` | 5 | Done | [E5-04-game-stream-endpoint.md](E5-04-game-stream-endpoint.md) |
| E5.5 | Server config for streaming | 2 | Done | [E5-05-streaming-server-config.md](E5-05-streaming-server-config.md) |
| E5.6 | SSE load test | 2 | Done | [E5-06-sse-load-test.md](E5-06-sse-load-test.md) |

### E6 — Persistence (M2)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E6.1 | Games & game_events schema | 3 | Done | [E6-01-games-and-events-schema.md](E6-01-games-and-events-schema.md) |
| E6.2 | Buffered batched-insert event writer | 3 | Done | [E6-02-copy-event-writer.md](E6-02-copy-event-writer.md) |
| E6.3 | Box score & stat lines from events | 5 | Done | [E6-03-box-score-from-events.md](E6-03-box-score-from-events.md) |
| E6.4 | End-of-game transaction | 3 | Done | [E6-04-end-of-game-transaction.md](E6-04-end-of-game-transaction.md) |
| E6.5 | Event log REST pagination | 2 | Done | [E6-05-event-log-pagination.md](E6-05-event-log-pagination.md) |
| E6.6 | Parquet export command | 3 | Done | [E6-06-parquet-export.md](E6-06-parquet-export.md) |
| E6.7 | Game read endpoints (live, detail, box score) *(added)* | 3 | Done | [E6-07-game-read-endpoints.md](E6-07-game-read-endpoints.md) |

### E7 — Frontend Live Views (M2)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E7.0 | ~~Mock SSE fixture server~~ (cancelled) | 2 | Cancelled | [E7-00-mock-sse-fixture-server.md](E7-00-mock-sse-fixture-server.md) |
| E7.1 | `sse.ts` wrapper + `useGameStream` | 3 | Done | [E7-01-sse-wrapper-and-use-game-stream.md](E7-01-sse-wrapper-and-use-game-stream.md) |
| E7.1a | `useLiveStream` + `useLiveBoardStore` | 5 | Done | [E7-01a-use-live-stream-and-live-board-store.md](E7-01a-use-live-stream-and-live-board-store.md) |
| E7.1b | Live Board page | 5 | Done | [E7-01b-live-board-page.md](E7-01b-live-board-page.md) |
| E7.1c | Big plays ticker & tile highlight | 2 | Done | [E7-01c-big-plays-ticker.md](E7-01c-big-plays-ticker.md) |
| E7.1d | Between-rounds state | 2 | Done | [E7-01d-between-rounds-state.md](E7-01d-between-rounds-state.md) |
| E7.1e | Home runs: one ticker entry, with the new score *(added)* | 1 | Done | [E7-01e-home-run-single-ticker-entry.md](E7-01e-home-run-single-ticker-entry.md) |
| E7.2 | Scorebug + count/outs lights | 3 | Done | [E7-02-scorebug.md](E7-02-scorebug.md) |
| E7.3 | ~~Base diamond SVG with runner animations~~ (cancelled) | 3 | Cancelled | [E7-03-base-diamond-svg.md](E7-03-base-diamond-svg.md) |
| E7.4 | Play-by-play feed | 3 | Done | [E7-04-play-by-play-feed.md](E7-04-play-by-play-feed.md) |
| E7.5 | Batter/pitcher cards | 3 | Done | [E7-05-batter-pitcher-cards.md](E7-05-batter-pitcher-cards.md) |
| E7.6 | Line score & box score | 3 | Done | [E7-06-line-score-box-score.md](E7-06-line-score-box-score.md) |
| E7.7 | Admin exhibition launcher | 2 | Done | [E7-07-admin-exhibition-launcher.md](E7-07-admin-exhibition-launcher.md) |
| E7.8 | Replay mode | 5 | Done | [E7-08-replay-mode.md](E7-08-replay-mode.md) |
| E7.9 | Live Game page composition *(added)* | 2 | Done | [E7-09-live-game-page.md](E7-09-live-game-page.md) |
| E7.10 | App shell, navigation, API client & shared types *(added)* | 2 | Done | [E7-10-app-shell-and-api-client.md](E7-10-app-shell-and-api-client.md) |

### E8 — Hooks & Modifiers (M3)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E8.1 | Hook interface, registry, phase dispatch | 5 | Done | [E8-01-hook-interface-registry-dispatch.md](E8-01-hook-interface-registry-dispatch.md) |
| E8.2 | Modifier system & effective attributes | 5 | Done | [E8-02-modifier-system.md](E8-02-modifier-system.md) |
| E8.3 | Custom event injection & interruptions | 3 | Done | [E8-03-custom-event-injection-interruptions.md](E8-03-custom-event-injection-interruptions.md) |
| E8.4 | Outcome override capability (guarded) | 3 | Done | [E8-04-outcome-override.md](E8-04-outcome-override.md) |
| E8.5 | Hook set persistence on game record | 2 | Done | [E8-05-hook-set-persistence.md](E8-05-hook-set-persistence.md) |

### E9 — Abilities (M3)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E9.1 | YAML ability loader + expr conditions | 5 | Done | [E9-01-yaml-ability-loader.md](E9-01-yaml-ability-loader.md) |
| E9.2 | Code ability registry | 2 | Done | [E9-02-code-ability-registry.md](E9-02-code-ability-registry.md) |
| E9.3 | Ship 9 starter abilities | 5 | Done | [E9-03-starter-abilities.md](E9-03-starter-abilities.md) |
| E9.4 | `ability_triggered` events & analytics tags | 2 | Done | [E9-04-ability-triggered-events.md](E9-04-ability-triggered-events.md) |
| E9.5 | Abilities in player UI | 2 | Done | [E9-05-abilities-in-player-ui.md](E9-05-abilities-in-player-ui.md) |
| E9.6 | Catalog abilities, batch 1 *(added)* | 3 | Done | [E9-06-catalog-abilities-batch-1.md](E9-06-catalog-abilities-batch-1.md) |

### E10 — Wind & Flavor Events (M3)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E10.1 | Wind at game start | 3 | Done | [E10-01-weather-generation.md](E10-01-weather-generation.md) |
| E10.2 | ~~Rain hook~~ (cancelled) | 5 | Cancelled | [E10-02-rain-hook.md](E10-02-rain-hook.md) |
| E10.3 | Wind modifiers | 2 | Done | [E10-03-wind-heat-modifiers.md](E10-03-wind-heat-modifiers.md) |
| E10.4 | Flavor event engine | 5 | Done | [E10-04-flavor-random-events.md](E10-04-flavor-random-events.md) |
| E10.5 | Season-level wind & flavor config | 2 | Done | [E10-05-season-event-config.md](E10-05-season-event-config.md) |
| E10.6 | Starter flavor events *(added)* | 3 | Done | [E10-06-starter-flavor-events.md](E10-06-starter-flavor-events.md) |

### E11 — League & Season (M4)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E11.1 | League structure & season config | 3 | Done | [E11-01-league-structure-season-config.md](E11-01-league-structure-season-config.md) |
| E11.2 | Schedule generator | 8 | Done | [E11-02-schedule-generator.md](E11-02-schedule-generator.md) |
| E11.3 | Slot assignment & seeds | 2 | Done | [E11-03-slot-assignment-and-seeds.md](E11-03-slot-assignment-and-seeds.md) |
| E11.4 | Scheduler service | 5 | Done | [E11-04-scheduler-service.md](E11-04-scheduler-service.md) |
| E11.5 | ~~Between-game state~~ (cancelled) | 5 | Cancelled | [E11-05-between-game-state.md](E11-05-between-game-state.md) |
| E11.6 | ~~Postponements & doubleheaders~~ (cancelled) | 3 | Cancelled | [E11-06-postponements-doubleheaders.md](E11-06-postponements-doubleheaders.md) |
| E11.7 | Admin season controls | 3 | Done | [E11-07-admin-season-controls.md](E11-07-admin-season-controls.md) |

### E12 — Stats & League UI (M4)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E12.1 | Standings & leaders queries / season summary tables | 3 | Done | [E12-01-standings-leaders-queries.md](E12-01-standings-leaders-queries.md) |
| E12.2 | Live Board side panel | 2 | Done | [E12-02-live-board-side-panel.md](E12-02-live-board-side-panel.md) |
| E12.3 | Schedule, standings, leaders views | 5 | Done | [E12-03-schedule-standings-leaders-views.md](E12-03-schedule-standings-leaders-views.md) |
| E12.4 | Team & player pages | 5 | Done | [E12-04-team-player-pages.md](E12-04-team-player-pages.md) |
| E12.5 | Spray chart | 3 | Done | [E12-05-spray-chart.md](E12-05-spray-chart.md) |
| E12.6 | League read REST endpoints (teams, players, seasons) *(added)* | 3 | Done | [E12-06-league-read-endpoints.md](E12-06-league-read-endpoints.md) |

### E13 — Calibration & Balancing (M4; E13.1 recommended in M1)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E13.1 | Calibration harness & report | 3 | Done | [E13-01-calibration-harness.md](E13-01-calibration-harness.md) |
| E13.2 | Tune constants to targets | 5 | Done | [E13-02-tune-constants.md](E13-02-tune-constants.md) |
| E13.3 | Calibration CI gate | 2 | Done | [E13-03-calibration-ci-gate.md](E13-03-calibration-ci-gate.md) |
| E13.4 | Ability balance report | 3 | Done | [E13-04-ability-balance-report.md](E13-04-ability-balance-report.md) |

### E14 — Ops & Hardening (M4)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E14.1 | Metrics & dashboards | 3 | To do | [E14-01-metrics-dashboards.md](E14-01-metrics-dashboards.md) |
| E14.2 | Graceful shutdown | 2 | Done | [E14-02-graceful-shutdown.md](E14-02-graceful-shutdown.md) |
| E14.3 | Embedded SPA single binary | 2 | Done | [E14-03-embedded-spa-binary.md](E14-03-embedded-spa-binary.md) |
| E14.4 | Backup/restore notes | 1 | Done | [E14-04-backup-restore-notes.md](E14-04-backup-restore-notes.md) |
| E14.5 | Admin auth hardening | 2 | To do | [E14-05-admin-auth.md](E14-05-admin-auth.md) |
| E14.6 | Keep factions and origins out of stored definitions *(added)* | 2 | To do | [E14-06-keep-factions-out-of-storage.md](E14-06-keep-factions-out-of-storage.md) |

### E16 — Persistent League Foundation (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E16.1 | The 20 league teams (review together) *(added)* | 3 | Done | [E16-01-league-teams.md](E16-01-league-teams.md) |
| E16.2 | Seed the league from the config file *(added)* | 5 | Done | [E16-02-seed-league-from-config.md](E16-02-seed-league-from-config.md) |
| E16.3 | Season numbers and the next season from the league *(added)* | 5 | Done | [E16-03-season-numbers-next-season.md](E16-03-season-numbers-next-season.md) |
| E16.4 | The weekly cycle *(added)* | 8 | Done | [E16-04-weekly-cycle.md](E16-04-weekly-cycle.md) |
| E16.5 | Dev cycle and admin controls *(added)* | 3 | Done | [E16-05-dev-cycle-admin-controls.md](E16-05-dev-cycle-admin-controls.md) |

### E17 — Sealed Stats (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E17.1 | Seal season stats in the API *(added)* | 3 | Done | [E17-01-seal-season-stats-api.md](E17-01-seal-season-stats-api.md) |
| E17.2 | Head-to-head records *(added)* | 2 | Done | [E17-02-head-to-head-records.md](E17-02-head-to-head-records.md) |
| E17.3 | Sealed stats in the UI and career lines *(added)* | 5 | Done | [E17-03-sealed-stats-ui-and-career-lines.md](E17-03-sealed-stats-ui-and-career-lines.md) |

### E18 — The Audit (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E18.1 | New end-of-game counters *(added)* | 3 | Done | [E18-01-new-end-of-game-counters.md](E18-01-new-end-of-game-counters.md) |
| E18.2 | Close the season *(added)* | 5 | Done | [E18-02-close-the-season.md](E18-02-close-the-season.md) |
| E18.3 | The category pool *(added)* | 5 | Done | [E18-03-category-pool.md](E18-03-category-pool.md) |
| E18.4 | The Audit: awards and candidates *(added)* | 5 | Done | [E18-04-audit-awards-candidates.md](E18-04-audit-awards-candidates.md) |

### E19 — Offseason Items (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E19.1 | The item registry *(added)* | 8 | Done | [E19-01-item-registry.md](E19-01-item-registry.md) |
| E19.2 | Upgrade and team-wide items *(added)* | 5 | Done | [E19-02-upgrade-and-team-items.md](E19-02-upgrade-and-team-items.md) |
| E19.3 | Ability items *(added)* | 3 | Done | [E19-03-ability-items.md](E19-03-ability-items.md) |
| E19.4 | Role, lineup and pitch items *(added)* | 5 | Done | [E19-04-role-lineup-pitch-items.md](E19-04-role-lineup-pitch-items.md) |
| E19.5 | Cross-team items *(added)* | 3 | Done | [E19-05-cross-team-items.md](E19-05-cross-team-items.md) |
| E19.6 | The Reveal *(added)* | 5 | Done | [E19-06-the-reveal.md](E19-06-the-reveal.md) |

### E20 — Gear (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E20.1 | Gear: catalog, slots and play *(added)* | 8 | Done | [E20-01-gear-catalog-and-play.md](E20-01-gear-catalog-and-play.md) |
| E20.2 | Gear items *(added)* | 5 | Done | [E20-02-gear-items.md](E20-02-gear-items.md) |
| E20.3 | Gear in the UI and narration *(added)* | 3 | Done | [E20-03-gear-ui-and-narration.md](E20-03-gear-ui-and-narration.md) |

### E21 — Grievances & Team Abilities (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E21.1 | Grievances *(added)* | 3 | Done | [E21-01-grievances.md](E21-01-grievances.md) |
| E21.2 | Verdicts and Settlements *(added)* | 5 | Done | [E21-02-verdicts-and-settlements.md](E21-02-verdicts-and-settlements.md) |
| E21.3 | Team abilities *(added)* | 5 | Done | [E21-03-team-abilities.md](E21-03-team-abilities.md) |
| E21.4 | The Grudge *(added)* | 2 | Done | [E21-04-the-grudge.md](E21-04-the-grudge.md) |
| E21.5 | The Underdog *(added)* | 3 | Done | [E21-05-the-underdog.md](E21-05-the-underdog.md) |

### E22 — Crowns & the Hopper (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E22.1 | The Hopper reset and the Hopper Draw *(added)* | 5 | Done | [E22-01-hopper-reset-and-draw.md](E22-01-hopper-reset-and-draw.md) |
| E22.2 | Multi-season balance report *(added)* | 5 | Done | [E22-02-multi-season-balance-report.md](E22-02-multi-season-balance-report.md) |
| E22.3 | Balance the item pool against offense inflation *(added)* | 5 | To do | [E22-03-item-pool-balance.md](E22-03-item-pool-balance.md) |

### E23 — Persistent League UI & Lore (M5)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E23.1 | The Offseason page *(added)* | 5 | Done | [E23-01-offseason-page.md](E23-01-offseason-page.md) |
| E23.2 | The History page *(added)* | 3 | Done | [E23-02-history-page.md](E23-02-history-page.md) |
| E23.3 | Badges, ledgers and history on existing pages *(added)* | 5 | Done | [E23-03-badges-ledgers-history.md](E23-03-badges-ledgers-history.md) |
| E23.4 | Persistent league narration *(added)* | 3 | Done | [E23-04-persistent-league-narration.md](E23-04-persistent-league-narration.md) |
| E23.5 | Lore and docs for the persistent league *(added)* | 2 | Done | [E23-05-lore-docs-persistent-league.md](E23-05-lore-docs-persistent-league.md) |

### E24 — Pressure & Form (M5, engine)
| ID | Story | Pts | Status | File |
|---|---|---|---|---|
| E24.1 | Clutch in pressure situations *(added)* | 5 | Done | [E24-01-clutch.md](E24-01-clutch.md) |
| E24.2 | Composure: Rattled *(added)* | 5 | Done | [E24-02-composure-rattled.md](E24-02-composure-rattled.md) |
| E24.3 | Consistency: daily form *(added)* | 5 | Done | [E24-03-consistency-form.md](E24-03-consistency-form.md) |
| E24.4 | Ability-scaled attributes: Leadership, Stamina, Durability *(added)* | 5 | Done | [E24-04-ability-scaled-attributes.md](E24-04-ability-scaled-attributes.md) |
| E24.5 | Abilities that scale with Leadership, Stamina and Durability *(added)* | 3 | Done | [E24-05-scaled-abilities-batch.md](E24-05-scaled-abilities-batch.md) |
