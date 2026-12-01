# E16.2 — Seed the league from the config file

| Field | Value |
|---|---|
| **Epic** | E16 — Persistent League Foundation |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E16.1 |
| **Blocks** | E16.3, E20.1 |
| **Plan refs** | M5 plan §1, §3.1, §3.2, §8.7 (starting gear), §12 (`league_meta`) |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** E20.1 fills the starting-gear hook point left here: `gear.Starting` on its own stream `gear:start`, run only when seeding the persistent league (never in `gen`, so random leagues and calibration don't move).

## User story

As the operator, I want the server to build the persistent league from `config/league.yaml` on a fresh database, and to check the file against the database on every later boot, so that the same 20 teams come back after any restart or rebuild and an accidental edit can't quietly reshape the league.

## Context

**Revised 2026-12-01 (implemented):** differences from the text below.

- **Store types live in `internal/store/leaguefile.go`:** `FileSeedRequest`, `SeedFileLeague`, `LeagueMeta`, `StoredLeague` (with `StoredName`, `StoredDivision`, `StoredTeam`, read by `Store.ReadStoredLeague`), `LeagueChanges`/`TeamCosmetics` and `ApplyLeagueChanges`, plus `SourceRandom`/`SourceFile`. `league.LeagueChanges` embeds `store.LeagueChanges` and adds `Lines` (one log line per edit), so `DiffLeague` returns it.
- **Extra queries:** `SetTeamAbbrev` (the `~<id>` placeholder step), `ListTeamIdentities` and `ListDivisionsAll` (what `ReadStoredLeague` reads) instead of reusing `ListDivisionsWithTeams`. `UpdateTeamCosmetics` casts the park name to `TEXT` so sqlc types it. `GetLeagueMeta` returns `source` and `config_hash` as planned.
- **`gen.PlayerSeedFor` and `gen.PlayerIDFor`** are exported helpers for the two hashes (E22.1 can reuse the scheme). The worked example matched: seed `1205731254591026176`, ID `p_754baf4d5d59`.
- **`parkWindAmong` scales the draw only for a subset of profiles.** The five shares needn't sum to exactly 1.0 in floating point, so multiplying by their total could have moved random parks. `seed --dry-run` (seeds 1-3; 6, 20, 48, 64 teams) is byte-identical to `main`, and every golden passes without `-update`.
- **`gen.ProfileOf`** returns `""` (not `"?"`) for a park matching no profile.
- **`BootResult.Teams`** and **`BootMode.Persistent()`** (true for `seeded` and `file`) were added; the server's `league ready` line logs `mode`, `teams`, `seed`, `changes` and `persistent`. Boot upserts abilities only when it seeds.
- **`cmd/seed --league --reset`** seeds straight through `SeedFileLeague` with `Reset` (it doesn't go through `Boot`), so it doesn't run `StartingGear` yet: E20.1 should pass `After` there too.
- **The sponsor scan** can't search for every key as a substring: many keys are public brands (`aurelian-zephyrs` is *Aurelian Zephyrs*). It checks that no text value *is* a key (keys are lower case, brands aren't), that nothing says "sponsor", and that the keys no public name spells (`horsehide`, `church`) appear nowhere.
- **`make compose-seed`** now runs `seed --league config/league.yaml`: the server seeds an empty compose database itself on first start, so `--teams 20` would be refused afterwards. Any fresh database meant for a random league must be seeded **before** the server first starts (`make demo`, `make season` and `deploy/loadtest.sh` already do).
- **The mismatch error** always says `config/league.yaml` (the `ErrLeagueMismatch` text), even when `LEAGUE_CONFIG_PATH` points elsewhere.
- **Added `make league-season`** (asked for on 2026-12-01): `make season` over the persistent league, in its own database (`data/league.db`), with `LEAGUE_FILE` and `LEAGUE_SHAPE` for the dev league. A one-off season via `cmd/season`, not the weekly cycle.
- Manual boot on a scratchpad database (`:18123`): first boot `mode=seeded teams=20`, second `mode=file changes=0`; a file with a changed seed and *The Snooze Yard* for *The Pillow* exits 1 listing both; a mascot and abbreviation edit is applied and logged.

E16.1 wrote the league down (`config/league.yaml`, `gen.LeagueFile`). This story turns the file into a database: teams with stable slug IDs, players generated from the seed and the team ID, parks whose physics come from the seed within the park name's `fits`. It also adds `cmd/seed --league` and the server's boot check. Season numbers and the weekly cycle come later (E16.3, E16.4).

**Product decisions (already made):**

- M5 starts from a **fresh database** seeded with the 20 teams. The current random league and its seasons aren't migrated (M5 plan §1, §3.1, §16).
- Players aren't in the file; they're generated from `hash(seed, teamID, lineupSlot)`, so the starting rosters are fixed (M5 plan §3.1).
- Park physics come from the seed, constrained to the park name's `fits` (M5 plan §3.1).
- **First boot:** the league is seeded from the file. **Later boots:** the server checks that the database league matches the file's team IDs. Cosmetic edits (names, colours) are applied; adding, removing or moving teams is refused with a clear error (M5 plan §3.1).
- `cmd/seed --league config/league.yaml --dry-run` prints the league (M5 plan §3.1).
- Random leagues (`content/names/teams.yaml`, `cmd/seed --teams`) stay for simcli, tests and calibration (M5 plan §3.1). `make demo` and `make season` keep working unchanged.
- About 10% of generated players start with one Standard gear piece (M5 plan §8.7, §16): **E20.1** does it. This story leaves the hook point.
- Sponsors stay behind the scenes: never in the database, the API or events (lore §0.3; `docs/generation.md`).
- Fully random and goofy: generated players use the same distributions as today; nothing is tuned to a position or a sponsor (`TestNothingIsOptimised`, `TestNoRoleBasedStats`).

**Decision (when the server seeds):** the server seeds only an **empty** database (no `league_meta` row and no teams). A database seeded with a random league by `cmd/seed --teams` (`make demo`, `make season`, the user's `data/baseball.db`) keeps working exactly as today: the server logs that the persistent league is off and E16.4's cycle doesn't run. This keeps every existing workflow intact without a new switch.

**Decision (player IDs):** a config league's players get opaque, deterministic IDs: `p_` followed by the top 48 bits of `rng.Hash64(seed, "player-id", teamID, slot)` as 12 lower-case hex digits (`p_754baf4d5d59`). They don't depend on file order (reordering teams in a division changes nothing), don't name a team (a player can later leave through the Hopper, E22.1) and don't collide with the `p_<n>` IDs of random leagues. Generation fails loudly on a duplicate (it won't happen with 180 players). Later stories that generate players (the Hopper Draw, E22.1) use the same scheme with their own labels.

**Decision (the sponsor is never stored, so the file's hash is):** `league_meta` gets `source` (`random` or `file`) and `config_hash` (SHA-256 of the file's bytes, hex). The file itself is not stored: it contains sponsor keys, which must stay out of the database. The boot check compares the file with the stored rows (`teams`, `divisions`, `leagues`).

**Decision (what is cosmetic):** league and division names, and a team's `prefix`, `mascot`, `abbrev`, `colors` and `park` *name*. Everything else is structural and refused: the seed, the set of team IDs, which division (by position) a team is in, the number of leagues or divisions, and a park whose `fits` don't include the stored park's wind profile (park physics never change after seeding; renaming *The Foundry* to *The Kiln* would turn an open park into a dome by name only).

### How it works today

- **Random seeding.** `cmd/seed` (`cmd/seed/main.go`) parses `--seed`, `--teams`, `--leagues`, `--divisions`, `--mode`, `--season`, `--reset`, `--dry-run`, `--ratings` (lines 41-76), loads names, the ability catalog and registry (lines 97-113), builds `gen.LeagueOptions` and generates with `gen.GenerateLeague` (lines 115-130), prints `gen.TeamsReport` and `gen.Summarize` on `--dry-run` (lines 132-136), otherwise migrates, upserts abilities with `abilityRows` (lines 146-152, defined at lines 196-220) and calls `store.SeedLeague` (lines 158-167).
- **Store.** `store.SeedLeague` (`internal/store/seed.go:36-66`) runs one write transaction: `checkSameLeague` (lines 70-95: an empty database or the same `gen.LeagueOptions` passes; anything else is `ErrLeagueExists`) or `resetReferenceData` (lines 100-111), then `EnsureSeason`, `saveLeague` (`internal/store/reference.go:55-92`: leagues, divisions, `UpsertTeam`, `savePlayer` with versioned attributes, rosters and lineups into the season, default `exhibition`) and `UpsertLeagueMeta` (seed bit-cast to `int64`, options JSON).
- **`league_meta`** (`migrations/00003_league_meta.sql`): one row (`id = 1`), `seed INTEGER`, `options TEXT` (JSON of `gen.LeagueOptions`), `created_at`. Queries `GetLeagueMeta`, `UpsertLeagueMeta`, `CountTeams` in `queries/seed.sql:3-11`. Read only by `checkSameLeague`; `cmd/seed/main_test.go:51-169` checks the row.
- **Teams.** `migrations/00002_reference_data.sql:19-27`: `teams (id, city, name, abbrev UNIQUE, colors JSON, division_id, park JSON)`. `UpsertTeam` (`queries/reference.sql:12-17`) updates every column on conflict. The park JSON is `domain.Park` (name, fence points, factors, dome, wind).
- **Team generation.** `TeamGenerator.team` (`internal/domain/gen/team.go:71-101`): IDs `t_<n>`, identity from the sponsor, park physics from `park(stream("park"))` (`internal/domain/gen/park.go:72-99`) which draws the wind profile over all five profiles by share (`parkWind`, `park.go:104-122`; shares dome 0.10, sheltered 0.25, open 0.40, gusty 0.20, exposed 0.05 at `park.go:35-41`), then nine players in `lineupPositions` order (P, C, 1B, 2B, 3B, SS, LF, CF, RF; `team.go:25`), the lineup shuffled by `stream("lineup")`.
- **Players.** `PlayerGenerator.Player` (`internal/domain/gen/player.go:76-91`) gives `p_<n>` IDs and draws each section from its own stream of `(seed, n)` (`player.go:122-124`). Abilities come from `cfg.Abilities.Pool` (the registry's drawable lists, `cmd/seed/main.go:123-126`).
- **The wind profile of a stored park** is worked out by `profileOf` in a test (`internal/domain/gen/lore_test.go:129-139`: a dome, else the profile with the park's `meanMph`).
- **The server** (`cmd/server/main.go`): `setup` (lines 125-170) loads and validates config files and content (fail fast) but not `content/names`; `main` opens and migrates the store (lines 196-200), builds `newGameServices` (line 215), recovers games and starts the scheduler. It never seeds. Process config is `internal/config/config.go:28-81` (`CONTENT_DIR`, `SIM_CONFIG_PATH`, …); `internal/config/config_test.go:14` lists every variable.
- **Make targets:** `seed`, `seed-full`, `demo-seed`, `season-setup` (`Makefile:42-43, 94-101, 192-198`) all use `cmd/seed --teams`.

## Scope

### 1. Generating the league from the file (`internal/domain/gen`)

- [x] `func GenerateFromFile(f LeagueFile, cfg Config) (GeneratedLeague, error)` in a new `internal/domain/gen/fromfile.go`. It validates `f` against `cfg.Names.Teams` first, then:
  - **Leagues and divisions:** `League{ID: "L<i>", Name}` and `Division{ID: "L<i>-D<j>", LeagueID, Name}` by position (1-based), names from the file.
  - **Teams,** in file order: `domain.Team{ID: entry.ID, City: entry.Prefix, Name: entry.Mascot, Abbrev: entry.Abbrev, Colors: [2]string(entry.Colors), LeagueID, DivisionID}`. `GeneratedLeague.Sponsors[i]` is `entry.Sponsor` (dry-run only, never stored).
  - **Park:** physics from `ParkFor(stream(f.Seed, "park", id), fits)` where `fits` is the sponsor's `fits` for `entry.Park`; the name is `entry.Park`.
  - **Players:** for each slot `k` of `lineupPositions` (0 = P, 1 = C, …, 8 = RF): `NewPlayerGenerator(rng.Hash64(f.Seed, "player", id, strconv.Itoa(k)), cfg)` then `.Player(Options{Position: lineupPositions[k]})`, and the ID replaced with `fmt.Sprintf("p_%012x", rng.Hash64(f.Seed, "player-id", id, strconv.Itoa(k))>>16)`. The roster is in slot order (pitcher first), as `TeamGenerator.team` does.
  - **Batting order:** `Lineup[k] = {PlayerID, Position}` in slot order, then shuffled with `stream(f.Seed, "lineup", id)`, the same `Shuffle` call as `team.go:95-96`.
  - Returns an error naming the team if two players get the same ID.
- [x] `stream(seed uint64, labels ...string) *rand.Rand` (unexported, in `fromfile.go`): `h := rng.Hash64(seed, labels...)`; `rand.New(rand.NewPCG(h, rng.SplitMix64(h)))`. Each team's park, each player and each lineup is a function of (seed, team ID, slot) only: the file's order and the other teams never move them.
- [x] `func ParkFor(r *rand.Rand, fits []string) (domain.Park, string)` in `park.go`: the same fence, wall-height and factor draws as `park`, without its legacy name draw, then the wind profile drawn **only among `fits`**, each weighted by its share renormalised. Refactor `parkWind` into `parkWindAmong(r, profiles []windProfile)` and keep `park` calling it with all five, so random parks don't move (`TestNamesNeverMoveAnything`, `TestTeamGolden` and the engine goldens pass without `-update`). Always three draws in the wind step, as today.
  - **Worked example:** *The Foundry* fits `[open, gusty, exposed]`, shares 0.40 + 0.20 + 0.05 = 0.65. With `x = r.Float64() × 0.65`: x < 0.40 → open (61.5%), x < 0.60 → gusty (30.8%), else exposed (7.7%). *Cloudtop Park* fits `[exposed]`: always exposed (15 mph mean, 6 SD, prevailing 30%). *The Pillow* fits `[dome]`: always a dome, no wind.
- [x] Export the stored-park helper: `func ProfileOf(p domain.Park) string` in `park.go` (moved from `lore_test.go:129-139`; the test uses it).
- [x] **Worked example values** (computed with a re-implementation of `rng.Hash64`; if a Go test disagrees, Go is right: fix this table in the Revised note): seed `20261130`, team `aurelian-zephyrs`, slot 0 (the pitcher): player seed `rng.Hash64(20261130, "player", "aurelian-zephyrs", "0")` = `1205731254591026176`, ID `p_754baf4d5d59`. A test pins both.

### 2. Storage

- [x] A new migration (`make migrate-new name=league_meta_source`):

```sql
-- +goose Up
-- Where the stored league came from (E16.2): 'random' (cmd/seed --teams) or
-- 'file' (config/league.yaml). config_hash is the SHA-256 of the league file
-- the database was last checked against; the file itself isn't stored (its
-- sponsors stay behind the scenes).
ALTER TABLE league_meta ADD COLUMN source TEXT NOT NULL DEFAULT 'random'
    CHECK (source IN ('random', 'file'));
ALTER TABLE league_meta ADD COLUMN config_hash TEXT;
-- +goose Down
ALTER TABLE league_meta DROP COLUMN config_hash;
ALTER TABLE league_meta DROP COLUMN source;
```

- [x] Queries in `queries/seed.sql`: `GetLeagueMeta` also returns `source` and `config_hash`; new `UpsertFileLeagueMeta` (seed, options, `source = 'file'`, config_hash); `SetLeagueConfigHash`. In `queries/reference.sql`: `UpdateTeamCosmetics` (city, name, abbrev, colors, and the park's name with `json_set(park, '$.name', ?)`), `UpdateLeagueName`, `UpdateDivisionName`. Run `make sqlc`.
- [x] `store.SeedFileLeague(ctx, req FileSeedRequest) (SaveResult, error)` in `internal/store/seed.go`, one write transaction:

```go
// FileSeedRequest seeds the league from config/league.yaml (E16.2).
type FileSeedRequest struct {
	League     gen.GeneratedLeague // from gen.GenerateFromFile
	Seed       uint64
	ConfigHash string             // hex SHA-256 of the file's bytes
	SeasonID   string             // rosters go here; default "exhibition"
	SeasonName string
	Weights    ratings.Weights
	Reset      bool
	// After runs last, inside the same transaction: starting gear (E20.1).
	// nil: nothing.
	After func(ctx context.Context, q *db.Queries) error
}
```

  It refuses a non-empty database (`ErrLeagueExists`, saying which kind of league is there) unless `Reset`, then `EnsureSeason`, `saveLeague`, `UpsertFileLeagueMeta` (`options` = `{"teams":20,"leagues":2,"divisionsPerLeague":2}`: the shape, no sponsors) and `After`.
- [x] `store.LeagueMeta(ctx) (LeagueMeta, error)` returning `{Source string; Seed uint64; ConfigHash string; Teams int}`, with `Source == ""` for an empty database (no row and no teams) and `"random"` for teams without a row (a league older than `league_meta`).
- [x] `store.ApplyLeagueChanges(ctx, changes LeagueChanges, configHash string) error`: the cosmetic updates of section 3 and the new hash in one write transaction. `teams.abbrev` is `UNIQUE`, so two teams swapping abbreviations must not fail halfway: first set every changed team's abbreviation to a placeholder (`'~' || id`), then to the new values.
- [x] `checkSameLeague` (`seed.go:70-95`) says `(a league from a league file; cmd/seed --league manages it)` when it meets `source = 'file'`, so `cmd/seed --teams` never overwrites a file league without `--reset`.

### 3. The boot check (`internal/league/boot.go`)

- [x] Types and function:

```go
// BootMode says what the database held at boot.
type BootMode string

const (
	BootSeeded BootMode = "seeded" // it was empty: seeded from the file
	BootFile   BootMode = "file"   // it holds the file's league: checked, cosmetic edits applied
	BootRandom BootMode = "random" // it holds a random league (cmd/seed --teams): the persistent league is off
)

// ErrLeagueMismatch is a league file whose structure differs from the stored league.
var ErrLeagueMismatch = errors.New("league: config/league.yaml doesn't match the stored league")

// BootDeps are what Boot needs.
type BootDeps struct {
	Store     *store.Store
	File      gen.LeagueFile // loaded; Boot validates it
	FileHash  string         // hex SHA-256 of the file's bytes
	Gen       gen.Config     // names, and the ability pool (registry.Drawable)
	Weights   ratings.Weights
	Abilities []store.Ability // AbilityRows: upserted before players are saved
	// StartingGear gives some generated players a Standard piece (E20.1),
	// inside the seed transaction. nil: none.
	StartingGear func(ctx context.Context, q *db.Queries, gl gen.GeneratedLeague) error
	Logger       *slog.Logger
}

// BootResult is what Boot did.
type BootResult struct {
	Mode       BootMode
	LeagueSeed uint64
	Changes    []string // cosmetic changes applied, one line each
}

// Boot seeds an empty database from the league file, checks a file league
// against it (applying cosmetic edits, refusing structural ones with
// ErrLeagueMismatch listing every difference), or leaves a random league
// alone.
func Boot(ctx context.Context, d BootDeps) (BootResult, error)

// DiffLeague compares a league file with the stored league: the cosmetic
// changes to apply and the structural differences that are refused.
func DiffLeague(f gen.LeagueFile, names gen.TeamNames, stored StoredLeague) (LeagueChanges, []string)
```

  `StoredLeague` is read with the existing `ListDivisionsWithTeams` plus a team read (city, name, abbrev, colors, park). `DiffLeague` is pure, so the table test needs no database.
- [x] **Structural differences** (each one line, all reported, the error wraps `ErrLeagueMismatch`):
  - `seed 20261130 in the file, 20261129 stored`;
  - `team sanitron-scrubbers is in the file but not in the database (adding teams isn't allowed)`, and the reverse (`removing`);
  - `team helios-blackout moved from L2-D1 (Canyon League / Uptown) to L2-D2 (Canyon League / Downtown)`;
  - `2 leagues stored, 3 in the file`; `L1 has 2 divisions stored, 1 in the file`;
  - `team omnidyne-ironclads: park The Kiln fits [dome], but the stored park is open (park physics never change)`.
- [x] **Cosmetic changes** (applied, each logged: `team glamwave-sequins: name "Sequins" → "Supermodels"`): league name, division name, team city (prefix), name (mascot), abbrev, colours, park name.
- [x] When the hash equals `config_hash`, Boot skips the diff's writes but still runs the structural check (cheap; it protects against a database edited by hand).
- [x] Move `abilityRows` (`cmd/seed/main.go:196-220`) to `internal/league/abilities.go` as `func AbilityRows(c *abilities.Catalog, r *abilities.Registry) ([]store.Ability, error)`; `cmd/seed` and the server call it.

### 4. `cmd/seed --league`

- [x] New flag `--league <path>`: seed from a league file. It can't be combined with `--teams`, `--leagues`, `--divisions`, `--mode` or `--seed` (detect explicitly set flags with `fs.Visit`; error: `--league takes the seed and size from the file: leave out --teams`).
- [x] `--league config/league.yaml --dry-run` prints `gen.TeamsReport` (abbreviation, team, park, sponsor: developers only) followed by each park's wind profile and `gen.Summarize`, with no database.
- [x] `--league` without `--dry-run`: an empty database is seeded (`store.SeedFileLeague`); the same file league gets the boot check (cosmetic edits applied and printed; structural differences are an error); a random league is an error unless `--reset`.
- [x] `make seed-league` runs `go run ./cmd/seed --league config/league.yaml`.

### 5. The server

- [x] `internal/config`: `LeagueConfigPath string \`env:"LEAGUE_CONFIG_PATH" envDefault:"config/league.yaml"\``; add it to the list in `config_test.go:14`.
- [x] `setup` (`cmd/server/main.go:125-170`) also loads `content/names` (`gen.LoadNames`), the league file (`gen.LoadLeagueFile`) and validates it (fail fast, like the other config files), and keeps them, the file's hash and the ability pool on `app`.
- [x] `main`, right after `openStore` and before `newGameServices`: `league.Boot(...)`. A mismatch logs every difference and exits 1 (`server: config/league.yaml doesn't match the stored league: ...`). Log one line with the outcome: `league ready` with `mode`, `teams`, `seed`, `changes`. Keep the result on `app` (E16.4 runs the cycle only when `Mode` is `seeded` or `file`).
- [x] The Docker image already copies `config/` and `content/` (`deploy/Dockerfile.server:27-28`); nothing to change there.

### 6. Docs

- [x] `docs/generation.md`: "Seeding the persistent league" (players from (seed, team ID, slot), player IDs, parks within `fits` with the Foundry example, the dry run).
- [x] `docs/league.md`: "The persistent league": first boot, later boots, cosmetic versus structural edits, `LEAGUE_CONFIG_PATH`, and that a random league database turns it off.
- [x] `README.md`: `make seed-league`, `LEAGUE_CONFIG_PATH`.

## Out of scope

- Season numbers, the season seed and creating seasons from the league: E16.3. The weekly cycle that starts season 1: E16.4.
- Starting gear (10% of players get a Standard piece): E20.1 plugs into `StartingGear` / `FileSeedRequest.After`.
- Migrating the existing random league: decided against (fresh database).
- Admin endpoints for the league: E16.5.

## Technical notes

- **Packages / files:** `internal/domain/gen/fromfile.go`, `park.go`; `internal/store/seed.go`, `queries/seed.sql`, `queries/reference.sql`, a new migration, `internal/store/db` (generated); `internal/league/boot.go`, `internal/league/abilities.go`; `cmd/seed/main.go`; `cmd/server/main.go`; `internal/config/config.go`; `Makefile`; docs.
- **Determinism:** same file + same content (names, ability catalog) + same code = byte-identical league. Every draw goes through a stream of `(seed, team ID, label[, slot])`, never file position or map order. `ParkFor` is new; `park` must keep its exact draws.
- **Purity:** `gen` stays free of I/O except the file loaders it already has (`LoadNames`, `LoadLeagueFile`); `GenerateFromFile` and `DiffLeague` are pure.
- **One transaction:** seeding (including `After`) and applying cosmetic changes are each one write transaction through the single writer; a failure leaves the database as it was.
- **Lore stays behind the scenes:** no sponsor key in any table, log line at info level in the server, API response or event. Only `cmd/seed --dry-run` prints sponsors.
- **Readers to check when changing things:** `league_meta` (`internal/store/seed.go`, `cmd/seed/main_test.go:51-169`); team IDs (`web/src/components/admin/ExhibitionForm.vue:88` has a `t_1` placeholder: change it to `e.g. omnidyne-ironclads`; web fixtures use `t_` IDs and stay as they are); `profileOf` (`lore_test.go`).
- **Don't run on the user's database:** test with `storetest.New(t)` and a scratchpad `DATABASE_PATH`.

## Acceptance criteria

- [x] `GenerateFromFile` on `config/league.yaml` twice gives identical JSON; 20 teams with the file's IDs, names, abbreviations, colours and parks; 180 players with unique `p_<12 hex>` IDs; every team has one player per lineup position and a valid team (`domain.Team.Validate`).
- [x] Reordering the teams inside a division, or swapping the two divisions' team lists *and* names, doesn't change any team's players, park physics or lineup. Changing one team's ID changes only that team.
- [x] `ParkFor` over 10,000 draws for each `fits` set in `teams.yaml` only returns profiles in `fits`, with frequencies within 2 percentage points of the renormalised shares. Random leagues' parks are unchanged (goldens pass without `-update`).
- [x] The worked-example player seed and ID are pinned by a test.
- [x] Booting the server on an empty database seeds the league once; a second boot changes nothing (row counts and `config_hash` equal).
- [x] Renaming a mascot, an abbreviation (including two teams swapping abbreviations), a colour and a division name in a copy of the file is applied on the next boot and logged; the team keeps its ID, players and park physics.
- [x] Removing a team, adding one, moving one to another division, changing the seed, or renaming a park to one whose `fits` don't include the stored profile stops the server with an error listing **every** difference.
- [x] A database seeded with `cmd/seed --teams 6` boots with `mode=random` and is not touched.
- [x] `cmd/seed --league config/league.yaml --dry-run` prints 20 teams with parks, profiles and sponsors; `--league` with `--teams` is an error; `--league` on a random league without `--reset` is an error.
- [x] No sponsor key is in the database after seeding (a test scans every text column of every table for the ten minor and ten other sponsor keys).

## Test plan

- `go test ./internal/domain/gen -count=1` (`GenerateFromFile`, `ParkFor` distribution, the worked example, order independence).
- `go test ./internal/league -run 'Boot|DiffLeague' -count=1` (table test for every structural and cosmetic case; `storetest.New(t)` for the boot tests).
- `go test ./internal/store ./cmd/seed ./cmd/server -count=1`.
- `make sqlc`, then `make sqlc-check`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`: unchanged without `-update`.
- `go run ./cmd/seed --league config/league.yaml --dry-run`: read the teams and parks aloud. `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` is unchanged from `main`.
- A manual boot on a scratchpad database: `APP_ENV=dev DATABASE_PATH=<scratchpad>/m5.db HTTP_ADDR=:18123 ADMIN_TOKEN=dev go run ./cmd/server`, stop it, boot again, check the log lines. Never on `:8080` or `data/baseball.db`.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
