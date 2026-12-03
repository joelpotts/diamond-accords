# E18.3 — The category pool

| Field | Value |
|---|---|
| **Epic** | E18 — The Audit |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E18.1 |
| **Blocks** | E18.4, E22.2 |
| **Plan refs** | M5 plan §3.3, §6.2, §7, §8.7 (gear tags) |
| **Area** | backend / content |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** Gear items (E20.2) carry the tags `gear`, `contact`, `defense`, `speed`, `oddity`, `underdog` and `team`; make sure at least the six `gear`-tagged categories can lead to them. Settlement items (E21.2, kind `settlement`) are never candidates.

## User story

As the league, I want a pool of serious and goofy stat categories, each with a public award name, so that every Saturday a different set of eight categories can be drawn and every team turns out to be relatively good at something.

## Context

**Revised 2026-12-03 (implemented):** differences from the text below.
- **Built as specified:** the package, the 36 categories (`content/categories/pool.yaml`, generated from the table below and checked against it by `TestRepoCategories`), the metric tables, `Rank`, `Degenerate`, `DrawCategories`, the loaders, `make categories-check`, the `offseason-purity` lint rule and `docs/offseason.md`.
- **Extra files:** `internal/offseason/pool_test.go` (the expected pool) and `offseason_test.go`; `Category.Metric()` and `IsTag` are small helpers; `MinPerKind = 2 * DrawSerious` names the "at least 8 of each kind" rule.
- **`KnownForSize = 3` lives in `draw.go`**, since the draw needs it first; E18.4 has a planned note not to redeclare it.
- **Teams come from `standings`** (every team with a final season game), joined to `v_season_team`; W, L, RS and RA are read from `standings` (the same numbers, and the canonical source). The teams' batting and pitching sums are added up in Go from the player rows rather than by another query.
- **Old seasons fail loudly:** if a team has fewer `team_lines` than games (games played before E18.1 and never recomputed), `LoadOffseasonStats` returns an error naming `recompute-stats --all` instead of ranking on zeros. `TestOffseasonStatsNeedsTeamLines` covers it.
- **The view is read through sqlc**, with `CAST(... AS INTEGER)` on each column so sqlc types them, so `LoadOffseasonStats` works on a caller's `*db.Queries` as specified.
- **Players are sorted by (player, team)** and `Check` treats that pair as the row key; `Player(id)` returns the first row.
- **The server loads `content/categories` after narration** (not next to the abilities), so the existing broken-narration test, which has no categories directory, still reaches the narration check. The pool is kept on `app.categories` for E18.4. `TestSetupRejectsBrokenCategories` checks a broken file stops startup and the repo's pool loads.
- **Duplicate awards** are reported on the second entry that uses the award.
- **Measured:** the store test plays 24 real season games (4 teams), plus an exhibition and an unfinished game that don't count; every category ranks on the result. In the draw's property test (200 weeks, 20 random teams, `most_bunts` made degenerate) every other category was drawn and none repeated from the week before.

### Product decisions (already made)

- **The pool** (M5 plan §7): about 36 categories, 8 drawn each week. **Serious** categories reward good play; **goofy** ones reward odd, bad or unlucky play. The award name is public; tags pick items (E18.4).
- **The draw** (M5 plan §6.2 step 1): 8 categories, roughly half goofy, none repeated from last week.
- **Ranking** (M5 plan §6.2 step 2): all 20 teams are ranked in each drawn category, by team totals, or by the team's best player for player categories. Ties are seeded.
- **Determinism** (M5 plan §3.2, §3.3): the offseason is a pure function of league state, season results and the season seed. The category draw uses its own named stream from the season seed.
- **Stats keep being computed as today** (M5 plan §5): the Audit reads the existing summary tables and stat lines. Only the API seals them (E17.1).
- **Lore:** award names are references, never explanations (lore.md §0.3). The plan's "The Rain Cloud (in a city with no rain)" ships as **The Rain Cloud**: the parenthesis was a note, and the name works without it.
- **Factions and origins** don't apply to categories: they have none.

**Decision: exactly 4 serious and 4 goofy.** "Roughly half goofy" is met by drawing exactly four of each kind. It's simpler to test and explain than a weighted draw, and the pool is big enough (16 serious, 20 goofy) that excluding last week's eight still leaves 12 and 16.

**Decision: categories name a Go metric, not SQL.** The breakdown says each category has "the stat query". A YAML file holding SQL would be untestable and could read hidden data. Instead, each category names a **metric key** (`hr`, `one_run_wins`, `longest_hr`...) from a fixed Go table. The store reads one `SeasonStats` snapshot for the season (one set of queries, below), and every metric is a pure function over it. Adding a category that reuses a metric is a content change; a new metric is a code change.

**Decision: no shared ranks.** Ranks are strictly 1..n. Equal values are ordered by a seeded hash per (category, team), and the rows that needed it are flagged `tied`. So "best rank" in E18.4 never has to deal with shared ranks, and the award always has exactly one winner.

**Decision: degenerate categories are skipped.** If every team has the same value (all zero ability triggers in a league with no abilities, say), the category can't be anyone's strength. The draw skips it and takes the next one in the shuffled order.

### How it works today

- **Season totals** (E12.1): `migrations/00007_season_stat_totals.sql:10-36` has `season_batting` (g, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf) and `season_pitching` (g, outs, bf, h, r, er, bb, so, hbp, hr, w, l, pitches), one row per (season, player, team), kept in step by `store.FinishGame` (`internal/store/finish.go:87`) and rebuilt by `RecomputeSeasonTotals` (`internal/store/season_totals.go:50`). The views `v_season_batting`/`v_season_pitching` (`00007:41-55`) compute AVG/OBP/SLG/OPS; sqlc types their nullable `REAL` columns as non-null, so hand-written SQL reads views and sqlc queries read tables (skill, "Database").
- **Per-game lines** (E6.4): `migrations/00005_stat_lines_and_standings.sql:8-50`. `batting_lines` also has `lob` and `sh`, which `season_batting` lacks. `fielding_lines` has `e` and `dp`. On a double play **every** fielder in the chain gets a DP (`internal/stats/rules.go:370-411`, `creditOut`), so summing `fielding_lines.dp` over a team overcounts plays.
- **Standings:** `standings` (`00005:54-65`): w, l, rs, ra, streak (current only), last10.
- **Games:** `games` (`migrations/00004_games_and_events.sql:11-41`): `away_score`, `home_score`, `innings`, `game_day`, `status` (`final` counts). `final_state` (`internal/store/finish.go:64-81`) holds RHE and per-team LOB but no walk-off flag.
- **Events:** `game_events` (`00004:46-64`) carry walk-offs (`game_end.walkOff`, `internal/engine/events/payloads.go:122-128`), home run distances (`payloads.go:326-331`) and double plays (`out.outsOnPlay`, `payloads.go:348-358`), but E18.1 turns all of these into line and `team_lines` counters, so this story doesn't read events.
- **E18.1** adds every counter the categories need that the summaries lacked. Player columns on `batting_lines` and `season_batting`: `pitches_seen`, `fouls`, `bunts`, `wt_flyouts` (flyouts caught in the warning-track zone), `hr_long_ft` (on `season_batting` the season's longest, not a sum), `ability_triggers`; `season_batting` also gains `sh` and `lob`; `pitching_lines`/`season_pitching` gain `wp`. A new `team_lines` table (one row per team per game: `won`, `rs`, `ra`, `innings`, `e`, `lob`, `dp_turned`, `max_deficit`, `walk_off_loss`) is summed per season by the view **`v_season_team`** (`g, w, l, rs, ra, e, lob, dp_turned, one_run_w, one_run_g, comeback_w, walk_off_l, extra_inning_g, worst_loss_margin`, final games only, extra innings against the season's `ruleset.innings`). `standings` gains `best_win_streak` and `worst_loss_streak`. Categories that read E18.1 data are marked **†** below. With E18.1 in place the Audit never reads `game_events`.
- **Leaders** (E12.6): `internal/store/league.go:657-689` has a fixed `leaderStats` map of public stat keys. The metric keys below are a separate, offseason-only table: don't merge them.
- **Seeds:** `rng.New(root).Stream(name)` and `rng.Hash64(root, parts...)` (`internal/engine/rng/rng.go:42-60, 82-89`). The season seed is `SeasonConfig.Seed` (`internal/league/config.go:123`), which E16.3 derives as `hash(leagueSeed, N)`.
- **Content files** follow the abilities pattern: YAML list files read with an `fs.FS`, unknown keys rejected with line numbers (`internal/abilities/def.go:228-273`), every problem reported with `errors.Join` and `file:line id:` prefixes (`internal/abilities/loader.go:44-104`), and a `TestRepoContent` run by `make abilities-check` (`Makefile:104-105`).
- **Purity:** `internal/league/schedule` is kept pure by `.golangci.yml:103-132` (depguard) and `internal/league/schedule/purity_test.go`. The new `internal/offseason` package follows the same pattern.

## Scope

### 1. The package

- [x] New package `internal/offseason` (doc comment: "Package offseason is the weekend between seasons: the category pool and the Audit's ranking (E18.3), candidates (E18.4), the item registry (E19.1) and the Reveal (E19.6). It is pure: callers read and write the database."). This story creates `doc.go`, `tags.go`, `category.go`, `stats.go`, `metrics.go`, `rank.go`, `draw.go` and `purity_test.go`.
- [x] **Purity:** no `os`, `net`, `time`, `database/sql`, `log`, `log/slog`, `math/rand` (v1), `crypto/rand`, and no `internal/store`, `runner`, `realtime` or `api` imports. `io/fs` is allowed (the loaders take an `fs.FS`; callers pass `os.DirFS`). Add an `offseason-purity` rule to `.golangci.yml` next to `schedule-purity`, and a `purity_test.go` copied from `internal/league/schedule/purity_test.go` with `io/fs` removed from the forbidden list.

### 2. Types

```go
// tags.go
// Tags are shared by categories and items (M5 plan §7, plus gear, §8.7).
var Tags = []string{"power", "contact", "eye", "speed", "defense", "pitching", "control",
	"clutch", "composure", "stamina", "toughness", "team", "underdog", "oddity", "gear"}

// category.go
const (
	KindSerious = "serious"
	KindGoofy   = "goofy"

	ScopeTeam   = "team"   // ranked by team totals
	ScopePlayer = "player" // ranked by each team's best player

	OrderMost   = "most"   // highest value ranks 1
	OrderFewest = "fewest" // lowest value ranks 1
)

// Category is one stat category (content/categories/*.yaml).
type Category struct {
	ID    string   `yaml:"id" json:"id"`       // ^[a-z][a-z0-9_]*$, stable forever (stored)
	Name  string   `yaml:"name" json:"name"`   // public: "Most home runs"
	Award string   `yaml:"award" json:"award"` // public: "The Moonshot Medal"
	Kind  string   `yaml:"kind" json:"kind"`   // serious | goofy
	Scope string   `yaml:"scope" json:"scope"` // team | player
	Stat  string   `yaml:"stat" json:"stat"`   // a metric key for the scope (metrics.go)
	Order string   `yaml:"order" json:"order"` // most | fewest
	Tags  []string `yaml:"tags" json:"tags"`   // 1-3 of Tags, no repeats
}

// CategoryPool is the loaded, validated categories.
type CategoryPool struct{ /* byID, sorted ids, version */ }

func LoadCategories(fsys fs.FS) (*CategoryPool, error) // every *.yaml in fsys's root
func (p *CategoryPool) Get(id string) (Category, bool)
func (p *CategoryPool) IDs() []string                  // sorted
func (p *CategoryPool) Version() string                // hex SHA-256 of the canonical JSON of all categories in ID order
```

```go
// stats.go: everything a category or an item's "by stats" target reads,
// for one season's final games. Built by the store (section 5); pure from
// here on.
type SeasonStats struct {
	SeasonID string
	Teams    []TeamStats   // sorted by TeamID
	Players  []PlayerStats // sorted by PlayerID; one row per (player, team)
}

type TeamStats struct {
	TeamID                                       domain.TeamID
	W, L, RS, RA                                 int // v_season_team († E18.1)
	AB, H, D2B, D3B, HR, BB, SO, HBP, SB, CS, SF int // sum of season_batting
	Fouls, Bunts, AbilityTriggers                int // sum of season_batting († E18.1)
	PitchSO, PitchBB, PitchHR, PitchHBP, WP      int // sum of season_pitching (wp † E18.1)
	Errors, DPTurned                             int // v_season_team e, dp_turned († E18.1)
	OneRunWins, OneRunGames, ComebackWins        int // v_season_team one_run_w, one_run_g, comeback_w († E18.1)
	WalkOffLosses, ExtraInningGames              int // v_season_team walk_off_l, extra_inning_g († E18.1)
	WorstLossMargin                              int // v_season_team worst_loss_margin († E18.1)
	BestWinStreak, WorstLossStreak               int // standings best_win_streak, worst_loss_streak († E18.1)
}

type PlayerStats struct {
	PlayerID domain.PlayerID
	TeamID   domain.TeamID
	G, PA, AB, R, H, D2B, D3B, HR, RBI, BB, SO, HBP, SB, CS, SF int // season_batting
	SH, LOB, PitchesSeen, Fouls, Bunts, WTFlyouts, AbilityTriggers int // season_batting († E18.1)
	HRLongFt  int // season_batting.hr_long_ft († E18.1): feet, 0 without a home run
	Errors    int // sum of fielding_lines.e
	RBIOneRun int // Σ batting_lines.rbi over final games decided by exactly one run (E19.3 Clutch Inheritance)
	Outs, PitchSO, PitchBB, PitchHR, PitchHBP, WP, Pitches int // season_pitching; 0 for non-pitchers
}

func (p PlayerStats) AVG() float64 // H/AB; 0 when AB = 0
func (p PlayerStats) OBP() float64 // (H+BB+HBP)/(AB+BB+HBP+SF); 0 when the denominator is 0
func (p PlayerStats) SLG() float64 // (H+D2B+2*D3B+3*HR)/AB; 0 when AB = 0
func (p PlayerStats) OPS() float64 // OBP()+SLG()

// Check reports unsorted slices, duplicate rows, and players whose team isn't in Teams.
func (s *SeasonStats) Check() error
func (s *SeasonStats) Team(id domain.TeamID) *TeamStats   // binary search; nil if absent
func (s *SeasonStats) Player(id domain.PlayerID) *PlayerStats
```

### 3. Metrics

```go
// metrics.go
type Format string

const (
	FormatCount   Format = "count"   // "41"
	FormatAverage Format = "average" // ".287" (3 decimals, no leading zero)
	FormatFeet    Format = "feet"    // "463 ft"
)

// Metric is one rankable value.
type Metric struct {
	Key    string
	Format Format
	Team   func(*TeamStats) float64   // set for team metrics
	Player func(*PlayerStats) float64 // set for player metrics
}

func TeamMetric(key string) (Metric, bool)
func PlayerMetric(key string) (Metric, bool)
func TeamMetricKeys() []string   // sorted
func PlayerMetricKeys() []string // sorted
func (m Metric) Display(v float64) string
```

**Team metrics** (keys; value):

| Key | Value | Source |
|---|---|---|
| `hr`, `d2b`, `d3b`, `sb`, `cs`, `bb`, `so`, `sf` | the team's batting sum | `season_batting` |
| `avg` | `H / AB` (0 if AB = 0), format average | `season_batting` |
| `rs`, `ra` | runs scored / allowed | `v_season_team` |
| `pitch_so`, `pitch_bb`, `pitch_hr` | strikeouts, walks, home runs allowed | `season_pitching` |
| `wild_hbp` | `WP + PitchHBP` | `season_pitching.wp` † + `.hbp` |
| `errors`, `dp_turned` | errors, double plays turned | `v_season_team` † |
| `one_run_wins`, `one_run_games`, `extra_inning_games`, `walk_off_losses`, `comeback_wins`, `blowout_margin` | `one_run_w`, `one_run_g`, `extra_inning_g`, `walk_off_l`, `comeback_w`, `worst_loss_margin` | `v_season_team` † |
| `win_streak`, `loss_streak` | `best_win_streak`, `worst_loss_streak` | `standings` † |
| `foul_balls`, `bunts`, `ability_triggers` | the team's batting sum of `fouls`, `bunts`, `ability_triggers` | `season_batting` † |

**Player metrics** (also the keys E19.1's "by stats" target helpers use, so item content can say `stat: ops`):

| Key | Value | Format |
|---|---|---|
| `pa`, `ab`, `r`, `h`, `d2b`, `d3b`, `hr`, `rbi`, `bb`, `so`, `hbp`, `sb`, `cs`, `sf`, `errors`, `rbi_one_run` | the field | count |
| `avg`, `obp`, `slg`, `ops` | the method | average |
| `longest_hr` | `HRLongFt` † | feet |
| `pitch_so`, `pitch_bb`, `pitch_hr`, `pitch_hbp`, `wp`, `outs`, `pitches` | the pitching field (`wp` †) | count |
| `lob`, `sh`, `foul_balls`, `pitches_seen`, `warning_track_flyouts`, `bunts`, `ability_triggers` | `LOB`, `SH`, `Fouls`, `PitchesSeen`, `WTFlyouts`, `Bunts`, `AbilityTriggers` † | count |

### 4. The content: `content/categories/pool.yaml` (all 36)

- [x] Ship this file exactly (a header comment says the format is in `docs/offseason.md` and that award names follow lore.md §0.3). † marks the categories that read E18.1 counters.

| # | `id` | `name` | `award` | `kind` | `scope` | `stat` | `order` | `tags` | Computed as |
|---|---|---|---|---|---|---|---|---|---|
| 1 | `most_home_runs` | Most home runs | The Moonshot Medal | serious | team | `hr` | most | power | Σ `season_batting.hr` |
| 2 | `best_batting_average` | Highest team batting average | The Contact Lens | serious | team | `avg` | most | contact | Σ h / Σ ab |
| 3 | `most_doubles` | Most doubles | The Gap Finder | serious | team | `d2b` | most | power, contact | Σ `d2b` |
| 4 | `most_triples` | Most triples | The Three-Bagger Bauble | serious | team | `d3b` | most | speed | Σ `d3b` |
| 5 | `most_stolen_bases` | Most stolen bases | The Getaway Car | serious | team | `sb` | most | speed, gear | Σ `sb` |
| 6 | `most_walks` | Most walks drawn | The Patience Plaque | serious | team | `bb` | most | eye | Σ `season_batting.bb` |
| 7 | `fewest_strikeouts` | Fewest batter strikeouts | The Bat-on-Ball Bell | serious | team | `so` | fewest | contact | Σ `season_batting.so` |
| 8 | `most_runs` † | Most runs scored | The Scoreboard Operator's Grudge | serious | team | `rs` | most | contact, power | `v_season_team.rs` |
| 9 | `most_strikeouts_thrown` | Most strikeouts thrown | The Whiff Wreath | serious | team | `pitch_so` | most | pitching | Σ `season_pitching.so` |
| 10 | `fewest_walks_allowed` | Fewest walks allowed | The Strike Zone Deed | serious | team | `pitch_bb` | fewest | control | Σ `season_pitching.bb` |
| 11 | `fewest_runs_allowed` † | Fewest runs allowed | The Padlock | serious | team | `ra` | fewest | pitching, defense | `v_season_team.ra` |
| 12 | `fewest_errors` † | Fewest errors | The Clean Glove | serious | team | `errors` | fewest | defense | `v_season_team.e` |
| 13 | `most_double_plays` † | Most double plays turned | The Two-for-One Coupon | serious | team | `dp_turned` | most | defense | `v_season_team.dp_turned` (plays, not per-fielder credits) |
| 14 | `most_one_run_wins` † | Most one-run wins | The Nail-Biter Trophy | serious | team | `one_run_wins` | most | clutch | `v_season_team.one_run_w` |
| 15 | `longest_win_streak` † | Longest win streak | The Hot Streak Lamp | serious | team | `win_streak` | most | team | `standings.best_win_streak` |
| 16 | `longest_home_run` † | Longest single home run | The Orbital Delivery Award | serious | player | `longest_hr` | most | power, gear | `season_batting.hr_long_ft` |
| 17 | `most_errors` † | Most errors | The Butterfingers Bucket | goofy | team | `errors` | most | defense, gear | `v_season_team.e` |
| 18 | `most_strikeouts` | Most batter strikeouts | The Air Conditioner | goofy | team | `so` | most | contact, eye | Σ `season_batting.so` |
| 19 | `most_left_on_base` † | Most runners left on base | The Stranded Motorist | goofy | player | `lob` | most | clutch | `season_batting.lob` |
| 20 | `most_hit_by_pitch` | Most hit-by-pitches taken | The Human Target | goofy | player | `hbp` | most | toughness | `season_batting.hbp` per batter |
| 21 | `most_wild_pitches` † | Most wild pitches and hit batters | The Loose Cannon | goofy | team | `wild_hbp` | most | control | Σ `season_pitching.wp` + Σ `season_pitching.hbp` |
| 22 | `most_home_runs_allowed` | Most home runs allowed | The Souvenir Stand | goofy | team | `pitch_hr` | most | pitching | Σ `season_pitching.hr` |
| 23 | `most_caught_stealing` | Most times caught stealing | The Brave Attempt | goofy | team | `cs` | most | speed, gear | Σ `season_batting.cs` |
| 24 | `longest_losing_streak` † | Longest losing streak | The Rain Cloud | goofy | team | `loss_streak` | most | underdog | `standings.worst_loss_streak` |
| 25 | `most_extra_inning_games` † | Most extra-inning games | The Infinite Inning Commendation | goofy | team | `extra_inning_games` | most | stamina, clutch | `v_season_team.extra_inning_g` |
| 26 | `most_walk_off_losses` † | Most walk-off losses | The Heartbreak Hotel Keycard | goofy | team | `walk_off_losses` | most | clutch, composure | `v_season_team.walk_off_l` |
| 27 | `biggest_blowout_loss` † | Biggest blowout loss | The Participation Trophy | goofy | team | `blowout_margin` | most | team | `v_season_team.worst_loss_margin` |
| 28 | `most_comeback_wins` † | Most comeback wins | The Lazarus Cup | goofy | team | `comeback_wins` | most | clutch | `v_season_team.comeback_w` (won with `max_deficit >= 3`) |
| 29 | `most_foul_balls` † | Most foul balls | The Almost | goofy | team | `foul_balls` | most | contact, eye, gear | Σ `season_batting.fouls` |
| 30 | `most_pitches_seen` † | Most pitches seen | The Long Day at the Office | goofy | player | `pitches_seen` | most | eye | `season_batting.pitches_seen` |
| 31 | `most_warning_track_flyouts` † | Most flyouts to the warning track | The So-Close Plaque | goofy | player | `warning_track_flyouts` | most | power | `season_batting.wt_flyouts` (caught in the warning-track zone) |
| 32 | `most_bunts` † | Most bunts | The Small Ball Society | goofy | team | `bunts` | most | contact | Σ `season_batting.bunts` |
| 33 | `most_sacrifice_flies` | Most sacrifice flies | The Selfless Sky Award | goofy | team | `sf` | most | team | Σ `season_batting.sf` |
| 34 | `most_one_run_games` † | Most games decided by exactly 1 run | The Photo Finish | goofy | team | `one_run_games` | most | clutch | `v_season_team.one_run_g` |
| 35 | `fewest_home_runs` | Fewest home runs | The Ground Floor Award | goofy | team | `hr` | fewest | power | Σ `season_batting.hr` |
| 36 | `most_ability_triggers` † | Most ability triggers | The Special Effects Budget | goofy | team | `ability_triggers` | most | oddity, gear | Σ `season_batting.ability_triggers` |

16 serious, 20 goofy. Six categories carry `gear` (M5 plan §8.7: ability triggers, foul balls, errors, stolen bases, plus longest home run and caught stealing). No item has the `gear` tag until E20.2; E18.4's slot draw uses the union of a category's tags, so the other tag still finds items.

YAML entry shape:

```yaml
- id: most_home_runs
  name: "Most home runs"
  award: "The Moonshot Medal"
  kind: serious
  scope: team
  stat: hr
  order: most
  tags: [power]
```

### 5. Loading the season's stats

- [x] `queries/offseason_stats.sql` and `internal/store/offseason_stats.go`:

```go
// OffseasonStats reads a season's SeasonStats (final games only) and calls Check.
func (s *Store) OffseasonStats(ctx context.Context, season string) (*offseason.SeasonStats, error)
// LoadOffseasonStats is the same inside a caller's transaction (E18.4's Audit, E19.6's Reveal).
func LoadOffseasonStats(ctx context.Context, q *db.Queries, season string) (*offseason.SeasonStats, error)
```

  The reads (exhibitions and non-final games never count):
  - **players:** `season_batting` rows of the season (all nine bat, so pitchers are included) with their `season_pitching` row merged in (sqlc, tables);
  - **player errors:** Σ `fielding_lines.e` per (player, team) over the season's final games;
  - **`RBIOneRun`:** Σ `batting_lines.rbi` over final games with `abs(away_score - home_score) = 1`;
  - **teams:** `v_season_team` (hand-written SQL: it's a view), the team sums of `season_batting`/`season_pitching`, and `standings.best_win_streak`/`worst_loss_streak`.

### 6. Ranking

```go
// rank.go
type Ranked struct {
	TeamID   domain.TeamID   `json:"teamId"`
	PlayerID domain.PlayerID `json:"playerId,omitempty"` // player scope: the team's best player
	Value    float64         `json:"value"`
	Rank     int             `json:"rank"`           // 1..len(Teams), no shared ranks
	Tied     bool            `json:"tied,omitempty"` // equal value to a neighbour: order set by the seeded tiebreak
}

// Rank ranks every team in s for c, best first.
func Rank(c Category, s *SeasonStats, seed uint64) []Ranked

// Degenerate reports whether every team has the same value for c.
func Degenerate(c Category, s *SeasonStats) bool
```

- [x] **Team scope:** value = `TeamMetric(c.Stat).Team(team)`.
- [x] **Player scope:** each team's value is its best player's value (highest for `most`, lowest for `fewest`), over the players whose `TeamID` is the team. Equal players are ordered by `rng.Hash64(seed, "offseason.tiebreak", c.ID, string(playerID))`, lower first; the first one is the team's `PlayerID`.
- [x] **Order:** by value (descending for `most`, ascending for `fewest`), then by `rng.Hash64(seed, "offseason.tiebreak", c.ID, string(teamID))`, lower first. Rank = position + 1. `Tied` is set on every row whose value equals the row before or after it.
- [x] Values compare with `==` on `float64`. Counts are exact. Averages are computed once from integers, so equal inputs give equal floats.

**Worked example** (6-team dev league, `most_triples`, seed 7): values Snoozers 31, Gavels 27, Scrubbers 27, Hounds 27, Drillers 19, Commuters 12. Say the hashes order the three 27s as Hounds, Scrubbers, Gavels. Then: 1 Snoozers 31; 2 Hounds 27 (tied); 3 Scrubbers 27 (tied); 4 Gavels 27 (tied); 5 Drillers 19; 6 Commuters 12. For `fewest_home_runs` the lowest total is rank 1.

### 7. The weekly draw

```go
// draw.go
const (
	DrawSize    = 8
	DrawSerious = 4 // and DrawSize - DrawSerious goofy
)

// DrawCategories draws the week's categories: DrawSerious serious and the
// rest goofy, none of them in last (last week's IDs), none degenerate. The
// result is in draw order (serious, goofy, serious, goofy, ...).
func DrawCategories(p *CategoryPool, s *SeasonStats, last []string, seed uint64) ([]Category, error)
```

- [x] Algorithm:
  1. `r := rng.New(seed).Stream("offseason.categories")`.
  2. Split the pool (in ID order) into serious and goofy, dropping IDs in `last`.
  3. `r.Shuffle` the serious list, then the goofy list (in that order, always both, so a change in one list's length doesn't move the other's draws more than it must).
  4. Walk each shuffled list, skipping `Degenerate` categories, and take the first 4 of each.
  5. If a kind has fewer than 4 usable categories, fill from the other kind's remaining ones (in shuffled order). If fewer than `KnownForSize` (3, E18.4) are usable in total, return an error naming the season; fewer than 8 but at least 3 is fine (it can only happen in tiny test leagues).
  6. Interleave: serious 1, goofy 1, serious 2, goofy 2, ... (a filled-in list keeps its own kind order and the leftovers go at the end).
- [x] The first season has no last week: `last` is nil.

### 8. Validation (`LoadCategories`)

Every problem is reported together as `file:line id: message`:

- unknown keys (`dec.KnownFields`-style check with line numbers, as `unknownKeys` in `internal/abilities/def.go:248-273`);
- `id` matches `^[a-z][a-z0-9_]*$` and is unique across files;
- `name` and `award` are non-empty; awards are unique across the pool;
- `kind` is `serious` or `goofy`; `scope` is `team` or `player`; `order` is `most` or `fewest`;
- `stat` is a key of `TeamMetricKeys()` for team scope, `PlayerMetricKeys()` for player scope;
- `tags`: 1 to 3, each in `Tags`, no repeats;
- the pool has at least 8 categories of each kind, so a full draw of 4 + 4 is still possible after excluding last week's 4 + 4. Report "pool: N serious, want at least 8".

- [x] `Makefile`: `categories-check: go test ./internal/offseason -run TestRepoCategories -count=1`, and add it to `.PHONY`.
- [x] `cmd/server/main.go` loads `content/categories` at startup next to the abilities (`main.go:140-148`), so a broken file stops the server, and keeps the pool on `app` for E18.4.
- [x] `docs/offseason.md` (new): the category format, the metric tables, ranking and tiebreaks, the draw. E18.4, E19.1 and E19.6 add their sections.

## Out of scope

- Storing the draw and awards, known-for and candidates: E18.4.
- The new counters themselves (foul balls, pitches seen, warning-track flyouts, bunts, wild pitches, ability triggers, comeback wins): E18.1.
- Items and their tags' meaning: E19.1–E19.5, gear items E20.2.
- Showing categories and awards: E18.4 (API), E23.1 (page).
- Category frequency reporting over many seasons: E22.2.

## Technical notes

- **Packages / files:** `internal/offseason/{doc,tags,category,stats,metrics,rank,draw,purity_test}.go`, `content/categories/pool.yaml`, `queries/offseason_stats.sql`, `internal/store/offseason_stats.go`, `cmd/server/main.go`, `Makefile`, `.golangci.yml`, `docs/offseason.md`.
- **Determinism:** the only randomness is the `offseason.categories` stream and the `offseason.tiebreak` hashes. Iterate slices, never maps; `TeamMetricKeys()` and friends return sorted keys. `SeasonStats` slices are sorted by the store and checked by `Check()`.
- **No hidden data:** metrics read only stat lines and game results, never attributes, so awards and ranks are safe to publish.
- **Performance:** a handful of grouped queries over summary tables and `team_lines` (about 2,300 rows a season); no `game_events` scan. The Audit runs once a week.
- **Not a leaders endpoint:** don't add metric keys to `store.leaderStats` or any public stat list.
- **E18.1 coupling:** this story reads E18.1's column and view names as listed above. If E18.1 renamed one when it was built, map it in the store; the metric keys and content don't change.

## Acceptance criteria

- [x] `content/categories/pool.yaml` has exactly the 36 categories above (16 serious, 20 goofy) with those ids, names, awards, kinds, scopes, stats, orders and tags; `make categories-check` passes.
- [x] A table-driven test has one failing case per validation rule, and every message names the file, line and id.
- [x] `Check()` rejects unsorted slices, duplicate rows and a player whose team is missing (one case each).
- [x] `Rank` gives strict ranks 1..n, flags ties, orders `fewest` ascending, picks the best player per team for player scope, and gives the same result for the same seed and a different tie order for another seed (a fixture with a three-way tie).
- [x] `DrawCategories` returns 4 serious and 4 goofy, never a category from `last`, never a degenerate one, in interleaved order; the same inputs give the same draw, and a property test over 200 seeds checks those rules plus that every category is drawn at least once.
- [x] `store.OffseasonStats` on a seeded test season (`storetest.New`, a 4-team season played in fast mode) matches totals summed by hand from `batting_lines`, `pitching_lines`, `fielding_lines`, `team_lines` and `games` for at least `hr`, `errors`, `dp_turned`, `lob`, `longest_hr`, `walk_off_losses`, `win_streak` and `foul_balls`.
- [x] Exhibition and non-final games never count.
- [x] `internal/offseason` passes its purity test and the `offseason-purity` lint rule.
- [x] The server refuses to start with a broken categories file.

## Test plan

- `go test ./internal/offseason -count=1` (validation table, `Check`, `Rank`, `DrawCategories`, purity), `go test ./internal/store -run Offseason -count=1`.
- `make categories-check`.
- `make sqlc` then `make sqlc-check` (new queries).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (it stops early on the pre-existing SA4000 finding in `internal/engine/override_test.go:644`; report it, don't fix it here).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
