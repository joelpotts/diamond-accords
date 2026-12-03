# E18.2 — Close the season

| Field | Value |
|---|---|
| **Epic** | E18 — The Audit |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E16.4, E17.2 |
| **Blocks** | E18.4, E21.4, E21.5, E22.1, E23.2, E23.3, E23.4 |
| **Plan refs** | M5 plan §1 (Champion), §2, §6.1, §10.1, §10.2, §11.1, §12, §14 |
| **Area** | backend + content |
| **Status** | Done |

> **Revised 2026-11-26 (planned, from E16.4):** E16.4 lands first and owns three things this story describes:
> - **`seasons.closed_at`:** E16.4 adds the column, so this story's migration must **not** add it (or drop it in its Down). It still sets it through `CloseSeasonRow ... WHERE closed_at IS NULL`.
> - **The transaction:** the close runs inside the weekly cycle's transaction. Expose `CloseSeasonTx(ctx, q, d CloseDeps, season)` doing all the work on the caller's queries, and keep `CloseSeason` as a thin wrapper that opens its own `store.WriteTx`. Calling `CloseSeason` inside the cycle's transaction would wait on SQLite's single writer forever. E16.4's `Steps.Close` uses `CloseSeasonTx`.
> - **The replay lock:** E16.4 already makes replaying a failed game of a closed season return `409 season_closed` (`games.ErrSeasonClosed` from `games.Service.Replay`). Reuse it rather than adding a second `store.ErrSeasonClosed` in `ResetFailedGame`.

> **Revised 2026-12-01 (planned):** E16.4 landed first. `league.ErrSeasonNotOver` already exists (`internal/league/cycle.go`): return it from `CloseSeasonTx`, don't redeclare it. `seasons.closed_at` exists (migration 00010) and the cycle's close step sets it to the season's CloseAt after `Steps.Close` returns; plug `CloseSeasonTx` into `league.CycleSteps.Close` in `cmd/server/main.go` (`newGameServices`).

## User story

As the league, I want the season closed on Friday evening: the final standings locked, the champion, runner-up and last place decided with clear tiebreakers, the champion's crown counted and next season's sky chosen, so that the Audit, the Reveal, the Grudge, the Underdog and the Hopper all build on one fixed, reproducible result.

## Context

**Revised 2026-12-03 (implemented):** differences from the text below.
- **Built as specified:** migration `00013_season_results.sql` (without `closed_at`, which is E16.4's), `standings.CoinFlip`, `league.LoadSkyColors`/`PickSky`, `content/sky/colors.yaml` (copied from this file), `league.CloseSeasonTx`/`CloseSeason`, the queries, the store readers, the docs. The worked example's three hashes match the story exactly.
- **The pure ranking is `league.FinalOrder(teams, h2h, seed) ([]FinalPlace, error)`** in `internal/league/close.go` (it wraps `standings.Order` with `CoinFlip` and sets the flags and stored tiebreak names); `ErrTooFewTeams` lives in `league`.
- **The cycle step is `league.CloseDeps{Sky, Log}.Step()`**, wired into `CycleSteps.Close` in `cmd/server/main.go`. It records the step's due time (`sc.At`, the season's CloseAt) as `closed_at`, so a rerun writes the same row. `CloseDeps.Store` is only used by `CloseSeason`; `CloseDeps.Now` defaults to the wall clock.
- **Idempotency is keyed on `season_results`, not `closed_at`:** the cycle sets `closed_at` itself after the step returns, and a season E16.4 closed before this story has `closed_at` without results. `CloseSeasonRow` keeps an existing `closed_at` (`COALESCE`) and sets the sky only while `sky_name IS NULL`.
- **The lock was already built** by E16.4 (`store.ErrSeasonClosed` in `ResetFailedGame`, `409 season_closed` in `gameError`, both tested); this story only adds a test that it holds after `CloseSeason` and updates the wording in `docs/api.md`.
- **The teams closed are the season's roster teams** (with their standings row, 0-0 without one), not every row of `teams`.
- **`PickSky`** skips champion colours that don't parse (either case accepted) and falls back to the first entry when none do. The sky file is read as `sky/colors.yaml` from `os.DirFS(CONTENT_DIR)`.
- **`PreviousSeasonPlaces` returns `(Places, ok, error)`**: `ok` is false for a league's first season or a previous season that isn't closed.
- **Head-to-head sums are `COALESCE`d:** a final game without scores (test fixtures) would otherwise make the sum NULL.
- **Tests:** the exact worked example (ids, ranks, flags, tiebreaks, sky) is asserted on the pure parts with the story's team ids. The database test (`TestCloseSeason`) uses a generated 6-team league with the same shape: a three-way head-to-head tie on top, a split pair at the bottom decided by the coin (expected order from `CoinFlip`), run differentials pointing the other way, and a failed and an aborted game that would change the order if counted. Also idempotency, not-over (scheduled and in-progress), atomicity (`closeFault` after the results and the crown), the lock, the readers, and `TestCycleRunsTheClose`, which runs the real cycle on a temp database through the close and into season 2.
- **Not done by hand:** the dev-cycle run in the test plan; `TestCycleRunsTheClose` drives the same cycle code on a temp database instead.

**Product decisions (already made):**
- **The champion is the best record at Friday's close.** No postseason (M5 plan §1).
- **Friday close** (§2): after the last game-day (about 18:00 UTC) the standings are locked; champion, runner-up and last place are decided. **Ties: head-to-head, then a COMMISSIONER coin flip, seeded.** Run differential stays sealed, so it is **not** a tiebreaker.
- Records are league-wide: champion = best record of all teams, runner-up = second, last place = worst (§10.1, §10.2: "worst record; ties as in §2").
- **A title adds a crown** (§11.1). The third crown triggers the Hopper at the end of the Reveal (E22.1), which resets crowns to 0 but keeps **all-time titles**.
- `season_results` holds season, team, final rank, W, L and the champion / runner-up / last flags (§12). Crowns and titles live on teams or are derived from it (§12).
- **The Diamond Scepter** (§14, `lore.md` §3.1): the champion chooses the official colour of next season's sky. In-game, the Reveal announces *"Next season's sky: Warning-Light Red"*, **drawn from the champion's colours**, and the site shows it as text all next season. Reference the lore, never explain it: no copy says why the champion picks the sky.
- Determinism: the season seed (`hash(leagueSeed, N)`, E16.3) with named streams/labels. The close reads only stored results; no game reads it back (team abilities read "last season's results" through their own stored config, E21.x).

**How it works today:**
- Standings: `standings` table (`migrations/00005_stat_lines_and_standings.sql:54-65`: W, L, RS, RA, streak, last10), kept by `store.FinishGame` and rebuilt by `store.RecomputeStandings` (`internal/store/finish.go:233-312`) from **final** games only. `store.SeasonStandings` (`internal/store/league.go:124-160`) returns every team with its record (`HasRecord` false and zeros before it has played).
- E17.2 adds the pure package `internal/league/standings` (`Team`, `HeadToHead`, `Order(teams, h2h, tie TieFunc) []Placed`, `Tiebreak` = `""`/`head_to_head`/`tie`, `ByID`) and `store.HeadToHead(ctx, season) ([]PairRecord, error)`.
- Game statuses (`migrations/00004_games_and_events.sql:22-23`): `failed` and `aborted` games are never counted in standings. The scheduler completes a season when no game is `scheduled` or `in_progress` (`internal/league/scheduler.go:450-519`, `CountOpenGames` in `queries/scheduler.sql:36-41`), so a season can complete with failed games in it.
- A failed game can be replayed later: `POST /admin/games/{id}/replay` → `games.Service` → `store.ResetFailedGame` (`internal/store/finish.go:370-395`) moves it back to `scheduled` and it runs again; when final, `FinishGame` updates the standings. Errors map to 409s in `gameError` (`internal/api/admin_games.go:171-198`).
- Season config: `league.LoadConfig` (`internal/league/season.go:136-147`) returns `SeasonConfig` with `Seed Seed` (`internal/league/config.go:123`, a `uint64`). E16.3 sets it to `hash(leagueSeed, N)`.
- Team colours: `teams.colors` is a JSON array of `#RRGGBB` strings, first the primary (`internal/store/reference.go:95-105`; `config/league.yaml` from E16.1).
- Seeded randomness: `rng.Hash64(root, labels...)` (`internal/engine/rng/rng.go:74-88`: SplitMix64 then FNV-1a per label; frozen).
- The cycle: E16.4's crash-safe state machine runs injected step functions, each idempotent and in one transaction; its **close** step is this story's function. Season statuses stay `draft/scheduled/running/paused/completed` (`migrations/00002_reference_data.sql:88`); the cycle state is E16.4's (`league_meta`).
- Content files are read from `CONTENT_DIR` at server start (`cmd/server/main.go:141-154`), YAML with unknown keys rejected and every problem reported.

**Decision: what "lock" means.** Closing writes `season_results` and `seasons.closed_at` once. From then on the season's results never change: `store.ResetFailedGame` refuses a game of a closed season (`ErrSeasonClosed`, a 409 `season_closed` from the replay endpoint), so a failed game left at the close stays unplayed and the final standings and every later offseason step stay consistent. Failed and aborted games at the close simply don't count (as in the standings all season); the close logs how many there were.

**Decision: the close needs a completed season.** It returns `ErrSeasonNotOver` (and writes nothing) while any game is `scheduled` or `in_progress`, so E16.4 retries on its next tick. It doesn't change `seasons.status`.

**Decision: crowns are a column, titles are derived.** `teams.crowns` (reset by E22.1) is incremented in the close's transaction; a team's all-time titles are `count(*)` of its `champion = 1` rows in `season_results`, so they can't drift. `season_results.crowns` records the team's crowns after that season, for the history page and narration ("the two-time champion Ironclads").

**Decision: when the results are public.** The plan publishes champion, runner-up, last place and crowns at the Audit (§6.1). This story stores them and adds store readers; it adds **no public endpoint**. E18.4's `GET /seasons/{id}/offseason` publishes them, and E23.x shows them. The standings response is unchanged (its order is E17.2's, which differs from the final rank only where a coin flip decided).

**Decision: the sky colour.** "Drawn from the champion's colours" needs a public name. A content list of named sky colours ships with this story; the close draws one of the champion's colours and takes the nearest named colour.

## Scope

- [x] **Migration** (`make migrate-new name=season_results`, the next free number):
  ```sql
  -- +goose Up
  -- The close of a season (E18.2): final standings written once by
  -- league.CloseSeason and never updated, the champion's crowns, and the
  -- sky the champion chose for the next season.
  CREATE TABLE season_results (
      season_id  TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
      team_id    TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
      final_rank INTEGER NOT NULL CHECK (final_rank >= 1),  -- 1 = champion, league-wide
      w          INTEGER NOT NULL CHECK (w >= 0),
      l          INTEGER NOT NULL CHECK (l >= 0),
      champion   INTEGER NOT NULL DEFAULT 0 CHECK (champion IN (0, 1)),
      runner_up  INTEGER NOT NULL DEFAULT 0 CHECK (runner_up IN (0, 1)),
      last_place INTEGER NOT NULL DEFAULT 0 CHECK (last_place IN (0, 1)),
      -- what set its place among teams with the same record; NULL when no
      -- other team had its record
      tiebreak   TEXT CHECK (tiebreak IS NULL OR tiebreak IN ('head_to_head', 'coin_flip')),
      crowns     INTEGER NOT NULL CHECK (crowns >= 0),      -- the team's crowns after this season
      PRIMARY KEY (season_id, team_id),
      UNIQUE (season_id, final_rank),
      CHECK (champion + runner_up + last_place <= 1)
  ) STRICT;
  CREATE UNIQUE INDEX season_results_champion  ON season_results (season_id) WHERE champion = 1;
  CREATE UNIQUE INDEX season_results_runner_up ON season_results (season_id) WHERE runner_up = 1;
  CREATE UNIQUE INDEX season_results_last      ON season_results (season_id) WHERE last_place = 1;
  CREATE INDEX season_results_team ON season_results (team_id);

  ALTER TABLE seasons ADD COLUMN closed_at TEXT; -- RFC3339 UTC, set once by the close
  ALTER TABLE seasons ADD COLUMN sky_name  TEXT; -- next season's sky, chosen at this season's close
  ALTER TABLE seasons ADD COLUMN sky_hex   TEXT CHECK (sky_hex IS NULL OR (length(sky_hex) = 7 AND substr(sky_hex, 1, 1) = '#'));

  ALTER TABLE teams ADD COLUMN crowns INTEGER NOT NULL DEFAULT 0 CHECK (crowns >= 0); -- E22.1 resets it

  -- +goose Down
  ALTER TABLE teams DROP COLUMN crowns;
  ALTER TABLE seasons DROP COLUMN sky_hex;
  ALTER TABLE seasons DROP COLUMN sky_name;
  ALTER TABLE seasons DROP COLUMN closed_at;
  DROP INDEX season_results_team;
  DROP INDEX season_results_last;
  DROP INDEX season_results_runner_up;
  DROP INDEX season_results_champion;
  DROP TABLE season_results;
  ```
- [x] **The ranking** (pure, in `internal/league/standings`, E17.2's package):
  - `func CoinFlip(seasonSeed uint64) TieFunc`: orders the group by `rng.Hash64(seasonSeed, "commissioner-coin", teamID)` ascending (the lowest hash wins the flip); equal hashes (never in practice) by team id. It doesn't depend on the group's order or on other groups, so it can't move when anything else changes.
  - The final order is `Order(all teams of the season, h2h, CoinFlip(seed))`: win percentage, then head-to-head among tied teams (applied again to every smaller tied group), then the coin flip. `ByTie` is stored as `coin_flip`, `ByHeadToHead` as `head_to_head`, `ByRecord` as NULL.
  - `final_rank` is the position (1..n). Champion = rank 1, runner-up = rank 2, last place = rank n. A league needs at least 3 teams (`ErrTooFewTeams` otherwise; the dev league has 6).
- [x] **Worked example** (season seed 42; ids illustrative, E16.1 fixes them):
  - Top of the table: `helios-blackout`, `omnidyne-ironclads` and `gulp-city-snackhawks` all finish 72-42 (.632); the next team is 70-44.
    Head-to-head among the three: Helios vs OmniDyne 7-5, Helios vs Gulp 6-6, OmniDyne vs Gulp 8-4.
    Mini-league: Helios 13-11 (.542), OmniDyne 5-7 + 8-4 = 13-11 (.542), Gulp 6-6 + 4-8 = 10-14 (.417).
    Gulp is 3rd (`head_to_head`). Helios and OmniDyne go again on their own games: Helios 7-5, so **Helios is champion** (rank 1, `head_to_head`) and **OmniDyne runner-up** (rank 2, `head_to_head`).
  - Bottom: `sanitron-scrubbers` and `petronix-robo-hounds` both finish 41-73 and split their series 6-6. Head-to-head can't separate them: the coin flip. `rng.Hash64(42, "commissioner-coin", "sanitron-scrubbers")` = `0x51a3074d5660e2fb` and `rng.Hash64(42, "commissioner-coin", "petronix-robo-hounds")` = `0xc3f5d1fa0b1c86bc`. Sanitron's is lower, so Sanitron is 19th and **Petronix last** (rank 20), both `coin_flip`.
  - Every other team has a record of its own: `tiebreak` NULL.
  - Crowns: Helios had 1 crown, so `teams.crowns` becomes 2 and Helios's row has `crowns = 2`; every other row has its team's unchanged count.
  - Sky: Helios's colours are `["#FFC400", "#1A1A1A"]` (illustrative). Index `rng.Hash64(42, "sky", "helios-blackout") % 2` = 0, so `#FFC400`; the nearest named colour is **Hazard Tape Yellow** (`#F7D117`, squared RGB distance 762). `sky_name = 'Hazard Tape Yellow'`, `sky_hex = '#F7D117'` on the closed season.
  - A unit test asserts exactly these values.
- [x] **Sky colours: content** `content/sky/colors.yaml`, loaded by `league.LoadSkyColors(fsys fs.FS) ([]SkyColor, error)` (`type SkyColor struct { Name, Hex string }`) from `os.DirFS(cfg.ContentDir)` at server start. Unknown keys rejected (`dec.KnownFields(true)`); validation reports every problem with the file and entry: a name 3-30 characters, unique (case-insensitive); `hex` matching `^#[0-9A-F]{6}$`, unique; at least 12 entries. Order matters only for ties (the first wins). Ship exactly:
  ```yaml
  # Named sky colours (E18.2). At a season's close the champion's colours
  # pick next season's sky: one of the champion's colours, then the nearest
  # name here. Public text: never explain why.
  colors:
    - { name: "Warning-Light Red",          hex: "#D0312D" }
    - { name: "Emergency Exit Red",         hex: "#A3122A" }
    - { name: "Traffic Cone Orange",        hex: "#FF6F1E" }
    - { name: "Nacho Cheese Orange",        hex: "#F2A541" }
    - { name: "Breakfast Soup Gold",        hex: "#D9A928" }
    - { name: "Hazard Tape Yellow",         hex: "#F7D117" }
    - { name: "Highlighter Yellow",         hex: "#E8F33A" }
    - { name: "Static Green",               hex: "#8DBF59" }
    - { name: "Screen-Saver Green",         hex: "#2FA84F" }
    - { name: "Server-Room Green",          hex: "#0E6B3A" }
    - { name: "Mint Condition",             hex: "#A8E6CF" }
    - { name: "Pool Party Teal",            hex: "#1FB5B0" }
    - { name: "Hologram Cyan",              hex: "#3FE0F0" }
    - { name: "Perfect May Blue",           hex: "#8EC5F0" }
    - { name: "Factory Default Blue",       hex: "#6CB4EE" }
    - { name: "Corporate Memo Blue",        hex: "#2F5DA8" }
    - { name: "Late-Night Broadcast Blue",  hex: "#1C2A6B" }
    - { name: "Night-Shift Navy",           hex: "#121A3A" }
    - { name: "Ultraviolet Billboard",      hex: "#6A2BD9" }
    - { name: "Grape Soda Purple",          hex: "#7B3FA0" }
    - { name: "Lavender Pillow",            hex: "#C9B6E4" }
    - { name: "Bubblegum Pink",             hex: "#F59AC3" }
    - { name: "Neon Sign Pink",             hex: "#FF3EA5" }
    - { name: "Lawn Flamingo Pink",         hex: "#F7768E" }
    - { name: "Rust Bucket Brown",          hex: "#8B4A2B" }
    - { name: "Cardboard Box Brown",        hex: "#B78B5C" }
    - { name: "Hold Music Grey",            hex: "#9AA0A6" }
    - { name: "Parking Garage Grey",        hex: "#5E5E5E" }
    - { name: "Polished Chrome",            hex: "#C0C6CC" }
    - { name: "Total Blackout",             hex: "#111111" }
    - { name: "Copy-Paper White",           hex: "#F4F4F0" }
  ```
  `league.PickSky(seasonSeed uint64, championID string, championColors []string, sky []SkyColor) SkyColor` (pure): the colour at index `rng.Hash64(seasonSeed, "sky", championID) % len(championColors)`, then the entry with the smallest squared RGB distance (first in file order on a tie). A champion with no valid colours gets the first entry.
- [x] **The close step** `internal/league/close.go`:
  ```go
  // CloseDeps are what CloseSeason needs.
  type CloseDeps struct {
      Store *store.Store
      Sky   []SkyColor
      Now   func() time.Time // the cycle's clock (closed_at)
      Log   *slog.Logger
  }

  // CloseSeason locks a completed season's final standings (E18.2). It is
  // idempotent: a season already closed returns nil and changes nothing.
  func CloseSeason(ctx context.Context, d CloseDeps, season SeasonID) error
  ```
  In **one** `store.WriteTx` transaction: return nil if `seasons.closed_at` is set; `ErrSeasonNotOver` if any game is `scheduled` or `in_progress`; read the standings (W, L per team: every team of the league, zeros if it never finished a game), the head-to-head records, the season seed, and the champion's colours; rank; insert the `season_results` rows; `UPDATE teams SET crowns = crowns + 1` for the champion; set `closed_at`, `sky_name`, `sky_hex`. Log the champion, runner-up, last place, the tiebreaks used and the count of failed or aborted games. E16.4's close step calls it (wrap it to E16.4's step signature if it differs).
- [x] **Queries** (`queries/season_results.sql`, `make sqlc`): `InsertSeasonResult`, `ListSeasonResults` (by rank), `IncrementCrowns`, `CloseSeasonRow` (`UPDATE seasons SET closed_at = ?, sky_name = ?, sky_hex = ? WHERE id = ? AND closed_at IS NULL`, `:execrows`), `GetSeasonClose`.
- [x] **Store readers** for later stories (`internal/store/results.go`): `SeasonResults(ctx, season) ([]SeasonResult, error)` (by rank; `SeasonResult{TeamID string; Rank, W, L, Crowns int; Champion, RunnerUp, LastPlace bool; Tiebreak string}`; `ErrNotFound` when not closed), `SeasonClose(ctx, season) (SeasonCloseInfo, error)` (`ClosedAt`, `SkyName`, `SkyHex`), `TeamHonours(ctx) (map[string]Honours, error)` (`Honours{Crowns, Titles int}`; titles = champion rows), `PreviousSeasonPlaces(ctx, season)` returning last season's champion, runner-up and last place ids (for E21.4/E21.5, via E16.3's previous-season link).
- [x] **Lock**: `store.ResetFailedGame` returns `ErrSeasonClosed` for a game whose season has `closed_at`; `gameError` maps it to `409 season_closed` ("the season is closed; its results are final").
- [x] **Docs:** `docs/league.md` ("Closing a season": the rule, the tiebreak, the worked example, the lock, crowns and titles, the sky); `docs/schema.md`; `docs/api.md` (the new 409 on replay).

## Out of scope

- Publishing the results (Audit page, `GET /seasons/{id}/offseason`): E18.4, E23.1. History page: E23.2. Crown badges: E23.3. Crown narration: E23.4.
- Announcing the sky at the Reveal and showing it all season: E19.6/E23.1 (the announcement) and E23.3 (the app shell text).
- The Grudge and Underdog abilities that read runner-up and last place: E21.4, E21.5. The Hopper on the third crown: E22.1.
- Running the close on a timer, retries and admin controls: E16.4, E16.5.
- Postseason games (never in M5).

## Technical notes

- **Packages / files:** `migrations/`, `queries/season_results.sql`, `internal/store/{results.go,finish.go}`, `internal/league/{close.go,sky.go}`, `internal/league/standings/coin.go`, `content/sky/colors.yaml`, `cmd/server/main.go` (load the sky colours, pass them to the cycle), `internal/api/admin_games.go`.
- **Determinism:** the result is a pure function of (records, head-to-head, season seed, champion colours, sky list). The coin flip and the sky use `rng.Hash64` labels (`"commissioner-coin"`, `"sky"`), never a shared stream, so neither depends on the other or on processing order. Never range over a map into the output.
- **Purity:** `CoinFlip` lives in the pure `internal/league/standings` (it imports only `internal/engine/rng`). `PickSky` is pure too (put it where no I/O is imported, or in `standings` if that's simpler).
- **One transaction, idempotent:** the `closed_at IS NULL` guard on `CloseSeasonRow` (checked rows = 1) plus the early return make a repeated or racing call harmless, and crowns can't be counted twice. A fault-injection test aborts after the inserts and checks nothing was written.
- **Never run differential:** a test gives two tied teams very different run differentials and checks they're ordered by head-to-head, then the coin.
- **Gotchas:** compare percentages exactly (E17.2's cross-multiplication), never with floats. A team that finished no game is 0-0 (.000). A sky colour must come from the champion's own colours, not the whole palette.

## Acceptance criteria

- [x] The worked example's ranks, flags, `tiebreak` values, crowns and sky are produced exactly (a unit test on the pure parts and an integration test on a `storetest.New(t)` database).
- [x] Closing twice writes once: the second call returns nil, `teams.crowns` went up by exactly 1, and `season_results` has one row per team.
- [x] A season with a game still `scheduled` or `in_progress` returns `ErrSeasonNotOver` and writes nothing.
- [x] Failed and aborted games don't count; after the close, `POST /admin/games/{id}/replay` on a failed game of that season is `409 season_closed`.
- [x] Every season's ranking is the same for any input order and on repeated runs (property test over many seeded random leagues); champion, runner-up and last place are always ranks 1, 2 and n with exactly one of each.
- [x] Run differential never changes the order (the test above).
- [x] `content/sky/colors.yaml` loads; the validation table test has one failing case per rule (unknown key, short name, duplicate name, bad hex, duplicate hex, too few entries) and reports the file and entry.
- [x] `TeamHonours` counts titles from `season_results` and crowns from `teams`.

## Test plan

- `go test ./internal/league/standings -count=1` (`CoinFlip` with the hashes above, order independence, the worked example).
- `go test ./internal/league -count=1` (`PickSky`, `LoadSkyColors` table test, `CloseSeason` on a temp database: example, idempotency, not over, atomicity, lock).
- `go test ./internal/store ./internal/api -count=1` (readers; the 409).
- `make sqlc && make sqlc-check`; `gofmt -l cmd internal`; `go vet ./...`; `go build ./...`; `go test ./... -count=1`; `go test -race -short -count=1 ./...`; `make lint`.
- By hand with the dev cycle (E16.5) on a scratchpad database (never `:8080` or `data/baseball.db`): fast-forward a season, let the close run, and check `season_results` and the log line.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
