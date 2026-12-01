# E17.2 — Head-to-head records

| Field | Value |
|---|---|
| **Epic** | E17 — Sealed Stats |
| **Milestone** | M5 |
| **Points** | 2 |
| **Depends on** | — |
| **Blocks** | E18.2, E21.1 |
| **Plan refs** | M5 plan §2, §5, §9, §13 |
| **Area** | backend + frontend |
| **Status** | Done |

## User story

As a fan, I want to see every pair of teams' win-loss record against each other this season, on the Standings page, so that I can follow the rivalries and the tiebreakers (and, later, the Grievances) while the season stats are sealed.

## Context

**Revised 2026-12-01 (implemented):** differences from the text below.
- **The worked example's 6-6 variant** can't be had by changing only A–B: at 6-6, A is 12-12 against {B, C} and B is 14-10, so B is 1st, A 2nd, C 3rd, all by head-to-head (tested as such). The variant the text means (A and B still 13-11 and ahead of C, but level with each other, so the id decides) is `TestOrderSplitPairFallsToTheTie`, with C's games moved; `docs/stats.md` words it that way.
- **`Order` panics** if a `TieFunc` doesn't return a permutation of its ids (a programmer error). The ids it passes are sorted.
- **`store.HeadToHead`** also filters `kind = 'season'`: the schema allows an exhibition to carry a season id. The test counts one of those.
- **DTO:** `dto.HeadToHeadOf(records)` builds the `standings.HeadToHead`; `orderDivision` replaces `sortStandings`. `dto.HeadToHead` is in `TestPublicDTOsHoldNoAttributes`. The head-to-head test checks the response keys instead of `TestLeagueResponseKeys`.
- **Purity:** forbidigo's scope (no `time.Now`, no global random functions) covers the package too, not just depguard.
- **Web:**
  - "Same team" and "has not played" are visually hidden text in the cell, not `aria-label`s: a label on a span without a role isn't read out.
  - The caption is visually hidden. The same words show as a line above the scroll box, because on a phone the caption scrolled with the table and was cut off.
  - The scroll box is `relative`. The visually hidden text is absolutely positioned, and without it the cells off to the right widened the page at 375 px; the 12-team e2e test caught this.
  - With one league there's no "Other league" column. The glossary item is "Head-to-head" (H2H).
- **Skill:** the feature-development skill's list of pure packages should gain `internal/league/standings`. Skill files aren't changed in story commits.

**Product decisions (already made):**
- A **head-to-head record for every pair of teams** is visible all season, sealed or not (M5 plan §5). It is wins and losses only: no runs.
- Ties in the final standings are broken by **head-to-head, then a seeded COMMISSIONER coin flip**. Run differential is never a tiebreaker: it stays sealed (§2). The close itself is E18.2.
- Grievances are decided by the head-to-head series between the plaintiff and the defendant (§9, E21.1/E21.2).
- The Standings page gets a **head-to-head matrix** (§13). The UI is static: no animations, a pointer cursor on everything clickable, tables scroll inside their own wrapper.

**How it works today:**
- Games: `games` (`migrations/00004_games_and_events.sql:11-43`) with `season_id`, `away_team_id`, `home_team_id`, `status`, `away_score`, `home_score`. Only `final` games count anywhere (standings: `store.recomputeStandings`, `internal/store/finish.go:295-312`; `ListFinalSeasonGames`, `queries/games.sql:63-68`). There are no ties (`events.GameEnd.WinnerTeamID`).
- Standings: `store.SeasonStandings` (`internal/store/league.go:124-160`) reads `standings` per team. `dto.NewStandings` (`internal/api/dto/league.go:377-408`) groups by league and division and calls `sortStandings` (:427-447): **win percentage, then run differential, then team id**. (`docs/api.md:202` wrongly says "then wins"; `docs/stats.md` says run differential.) E17.1 adds `dto.StandingsOptions{Sealed, UnsealsAt}` and drops the run-differential step while sealed. The two stories don't depend on each other: whichever lands first creates `StandingsOptions` (as `NewStandings(season, rows, opts)`) and the other adds its fields.
- `getTeam` (`internal/api/league.go:151-160`) takes `divisionRank` from the same `NewStandings` order.
- Schedule weights (`config/season.default.yaml`): `opponentWeights: { division: 4, league: 2, interleague: 1 }`, series of 2-4. Division rivals meet about 12-13 times in a 114-game season; every pair of teams may meet, interleague too.
- Web: `web/src/views/StandingsView.vue` shows one league at a time (`ToggleGroup`, `?league=`), a `StandingsTable` per division (`web/src/components/league/StandingsTable.vue`), then `GlossarySection`. Query keys in `web/src/api/queryClient.ts:30-46` (`qk.standings`), fetchers and `STALE` in `web/src/api/league.ts`. Team names, abbreviations and colours come from the standings rows (`StandingsRowDTO.team: TeamRef`).
- Readers of the order: `internal/api/league.go:152` (`divisionRank`), `web/src/components/league/StandingsTable.vue` (rank is "the server's standing"), `web/src/views/TeamView.vue:55-60` (streak lookup only).

**Decision: where the ordering code lives.** The tiebreak (head-to-head among tied teams, applied again to smaller groups) is needed by the standings display now and by the season close (E18.2, with a coin flip instead of team id). It goes in a new **pure** package `internal/league/standings` with the same purity rules as `internal/league/schedule`, so E18.2 reuses it exactly.

**Decision: "standings data for pair records".** The standings response doesn't carry the 380 pair records (that's the new endpoint). It uses them: every season's division order becomes win percentage, then head-to-head, then team id. Run differential is no longer a tiebreaker for any season, sealed or not.

## Scope

- [x] **Pure package `internal/league/standings`** (package doc; no I/O, clock, database or server imports):
  ```go
  // Team is a team's record.
  type Team struct {
      ID   string
      W, L int
  }

  // WL is wins and losses.
  type WL struct{ W, L int }

  // HeadToHead is each ordered pair's record: H[[2]string{a, b}] is a's
  // wins and losses against b. A pair that hasn't met is absent.
  type HeadToHead map[[2]string]WL

  // Tiebreak says what set a team's place among teams with its record.
  type Tiebreak string

  const (
      ByRecord     Tiebreak = ""             // its win percentage was its own
      ByHeadToHead Tiebreak = "head_to_head"
      ByTie        Tiebreak = "tie"          // head-to-head couldn't separate them: the TieFunc did
  )

  // Placed is one team in order.
  type Placed struct {
      ID       string
      Tiebreak Tiebreak
  }

  // TieFunc orders teams head-to-head can't separate. It must return a
  // permutation of ids and not depend on their order.
  type TieFunc func(ids []string) []string

  // ByID orders by team id: the display tiebreak.
  func ByID(ids []string) []string

  // Order returns teams best first.
  func Order(teams []Team, h2h HeadToHead, tie TieFunc) []Placed
  ```
- [x] **The algorithm** (`Order`):
  1. Sort by win percentage, best first. Compare exactly, never with floats: `a` is ahead of `b` when `a.W * max(b.W+b.L, 1) > b.W * max(a.W+a.L, 1)` (a team with no games is .000).
  2. Split into groups of equal percentage. A group of one is placed `ByRecord`.
  3. `breakTie(group)`: compute each member's head-to-head record against the **other members of the group only** (sum of `h2h[{me, other}]`). Its head-to-head percentage is `W/(W+L)`, or **.500** when it has no games against the group (no reward or penalty for not having met). Compare exactly as in step 1.
     - If every member has the same head-to-head percentage, return `tie(group)`, each placed `ByTie`.
     - Otherwise sort by head-to-head percentage (best first) and split into equal subgroups. A subgroup of one is placed `ByHeadToHead`; a bigger subgroup goes through `breakTie` again, **restricted to its own members**. This ends because every subgroup is smaller than its group.
  4. Iterate groups in percentage order; never range over a map where order reaches the output.
- [x] **Worked example** (one division, illustrative ids):

  | Team | W-L | vs A | vs B | vs C | vs D |
  |---|---|---|---|---|---|
  | A | 60-54 | — | 7-5 | 6-6 | 6-7 |
  | B | 60-54 | 5-7 | — | 8-4 | 7-6 |
  | C | 60-54 | 6-6 | 4-8 | — | 6-6 |
  | D | 58-56 | 7-6 | 6-7 | 6-6 | — |

  A, B and C share .526; D is .509 and placed 4th `ByRecord`. Among {A, B, C}: A is 13-11 (.542), B is 13-11 (.542), C is 10-14 (.417). C is 3rd `ByHeadToHead`. {A, B} go round again on their own games: A is 7-5 against B, so A is 1st and B 2nd, both `ByHeadToHead`. Had A and B split 6-6, `ByID` would put the lower id first and both would be `ByTie`.
- [x] **Store** (`internal/store/league.go`): `type PairRecord struct { TeamID, OpponentID string; W, L int }` and
  `func (s *Store) HeadToHead(ctx context.Context, season string) ([]PairRecord, error)`: one row per ordered pair that has met, both directions, from final games only, sorted by team id then opponent id:
  ```sql
  SELECT away_team_id, home_team_id,
         sum(away_score > home_score), sum(home_score > away_score)
  FROM games
  WHERE season_id = ? AND status = 'final'
  GROUP BY away_team_id, home_team_id
  ```
  folded in Go into both directions (a's wins at home and away against b). Uses the existing `games_season_scheduled` index. Add it to `api.LeagueReader`.
- [x] **Standings order** (`internal/api/dto/league.go`): `StandingsOptions` gains `H2H standings.HeadToHead`. `sortStandings` is replaced by `standings.Order(division teams, opts.H2H, standings.ByID)`. Sealed or not, the run differential is never used. `getStandings` and `getTeam` read `HeadToHead` once and pass it.
- [x] **Endpoint** `GET /api/v1/seasons/{id}/head-to-head` (`internal/api/league.go`): `200 {season, records: [{team, opponent, w, l}]}` with team ids, as the store returns them. An unknown season is a 404 (`pathSeason`). `cached(w, 15)`. Not sealed: visible all season. DTO `dto.HeadToHead{Season string; Records []dto.PairRecord}` with `PairRecord{Team, Opponent string; W, L int}` (`json:"team"`, `"opponent"`, `"w"`, `"l"`).
- [x] **Web**:
  - `web/src/types/api.ts`: `PairRecordDTO {team, opponent, w, l}`, `HeadToHeadDTO {season, records}`.
  - `web/src/api/league.ts`: `getHeadToHead(seasonId)`; `qk.headToHead(seasonId)` in `queryClient.ts` (`['headToHead', seasonId]`); staleness `STALE.standings`.
  - `web/src/components/league/headToHead.ts` (pure): `matrix(rows: StandingsRowDTO[], others: StandingsRowDTO[], records: PairRecordDTO[])` returning, for each row team (in the given order), one cell per column team (`{w, l} | 'self' | null` for never met) plus an "Other league" total `{w, l}` summed over `others`.
  - `web/src/components/league/HeadToHeadMatrix.vue` (`defineOptions({ name: 'HeadToHeadMatrix' })`): a `<table>` with a `<caption>` ("Head-to-head: the row team's wins and losses against the column team"), column headers are team abbreviations (`<th scope="col">` with the full name in `title` and an `abbr`), row headers the team with `TeamBadge` linking to `/teams/:id` (pointer cursor), cells `W-L`, "—" for self, empty for never met (with an `aria-label` "has not played"). The row team's winning records in bold. Inside an `overflow-x-auto` wrapper with the first column `sticky left-0`; no transitions.
  - `StandingsView.vue`: under the shown league's divisions, a section "Head-to-head" with the matrix for that league: rows and columns are the league's teams in standings order (divisions in order), plus the "Other league" column. One request per season. Loading and error states as the page's others; a glossary item "Head-to-head: wins and losses against one team this season."
- [x] **Purity:** a `standings-purity` depguard rule in `.golangci.yml` (copy `schedule-purity`) and a `purity_test.go` in the package (copy `internal/league/schedule/purity_test.go`). Skill files aren't changed in story commits: say in the report that the feature-development skill's purity list should gain `internal/league/standings`.
- [x] **Docs:** `docs/api.md` (the new endpoint; fix the standings order sentence: "win percentage, then head-to-head among tied teams, then team id"); `docs/stats.md` and `docs/league.md` (the tiebreak rule and the worked example).

## Out of scope

- The final ranking with the coin flip, champion, runner-up and last place: E18.2 (it calls `standings.Order` with its own `TieFunc`).
- Grievance pairings and the running series score: E21.1 (it reads `store.HeadToHead`).
- Head-to-head on the Team page: E23.3 may add it.
- Run totals between pairs: sealed by design.

## Technical notes

- **Packages / files:** `internal/league/standings/{standings.go,standings_test.go,purity_test.go}`, `internal/store/league.go`, `internal/api/league.go`, `internal/api/dto/league.go`, `.golangci.yml`, `web/src/components/league/{headToHead.ts,HeadToHeadMatrix.vue}`, `web/src/views/StandingsView.vue`, `web/src/api/{league.ts,queryClient.ts}`, `web/src/types/api.ts`.
- **Determinism:** `Order` is a pure function of its inputs; build groups from sorted slices, never from map iteration. `TieFunc` must not depend on the order it's given (the test shuffles the input).
- **Cost:** the head-to-head query is a `GROUP BY` over one season's final games (1,140 rows at most); it's read on every standings and team request (both cached 15 s).
- **What must not change:** standings W/L/PCT/GB/streak/last 10 values; only the order of exactly tied teams can move.
- **Gotchas:** a pair's two directions must agree (`a vs b` W = `b vs a` L): assert it in the store test. A team that never met a tied rival gets .500 in that mini-league, not .000.

## Acceptance criteria

- [x] `standings.Order` reproduces the worked example, including the `Tiebreak` of each team, and the 6-6 variant (`ByTie`, id order).
- [x] `Order` gives the same result for any permutation of its input (a property test over many random leagues of records and head-to-head tables, drawn from seeded `rng` streams); every team appears exactly once.
- [x] A three-way tie where one team never played the others gives it .500 in the mini-league.
- [x] `store.HeadToHead` matches a brute-force count over the season's final games, both directions agree, and failed, aborted, scheduled and exhibition games never count.
- [x] `GET /seasons/{id}/head-to-head` returns every pair that has met; an unknown season is 404.
- [x] In a division where two teams have the same record and different run differentials, the standings order follows their head-to-head, not the run differential.
- [x] The Standings page shows the matrix for the shown league; at 375 px the matrix scrolls inside its wrapper and the page doesn't scroll sideways; team links have a pointer cursor; there are no transition or animation classes.
- [x] `TestPackageIsPure` passes for `internal/league/standings` and `make lint` enforces the depguard rule.

## Test plan

- `go test ./internal/league/standings -count=1`: the worked example, the variants, the permutation property, purity.
- `internal/store`: `HeadToHead` against a brute-force count on a seeded season (`storetest.New(t)` plus played games, as in `internal/api/league_test.go`'s `runGame`).
- `internal/api/league_test.go`: the endpoint (keys, 404) and the order case; extend `TestLeagueResponseKeys` with the new response.
- Vitest: `headToHead.spec.ts` (cells, self, never met, other-league totals); `HeadToHeadMatrix` and `StandingsView` specs with fixtures (exact request URLs, no `/admin/`). Playwright: the Standings page at 375 and 1280 px with `page.route()` mocks (`web/e2e/league.spec.ts`).
- Commands: `gofmt -l cmd internal`; `go vet ./...`; `go build ./...`; `go test ./... -count=1`; `go test -race -short -count=1 ./...`; `make lint`; `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `build-only`, `test:e2e`. Look at the page (feature-development skill, "Running the app safely").

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
