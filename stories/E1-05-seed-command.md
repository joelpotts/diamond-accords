# E1.5 — Seed command

| Field | Value |
|---|---|
| **Epic** | E1 — Domain Model & Data Generation |
| **Milestone** | M1 |
| **Points** | 2 |
| **Depends on** | E0.4, E1.2, E1.4, E1.6, E1.3 |
| **Blocks** | E3.5, E11.1, E12.6 |
| **Plan refs** | §16 (`cmd/seed`), §19.2 (E1.5), §13.1, README working assumption 1 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5 (E16.2): `cmd/seed --league config/league.yaml` seeds the fixed persistent league with stable slug team IDs and deterministic `p_<hex>` player IDs; the ability-rows helper moves to `internal/league`. Random seeding stays for dev, tests and calibration.

## User story

As a developer or admin, I want `cmd/seed` to generate a league and write it to the database idempotently from a seed so that every environment can be populated reproducibly, and re-running the command never creates duplicates.

## Context

- `cmd/seed` "generates league, teams, players into DB" (§16). The AC from §19.2 is **idempotent with a seed flag**.
- It uses the generators from E1.3/E1.4 (`gen.GenerateLeague`), derives visible ratings with E1.2 (`ratings.Derive`, weights from `config/ratings.yaml`), and persists through E1.6 (`store.SaveLeague`).
- League size is configurable. The default is 30 teams (2 leagues × 3 divisions); dev uses something like 6 teams (README assumption 1).
- Rosters and lineups are keyed by `season_id` (E1.6). Each team is 9 players with one fixed lineup (README assumption 4). The seed command creates or uses a default **exhibition** season (`id = "exhibition"`, status `draft`), so exhibition games (E3.5) can run before any real season exists. Real seasons (E11.1) copy or attach rosters later.

**Implemented 2026-11-06.** Differences from the scope below:
- **Detecting "a different league":** migration `00003_league_meta.sql` adds a one-row `league_meta` table holding the seed (bit-cast to `int64`) and the full `gen.LeagueOptions` as JSON. Any difference, including the same seed with a different team count, is refused unless `--reset` is given. A database with teams but no metadata is also refused.
- **One transaction:** `store.SeedLeague(ctx, SeedRequest)` does the check, the optional reset, `EnsureSeason`, `SaveLeague` and the metadata write in one write transaction, so a failed or refused run, or a reset whose save fails, leaves the old league intact. This replaces the separate `LeagueExists`/`ResetReferenceData` helpers.
- **Reset scope:** the reset deletes every league table but keeps `seasons` and `abilities` (ability definitions are content, not generated data).
- **`--mode average`** means `gen.ModeAllAverage` plus neutral parks, which is the calibration league. `gen.Mode` gained a `String()` method for messages.
- **Pacing:** a 30-team seed takes about 30 ms.

## Scope

- [x] `cmd/seed/main.go` flags:
  - `--seed uint64` (required, or default `1`)
  - `--teams int` (default 30), `--leagues int` (2), `--divisions int` (3 per league)
  - `--mode normal|average` (average = calibration league)
  - `--season string` (default `exhibition`)
  - `--reset` (delete existing reference data for this league/season first)
  - `--dry-run` (generate and print the distribution report from `gen.Summarize`; no DB access)
  - `--ratings path` (default from `RATINGS_CONFIG_PATH`)
- [x] Loads config and logger (E0.4) and opens the store at `DATABASE_PATH` (default `data/baseball.db`, migrated on open) unless `--dry-run` is set. Validates the ratings weights at startup (E1.2).
- [x] **Idempotency strategy:** generated IDs are deterministic from the seed (E1.3/E1.4), and all writes are upserts. Running twice with the same seed and flags leaves exactly the same rows (no duplicates, no new attribute versions). If attributes for an existing player differ (e.g. after a generator change), insert a new `player_attributes` version rather than overwriting. Log a warning with the count.
- [x] Running with a *different* seed against a DB that already has a league: refuse with a clear error unless `--reset` is given. The DB holds one league per environment in v1. IDs could collide (`p_1`), so `--reset` is required.
- [x] Everything happens in one transaction (`SaveLeague`), so a failure leaves the DB unchanged.
- [x] Output: a summary log line (teams, players, pitchers, elapsed time) and, with `--dry-run`, a table of attribute means and SDs.
- [x] Makefile target `make seed` (dev defaults: `--seed 1 --teams 6 --leagues 2 --divisions 1`) and `make seed-full` (30 teams).

## Out of scope

- Season creation with config and schedule: E11.1, E11.2 (`POST /admin/seasons`).
- Ability assignment: E9.3. Abilities can be assigned by a later seed flag.
- Multiple leagues per DB.

## Technical notes

- **Packages / files:** `cmd/seed/main.go`, small helpers in `internal/store/reference.go` (`LeagueExists`, `ResetReferenceData`).
- **Config:** `DATABASE_PATH`, `RATINGS_CONFIG_PATH`, `LOG_*`.
- **Gotchas:** the seed (not wall-clock time) is the only source of variation. `created_at`/`valid_from` timestamps are allowed to differ between runs. Idempotency is checked on content, not timestamps.

## Acceptance criteria

- [x] `make seed` on an empty migrated DB creates 6 teams with 9 roster entries each, 54 players with attributes v1 plus visible ratings and pitches, one lineup per team (9 slots, pitcher included), and the `exhibition` season.
- [x] Running the same command again exits 0, and row counts and contents for every reference table are unchanged (integration test compares table dumps excluding timestamps).
- [x] `--seed 2` on a populated DB without `--reset` exits non-zero with a message telling the user to use `--reset`. With `--reset`, it replaces the league.
- [x] `--dry-run` never opens or creates a DB file and prints the distribution report.
- [x] `--teams 7 --leagues 2 --divisions 1` (not divisible) fails fast with a validation error before touching the DB.
- [x] A 30-team seed completes in under 5 seconds on a local DB file.

## Test plan

- Integration test (temp-file DB via `storetest.New(t)`, E0.5; plain `go test`) runs the command's `run(ctx, args)` function twice and diffs the tables, then runs the reset path.
- Unit test for flag parsing and validation.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
