# E21.1 — Grievances

| Field | Value |
|---|---|
| **Epic** | E21 — Grievances and Team Abilities |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E16.3, E17.2, E16.4 |
| **Blocks** | E21.2, E23.3 |
| **Plan refs** | M5 plan §1 (Grievances), §2 (Monday), §3.3, §5 (Grievance tracker), §9, §12 (`grievances`) |
| **Area** | backend / frontend / content |
| **Status** | Done |

## User story

As a fan, I want every team to file a Grievance against a division rival at the start of each season, with something silly at stake and a running series score I can follow all week, so that the regular season has a second story running through it.

## Context

**Revised 2026-12-07 (implemented):** differences from the text below.
- `FileGrievances(layout, seed, stakes)` returns `([]Grievance, error)` (more Grievances than stakes is an error, as the scope says). `Grievance` is `{Plaintiff, Defendant, Stakes, StakesIndex}`. Both streams come from one `rng.New(seed)`; the stakes are drawn after all the pairs.
- `LoadStakes(fsys)` reads `grievances/stakes.txt` from the **content directory** (like `LoadSkyColors`); `LoadStakesDir(dir)` takes the content directory too. The file has a `#` header comment. Rules checked on load: 40-200 lines, unique, lower-case start, at most 80 characters, no final full stop, no double quotes, no lore character name. The sponsor check is a test (`TestStakesNameNoSponsor`: sponsor keys, prefixes and mascots from `teams.yaml` and `config/league.yaml`, whole words in any case); all 200 lines pass.
- **Callers:** `cmd/server` (the cycle's `CycleDeps.Stakes` → `NextSeasonSpec.Stakes`, and `league.Admin.Stakes`) and `cmd/season` (the dev tool that creates random-league seasons) load the stakes. `cmd/seed` doesn't: it never creates a season.
- `remaining` counts the pair's **scheduled or in-progress** games (not aborted ones either, which never play).
- **API:** `SeasonGrievances` is on `LeagueReader` (no separate reader). Standings and team detail read it on every request (one small query). DTOs in `internal/api/dto/grievances.go`; `StandingsGrievance` embeds the series (`{defendant, plaintiffWins, defendantWins, remaining}`).
- **Standings UI:** the column only appears when the division has Grievances (a random-league season without them shows no column of dashes). It shows **"vs [LGV badge] 3-2"**: the badge is the abbreviation, so the text abbreviation is dropped to fit the table into 1280 px without scrolling (column 136 px, table min-width 1200 px; Team keeps about 230 px). Screen readers get "vs LGV 3-2". The column also shows **while the season is sealed** (head-to-head stays open), and sealed phone rows, which have no details panel, carry "Grievance: vs LGV 3-2" under the team name. The phone details' Grievance entry spans the row so it never wraps.
- **Team page:** `TeamGrievances.vue`, a framed block under the hero, shown only when the team has Grievances. The named line puts the team's own wins first ("Series 2-4."), and either line ends "N to play." while games are left, "Upheld." / "Dismissed." once decided. Helpers in `grievanceText.ts`.
- `getGrievances` and `qk.grievances` exist in the web client; no page fetches the endpoint yet (standings and team detail carry the data). E23.1 can use it.
- Screenshots checked at 375 and 1280 px (standings sealed and open, team page): no horizontal scroll.
- **200 stakes, not 60:** after review the list was extended to the loader's maximum. The 60 below stay first, in order, followed by 140 new ones. Appending moves no old season (each Grievance keeps its copied text); future seasons draw from all 200.

A Grievance is a season-long grudge match inside a division: the plaintiff "wins" if it wins the head-to-head series. This story files the Grievances, writes the stakes, stores them and shows the series score. The Saturday verdict and the Sunday Settlement are E21.2.

### Product decisions (already made)

- **Monday:** each team files a Grievance against **a team in its own division**. The pairing is a **seeded random cycle within each division**, so every team is a plaintiff once and a defendant once, and nobody sues themselves (M5 plan §9).
- **Stakes** are generated flavour text from a content file: *"Grievance vs. the Litigrate Gavels: the rights to the color teal."* It never explains, and it **names no sponsors** (§9).
- **Verdict (Saturday):** the plaintiff wins if it won the head-to-head series; ties go to the defendant ("dismissed"). Only the plaintiff benefits (§1, §9). That's E21.2.
- **Visible all week** on standings and team pages as a running series score (§5, §9). Head-to-head records are visible during the season; only cumulative season stats are sealed (§5).
- Season seeds: each draw uses its own named stream from the season's seed (§3.3, E2.1 stream discipline).
- Reference the lore, never explain it. No lore character names. A static UI with pointer cursors.

### How it works today

- **Season creation:** `league.CreateSeason(ctx, st, cfg, opts)` (`internal/league/season.go:56-115`) validates the config, loads the `Structure`, and in **one write transaction** inserts the season, copies rosters and lineups, and runs `opts.Scheduler` (`CreateOptions`, `:43-49`). E16.3 calls it for each new season of the persistent league, and E16.4 runs that at Monday 00:00.
- **Structure:** `league.Structure` (`internal/league/structure.go:13-28`) is leagues → divisions → team IDs in a fixed order; `LoadStructure` (`:83`).
- **Seeds:** `SeasonConfig.Seed` (`internal/league/config.go:123`); `rng.New(seed).Stream(name)` (`internal/engine/rng/rng.go:42-52`).
- **Head-to-head:** E17.2 adds `store.HeadToHead`, the W-L between every pair of teams in a season from final games.
- **Standings API:** `GET /api/v1/seasons/{id}/standings` (`internal/api/league.go:388-400`) returns `dto.Standings`; a row is `dto.StandingsRow` (`internal/api/dto/league.go:311-322`). `GET /api/v1/teams/{id}?season=` (`internal/api/league.go:85-160`) returns `dto.TeamDetail` (`dto/league.go:81-94`).
- **Standings page:** `web/src/components/league/StandingsTable.vue`: the desktop table's columns are `columns` (`:38-48`), all sortable through `headers` (`:50`); rows `:172-232`; the phone list with a details panel `:235-300` (`details(r)`). **Team page:** `web/src/views/TeamView.vue` (hero `TeamHero.vue`, sections from `:115`).
- **Text content:** one entry per line with `#` comments, order matters (picks by index), validated on load; lore names checked with `internal/domain/gen`'s banned list (E20.1 exports `gen.BannedWord`; if E20.1 hasn't landed, export it here).
- Nothing about Grievances exists yet.

### Decisions

- **Decision: Grievances are filed by `CreateSeason`,** in its transaction after the schedule, whenever `CreateOptions.Stakes` is set. The persistent league's season step and the admin create endpoint pass the loaded stakes; tests and old callers that leave it nil get no Grievances. Divisions with fewer than two teams file none.
- **Decision: stakes never repeat within a season,** and the text is copied into the row, so editing `stakes.txt` never changes an old season.
- **Decision: the UI for the tracker is here** (standings column, team page block). E23.3's "Grievance column" and team-page Grievance are therefore done by this story.

## Scope

### 1. Stakes content

- [x] `content/grievances/stakes.txt`, one stake per line, lower case, no final full stop, at most 80 characters, no double quotes. Loader `league.LoadStakes(fs.FS)` / `LoadStakesDir(dir)` validates: 40-200 lines, unique, length, no double quotes, no lore character name (`gen.BannedWord(s, false)`), no sponsor name or team prefix (a test checks every sponsor name, prefix and mascot in `content/names/teams.yaml` and `config/league.yaml`, as whole words, any case). `cmd/server` and `cmd/seed` load it at start.
- [x] Ship exactly these 60 lines, in this order:

```text
the rights to the color teal
a parking space on the 40th floor
naming rights to a Tuesday
the last good booth at the noodle bar on Level 9
a billboard on a specific cloud
custody of a lucky foul ball
the recipe for a nacho cheese that glows faintly
one city block, slightly used
the patent on the left-handed spork
the echo in the old underpass
who gets to stand closest to the hot-dog cannon
the jingle everyone has had stuck in their head since spring
a lifetime supply of mildly expired energy gel
the third-best view of the sunset
ownership of the word clutch
a streetlight that hums in B-flat
the right to go first at the karaoke machine
the exclusive rights to the high five
a mascot costume nobody admits to wearing
a vending machine that sometimes gives two
the official spelling of nacho
the corner office in a building that hasn't been built
a pigeon that may or may not be a drone
the right to put a logo on the far side of the moon
the good extension cord
visitation rights to a retired scoreboard
the copyright on a very specific shade of beige
a slightly haunted batting helmet
the 4:15 monorail and everyone on it
the seat nearest the snacks at the next Accord Table dinner
the last working payphone in the Sprawl
the second verse of the seventh-inning stretch song
a sandwich left in the clubhouse fridge
a cloud shaped like a trophy
the left half of a rooftop garden
the official mood of next Thursday
a crate of foam fingers, mostly left-handed
the wind chime on the stadium gate
naming rights to an unnamed alley
a fountain that only runs on Sundays
the sole right to say back, back, back
one umbrella, never opened
the trademark on the word tremendous
a souvenir cup with a mysterious hum
the dental records of a robot dog
the light switch for the 12th floor
a thirty-second slot between two other thirty-second slots
the route of a parade nobody scheduled
a lost-and-found box and everything in it
the elevator music in a ninety-story elevator
a framed photo of a very good catch
the hot water on Wednesdays
one bleacher seat with a view of another bleacher seat
the official sound of a vending machine
the exclusive right to wear striped socks
a potted plant with a loyalty program
the formula for an extra-crunchy pretzel
a postcode with two zeros in it
the window seat on the team blimp
the right to name the next pothole
```


### 2. Pairing and filing

- [x] `league.FileGrievances(layout Structure, seed uint64, stakes []string) []Grievance` (pure). For each division in `Structure` order, its teams sorted by ID, shuffled with `r := rng.New(seed).Stream("grievances")` (Fisher-Yates, `r.IntN`); team `k` of the shuffled order sues team `(k+1) mod n`. Then stakes: one draw per Grievance, in the same order, from `rng.New(seed).Stream("grievances:stakes")`, as a partial Fisher-Yates over the line indexes, so no stake repeats in a season (a league needs at most `len(stakes)` Grievances; more is an error).
- [x] **Worked example.** A division with teams `[a, b, c, d, e]` shuffles to `[c, a, e, b, d]`: c v a, a v e, e v b, b v d, d v c. Each team is plaintiff once and defendant once. With two teams, they sue each other; with one, none.
- [x] Migration (`make migrate-new name=grievances`):

```sql
CREATE TABLE grievances (
    season_id    TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    plaintiff_id TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    defendant_id TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    stakes       TEXT NOT NULL,
    stakes_index INTEGER NOT NULL CHECK (stakes_index >= 0),
    verdict      TEXT CHECK (verdict IN ('upheld', 'dismissed')), -- E21.2, Saturday
    decided_at   TEXT,
    PRIMARY KEY (season_id, plaintiff_id),
    UNIQUE (season_id, defendant_id),
    CHECK (plaintiff_id <> defendant_id)
) STRICT;
```

- [x] `CreateOptions.Stakes []string`; `CreateSeason` inserts the Grievances in its transaction. E16.3's next-season step and the admin `POST /admin/seasons` path pass the loaded stakes.

### 3. The series score

- [x] `store.SeasonGrievances(ctx, season) ([]GrievanceRow, error)`: each Grievance with its series from `store.HeadToHead` (plaintiff wins, defendant wins; final games only) and `remaining`: the pair's games in the season not yet final or failed (a query in `queries/grievances.sql`).
- [x] `GET /api/v1/seasons/{id}/grievances` →

```json
{"season": "2026-S1", "grievances": [
  {"plaintiff": {TeamRef}, "defendant": {TeamRef}, "stakes": "the rights to the color teal",
   "series": {"plaintiffWins": 3, "defendantWins": 2, "remaining": 7}, "verdict": null}
]}
```

  in division order, plaintiff by name. `cached(w, 15)` like standings. A season without Grievances returns an empty list.
- [x] `dto.StandingsRow` gains `grievance` (omitempty): the row team's own filing, `{"defendant": TeamRef, "plaintiffWins", "defendantWins", "remaining"}`.
- [x] `dto.TeamDetail` gains `grievances` (omitempty): `{"filed": Grievance|null, "named": Grievance|null}`, the one the team filed and the one filed against it, in the shape above.
- [x] `docs/api.md`, the exact-key tests and `web/src/types/api.ts` updated.

### 4. UI

- [x] **Standings:** a last, non-sortable "Grievance" column (header text "Grievance", abbr `GRV`, no sort button) on the desktop table: the defendant's `TeamBadge` and abbreviation and the series, e.g. "vs LGV · 3-2". In the phone list's details panel, one more entry "Grievance: vs LGV 3-2". Rows without one show "–".
- [x] **Team page:** a "Grievances" block (a `Frame` under the hero in `TeamView.vue`) with up to two lines, team names as links (pointer cursor):
  - "Grievance vs. the Litigrate Gavels: the rights to the color teal. Series 3-2, 7 to play."
  - "Named by the Maglev Commuters: a pigeon that may or may not be a drone. Series 2-4."
  Once E21.2 records a verdict, "Upheld" or "Dismissed" replaces "N to play".
- [x] Wording helpers in `web/src/components/team/grievanceText.ts` with unit tests (series text, "to play", verdict text). Vitest for the column and the block; screenshots at 375 and 1280 px with no horizontal scroll.

## Out of scope

- The verdict and Settlements: E21.2.
- Grievance verdicts on the Offseason page: E23.1. History of past Grievances on team pages: E23.3.
- Lore text about Grievances: E23.5.

## Technical notes

- **Packages / files:** `internal/league/grievances.go`, `internal/league/season.go`, `content/grievances/stakes.txt`, `migrations/<n>_grievances.sql`, `queries/grievances.sql`, `internal/store/grievances.go`, `internal/api/league.go`, `internal/api/dto/league.go`, `web/src/components/league/StandingsTable.vue`, `web/src/views/TeamView.vue`, `web/src/types/api.ts`, `web/src/api/league.ts`.
- **Determinism:** two named streams (`grievances`, `grievances:stakes`) from the season seed; the pairing doesn't touch the schedule's streams, so schedules don't move. Teams are sorted before shuffling (never map order).
- **Purity:** `FileGrievances` is pure; the store does the I/O.

## Acceptance criteria

- [x] For the 20-team league, every season files 20 Grievances: each team is a plaintiff once and a defendant once, always within its division, never against itself; the same seed gives the same pairs and stakes; no stake repeats in a season. A property test checks it over 1,000 seeds and division sizes 1-8.
- [x] `stakes.txt` passes the loader: 200 lines, no sponsor names, prefixes or mascots, no lore character names, no double quotes.
- [x] `GET /seasons/{id}/grievances` shows series scores that match `store.HeadToHead`, and `remaining` counts the pair's unfinished games; standings rows and team detail carry the same numbers.
- [x] The Standings table shows the Grievance column; the team page shows both Grievances with links; both are static and pass the 375 px check.
- [x] Schedules and every game are unchanged by filing Grievances (the schedule for a seed is identical with and without `Stakes`).

## Test plan

- `go test ./internal/league ./internal/store ./internal/api -count=1` (pairing property test, worked example, `CreateSeason` integration with `storetest.New(t)`, API keys).
- `make sqlc` then `make sqlc-check`; `go run ./cmd/simcli schedule --seed 7` unchanged.
- `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `build-only`, `test:e2e`.
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
