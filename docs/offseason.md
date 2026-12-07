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
| `pa`, `ab`, `r`, `h`, `d2b`, `d3b`, `hr`, `rbi`, `bb`, `so`, `hbp`, `sb`, `cs`, `sf`, `errors`, `chances` (putouts + assists, E19.3), `rbi_one_run` | counts |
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

## The Audit (E18.4)

Saturday 00:00 UTC, in one write transaction (`weekend.Auditor`, the weekly cycle's audit step; `Run` for tools, `RunTx` on a caller's transaction, `Step()` for the cycle):

1. **Only once, only closed.** A season that already has an `offseason_audits` row returns nil and changes nothing, so a retried step is harmless. A season the close (E18.2) hasn't closed is `weekend.ErrNotClosed`.
2. **Read:** the season's seed and number, its stats (`store.LoadOffseasonStats`), the league (`store.LoadOffseasonLeague` from the current roster season) with each team's final rank from `season_results`, and the previous season's drawn categories (none for a first season).
3. **Compute** (`offseason.RunAudit`, pure): draw the week's categories (`DrawCategories`, never last week's), rank every team in each (`Rank`), then for each team in final-rank order:
   - **Known for** (`PickKnownFor`): its three drawn categories with its best ranks; equal ranks ordered by `rng.Hash64(seed, "offseason.knownfor", team, category)`, lower first. Every team, even the last, is relatively good at something.
   - **Candidates** (`PickCandidates`), one per known-for slot, from the team's own stream `offseason.candidates:<team>` (one draw per slot): the eligible candidate-pool items with any of the category's tags, not already picked; if none, every eligible candidate-pool item not yet picked (a fallback). **While the item pool is small** (before E19.2) a slot with nothing left gets no candidate, so a team may have 1 or 2; a team with none at all fails the Audit (a content bug). Each candidate's targets are previewed with `offseason.ItemStream(seed, team, item)` (`offseason.item:<team>:<item>`), the stream Sunday's Reveal uses, and stored, never served.
   - **The Hopper:** a team the Hopper calls (`Auditor.HopperCalls`: `weekend.ThirdCrown`, three crowns, E22.1) keeps its known-for categories and gets no candidates.
4. **Write:** the Grievance verdicts (E21.2, `league.DecideGrievances`, see [Settlements](#settlements-e212)), the item registry (`offseason_items`), the Audit (`store.SaveAudit`: `offseason_audits` with the content versions, `offseason_categories` with each winner, its displayed value and every team's ranks, `offseason_known_for`, `offseason_candidates`), then unseal the season's stats (E17.1). A failure anywhere rolls all of it back, and the season stays sealed.

Same season, same seed: the same rows (`audited_at` aside). `GET /seasons/{id}/offseason` publishes the Audit ([api.md](api.md)).

## The Reveal (E19.6)

Sunday 12:00 UTC, in one write transaction (`weekend.Revealer`, the weekly cycle's reveal step; `Run` for tools, `RunTx` on a caller's transaction, `Step()` for the cycle, which records the step's due time as `revealed_at`):

1. **Only once, only audited.** A season with an `offseason_reveals` row returns nil and changes nothing. A season without an Audit is `weekend.ErrNotAudited`.
2. **Read:** the season's seed and number, its stats, the current league (`store.LoadOffseasonLeague`) with final ranks, the league's gear (`store.LoadOffseasonGear`, when `Revealer.Gear` is set, E20.2), the latest Hopper reset for Heirloom (`store.LoadHopperHistory`, E22.1), each `Revealer.Extensions` state, Saturday's candidates (`store.RevealCandidates`), and the extension steps (`Revealer.Steps`: `weekend.HopperSteps` builds the Hopper step when a team has three crowns, E22.1). When the steps leave `Settlement` nil, the Revealer builds it from the season's upheld Grievances (E21.2; none: no step).
3. **Compute** (`offseason.Reveal`, pure). Every team in **reveal order, last place first** (reveal order 1 = last place, n = champion), gets a block:
   - **Its item.** One uniform draw from its candidates, from `offseason.draw:<team>` (`IntN(len(candidates))`). The drawn item runs with `offseason.ItemStream(seed, team, item)`, the stream Saturday's preview used. **Fallback:** Saturday's eligibility can be stale (a lower team's change, a full cap), so if the drawn item isn't eligible or returns `ErrNoTarget`, the others are tried in slot order; if none applies, the block is one `none` row for the drawn item. The draw is never redone, so the published draw is always the uniform pick. An `Apply` that returns `ErrNoTarget` is rolled back in memory, so nothing half-applies.
   - **Its Settlement** (`Steps.Settlement`, E21.2; stream `offseason.settlement:<team>`), when its Grievance was upheld ([Settlements](#settlements-e212)). A step that is also an `offseason.Skipper` records a row for a Hoppered team instead (`settlement_skipped`).
   - **Its team ability** (`Steps.TeamAbility`, E21.3-E21.5; stream `offseason.team_ability:<team>`).
   - **The Hopper** (`Steps.Hopper`, E22.1): the teams it names skip their item and Settlement (their team ability still runs); after every block it resets them (stream `offseason.hopper`) at reveal order n + 1.

   Every change gets its block's `reveal_order`, the team (unless the step named one), and `seq` 1.. over the whole Reveal. Item changes have source `item`; a step's changes keep the source it set (default: the step's own). Then every kind and source is checked and the league validated. Any error other than `ErrNoTarget` aborts the Reveal.
4. **Write:** the item registry, the league (`store.SaveOffseasonLeague`: one attributes version per changed player, lineups in the roster season that next season copies), the gear, the Hopper, next season's team abilities (E21.3) and the Injunctions the Settlements granted (E21.2), each extension's state, then `store.SaveReveal`: `offseason_reveals` (publishes it), one `offseason_draws` row per team (`slot`, drawn `item_id`, `applied_item_id`, `hoppered`) and the ledger. A failure anywhere rolls all of it back; E16.4 retries the step from scratch and gets the same result.

Because lower teams go first, a lower team's ⚖ item (E19.5, E20.2) takes from a higher team **before** that team's own item applies. Season N's rosters, lineups and game setups are never touched, so old games replay exactly; season N+1 (E16.3) copies the changed league. Same database, seed and content: the same draws, ledger and attributes (`revealed_at` aside). `GET /seasons/{id}/offseason` publishes it ([api.md](api.md)) with deltas, never values. `simcli offseason` runs an Audit and a Reveal on a fixture league ([cmd/simcli/README.md](../cmd/simcli/README.md#simcli-offseason)).

## Settlements (E21.2)

A Grievance (E21.1, [league.md](league.md#grievances-e211)) is decided on Saturday and paid on Sunday.

**Verdicts** (the Audit, step 4): `league.DecideGrievances` sets every undecided Grievance of the season to `upheld` when the plaintiff won more of the pair's **final** season games than the defendant, else `dismissed` (a tied series too; failed and aborted games count for neither), with `decided_at`. One SQL update (`DecideGrievances` in `queries/grievances.sql`); decided rows are left alone, so a retried Audit changes nothing. Published in the Audit's `verdicts` and on `GET /seasons/{id}/grievances` ([api.md](api.md)).

**The Settlement** (the Reveal, `offseason.SettlementStep`, built by `weekend` from `ListUpheldGrievances`): an upheld plaintiff, in its own block after its item, gets **one** item from the settlement pool, at the defendant's expense. The step sets `Context.Defendant` (and `Context.Items`, the registry) while it applies, keeps the eligible settlement-pool items in ID order, draws one with `IntN` from `offseason.settlement:<plaintiff>`, and applies it like a Reveal item (`ErrNoTarget` rolls back); if it changes nothing, the others are tried in ID order. Every change has source `settlement`, the item's ID, and the Grievance's `stakes` and `defendant` in `targets.params`. A dismissed plaintiff and every defendant get nothing. A plaintiff the Hopper takes keeps its verdict but gets no Settlement: one `settlement_skipped` row with `params.reason = "hopper"`.

| id | Name | Eligible | What it does |
|---|---|---|---|
| `damages_awarded` | Damages Awarded | a plaintiff batter can rise | The plaintiff's worst batter by OPS takes the first attribute (defendant's best batter by OPS, values high to low, ties by key) where `min(source value, target's ceiling) > target value`, up to that value. |
| `injunction` | Injunction | a numbered season | Grants the team ability `injunction` for next season (below). Changes no player: one `team_ability` row. |
| `punitive_damages` | Punitive Damages ⚖ | an attribute can move | Up to `items.PunitiveMax` (4) points of one engine-read attribute move from the defendant's best player by Overall to the plaintiff's worst: `n = min(4, donor − max(min, donor generated − cap), receiver ceiling − receiver)`, one attribute drawn uniformly among those with `n ≥ 1`, sorted by key. Two rows (the donor's on the defendant's team). |
| `intellectual_property` | Intellectual Property | a pair below exists | Copies one of the defendant's own abilities (never gear's) to a plaintiff player who may hold it and doesn't; pairs sorted by ability ID then lineup slot, one drawn uniformly. The 3-ability cap forgets the oldest; the defendant keeps theirs. |
| `out_of_court_settlement` | Out-of-Court Settlement | an upgrade item is eligible | One eligible candidate-pool `upgrade` item, drawn uniformly from the sorted IDs, applied to the plaintiff as a normal item (`params.settlementUpgrade` names it). |
| `seized_property` | Seized Property ⚖ | a piece can move | One of the defendant's gear pieces moves to a plaintiff player, as the Heist does (E20.2's full-slot rule), gear event `seized`. |

**The Injunction's grant:** the Revealer turns the Settlement's `team_ability` rows into `team_ability_grants` for the next season number, source `settlement`, params `{against: <defendant>}` (the Grievance's stakes and defendant aren't copied), after E21.3's awards; the next-season step copies them into the config like every grant. See [abilities.md](abilities.md#the-injunction-e212).

**Published** in the Reveal's `settlement` per team, with seized gear in the team's `gear` ([api.md](api.md)). Never a faction or origin.

## Items (E19.1)

An **item** is one offseason change: registered with metadata and either **data** (YAML attribute raises, `content/items/*.yaml`) or **code** (Go in `internal/offseason/items`, for anything that moves players, picks attributes or reads stats). `offseason.Registry` holds both under one set of IDs; an ID used by both stops the server. The core is pure (`internal/offseason`, the `offseason-purity` rule): store reads and writes are in `internal/store/offseason.go`.

**Metadata** (`offseason.Meta`): `id` (stable forever, stored), `name` and `description` (public; the description is one sentence of the effect), `kind` (`upgrade`, `ability`, `role`, `team`, `cross_team`, `settlement`, `gear`), `pool` (`candidate`, the default, or `settlement`; a `settlement` item is always in the settlement pool, never a candidate), `tags` (1-3 of the category tags), `faction` and `origin` (internal only: one of `offseason.ItemFactions`, the abilities' factions plus the ten minor sponsors, and one in-world sentence; never stored, served or shown), `version` (bump on any change to what it does).

**The interface:** `Eligible(c, team)` (at least one possible target; no randomness), `ChooseTargets(c, team, r)` (draws only from `r` and never changes the league, so the Audit can preview Saturday's targets with the stream the Reveal uses), `Apply(c, team, targets)` (changes the league only through the Context helpers and returns the changes). `ErrNoTarget` means nothing can change.

### Data items

```yaml
- id: remedial_batting_clinic
  name: "Remedial Batting Clinic"
  description: "The team's worst batter by OPS: Contact +5, Eye +3."
  kind: upgrade
  tags: [contact, underdog]
  faction: Order of the Horsehide
  origin: "Free cage time at the old Horsehide parish field, chalk lines redrawn by hand."
  version: 1
  target:
    pick: stat          # random | stat | attr | role | everyone
    among: all          # all | position | pitcher | catcher (default all)
    stat: ops           # pick stat: a player metric key
    order: lowest       # pick stat/attr: lowest | highest
    count: 1            # 1-9, default 1 (not for everyone)
    fallback: random    # pick stat only: random when every candidate's stat is 0
  effects:
    - { attr: Contact, add: 5 }
    - { attr: Eye, add: 3 }
```

`pick` gives a preference order: `random` (the members shuffled with the item's stream), `stat` (`ByStat`), `attr` (`ByAttr`, with `attr:` instead of `stat:`), `role` (`among: pitcher` or `catcher`), `everyone` (`among: all` or `position`: every one with room), `rest` (every player an earlier change of the item didn't pick; never the first change).

**Several changes** (E19.2): instead of one `target` and `effects`, an item may list `changes:`, each `{target, effects}`, applied in order (Altitude Training: the pitcher's Velocity and Composure, then Stamina if the pitcher has a Stamina ability). The first change decides eligibility; a later one that finds nobody is skipped. An item's changes to one player make **one** ledger row and one attributes version, listing only what moved.

**`requires_scaled: Leadership | Stamina | Durability`** (E19.2) keeps only candidates holding an ability that scales with that attribute (`Context.ScalesWith`: E24.4's `amount_from`/`limit_from`, or a code ability's `ScalesWith`). Those three attributes may be raised only in a change with it, so an item never raises an attribute that does nothing for the player. Never in the first change. Clutch and Consistency are raised for anyone: they start to count with E24.1 and E24.3.

**The cap rule** (E19.2 rule 1.4): each attribute gets `min(amount, room)`. A ranked or random change walks its order twice: pass 1 takes the first targets that get **every amount in full**; if that's fewer than `count`, pass 2 fills up with the first that aren't **blocked** (every attribute at its cap), with clamped amounts. Blocked players are never picked; `everyone` and `rest` skip them. So the worst batter by OPS with Contact room 1 is passed over for the next one who gets the full +5, unless nobody does.

Every problem is reported as `file:line id: message`: unknown keys (top level, `target`, effects, `changes[n].…`); the id; name, description, origin; faction; version; `kind` is `upgrade` or `team` (anything else is code); pool; tags; one of target/effects or changes (1-4); `pick`, `among` for the pick, `stat` a player metric, `attr` an attribute, `order`, `count` 1-9 and none for `everyone`/`rest`, `fallback` only `random` with `pick: stat`, `rest` and `requires_scaled` not in the first change, `requires_scaled` only Leadership, Stamina or Durability; effects 1-4, each a known attribute, not `VsLHP`/`VsRHP` (a -15..15 scale), Leadership/Stamina/Durability only with `requires_scaled`, `add` 1-10, no attribute twice. A change's errors start with `change N:`. `make items-check` loads the repo's items and runs every item (data and code) through the harness below; a test checks each data item's description names every attribute and amount it raises.

### The perks (E19.1, E19.2)

| Item | Kind | Target | Change | Tags |
|---|---|---|---|---|
| Remedial Batting Clinic | upgrade | the lowest OPS | Contact +5, Eye +3 | contact, underdog |
| Limb Lease Program | upgrade | a random position player | Power +5, ArmStrength +3 | power |
| Sugar Water Sponsorship | upgrade | a random player | Speed +5, BaseRunning +2 | speed |
| Night-Shift Bulbs | upgrade | the two with the most strikeouts | Eye +4, AvoidK +3 | eye, contact |
| Laugh-Track Confidence | upgrade | the most runners left on base | Clutch +8 | clutch |
| Altitude Training | upgrade | the pitcher | Velocity +4, Composure +2; Stamina +5 with a Stamina ability | pitching |
| Monastery Retreat | upgrade | the pitcher | Control +5, Composure +3 | control |
| The Glove Blessing | upgrade | the most errors | Hands +6, Reaction +2 | defense |
| Hover-Hog Tune-Up | upgrade | the lowest Speed | Speed +6, Stealing +4 | speed, underdog |
| Sleep Study | upgrade | the most plate appearances | Consistency +10; Durability +5 to the Durability-ability holder with the most | stamina |
| Premium Coverage | upgrade | the most hit by pitches | Consistency +8, Clutch +4; Durability +5 to the most-hit Durability-ability holder | toughness |
| Batting Cage Arcade Pass | upgrade | two random players | Contact +3, Gap +3 | contact, power |
| Deep Core Sample | upgrade | the most warning-track flyouts, else random | Power +6 | power |
| Framing Seminar | upgrade | the catcher | Framing +5, Blocking +3 | pitching, defense |
| Moonshot Insurance *(E22.3)* | upgrade | the pitcher | Movement +3, Velocity +2 | power, pitching |
| Strike-Zone Firmware *(E22.3)* | upgrade | the pitcher | Control +3, Movement +2 | contact, eye, control |
| Ground Ball Bootcamp *(E22.3)* | upgrade | the two position players with the lowest Range | Range +4, Reaction +3 | contact, defense, underdog |
| Gene Polish (code) | upgrade | a random player | +3 to their three lowest attributes (no platoon; Composure only for the pitcher; Leadership/Stamina/Durability only with a scaling ability) | underdog, oddity |
| Patch Notes v2.0 (code) | upgrade | a random player | +2 to every attribute of one random group (Hitting, Running, Fielding or Pitching; the group is recorded) | team, oddity |
| Team-Building Retreat | team | everyone; the pitcher | Clutch +2; Composure +3 | team, composure |
| Matching Jackets | team | everyone | Consistency +6 | team |
| Commuter Rail Pass | team | everyone | BaseRunning +2 | speed, team |
| The Pep Talk Hologram | team | everyone; the Leadership-ability holder with the most Leadership | Clutch +2; Leadership +6 | team, clutch |

Until E24.1 and E24.3 land, the Clutch and Consistency raises do nothing on the field. The three E22.3 items carry offense tags on purpose: the category pool's tags are mostly offensive, so without them a team's candidates were mostly hitting raises and the league's scoring climbed season after season ([calibration.md](calibration.md#balancing-the-item-pool-e223-2026-12-07)).

### Ability perks (E19.3)

Six code items (`internal/offseason/items`, sharing `abilityItem`) each teach **one** player **one** ability. The rules for all six:

- **Who may receive what** (`Context.Receivable`): an ability drawable for the player's **draw group** (`pitcher` for the lineup's pitcher, else `position`: `abilities.Registry.Drawable`, which never lists a negative ability) that they don't already hold. So a pitcher never gets Speed Demon or a fielder ability, and a position player never gets Two-Way Threat or a pitcher ability.
- **Fallthrough:** the item walks its order of players and takes the first who can receive anything from it; eligible when anyone can. Applying it when the player can no longer receive the ability (an earlier change in the Reveal) is `ErrNoTarget`, so the Reveal falls back.
- **Randomness**, from the item's stream only: the order's shuffle (Capsule Gift, Heirloom), then one uniform pick from the sorted abilities the player can receive. Stat orders use the seeded tiebreak.
- **The cap:** `Context.GiveAbilityRef` with `source` = the item ID and `acquired_season` = the audited season's number; a 4th ability forgets the oldest (lowest acquired season, then slot), recorded as `targets.params.forgot` and served as a `forget` change ("learns Moonshot, forgets Night Owl"). The ledger row is kind `ability` with the learned ability in `targets.ability` and the before/after IDs in slot order.

| Item | Order | The ability | Tags |
|---|---|---|---|
| Capsule Gift | all nine, shuffled | anything they can receive | oddity |
| Signature Move | all nine by OPS, highest first | their best skill's (below) | power, contact, speed |
| Pitcher's Secret | the pitcher only | a pitcher-owned ability | pitching, control |
| Glove Relic | the eight position players by errors (fewest), then chances (putouts + assists, most), then seeded | a fielder-owned ability that fits their position (below) | defense |
| Heirloom | all nine, shuffled | one held by a player of the latest Hopper reset, with that holder's params | oddity |
| Clutch Inheritance | all nine by RBI in one-run games, most first | Clutch Gene, else the clutch set: `bases_loaded_calm`, `code_of_honor`, `night_owl`, `pack_mentality`, `seventh_heaven` | clutch |

**Signature Move** ranks the player's skills by current value (ties in this order) and takes the first whose abilities include one they can receive: Contact (`home_cooking`, `sugar_rush`), Power (`hydraulic_swing`, `moonshot`, `showboat`), Eye (`third_eye`), AvoidK (`sewer_rat`), Gap (`pack_mentality`), Speed (`speed_demon`), Clutch (`clutch_gene`, `code_of_honor`, `night_owl`). `items.SignatureSkills`.

**Glove Relic** fits: `human_vacuum` 1B, 2B, 3B, SS; `cannon_arm` LF, CF, RF (`items.GloveFits`); `field_general` and `short_memory` every position, the catcher included (`items.GloveEveryPosition`, E24.5). A new fielder ability must be added to `GloveFits` or `GloveEveryPosition`, or `TestAbilityItemTables` fails.

**Heirloom** reads `Context.Hopper` (`offseason.HopperHistory`: `LastReset() ([]HopperPlayer, bool)`, each player with the abilities they hold). E22.1 sets it in the Audit and the Reveal from the ledger's latest `hopper_out` rows (`store.LoadHopperHistory`); before the first reset it's nil, so Heirloom is never offered. When several reset players hold an ability, the lowest player ID is its holder: their params are copied and `after.extra.fromPlayerId` names them; they keep it.

### Role, lineup and pitch perks (E19.4)

Six code items (kind `role`) change who does what. Their changes go to the current roster season (`league.CurrentRosterSeason`), which the next season copies; a closed season's `lineups` row is never touched, and played games keep their `setup_snapshot`. Positions, bats and repertoires aren't versioned: the ledger holds before and after, and a player whose positions or pitches change gets a new attributes version when their visible ratings move. A player who changes position keeps their proficiency. No randomness except where noted; the `pitcher` is the lineup's P.

| Item | Who | What |
|---|---|---|
| Mound Audition | the position player with the best pitching rating (their own repertoire, else `gen.Repertoire` from `item:mound_audition:repertoire:<player>` on the season seed, so the Audit and the Reveal agree); ties by Control, then the earlier batting slot | only when they rate **strictly** higher than the pitcher: they move to P with that repertoire (`Context.SetRole`), the pitcher takes their position and keeps their own pitches; the two lineup slots swap positions, batting slots stay |
| Batting Order Rewrite | the nine | slots 1-2 the two best OBP; of the rest the best SLG bats 4th, the second 3rd, the third 5th; the last four 6th-9th by OPS. Ties: OPS, then PA, then the current slot. Only when the order changes |
| Position Swap | pairs among 1B, 2B, 3B, SS, LF, CF, RF (never P or C) | the pair where neither's visible fielding drops and the total gain is at least 1, the largest total, then the larger smaller gain, then the earliest slots; they swap positions |
| Switch-Hitting Course | L and R batters | the lowest same-side split (`VsRHP` for R, `VsLHP` for L), then the lower Contact, then the earlier slot, bats S |
| New Pitch Patent | the pitcher, under 5 pitches | from the item's stream: a secondary kind they lack (`gen.SecondaryKinds` order; never a second fastball), grade 45-60, speed `gen.VeloOff`. `Context.AddPitch` gives it the mean usage and renormalises: [0.5, 0.3, 0.2] becomes [0.375, 0.225, 0.15, 0.25] |
| Pitch Polish | the pitcher | by grade (then usage, then slot), the first pitch with room for +6, else the first with any room gets what's left. Room = min(100 − grade, 15 − already polished); `Context.Polished` is loaded from the ledger (`store.PitchPolished`) by the Audit and the Reveal |

Ledger kinds: `positions` (with the repertoire when a player takes the mound), `lineup`, `bats`, `pitch`. Each item re-checks its choice when applied and returns `ErrNoTarget` (the Reveal falls back) if an earlier change in the Reveal moved it.

### Cross-team perks (E19.5)

Two code items (kind `cross_team`, tag `underdog`) take from a team that **finished above** the receiver (`Context.Above`: a better final rank league-wide, from E18.2's `season_results`). Never eligible for the champion.

- **The source** on a team above is its best batter by OPS in the audited season (seeded ties). Attributes are read when the item applies, so an earlier change in the Reveal counts.
- **A group's gain:** over the group's attributes in registry order, `max(0, min(source − receiver, the receiver's room))`. A group **helps** when its gain is at least 1. Groups: Hitting, Running, Fielding, Pitching (never General).
- **The search**, from the item's stream in this order: shuffle the receiving team's nine; shuffle the teams above; the first (receiver, team) with a helping group wins; the group is drawn uniformly among the helping ones. Eligible when any pair has one.
- **Talent Subpoena** copies: the receiver gains each attribute's gain; the source keeps theirs. One ledger row.
- **Hostile Takeover (of Stats) ⚖** swaps only where the source is better: the receiver gains, the source loses exactly as much, attribute by attribute (a partial swap when the receiver's cap is in the way). Two ledger rows in the receiver's block: the receiver's, and the source's on **the source's team**. `store.OffseasonReveal` groups ledger rows by block (reveal order), so the loss shows in the receiver's item, as the source player's negative deltas with `from` naming the receiver.
- Both rows carry `other_team_id`, `targets.team`, `targets.others` and `targets.group`, and `after.extra` names the group and the other player and team.

### Gear perks (E20.2)

Eight code items (kind `gear`, tag `gear`) make, upgrade, craft and move gear: Equipment Grant, Sponsor Prototype, The Workshop, Custom Fitting, Lost & Found Claim, The Heist, Repossession and Hand-Me-Down. Their rules, the full-slot rule and how gear is loaded and saved are in [gear.md](gear.md#gear-items-e202). Each gear event is one ledger row of kind `gear` and one `gear_events` row. Gear is loaded by both the Audit and the Reveal (`Auditor.Gear`, `Revealer.Gear`), so a gear item is offered only when the Reveal could apply it; without a catalog no gear item is ever eligible.

### Code items

One file per item in `internal/offseason/items`, registering from `init` with `offseason.Register(...)`; embed `offseason.Base{M: Meta{...}}`. An invalid Meta or a duplicate ID panics. `items.Shipped` lists them (a test checks the registry has exactly those). Commands that run the offseason import the package for that side effect.

### Targets and changes

**Selection helpers** (`Context`) return players in preference order, ties seeded by `rng.Hash64(seed, "offseason.tiebreak", key, playerID)` (lower first): `Members(team, among)` (batting order), `ByStat(team, among, stat, order)` (a player metric over the audited season), `ByAttr(team, among, attr, order)`, `StatAllZero`, `Shuffled(r, ids)`, `Headroom`, `Ceiling`, `WithHeadroom`, and `Above(team)` (the teams that finished above it, best first). "Worst batter by OPS" is `ByStat(team, AmongAll, "ops", OrderLowest)`; "the slowest player" `ByAttr(team, AmongAll, domain.Speed, OrderLowest)`.

**Mutation helpers** check a cap, change the league, mark the player or team dirty and return one `Change` with `Before` and `After`: `Raise` (clamped to headroom; `ok` false when every attribute is capped), `SetAttrs` (copies and swaps; never lowers the receiving team, `ErrNotABoon`), `GiveAbility` (never a negative one; at the cap forgets the oldest: lowest acquired season, then slot), `AddPitch`, `SetPitchGrade` (never lowers), `SetBats`, `SetPositions`, `SetLineup` (the same nine).

**Caps** (M5 plan §11.2, `offseason.DefaultCaps`): an attribute rises at most 15 above its **generated** value (`player_attributes` version 1) and never above its max (a value a swap brought above that stays, with no headroom); at most 3 abilities; at most 5 pitches.

**The league model** (`offseason.League`) is the current league in memory: teams sorted by ID with `FinalRank` (from the close, E18.2), and players with their generated attributes and each ability's `acquired_season` and `source`. `store.LoadOffseasonLeague` reads it from the league's current roster season (`league.CurrentRosterSeason`); `store.SaveOffseasonLeague` writes only what's dirty: one new attributes version per changed player (with visible ratings), pitches, abilities with their meta, and dirty teams' lineups in the roster season, which the next season copies. A season's own rosters and lineups are never touched, so old games stay as they were.

### The ledger

`offseason_changes` has one row per applied change: the season, `seq` (1.. over the whole Reveal), `reveal_order`, the receiving team, `source` (`item`, `settlement`, `team_ability`, `hopper`), the item, `kind` (`attributes`, `ability`, `pitch`, `bats`, `positions`, `lineup`, `none`, `gear` (E20.2), `team_ability` and `settlement_skipped` (E21.2); later stories add kinds in Go, so there's no DB constraint), the player and the other team, and `targets`, `before`, `after` as JSON. `before`/`after` hold real attribute values (hidden): public views show only deltas ("Contact +3") and visible ratings. `offseason_items` keeps each item's name, description, kind, implementation and version (`store.UpsertOffseasonItems`), so old rows keep a name; never the faction or origin. `player_abilities` gained `acquired_season` and `source` (`0`, `generated` for seeded ones).

### The harness

`internal/offseason/offseasontest` (pure, no `content/`): `League(seed, n)`, `Stats(l, seed)`, `Context(t, seed, n)` / `NewContext(seed, n)`, `Stream(c, team, item)` (the Reveal's stream for an item), and `Apply(t, c, item, team)`, which runs an item as the Reveal will and checks every invariant: an eligible item finds a target; `ChooseTargets` leaves the league byte-for-byte unchanged; nothing on the receiving team goes down; raised attributes stay within the cap; at most 3 abilities and 5 pitches; the league stays valid; every change has a known kind and differs before and after. `TestEveryItem` runs every registered item on every team of a 6-team league over 50 seeds, so item stories get this for free. `simcli items` prints what each item does to a fixture league's last-place team.
