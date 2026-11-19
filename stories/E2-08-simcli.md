# E2.8 — simcli

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E1.4, E2.3, E2.4, E2.5, E2.10, E1.3, E4.2, E4.4 |
| **Blocks** | E13.1 |
| **Plan refs** | §16 (`cmd/simcli`), §10.3 (Headless mode), §19.1 (M1), §19.2 (E2.8), D1 |
| **Area** | engine / backend |
| **Status** | Done |

## User story

As a developer, I want a headless CLI that plays one or N games between generated teams and prints the play-by-play and a box score for a given `--seed` so that I can see, debug and reproduce the engine's behavior without a database, server or browser. This is milestone M1's deliverable.

## Context

**M1 outcome (§19.1):** `simcli` plays a full game between two generated teams, prints play-by-play plus a box score, and is deterministic. **Headless mode (§10.3):** unpaced and not persisted. D1: the engine runs as fast as the CPU allows (thousands of games per minute).

- Teams come from the generators (E1.4 `gen.GenerateLeague`) **in memory**, with no DB. Constants come from `config/sim.yaml` via `simcfg.Load` (E2.10), and the engine version from `simcfg.Version`.
- **Play-by-play text:** narration is E4. When the E4 narrator (fallback templates, E4.4) is available, simcli uses it with the `narration` RNG stream. Until then, simcli prints a built-in plain formatter per event type (e.g. `T6 1-2, 1 out: Rivera singles to left_center_gap (Okafor)`). The formatter stays as `--narrate=false` for speed.
- **Box score: decision.** `stats.FromEvents` is E6.3 (M2). Pulling all of E6.3 into M1 isn't required, so **simcli ships a minimal in-CLI box score** computed from the event stream: line score (R/H/E per inning), batting (AB, R, H, 2B, 3B, HR, RBI, BB, SO, HBP) and pitching (IP, H, R, BB, SO, HR, pitches). No ER, decisions or fielding lines. Once E6.3 lands, simcli switches to `stats.FromEvents` and deletes this code (tracked in E6.3). Keep the minimal version isolated in `cmd/simcli/box.go`.
- League-wide calibration reports (`simcli calibrate`) are **E13.1**, which builds on this command and its runner loop.

**Implemented 2026-11-06.** Differences from the scope below:
- **`game`:**
  - `--narrate` defaults to true and uses `narration.Basic` (E4.4). `--narrate=false` prints the plain format (`T6 1-2, 1 out: ...`).
  - `--format json` prints one JSON array. `ndjson` includes the narration when narrating.
  - `--teams` (default 2) sets the league size.
- **`games`:** game i plays seed `rng.Hash64(seed, i)`, away team `i mod T`, and a home team that is never the same. The summary is aggregated in game order, and the timing line comes last, prefixed `time:`. 1,000 games take about 0.5 s (about 1,900 games/s).
- **`version`** prints the engine version and the sim config hash (the part after `+`).
- **The box score is in `cmd/simcli/box.go`**, isolated for E6.3 to replace. Outs are counted from the state, so double plays and doubled-off runners credit the pitcher correctly.
- **The models are built in `newResolvers`**, a variable so tests can force an engine error and check exit code 1 with the reproduction seed.

## Scope

- [x] `cmd/simcli` with subcommands (stdlib `flag` with a small subcommand switch):
  - `simcli game --seed 42 [--league-seed 1] [--away 0 --home 1] [--mode normal|average] [--format text|json|ndjson] [--box] [--narrate] [--sim-config path]`
    - Generates a 2+ team league from `--league-seed`, picks teams by index, builds `TeamSnapshot`s from each team's fixed 9-player `Lineup` (the pitcher at P pitches the whole game and bats), runs `engine.New` / `Next` until `ErrGameOver`, and prints.
    - `text`: one line per event (narration or formatter), with inning separators, then the box score with `--box`.
    - `ndjson`: one envelope per line (E2.5 encoding). This is the format used for golden files (E2.9) and for recording fixtures for the mock SSE server (E7.0).
  - `simcli games --n 100 --seed 1 [--workers 8] [--league-seed 1]`: runs N games with seeds derived via `rng.Hash64(seed, i)` and prints a summary (games, avg runs/team, avg pitches/game, avg innings, extra-inning share, events/game, wall time, games per second). Results are aggregated in game-index order, so output doesn't depend on `--workers`.
  - `simcli version`: prints the engine version and sim config hash.
- [x] Exit codes: 0 on success, 1 on engine error (print the seed and the last event to stderr for reproduction), 2 on usage error.
- [x] Makefile: `make sim` (one game, seed 42, text + box).

## Out of scope

- `simcli calibrate` and the target report: E13.1.
- Full box score and stat lines (ER, decisions, fielding): E6.3.
- Narration templates: E4.x.
- DB-backed teams (`--from-db`): later, optional.
- Pacing: E3.1. Runner modes: E3.3.

## Technical notes

- **Packages / files:** `cmd/simcli/{main,game,games,format,box}.go`. Shared snapshot-building helper in `internal/engine` (`NewTeamSnapshot`, E2.2) so the runner (E3) reuses it.
- **Domain names:** `domain.Team.Lineup`, `domain.Team.Pitcher()`, `domain.HandL/HandR`, `Player.Clone`.
- **Gotchas:**
  - Output must be byte-identical for the same flags. Never print wall-clock time in `game` output. Timing goes only in `games` summary lines, which are excluded from determinism checks.
  - Use one `engine.Game` per goroutine. Workers never share an RNG.
  - Load `sim.yaml` once and share the immutable `Constants`.

## Acceptance criteria

- [x] `simcli game --seed 42 --box` plays a complete legal game (9+ innings, a winner) and prints the play-by-play and box score. Running it twice produces byte-identical stdout.
- [x] `--format ndjson` output decodes line by line with `events.Decode` (E2.5). `seq` starts at 1 and is contiguous. The last event is `game_end`.
- [x] Box score consistency: line-score runs equal the final score, the hits total equals the count of `hit` + `home_run` events, and batting R and RBI totals match `run_scored` events.
- [x] `simcli games --n 1000 --workers 1` and `--workers 8` print identical summaries (excluding timing), and 1,000 games finish in under 60 seconds on a dev laptop (D1).
- [x] A different `--seed` gives a different game. A different `--league-seed` gives different teams.
- [x] Runs without a database (never opens or creates a DB file, ignores `DATABASE_PATH`) or network access.
- [x] An engine error exits 1 and prints the reproduction seed.

## Test plan

- A Go test that calls simcli's `run(args, stdout)` for seed 42 twice and compares the outputs.
- A box-score consistency test over 50 seeds.
- The ndjson decode test.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
