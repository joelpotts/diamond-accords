# E18.4 — The Audit: awards and candidates

| Field | Value |
|---|---|
| **Epic** | E18 — The Audit |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E17.1, E18.2, E18.3, E19.1, E16.4 |
| **Blocks** | E19.6, E21.2, E22.1, E23.1 |
| **Plan refs** | M5 plan §2 (Saturday), §3.3, §6.1, §6.2, §7, §12 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** From E21.2: the Audit transaction also calls `DecideGrievances` and publishes the verdicts (`upheld` / `dismissed`). Candidate picking must skip items of kind `settlement`, and should pass the candidate's reason tag to the item (E20.2's Equipment Grant uses it as a slot hint). From E18.2/E16.4: run the close through `CloseSeasonTx`, never `CloseSeason`, inside the cycle's transaction.

> **Revised 2026-12-03 (planned):** From E19.1 (implemented): `offseasontest.Stream(c, team, item)` already builds `offseason.item:<team>:<item>`; when this story adds `offseason.ItemStream`, make `offseasontest.Stream` call it so the harness and the Audit can't drift. The item registry is `offseason.LoadItems(os.DirFS(<content>/items))` plus `offseason.NewRegistry`, with `_ "baseball-sim/internal/offseason/items"` imported for the code items; nothing loads it at server start yet.

> **Revised 2026-12-03 (planned):** From E18.3 (implemented): `offseason.KnownForSize = 3` already exists (`internal/offseason/draw.go`, `DrawCategories` uses it); `audit.go` declares only `CandidatesPerTeam`. The loaded pool is `app.categories` in `cmd/server/main.go`. The stats loader is `store.LoadOffseasonStats(ctx, q, season)`; it returns an error when a season has games without `team_lines` (played before E18.1 and never recomputed), so the Audit step fails loudly instead of awarding on zeros.

> **Revised 2026-12-01 (planned):** E17.1 is done and the weekly cycle's audit step already calls `store.UnsealSeasonStats` after `Steps.Audit`, in the same transaction. This story's Audit step doesn't need to unseal; doing so as well is harmless (idempotent). Plug the step into `league.CycleSteps.Audit` in `cmd/server/main.go` (`newGameServices`).

## User story

As a fan, I want Saturday's Audit to unseal the season's numbers, hand out this week's awards and tell me what each team is known for and which three changes it might get, so that I have something to argue about before Sunday's Reveal.

## Context

**Revised 2026-12-03 (implemented):** differences from the text below.
- **Fewer candidates while the item pool is small (product owner, 2026-12-03).** Only two items exist until E19.2, so a team can't always get three distinct candidates. A slot with no eligible item left gets no candidate, and a team may have 1 or 2. The Audit fails (`offseason.ErrNoCandidates`, naming the team) only when a team has none at all. A warning is logged with the count of short teams. Without this the failing step would have stalled the weekly cycle on a persistent league. Once E19.2 adds items every team gets 3.
- **The Auditor runs on the cycle's transaction:** `Auditor.RunTx(ctx, q, season)` does the work, `Run` wraps it in its own `WriteTx` (tools and tests), and `Auditor.Step()` adapts it to `league.StepFunc` with `audited_at` = the step's due time. It is plugged into `league.CycleSteps.Audit` in `cmd/server/main.go`, which also loads `content/items` at startup (a broken file stops the server) and imports `internal/offseason/items`. `Auditor.Store` is only used by `Run`.
- **Only the seed is read from the season config**, by the Audit and now by E18.2's close too (`struct{ Seed }` instead of the whole `SeasonConfig`), so an odd field elsewhere in a stored config can't fail either step.
- **`offseasontest.Stream` calls `offseason.ItemStream`**, so the harness and the Audit share one stream name.
- **`Candidate.Fallback`** (true when a slot drew from the whole pool) is in the Go type for tests and logs; it isn't stored.
- **The `weekend` package is excluded from the `offseason-purity` lint rule** (it runs the store transaction); `internal/offseason` itself stays pure.
- **Store:** `store.IsAudited`, `store.PreviousCategoryIDs` and the read view `Store.OffseasonAudit` (`AuditView`; nil when not audited, `ErrNotFound` for an unknown season) next to `SaveAudit`. Fault injection is a test hook in `weekend` after `SaveAudit` (before the unseal), which covers "no rows" and "stays sealed" at once.
- **`storetest.SeasonGame`** (new) plays and finishes a real season game, for the weekend and API tests.
- **API:** `season.number` is `null` for a season without a number (non-persistent). Web types (`OffseasonDTO`, `AuditDTO`, `AuditResultDTO`) are added in `web/src/types/api.ts` since E23.1 hasn't landed; `reveal` and `verdicts` are typed `unknown` until E19.6 and E21.2.
- **Worked example** is a unit test with test stand-in items under the story's names and seed 1613 (searched for: it orders the rank-4 tie triples, foul balls, sacrifice flies and draws 1 of 4, 1 of 4, 2 of 6), giving The Glove Blessing, Hover-Hog Tune-Up and Night-Shift Bulbs.
- **Tests on the real content:** the property test (100 seeds, 20 teams) checks known-for, distinct eligible candidates (1-3 with the current pool), tag matches or fallback, determinism and an unchanged league; the database tests play 6 real games on a 4-team league, close it with E18.2's step and audit it.
- **Not done:** passing the candidate's reason tag to the item (E20.2's slot hint, from the E21.2 note): `Item.ChooseTargets` has no parameter for it; E20.2 can read it from the category when it needs it. Grievances (E21.2) are out of scope as before.

### Product decisions (already made)

- **Saturday 00:00 UTC, the Audit, all at once** (M5 plan §2): season stats unseal; the drawn categories and their award winners, Grievance verdicts, the champion's crown count and every team's 3 candidates are published.
- **What's published** (M5 plan §6.1): final standings (champion, runner-up, last place); every season stat; this week's 8 categories, each with its winning team or player as an award; Grievance verdicts; each team's 3 candidates with why ("Known for: Most Foul Balls, Most Triples, Fewest Errors"); "Third crown. The Hopper calls." when it applies, never explained (lore.md §0.3).
- **Picking candidates** (M5 plan §6.2):
  1. Draw 8 categories (E18.3's `DrawCategories`).
  2. Rank all teams in each (E18.3's `Rank`).
  3. Each team is **known for** its 3 drawn categories with its **best rank** (ties seeded). Every team, even the worst, is relatively good at something.
  4. Each known-for category has tags. Draw one **eligible** item matching each tag: **3 candidates, no two the same**.
  5. Sunday draws one of the 3 uniformly (E19.6).
- **Goofy and "bad" categories mostly lead to items that fix the weakness** (M5 plan §6.2): that's in the tags (E18.3) and items (E19.x), not in this story's code.
- **Determinism** (M5 plan §3.3): the category draw and the candidate picks each use their own named stream from the season seed.
- **Every team gets exactly one item on Sunday** (M5 plan §1), so every team needs 3 candidates (except a Hoppered team, below).
- **A Hoppered team skips its item** (M5 plan §11.1): the Hopper replaces it.

**Decision: a known-for slot draws from the union of its category's tags.** "Draw one eligible item matching each tag" reads as one item per category, matching any of its tags. If none is left (all ineligible or already picked), the slot draws from **every** eligible candidate-pool item not yet picked. Fewer than 3 eligible items in the whole pool is a content bug and fails the Audit with an error naming the team.

**Decision: each team draws from its own stream**, `offseason.candidates:<teamID>`, one `IntN` per slot, so a change in one team's eligibility never moves another team's candidates.

**Decision: Saturday shows preview targets.** Each candidate's targets are chosen on Saturday with the **same stream the Reveal will use** (`ItemStream`, below), so "Remedial Batting Clinic: Plunk" on Saturday is what Sunday applies, unless an earlier item in the Reveal changed that team (a theft from a team above). Sunday always re-chooses against Sunday's state (E19.6); the ledger has what really happened. They are stored with the candidate (`offseason_candidates.targets`) for E19.6, the logs and `simcli`; E23.1's response contract doesn't show them, so the API leaves them out.

**Decision: known-for ties** between categories (the same rank in two categories) are ordered by `rng.Hash64(seed, "offseason.knownfor", teamID, categoryID)`, lower first.

**Unsealing (E17.1):** E17.1 marks a season `stats_sealed` and lifts it only through `store.UnsealSeasonStats(ctx, q, season)`. The Audit calls it inside its own transaction, so the stats unseal exactly when the awards and candidates are published, never earlier. `offseason_audits` is only this step's own "done" marker.

**Publishing the close (E18.2):** E18.2 stores the results and publishes nothing. This response publishes them: champion, runner-up and last place with W-L and crowns (`results`), and every team's final rank and crowns.

**Decision: the Hopper hook.** A team whose title this season is its third crown gets no candidates and shows "The Hopper calls." But that only makes sense once E22.1 replaces its item. So `Auditor.HopperCalls` is an injected function, nil (never) until E22.1 sets it. Before E22.1 a third-crown team draws candidates like everyone else.

**Decision: one transaction, idempotent.** The Audit is one `WriteTx`. If the season already has an `offseason_audits` row, it returns nil and changes nothing, so E16.4 can retry it after a crash.

### How it works today

- **E18.3** (`internal/offseason`): `CategoryPool`, `SeasonStats`, `LoadOffseasonStats(ctx, q, season)`, `Rank(c, s, seed) []Ranked` (strict ranks, `Tied` flags), `DrawCategories(p, s, last, seed)` (4 serious + 4 goofy, interleaved), `KnownForSize`-style constants, metric `Display`.
- **E19.1** (`internal/offseason`): `Item` (`Eligible`, `ChooseTargets`, `Apply`), `Registry.WithAnyTag(PoolCandidate, tags)`, `Registry.Pool`, `Registry.Version`, `Context`, `League`, `LoadOffseasonLeague`, `UpsertOffseasonItems`, the `offseason_items` table and `Targets`.
- **E18.2** (`league.CloseSeason`) closes the season: sets `seasons.closed_at` (and next season's sky, `seasons.sky_name`/`sky_hex`), writes `season_results` (season, team, `final_rank`, `w`, `l`, `champion`/`runner_up`/`last_place` flags, tiebreak, `crowns` after this season) and increments `teams.crowns`. Store readers `ListSeasonResults` (by rank) and `GetSeasonClose`. It publishes nothing itself. The standings order helper is `internal/league/standings.Order`.
- **E16.3:** seasons have a `number` and a link to the previous season; the season seed is `SeasonConfig.Seed` = `hash(leagueSeed, N)` (`internal/league/config.go:123`).
- **E16.4:** the weekly cycle calls an injected Audit step at Saturday 00:00, retrying a failed step; steps must be idempotent and run in one transaction.
- **E17.1:** seals leaders, season lines, game logs and RS/RA while `seasons.stats_sealed = 1`; `store.UnsealSeasonStats(ctx, q, season)` (`UPDATE seasons SET stats_sealed = 0 ...`) lifts it, called only by the Audit.
- **API conventions:** routes in `internal/api/league.go:38-51` (`leagueRoutes`, registered only when `Deps.League` is set); `Deps` in `internal/api/server.go:45-75`; route helpers `s.handle` / `s.admin` (`server.go:86-98`); store errors mapped by `leagueErr` (`league.go:53-61`); `cached(w, seconds)` (`league.go:79`); `dto.TeamRef` and `dto.PlayerRef` (`internal/api/dto/games.go:18-37`); exact-key tests like `TestLeagueResponseKeys` (`internal/api/league_test.go:529`).
- **Season endpoints today:** `GET /seasons`, `/seasons/{id}`, `/schedule`, `/standings`, `/leaders` (`league.go:45-49`; `docs/api.md` "League pages (E12.6)").

## Scope

### 1. Known-for and candidates (pure, `internal/offseason/audit.go`)

```go
const (
	KnownForSize      = 3
	CandidatesPerTeam = 3
)

type KnownFor struct {
	CategoryID string `json:"categoryId"`
	Rank       int    `json:"rank"`
}

type Candidate struct {
	Slot         int     `json:"slot"`         // 1..3, in known-for order
	CategoryID   string  `json:"categoryId"`   // the reason
	CategoryRank int     `json:"categoryRank"`
	ItemID       string  `json:"itemId"`
	Targets      Targets `json:"targets"`      // Saturday's preview
}

type AuditCategory struct {
	Category
	DrawOrder int      // 1..8
	Ranks     []Ranked // every team, rank order
}

type AuditTeam struct {
	TeamID      domain.TeamID
	KnownFor    []KnownFor  // 3, best first
	Candidates  []Candidate // 3, or none when HopperCalls
	HopperCalls bool
}

type Audit struct {
	Categories []AuditCategory // draw order
	Teams      []AuditTeam     // by FinalRank, champion first
}

// ItemStream is the stream an item draws its targets from for team: the
// Audit's preview and the Reveal (E19.6) both use it.
func ItemStream(seed uint64, team domain.TeamID, itemID string) *rand.Rand // rng.New(seed).Stream("offseason.item:" + team + ":" + itemID)

func PickKnownFor(team domain.TeamID, cats []AuditCategory, seed uint64) []KnownFor
func PickCandidates(c *Context, reg *Registry, pool *CategoryPool, team domain.TeamID, known []KnownFor) ([]Candidate, error)
// RunAudit is the whole Saturday computation. last is last week's category
// IDs; hopperCalls may be nil.
func RunAudit(c *Context, pool *CategoryPool, reg *Registry, last []string, hopperCalls func(domain.TeamID) bool) (Audit, error)
```

- [x] **`PickKnownFor`:** for each drawn category (in draw order) take the team's `Rank`; sort by rank, then by `rng.Hash64(seed, "offseason.knownfor", string(team), categoryID)`; keep the first 3.
- [x] **`PickCandidates`**, for slot `i` = 1..3 with category `known[i-1]`:
  1. `r := rng.New(c.Seed).Stream("offseason.candidates:" + string(team))` (created once per team, reused for its three slots).
  2. `list := reg.WithAnyTag(PoolCandidate, category.Tags)`, keeping items that are `Eligible(c, team)` and not already picked for this team (sorted IDs, as the registry returns them).
  3. If `list` is empty: `reg.Pool(PoolCandidate)` with the same filter. Still empty: error `offseason: team <id>: fewer than 3 eligible items`.
  4. `id := list[r.IntN(len(list))]`.
  5. `targets, err := item.ChooseTargets(c, team, ItemStream(c.Seed, team, id))`. `ErrNoTarget` after `Eligible` said yes is a bug in that item: return an error naming the item and team (E19.1's harness tests every item for this).
- [x] **`RunAudit`:** `DrawCategories` (with `c.Stats`, `last`, `c.Seed`); `Rank` each; then for each team in `FinalRank` order: `PickKnownFor`, then (unless `hopperCalls(team)`) `PickCandidates`. `RunAudit` never changes `c.League` (checked in a test by comparing JSON before and after).

### 2. Worked example: the Sanitron Scrubbers

Season 3, seed `S`, the Scrubbers finished 18th of 20. The draw gave, in draw order, with the Scrubbers' rank in each:

| Draw | Category | Kind | Tags | Scrubbers' rank |
|---|---|---|---|---|
| 1 | Most home runs | serious | power | 17 |
| 2 | Most errors | goofy | defense, gear | **2** |
| 3 | Fewest walks allowed | serious | control | 11 |
| 4 | Most foul balls | goofy | contact, eye, gear | **4** |
| 5 | Most triples | serious | speed | **4** |
| 6 | Most runners left on base | goofy | clutch | 9 |
| 7 | Longest win streak | serious | team | 15 |
| 8 | Most sacrifice flies | goofy | team | **4** |

**Known for:** rank 2 (Most errors) comes first. Three categories share rank 4 for the last two places; the hashes `Hash64(S, "offseason.knownfor", "sanitron-scrubbers", id)` happen to order them `most_triples`, `most_foul_balls`, `most_sacrifice_flies`. So the Scrubbers are known for **The Butterfingers Bucket (2nd), The Three-Bagger Bauble (4th), The Almost (4th)**.

**Candidates**, with `r = Stream("offseason.candidates:sanitron-scrubbers")` and the full M5 item pool (E19.2–E19.5; no gear items before E20.2):

1. **Slot 1, Most errors** `[defense, gear]`: items with `defense` or `gear`, eligible, sorted: `framing_seminar`, `glove_blessing`, `glove_relic`, `position_swap` (no gear items yet). `r.IntN(4) = 1` → **The Glove Blessing**. Preview: `ByStat(AmongPosition, "errors", highest)` → their shortstop (14 errors).
2. **Slot 2, Most triples** `[speed]`: `commuter_rail_pass`, `hover_hog_tune_up`, `signature_move`, `sugar_water_sponsorship`. `r.IntN(4) = 1` → **Hover-Hog Tune-Up**. Preview: `ByAttr(AmongAll, Speed, lowest)` → their pitcher.
3. **Slot 3, Most foul balls** `[contact, eye, gear]`: `batting_cage_arcade_pass`, `batting_order_rewrite`, `night_shift_bulbs`, `remedial_batting_clinic`, `signature_move`, `switch_hitting_course` (Glove Blessing and Hover-Hog are already picked but don't match anyway). `r.IntN(6) = 2` → **Night-Shift Bulbs**. Preview: the 2 batters with the most strikeouts.

If every `speed` item had been ineligible or picked, slot 2 would have drawn from every eligible candidate-pool item instead. The Audit publishes: *"Known for: The Butterfingers Bucket, The Three-Bagger Bauble, The Almost. Candidates: The Glove Blessing, Hover-Hog Tune-Up, Night-Shift Bulbs."*

### 3. Storage (one new goose migration, `make migrate-new name=offseason_audit`)

```sql
-- +goose Up
-- Saturday's Audit (E18.4). A season with an offseason_audits row is
-- audited: its stats are unsealed (E17.1) and the Audit never runs again.
CREATE TABLE offseason_audits (
    season_id          TEXT PRIMARY KEY REFERENCES seasons (id) ON DELETE CASCADE,
    audited_at         TEXT NOT NULL,          -- RFC3339 UTC
    categories_version TEXT NOT NULL,          -- CategoryPool.Version()
    items_version      TEXT NOT NULL           -- Registry.Version()
) STRICT;

-- The week's drawn categories and their awards. Names are copied so an
-- old award reads the same after the content changes.
CREATE TABLE offseason_categories (
    season_id        TEXT NOT NULL REFERENCES offseason_audits (season_id) ON DELETE CASCADE,
    category_id      TEXT NOT NULL,
    draw_order       INTEGER NOT NULL CHECK (draw_order BETWEEN 1 AND 8),
    name             TEXT NOT NULL,
    award            TEXT NOT NULL,
    kind             TEXT NOT NULL CHECK (kind IN ('serious', 'goofy')),
    scope            TEXT NOT NULL CHECK (scope IN ('team', 'player')),
    winner_team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    winner_player_id TEXT REFERENCES players (id) ON DELETE RESTRICT, -- player scope only
    value            REAL NOT NULL,
    display          TEXT NOT NULL,            -- Metric.Display(value): "41", ".287", "463 ft"
    tied             INTEGER NOT NULL DEFAULT 0 CHECK (tied IN (0, 1)),
    ranks            TEXT NOT NULL CHECK (json_valid(ranks)), -- []Ranked, every team
    PRIMARY KEY (season_id, category_id),
    UNIQUE (season_id, draw_order)
) STRICT;

-- Each team's three known-for categories, best first. Every team has
-- them, a Hoppered one too.
CREATE TABLE offseason_known_for (
    season_id   TEXT NOT NULL REFERENCES offseason_audits (season_id) ON DELETE CASCADE,
    team_id     TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    slot        INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 3),
    category_id TEXT NOT NULL,
    rank        INTEGER NOT NULL CHECK (rank >= 1),
    PRIMARY KEY (season_id, team_id, slot),
    UNIQUE (season_id, team_id, category_id),
    FOREIGN KEY (season_id, category_id) REFERENCES offseason_categories (season_id, category_id)
) STRICT;

-- One candidate per known-for slot; none for a Hoppered team.
CREATE TABLE offseason_candidates (
    season_id TEXT NOT NULL,
    team_id   TEXT NOT NULL,
    slot      INTEGER NOT NULL,
    item_id   TEXT NOT NULL REFERENCES offseason_items (id) ON DELETE RESTRICT,
    targets   TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(targets)), -- Saturday's preview (offseason.Targets)
    PRIMARY KEY (season_id, team_id, slot),
    UNIQUE (season_id, team_id, item_id),
    FOREIGN KEY (season_id, team_id, slot) REFERENCES offseason_known_for (season_id, team_id, slot) ON DELETE CASCADE
) STRICT;

-- +goose Down
DROP TABLE offseason_candidates;
DROP TABLE offseason_known_for;
DROP TABLE offseason_categories;
DROP TABLE offseason_audits;
```

- [x] `queries/offseason_audit.sql` (sqlc): inserts for the four tables; `GetOffseasonAudit`; `ListOffseasonCategories`; `ListOffseasonKnownFor`; `ListOffseasonCandidates` (joined to `offseason_items` for name, description and kind); `ListPreviousCategoryIDs` (the previous season's `category_id`s, via E16.3's link).
- [x] `internal/store/offseason_audit.go`: `SaveAudit(ctx, q, season string, a offseason.Audit, auditedAt time.Time, catVersion, itemVersion string) error`; `(s *Store) OffseasonAudit(ctx, season) (*AuditView, error)` for the API (nil when not audited, `ErrNotFound` for an unknown season).

### 4. The Saturday step (`internal/offseason/weekend`)

New package `internal/offseason/weekend` (not pure: it runs the store transaction around the pure core). Doc: "Package weekend runs the offseason's steps against the database: the Audit (E18.4) and the Reveal (E19.6)."

```go
type Auditor struct {
	Store        *store.Store
	Categories   *offseason.CategoryPool
	Items        *offseason.Registry
	Abilities    *abilities.Registry
	Weights      ratings.Weights
	RosterSeason string           // the current-league roster season (E19.1)
	Now          func() time.Time // the step's clock; recorded as audited_at
	// HopperCalls reports whether team's title this season was its third
	// crown (E22.1 sets it from E18.2's crowns). nil: never.
	HopperCalls func(ctx context.Context, q *db.Queries, season string, team domain.TeamID) (bool, error)
	Log         *slog.Logger
}

var ErrNotClosed = errors.New("weekend: the season isn't closed yet")

// Run audits season in one write transaction. Idempotent: an audited season returns nil.
func (a *Auditor) Run(ctx context.Context, season string) error
```

- [x] `Run`, inside one `a.Store.WriteTx`:
  1. `offseason_audits` has the season → return nil.
  2. `seasons.closed_at` is not set (E18.2 hasn't closed it) → `ErrNotClosed`.
  3. Read the season config (seed, number), `LoadOffseasonStats`, the final ranks from `season_results`, `LoadOffseasonLeague(RosterSeason)` with each `Team.FinalRank` set, and last week's category IDs (none for the first season).
  4. Build the `Context` (`Caps: offseason.DefaultCaps`) and call `RunAudit`.
  5. `UpsertOffseasonItems`, then `SaveAudit` with `a.Now().UTC()` and both content versions, then `store.UnsealSeasonStats(ctx, q, season)` (E17.1).
  6. Log `season`, categories drawn, teams, duration.
- [x] `cmd/server` builds the `Auditor` (loading `content/items` and importing `internal/offseason/items` for its `init`s, as it does `internal/abilities/code`) and hands `Auditor.Run` to E16.4 as the Audit step, adapting to E16.4's step type there.

### 5. Public API: `GET /api/v1/seasons/{id}/offseason` (audit part)

- [x] `internal/api/offseason.go`, registered in `leagueRoutes` when `Deps.Offseason` (new `OffseasonReader` interface, implemented by `*store.Store`) is set. DTOs in `internal/api/dto/offseason.go`.
- [x] Response, matching E23.1's contract (`OffseasonDTO`; E23.1 builds its page against these names):

```json
{
  "season": {"id": "2026-S3", "number": 3},
  "audit": {
    "publishedAt": "2026-12-05T00:00:00Z",
    "results": {
      "champion": {"team": {"id": "dreamdeck-snoozers", "abbrev": "DDS", "city": "Dreamdeck", "name": "Snoozers", "colors": ["#...", "#..."]}, "w": 71, "l": 43, "crowns": 2},
      "runnerUp": {"team": {"...": "..."}, "w": 69, "l": 45, "crowns": 0},
      "last":     {"team": {"...": "..."}, "w": 44, "l": 70, "crowns": 0}
    },
    "categories": [
      {"id": "most_errors", "label": "Most errors", "awardName": "The Butterfingers Bucket", "kind": "goofy",
       "scope": "team", "winner": {"team": {"...": "..."}}, "value": "131"},
      {"id": "longest_home_run", "label": "Longest single home run", "awardName": "The Orbital Delivery Award", "kind": "serious",
       "scope": "player", "winner": {"team": {"...": "..."}, "player": {"id": "p_0233", "firstName": "...", "lastName": "...", "displayName": "..."}}, "value": "481 ft"}
    ],
    "verdicts": [],
    "teams": [
      {"team": {"id": "sanitron-scrubbers", "...": "..."}, "rank": 18, "crowns": 0,
       "knownFor": [{"categoryId": "most_errors", "label": "Most errors", "rank": 2}],
       "candidates": [
         {"slot": 1, "itemId": "glove_blessing", "name": "The Glove Blessing",
          "description": "The fielder with the most errors: Hands +6, Reaction +2.", "categoryId": "most_errors"}
       ]}
    ]
  },
  "reveal": null
}
```

  - `season` is always present; `audit` is `null` until the season is audited; `reveal` is `null` here (E19.6 fills it).
  - `results` from `season_results` (E18.2): the champion, runner-up and last-place rows, `crowns` as recorded after the close.
  - `categories` in draw order: `label` = the category's `name`, `awardName` = its `award`, `value` = `Metric.Display` (stored `display`). `winner.player` only for player scope.
  - `verdicts` is `[]` until E21.2 fills it (E21.2 owns its shape, already in E23.1's contract).
  - `teams` in final-rank order (champion first): `rank` = `final_rank`, `crowns` from `season_results.crowns`, `knownFor` in slot order with the category `label`, `candidates` in slot order (`[]` for a team the Hopper calls; E23.1 shows "Third crown. The Hopper calls." from `crowns == 3`).
  - Unknown season: 404 `not_found`. A season that exists but isn't audited: 200 with `audit: null`.
  - Never in the response: factions, origins, tags, metric keys, the stored rank lists, preview targets, hidden attributes.
  - `cached(w, 60)`.
- [x] `docs/api.md`: the endpoint, field meanings, the null rules. `web/src/types/api.ts`: E23.1 adds the TypeScript types; this story adds them only if E23.1 hasn't landed yet, with exactly these names.
- [x] An exact-key test (like `TestLeagueResponseKeys`) for every object in the response.

## Out of scope

- Grievance verdicts in the Audit response: E21.2 adds `audit.verdicts`.
- Computing the results, crowns and the sky: E18.2 (this story only publishes them). The sky line is shown with the Reveal (E19.6).
- The Offseason page: E23.1. Sealed blocks in the UI: E17.3.
- Drawing one of the 3 and applying it: E19.6.
- The Hopper itself: E22.1 (it sets `HopperCalls`).

## Technical notes

- **Packages / files:** `internal/offseason/audit.go`, `internal/offseason/weekend/{doc,audit}.go`, a new migration, `queries/offseason_audit.sql`, `internal/store/offseason_audit.go`, `internal/api/offseason.go`, `internal/api/dto/offseason.go`, `internal/api/server.go` (`Deps.Offseason`), `cmd/server/main.go`, `docs/api.md`, `docs/offseason.md`, `web/src/types/api.ts`.
- **Determinism:** streams `offseason.categories` (E18.3), `offseason.candidates:<team>` and `offseason.item:<team>:<item>`; hashes `offseason.tiebreak` and `offseason.knownfor`. Iterate `League.Teams` and slices only. Same season state and seed → identical rows (a test runs the Audit on two copies of the same seeded DB and compares every table except `audited_at`).
- **Purity:** `internal/offseason/audit.go` stays pure; all I/O is in `weekend` and `store`.
- **Clock:** `Auditor.Now` is injected (tests use a fixed time). No `time.Now` in `internal/offseason`.
- **Hidden data:** preview targets are stored, never served.
- **Transaction size:** ~8 category rows, 60 known-for rows, 60 candidate rows and the item upserts: trivial for the single writer.

## Acceptance criteria

- [x] The Scrubbers worked example is a unit test over a hand-built 8-category ranking and a fixed registry, with the three-way tie at rank 4 resolved by the knownfor hash and the three candidates drawn as described for a seed chosen to give those draws.
- [x] Every team gets 3 known-for categories and 3 distinct candidates, each eligible for it, each matching a tag of its category unless the fallback was needed (a property test over 100 seeds on a 20-team fixture league with the full item registry).
- [x] A slot whose tags match no eligible item falls back to the whole candidate pool; a pool with fewer than 3 eligible items fails with an error naming the team.
- [x] With `HopperCalls` returning true for one team, that team has known-for rows and no candidates (`candidates: []` in the API).
- [x] `Auditor.Run` writes `offseason_audits`, 8 `offseason_categories`, 3 known-for and 3 candidate rows per team in one transaction; a second `Run` changes nothing; a failure part-way (a fault injected in `SaveAudit`) leaves no rows.
- [x] Running the Audit on an unclosed season returns `ErrNotClosed` and writes nothing; the season stays sealed.
- [x] No category from the previous season's Audit is drawn again (two audited seasons in a test).
- [x] The season's stats are sealed before the Audit and unsealed after it (`seasons.stats_sealed` goes 1 → 0 in the Audit's transaction; a fault injected after `SaveAudit` leaves it sealed).
- [x] `GET /seasons/{id}/offseason` returns `audit: null` before, the full audit after, 404 for an unknown season, and passes the exact-key test; no response contains `faction`, `origin`, `tags` or an attribute key (a test greps the JSON).
- [x] Two runs on identical databases give identical rows (apart from `audited_at`).

## Test plan

- `go test ./internal/offseason/... -count=1` (known-for, candidates, `RunAudit`, the worked example, the property test).
- `go test ./internal/store -run 'Offseason|Audit' -count=1` and `go test ./internal/api -run Offseason -count=1` (`storetest.New(t)`, a 4-team season played in fast mode, closed with E18.2's step, then audited).
- `make sqlc` then `make sqlc-check`.
- Web types only: `npm --prefix web run type-check`.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (stops early on the pre-existing SA4000 in `internal/engine/override_test.go:644`; report it).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
