# The offseason

The weekend between persistent-league seasons ([persistent-league-plan.md](../persistent-league-plan.md) §6): Saturday's Audit ranks every team in eight stat categories, and Sunday's Reveal hands out items. `internal/offseason` holds the pure parts: it reads nothing and writes nothing, and callers pass in what the store read. Its purity is enforced by `internal/offseason/purity_test.go` and the `offseason-purity` lint rule (`io/fs` is allowed, so loaders take an `fs.FS`).

This page covers the category pool, the ranking and the weekly draw (E18.3). The Audit's awards and candidates (E18.4), the item registry (E19.1) and the Reveal (E19.6) add their sections as they land.

## Categories

`content/categories/*.yaml` is a list of categories, loaded and validated by `offseason.LoadCategories` when the server starts: a broken file stops it. `make categories-check` checks the repo's pool against the spec (E18.3's table).

```yaml
- id: most_home_runs            # ^[a-z][a-z0-9_]*$, unique, stored with every Audit: never rename one
  name: "Most home runs"        # public
  award: "The Moonshot Medal"   # public, unique; references the lore, never explains it (lore.md §0.3)
  kind: serious                 # serious (good play) or goofy (odd, bad or unlucky play)
  scope: team                   # team: the team's totals; player: the team's best player
  stat: hr                      # a metric key for the scope (below)
  order: most                   # most: the highest value ranks 1; fewest: the lowest does
  tags: [power]                 # 1 to 3 of the tags below, no repeats; items are picked by tag (E18.4)
```

**Tags:** `power`, `contact`, `eye`, `speed`, `defense`, `pitching`, `control`, `clutch`, `composure`, `stamina`, `toughness`, `team`, `underdog`, `oddity`, `gear`.

Every problem is reported together, as `file:line id: message`: unknown keys, a bad or repeated id, an empty name or award, a repeated award, an unknown kind, scope, order, metric or tag, a wrong number of tags or a repeated one. The pool needs at least 8 categories of each kind, so a full draw of 4 + 4 is possible after excluding last week's ("pool: N serious, want at least 8").

`CategoryPool.Version()` is the SHA-256 of the canonical JSON of every category in ID order: it changes when any category does.

The pool has 36 categories: 16 serious and 20 goofy. Six carry `gear` (most stolen bases, longest home run, most errors, most caught stealing, most foul balls, most ability triggers).

## Season stats

`store.OffseasonStats(season)` (or `store.LoadOffseasonStats(ctx, q, season)` inside a transaction) reads an `offseason.SeasonStats`: one row per team and one per (player, team), sorted by ID, for the season's **final season games only** (exhibitions and unfinished games never count). It reads the summary tables, never `game_events`:

- **Players:** `season_batting` (all nine bat, so pitchers too) with the player's `season_pitching` row merged in; errors summed from `fielding_lines`; `RBIOneRun`, the RBI in games decided by exactly one run, from `batting_lines`.
- **Teams:** every team with a `standings` row: W, L, RS, RA and the longest streaks from `standings`, the team-line sums from `v_season_team` (errors, double plays turned, one-run wins and games, comeback wins, walk-off losses, extra-inning games, the worst loss margin), and the batting and pitching sums of its players' rows.

A season whose games predate the E18.1 counters (fewer `team_lines` than games) is an error naming `recompute-stats --all`: ranking on zeros would hand out the wrong awards. `SeasonStats.Check()` rejects unsorted rows, duplicates and a player whose team isn't listed.

## Metrics

A category's `stat` names a metric: a pure function of `TeamStats` or `PlayerStats` (`internal/offseason/metrics.go`). The keys are an offseason table, not the public leaders' stats. Adding a category that reuses a metric is a content change; a new metric is a code change. Formats: `count` ("41"), `average` (".287") and `feet` ("463 ft").

**Team metrics**

| Key | Value |
|---|---|
| `hr`, `d2b`, `d3b`, `sb`, `cs`, `bb`, `so`, `sf` | the team's batting sum |
| `avg` | H / AB (0 with no at-bats), average |
| `rs`, `ra` | runs scored and allowed |
| `pitch_so`, `pitch_bb`, `pitch_hr` | strikeouts, walks and home runs allowed |
| `wild_hbp` | wild pitches + hit batters |
| `errors`, `dp_turned` | errors committed, double plays turned (plays, not fielder credits) |
| `one_run_wins`, `one_run_games` | games won by, and decided by, exactly one run |
| `comeback_wins` | wins after trailing by 3 or more |
| `walk_off_losses`, `extra_inning_games` | walk-off losses, games longer than the season's innings |
| `blowout_margin` | the biggest losing margin |
| `win_streak`, `loss_streak` | the season's longest winning and losing streaks |
| `foul_balls`, `bunts`, `ability_triggers` | the team's batting sums |

**Player metrics** (also the keys item content's "by stats" targets use, E19.1)

| Key | Value |
|---|---|
| `pa`, `ab`, `r`, `h`, `d2b`, `d3b`, `hr`, `rbi`, `bb`, `so`, `hbp`, `sb`, `cs`, `sf`, `errors`, `rbi_one_run` | counts |
| `avg`, `obp`, `slg`, `ops` | averages, 0 with no denominator |
| `longest_hr` | the season's longest home run, feet (0 without one) |
| `pitch_so`, `pitch_bb`, `pitch_hr`, `pitch_hbp`, `wp`, `outs`, `pitches` | pitching counts, 0 for non-pitchers |
| `lob`, `sh`, `foul_balls`, `pitches_seen`, `warning_track_flyouts`, `bunts`, `ability_triggers` | counts |

## Ranking

`offseason.Rank(category, stats, seed)` ranks every team, best first:

- **Team scope:** the team's metric value. **Player scope:** the value of the team's best player (highest for `most`, lowest for `fewest`), who is named in `PlayerID`. Equal players are ordered by `rng.Hash64(seed, "offseason.tiebreak", categoryID, playerID)`, lower first.
- **Order:** by value (descending for `most`, ascending for `fewest`), then by `rng.Hash64(seed, "offseason.tiebreak", categoryID, teamID)`, lower first.
- **Ranks are 1..n with no shares**, so a category always has exactly one winner. Every row whose value equals a neighbour's is flagged `tied`: its place was set by the tiebreak.

Example (`most_triples`, six teams): 31, 27, 27, 27, 19, 12 rank 1 to 6; the three 27s are `tied` and the seed decides which of them is 2nd, 3rd and 4th.

`offseason.Degenerate(category, stats)` reports a category where every team has the same value (no ability triggers in a league without abilities, say): it can't be anyone's strength.

## The weekly draw

`offseason.DrawCategories(pool, stats, last, seed)` draws the week's 8 categories:

1. The stream `offseason.categories` of the season seed.
2. The pool in ID order, split into serious and goofy, without last week's IDs (`last`; nil in a league's first season).
3. Shuffle the serious list, then the goofy list (always both, in that order).
4. Take the first 4 of each that aren't degenerate.
5. A kind that runs short is filled from the other kind's leftovers in shuffled order (tiny test leagues only). Fewer than 3 usable categories (E18.4's known-for size) is an error naming the season.
6. Interleave: serious, goofy, serious, goofy, ...; leftovers that filled in go at the end.

Same pool, stats, last week and seed: the same draw. Over 200 seeds every category is drawn, and no week repeats one from the week before.
