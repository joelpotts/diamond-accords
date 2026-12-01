# Stats

Box scores and stat lines are computed from a game's event log by `stats.FromEvents` (`internal/stats`, E6.3). The log is the source of truth (D3): any stat can be recomputed at any time (`cmd/recompute-stats`). The function is pure (no I/O, no clock), so the same log always gives the same box score.

Each team has the same nine players all game, batting in a fixed order, and one pitcher who pitches every inning (README assumption 4). So a box score has 9 batting lines, 9 fielding lines and exactly **one** pitching line per team.

## Scoring rules

These are the rules the code applies (`internal/stats/rules.go`). Keep the two in step.

### Batting

| Stat | Rule |
|---|---|
| PA | Every `plate_appearance_start` that ends with an outcome. One cut short by the third out between pitches (caught stealing, a pickoff) or a walk-off on a wild pitch or steal (E2b.5) isn't a plate appearance: that batter leads off next time. |
| AB | PA − BB − HBP − SF − SH. A hit, an out (including a fielder's choice), a strikeout and reaching on an error are at-bats. |
| H, 2B, 3B, HR | From `hit` (by kind) and `home_run`. |
| R | The `run_scored` runner. |
| RBI | The `run_scored` batter. The engine leaves it out when the run scores on an error or a ground-into-double-play, so neither earns an RBI. A sacrifice fly does. |
| BB, SO, HBP | From `walk`, `strikeout`, `hit_by_pitch`. |
| SF | `sacrifice` of kind `fly`. |
| SH, SB, CS | Always 0 for now: the engine doesn't emit bunts or steals yet (E2b.5, E2b.6). |
| LOB (batter) | When a batter makes an out (strikeout or `out`), the runners still on base when his plate appearance ends. |

### Pitching

Every run a team allows is charged to its one pitcher.

| Stat | Rule |
|---|---|
| Outs | Every out his defense records: strikeouts, each `out`'s `outsOnPlay`, and the outs of a sacrifice play. They are counted from the plays, not the state, because the engine ends a walk-off play the moment the winning run scores: on a walk-off ground out the state never shows the batter's out, but the scorer still counts it. |
| BF | Plate appearances against him. |
| H, HR, BB, SO, HBP | As for batting, against him. |
| R, ER | Each `run_scored` while his team is fielding; ER counts those with `earned: true`. The engine decides whether a run is earned (a runner who reached on an error scores unearned). |
| Pitches, Strikes | Every `pitch`; strikes are every result except a ball and a hit by pitch (called, swinging, foul, in play). Display only. |
| Decision | `W` for the winning team's pitcher, `L` for the losing team's. No saves or holds. |

### Fielding

| Stat | Rule |
|---|---|
| SB, CS | From `stolen_base` and `caught_stealing` (E2b.5). |
| PO, A | From each `out`'s fielder chain (e.g. 6-4-3: shortstop, second baseman, first baseman): every fielder who threw gets one assist, and the last `outsOnPlay` fielders get one putout each. Outs beyond the chain's length (a runner doubled off a line drive caught by one fielder) go to the last fielder. A strikeout's putout goes to the catcher. A sacrifice fly's putouts go to the fielder the ball was hit to (`ball_in_play.fielderId`). A runner thrown out on a hit (E2b.4) has no `out` event: his `throw` gives the thrower an assist and the receiver (`receiverId`) a putout, and the pitcher an out. A runner caught stealing gives the catcher an assist and the tagger a putout; a pickoff, the pitcher an assist and the receiver a putout; both give the pitcher an out (E2b.5). |
| DP | Every fielder in the chain of an out with `outsOnPlay` ≥ 2. |
| E | Each `error` event, charged to its fielder. |

### Team totals and line score

- **R, H** are the sums of the batting lines. **E** counts the errors the team committed in the field.
- **LOB** is the sum of `inning_end.leftOnBase` for the team's half-innings. A walk-off half has no `inning_end`, so it adds nothing.
- **Line score:** runs per half-inning played. A home half that wasn't played (home ahead after the top of the last inning) has no entry. `stats.LineScore(events)` computes just this, cheaply, for games in progress.

## Checks

- **Hand-scored games** (`internal/stats/fixtures_test.go`) compare complete box scores worked out by hand. One covers errors, an unearned run on a sacrifice fly, a 6-4-3 double play and a walk-off single; the other covers a walk-off ground out.
- **Invariants over 1,000 simulated games:**
  - runs agree everywhere (batting, line score, final score, the opposing pitcher)
  - hits agree likewise
  - PA = AB + BB + HBP + SF + SH
  - ER ≤ R
  - pitcher outs = putouts = the outs actually played
  - one W and one L
- **Malformed logs** (no `game_start`, no lineups, a seq gap) return `stats.ErrMalformed`, never a panic.

## Season totals (E12.1)

Per-game lines add up to season totals in two summary tables, `season_batting` and `season_pitching` (one row per season, player and team: counting stats only). SQLite has no materialized views, so the end-of-game transaction (`store.FinishGame`) adds each season game's lines to them along with the lines and standings: either all of it commits or none, so the totals never drift from the lines. Exhibitions (no season) and games that aren't final never count.

- **Rates** are computed when read, by the views `v_season_batting` (AVG, OBP, SLG, OPS) and `v_season_pitching` (IP as `"54.1"`, ERA = 27·ER/outs, WHIP = 3·(BB+H)/outs, K/9 = 27·SO/outs). Divisions are `NULLIF`-guarded and done in REAL: a player with no at-bats or outs has NULL rates.
- **Rebuilding.** `store.RecomputeSeasonTotals(season)` deletes a season's rows and rebuilds them from its final games' lines; the result equals the incrementally maintained rows (tested over 50 games). `cmd/recompute-stats` runs it after rewriting lines, with the standings. The migration that added the tables filled them for existing seasons.
- **Leaders** (`store.Leaders`, `GET /seasons/{id}/leaders`) read the views. Rate stats rank only qualified players: plate appearances at least `qualifyPAPerGame` (3.1) per game the player's team has played (`standings.w + l`), or outs at least `qualifyOutsPerGame` (3) per team game, both from the season config. An unknown stat is `store.ErrUnknownStat`.
- **Season lines** (`PlayerSeasonLines`, `TeamSeasonLines`) total the summary rows. A game log (`PlayerGameLog`) still reads the per-game lines.
- **Standings** come from `standings`, kept by the same transaction. A division is ordered by win percentage, then head-to-head among the tied teams, then team id ([below](#standings-order-e172)); games behind = ((leader W − W) + (L − leader L)) / 2.

On a generated full season (20 teams × 114 games, M1): leaders take 0.1-0.4 ms, standings 0.1 ms, a full rebuild of the totals 40 ms (95 ms for 30 × 162). `go test ./internal/store -run XXX -bench SeasonReads -benchtime 20x`.

## Standings order (E17.2)

`internal/league/standings.Order` (pure; the standings page and the season's close, E18.2, both use it) orders teams by:

1. **Win percentage**, compared exactly (`a.W × b.G > b.W × a.G`, never floats). A team with no games is .000.
2. **Head-to-head among the tied teams**: each tied team's wins and losses against the *other tied teams only* (`store.HeadToHead`, from final season games). A team that hasn't played the others counts as .500, neither rewarded nor penalised. A team alone on its head-to-head percentage takes that place; two or more still level go round again on their own games only.
3. **The tie function** when head-to-head separates nobody: the team id on the standings page, a seeded coin flip at the season's close (E18.2).

The run differential is never a tiebreaker, sealed or not: it is sealed until the Audit (E17.1).

**Worked example** (one division):

| Team | W-L | vs A | vs B | vs C | vs D |
|---|---|---|---|---|---|
| A | 60-54 | — | 7-5 | 6-6 | 6-7 |
| B | 60-54 | 5-7 | — | 8-4 | 7-6 |
| C | 60-54 | 6-6 | 4-8 | — | 6-6 |
| D | 58-56 | 7-6 | 6-7 | 6-6 | — |

A, B and C share .526; D (.509) is 4th by record. Among {A, B, C}: A is 13-11, B 13-11, C 10-14, so C is 3rd by head-to-head. A and B go round again on their own games: A is 7-5 against B, so A is 1st and B 2nd. Had A and B split their games 6-6 (and stayed 13-11 against the three), the id would put the lower one first.
