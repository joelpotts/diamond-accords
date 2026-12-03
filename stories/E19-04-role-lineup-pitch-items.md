# E19.4 — Role, lineup and pitch items

| Field | Value |
|---|---|
| **Epic** | E19 — Offseason Items |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E19.1 |
| **Blocks** | E22.2 |
| **Plan refs** | M5 plan §8 (intro), §8.3, §11.2, §3.2 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-12-03 (implemented):** differences from the text below.
> - **Package and kind:** six code items in `internal/offseason/items` (one file each, helpers in `roles.go`), kind `role`. Docs are in `docs/offseason.md` "Role, lineup and pitch perks (E19.4)" (there's no `docs/items.md`) and `docs/generation.md` "Positions between seasons".
> - **The current lineup already existed:** E19.1's `SaveOffseasonLeague` writes dirty teams' lineups to `league.CurrentRosterSeason`, which E16.3 copies; no `SetCurrentLineup` was needed.
> - **New core helpers:** `Context.SetRole(player, positions, pitches)` changes positions and (optionally) the repertoire in one valid step (a position player can't be at P without pitches). `Context.AddPitch` now gives the new pitch the mean usage and renormalises (it ignored usage before; only a test called it).
> - **Ledger kinds are E19.1's:** `positions` (not `position`), `lineup`, `bats`, `pitch`. "Summaries" are the public change entries E19.6's `dto.OffseasonChanges` builds; this story made them richer: a `position` entry's `detail` is "from SS" (plus the new repertoire for a new pitcher), a `pitch` entry carries `delta` when an existing pitch's grade rose, and a `lineup` entry lists the new order by last name when the order changed.
> - **Pitch Polish's history:** `Context.Polished` (pitcher → kind → grade already added), loaded from the ledger by `store.PitchPolished` in both the Audit and the Reveal (items are pure and can't read the ledger themselves).
> - **Attributes versions:** a player whose positions or pitches change is saved with recomputed visible ratings, and gets a new `player_attributes` version when those ratings moved (E19.1's writer); an unchanged rating writes none.
> - **Targets:** Mound Audition, Batting Order Rewrite, Position Swap, Switch-Hitting Course and Pitch Polish are deterministic and re-derive their choice on Apply (returning `ErrNoTarget` if an earlier change in the Reveal moved it). New Pitch Patent carries its kind, grade and speed in `targets` (`pitch`, `params.grade`, `params.veloOff`).
> - **Tests:** the worked examples use fixture players with set attributes; the Mound Audition example gives the shortstop their own repertoire (an audition uses it) so the 61/61 tie is exact. Position Swap's "not offered" case uses identical fielders. A store-level test applies each item to a stored league and checks every team loads and validates from the roster season while a closed season's lineups stay byte-identical. `cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` is byte-identical to `main`.

## User story

As a fan, I want offseason items that change who does what (a shortstop auditions for the mound, the batting order gets rewritten, a hitter learns to switch-hit, the pitcher learns a new pitch) so that my team's shape changes between seasons, not only its numbers.

## Context

This story ships the six items of the M5 plan §8.3 as code items on the E19.1 item registry: **Mound Audition, Batting Order Rewrite, Position Swap, Switch-Hitting Course, New Pitch Patent and Pitch Polish**. They change positions, the batting order, a batter's side or the pitcher's repertoire. The changes apply to the **next** season's lineup snapshot: the offseason runs after the season has closed, and every played game replays from its own `setup_snapshot`.

### Product decisions (already made)

- **Nine players, a fixed lineup within a season, the pitcher bats, no manager AI, no subs** (README working assumption 4). Between seasons, these items may change positions and the order. Nothing changes during a season.
- **Boons only** for the receiving team (M5 plan §8, §8.8): nobody loses an attribute, an ability or a pitch.
- **Caps** (M5 plan §11.2): at most **5 pitches** in a repertoire.
- "By stats" uses the audited season; random uses the item's stream; **ties are seeded** (M5 plan §8).
- The Mound Audition is **only offered if the new pitcher would rate higher than the current one**, and the new pitcher gets a **generated repertoire** (M5 plan §8.3).
- New Pitch Patent: a pitch they don't have, **grade 45–60**. Pitch Polish: the best pitch **+6 grade** (M5 plan §8.3).
- Faction and origin are internal only (lore.md §0.3).

### How it works today

- **Positions:** each player has exactly one position, with a random proficiency (`internal/domain/gen/player.go:174-182`; the comment at line 175 says "Lineups are fixed, so nobody ever changes position"). `PositionRating{Position, Proficiency}` (`internal/domain/player.go:26-30`). The engine never reads proficiency (only `internal/engine/enginetest/teams.go:29` sets it); it only scales the **visible** fielding rating.
- **Visible ratings** (`internal/domain/ratings/derive.go:27-71`, weights in `config/ratings.yaml`):
  - fielding at a position = the position's formula (`config/ratings.yaml:22-33`; `1B` … `RF` override `default`) × `(0.5 + 0.5 × proficiency/100)`; `Visible.Fielding` is the value at `Positions[0]`;
  - `pitching` = `0.25·Velocity + 0.30·Movement + 0.30·Control + 0.15·$bestPitchGrade` (line 19), derived only for players with a repertoire (`derive.go:48-50`);
  - `overall` blends the visible ratings by primary position (lines 37-46).
  `Visible` is stored with each `player_attributes` version (`migrations/00002_reference_data.sql:44-51`).
- **Repertoires** are generated by the unexported `repertoire(r, mode)` (`internal/domain/gen/repertoire.go:41-73`): 2–5 pitches, one fastball (`FourSeam` or `Sinker`, `VeloOff` 0) plus distinct secondaries from `secondaryKinds` (lines 17-20: Cutter, Slider, Curve, Changeup, Splitter, Knuckle). Grades ~ N(50, 12) clamped 1..100; `VeloOff` = `baseVeloOff[kind]` (lines 24-31) ± 1.5 rounded to 0.1; usages are random and sum to 1. Pitch grades are public (`PitchDTO`, `internal/api/dto/league.go:104-108`).
- **Stored player data that isn't versioned:** `players.bats` and `players.positions` (`migrations/00002_reference_data.sql:29-39`, written by `UpsertPlayer`, `queries/reference.sql:25-31`) and `player_pitches` (lines 53-63; `DeletePlayerPitches`/`InsertPlayerPitch`, `queries/reference.sql:36-41`). Only attributes are versioned.
- **Lineups** are one row per team and season: `lineups (team_id, season_id, slots)` with 9 `{playerId, position}` (`migrations/00002_reference_data.sql:107-112`; `UpsertLineup`, `queries/reference.sql:55-57`). A new season copies each team's lineup and roster from `CreateOptions.RosterFrom`, by default `league.DefaultRosterSeason = "exhibition"` (`internal/league/season.go:31-33, 88-99`). `Store.LoadTeam` reads the season's row (`internal/store/reference.go:221-275`). `Team.Validate` requires each of the nine positions exactly once (`internal/domain/validation.go:83-101`); `Player.Validate` requires a player at P to have pitches (lines 40-42).
- **Switch hitting:** a switch hitter bats opposite the pitcher's hand (`BattingSide`, `internal/engine/state/state.go:166-176`). The batter's split attribute is chosen by the pitcher's hand (`VsRHP` or `VsLHP`, `internal/engine/pitch/resolver.go:115-119`), and a same-side matchup costs `SameHandPenalty` while an opposite-side one gains it (`PlatoonDiff`, `internal/engine/pitch/probs.go:52-58`). So becoming a switch hitter always turns the penalty into a bonus.
- **Season stats:** `season_batting` counts (`migrations/00007_season_stat_totals.sql:10-21`; rates as in the view at lines 40-46).

### Interfaces this story uses from E19.1

Use E19.1's actual names: the **item registry** (code items with **Meta**: id, name, description, tags, kind, eligibility, internal faction and origin), the **item's stream** and seeded tie-breaks, the **pitch cap** (5), **writing a new `player_attributes` version** (with visible ratings recomputed from the player's new positions and pitches), the rating **weights** (`ratings.Weights`), and the **`offseason_changes` ledger**.

### Decisions

- **Decision: where lineup changes go.** Items never edit a closed season's `lineups` row (that's history: the season's team pages read it). They write the team's **current lineup**: the row the next season copies, today the `lineups` row of `league.DefaultRosterSeason` (`"exhibition"`). Use E19.1's lineup writer if it has one; otherwise add `SetCurrentLineup(ctx, q, teamID, [9]domain.LineupSlot)` next to E19.1's attribute writer, calling `UpsertLineup` for that season. **E16.3 must create season N+1 from this current lineup**, not from season N's row.
- **Decision: positions, bats and pitches are updated in place** (they aren't versioned). History is in the ledger's before/after, and played games keep theirs in `setup_snapshot`. Whenever positions or pitches change, the player also gets a new `player_attributes` version with the same attributes and recomputed visible ratings, so stored ratings stay right.
- **Decision: a player who changes position keeps their proficiency.** Proficiency is the player's, not the position's (the generator draws it independently of the position). So fielding gains come from the position formulas alone.
- **Decision: Position Swap leaves out P and C.** The pitcher is the Mound Audition's business. The catcher has its own rating (`catching`, framing and blocking), which the fielding formulas don't see.
- **Decision: "the worst split"** is read from the platoon attributes, because no stats are split by pitcher hand: a right-handed batter's `VsRHP`, a left-handed batter's `VsLHP` (their split against same-side pitching).
- **Decision: Pitch Polish has a growth cap** like attributes: a pitch's grade can be raised by items by **at most +15 in total**, counted from the ledger (the sum of earlier Pitch Polish grade deltas for that player and pitch kind), and never above 100. The plan caps attributes and pitch counts but not grades; without this, one pitcher could be polished to 100.

## Scope

### 1. Shared rules

- [x] **1.1 Who is who.** *The pitcher* is the lineup player at P (`Team.Pitcher()`); *position players* are the other eight; *batters* are all nine. "Batting slot" is the 1-based place in the current lineup.
- [x] **1.2 Stats** (audited season, final games, the player's lines for this team): from `season_batting` counts, OBP = (h+bb+hbp)/(ab+bb+hbp+sf), SLG = (h+d2b+2·d3b+3·hr)/ab, OPS = OBP + SLG, `pa`. A zero denominator gives 0; a player with no row has 0 for everything.
- [x] **1.3 Fielding at a position** for player *x* and position *pos*: `ratings.Derive(w, x')`.Fielding, where `x'` is a clone of *x* with `Positions = [{pos, x's proficiency}]`. **Pitching rating** with a repertoire *R*: `ratings.Derive(w, x')`.Pitching, where `x'` is a clone with `Pitches = R`.
- [x] **1.4 Ledger kinds** (use E19.1's names if they differ): `position` (a player's position, plus `pitches` when they gain a repertoire), `lineup` (the team's nine slots), `bats`, `pitch`. Every row has before/after JSON of the changed fields only, and a public summary as given per item.
- [x] **1.5 Eligibility** is checked by E18.4 before offering and again by E19.6 before applying. Applying an ineligible item writes nothing.
- [x] **1.6 Exports from `internal/domain/gen`**, without changing a single generated draw (the generator's golden files must not move):

  ```go
  // Repertoire generates a random repertoire exactly as for a new pitcher.
  func Repertoire(r *rand.Rand, mode Mode) []domain.PitchType { return repertoire(r, mode) }

  // SecondaryKinds lists the non-fastball pitch kinds, in a fixed order.
  func SecondaryKinds() []domain.PitchKind { return slices.Clone(secondaryKinds) }

  // VeloOff is a new secondary pitch's speed relative to the fastball:
  // the kind's typical gap plus up to ±1.5 mph of noise, rounded to 0.1.
  func VeloOff(r *rand.Rand, k domain.PitchKind) float64
  ```

  `VeloOff` draws one `r.Float64()`, the same arithmetic as `repertoire` (line 61 and 68); `repertoire` itself stays unchanged. Update the comment at `gen/player.go:175` to say positions are fixed within a season.

### 2. The six items (full behaviour)

Code items, one file each in E19.1's code-item package (e.g. `internal/offseason/items/code/mound_audition.go`), with this Meta:

| id | name | description (public) | tags | faction | origin (internal) |
|---|---|---|---|---|---|
| `mound_audition` | Mound Audition | "The position player with the best pitching arm takes the mound, with a new repertoire. The pitcher takes their place in the field." | `pitching` | NovaCast | "A NovaCast talent show with one judge, one mound and no rehearsal." |
| `batting_order_rewrite` | Batting Order Rewrite | "The batting order is rewritten by last season's numbers: the best on-base hitters lead off and the best sluggers bat in the middle." | `team, contact` | Byte Knights | "The Byte Knights refactor the lineup card. It compiles on the first try." |
| `position_swap` | Position Swap | "The two fielders who'd field better in each other's positions swap them." | `defense` | Sanitron | "A Sanitron sorting robot puts everyone back where they belong. We'll Take It From Here." |
| `switch_hitting_course` | Switch-Hitting Course | "The hitter who struggles most against same-side pitching learns to switch-hit." | `contact, oddity` | Aurelian | "Six weeks at an Aurelian academy, batting with the other hand and a book on the head." |
| `new_pitch_patent` | New Pitch Patent | "The pitcher learns a new pitch." | `pitching` | Litigrate | "Litigrate files the patent first and lets the pitcher figure out the grip." |
| `pitch_polish` | Pitch Polish | "The pitcher's best pitch: grade +6." | `pitching, control` | OmniDyne | "OmniDyne buffs the pitch to factory spec. It comes back very shiny." |

- [x] **2.1 Mound Audition.**
  1. **Audition repertoire** for each of the eight position players: their own repertoire if they already have one (an earlier audition's ex-pitcher keeps theirs), else `gen.Repertoire(r, gen.ModeNormal)` where `r` is a stream keyed on the season seed, the item ID and the player ID, e.g. `rng.New(seasonSeed).Stream("item:mound_audition:repertoire:" + playerID)`. It is **not** the item's sequential stream, so the Audit (eligibility) and the Reveal (applying) generate the same repertoire for the same player.
  2. **Score** each by their pitching rating with that repertoire (rule 1.3). Best: highest score; ties by higher `Control`, then the earlier batting slot. No random draw.
  3. **Eligible** when the best score is strictly higher than the current pitcher's pitching rating (rule 1.3 with their own repertoire).
  4. **Apply:**
     - the candidate: `Positions = [{P, own proficiency}]`, `Pitches` = the audition repertoire (rewrite `player_pitches` in slot order);
     - the old pitcher: `Positions = [{the candidate's old position, own proficiency}]`; they **keep their repertoire** and abilities;
     - the lineup: the two slots swap their `position` values; nobody's batting slot changes.

     Both players get a new attributes version (rule 1.3, recomputed visible ratings).
  5. **Ledger:** a `position` row per player (the candidate's `after` includes `pitches` with kind and grade) and one `lineup` row. Summaries: `moves from SS to P (Sinker 55, Slider 48, Curve 61)` and `moves from P to SS`.

  **Worked example.** The current pitcher has Velocity 52, Movement 48, Control 45 and a best grade of 55: 13 + 14.4 + 13.5 + 8.25 = 49.15, pitching **49**. The shortstop (Velocity 66, Movement 58, Control 61) generates a repertoire with a best grade of 57: 16.5 + 17.4 + 18.3 + 8.55 = 60.75, **61**. The centre fielder (Velocity 60, Movement 62, Control 55, best audition grade 70) also scores 15 + 18.6 + 16.5 + 10.5 = 60.6, **61**. Tie: the shortstop has more Control, so the shortstop takes the mound and the pitcher plays shortstop. 61 > 49, so the item was eligible.
- [x] **2.2 Batting Order Rewrite.**
  1. Slots 1 and 2: the two highest OBP, in that order.
  2. Of the other seven: the highest SLG bats **4th** (cleanup), the second highest **3rd**, the third highest **5th**.
  3. The remaining four bat 6th to 9th by OPS, highest first.
  4. Ties in any step: higher OPS, then more PA, then the earlier current batting slot. No random draw.
  5. Positions don't change. **Eligible** when the new order differs from the current one.
  6. **Ledger:** one `lineup` row, before/after as the nine player IDs in order. Summary: `new batting order: Ruiz, Okafor, Lind, Mbeki, Sato, Kahale, Brandt, Novak, Ferro` (last names).

  **Worked example** (current order A, B, C, D, E, F, G, H, I; I is the pitcher):

  | Player | OBP | SLG | OPS |
  |---|---|---|---|
  | A | .300 | .380 | .680 |
  | B | .340 | .420 | .760 |
  | C | .310 | .500 | .810 |
  | D | .290 | .450 | .740 |
  | E | .360 | .390 | .750 |
  | F | .280 | .330 | .610 |
  | G | .320 | .470 | .790 |
  | H | .270 | .360 | .630 |
  | I | .250 | .300 | .550 |

  Top OBP: E (.360), B (.340) → slots 1, 2. Remaining by SLG: C .500, G .470, D .450 → C 4th, G 3rd, D 5th. The rest by OPS: A .680, H .630, F .610, I .550. New order: **E, B, G, C, D, A, H, F, I**.
- [x] **2.3 Position Swap.**
  1. Candidates: the players at 1B, 2B, 3B, SS, LF, CF and RF (21 pairs).
  2. For a pair (*a* at *pa*, *b* at *pb*): `gainA` = fielding(*a*, *pb*) − fielding(*a*, *pa*), `gainB` = fielding(*b*, *pa*) − fielding(*b*, *pb*) (rule 1.3, on the rounded ratings).
  3. A pair is **valid** when `gainA ≥ 0`, `gainB ≥ 0` and `gainA + gainB ≥ 1`: nobody fields worse.
  4. Pick the valid pair with the largest `gainA + gainB`; ties by the larger `min(gainA, gainB)`, then the pair whose earlier batting slot is lower, then the other slot. No random draw. **Eligible** when a valid pair exists.
  5. **Apply:** each keeps their proficiency and takes the other's position; the two lineup slots swap `position`; batting slots stay. New attributes versions for both.
  6. **Ledger:** a `position` row per player with the visible fielding before and after (public ratings), and one `lineup` row. Summary: `moves from 1B to SS (fielding 38 → 44)`.

  **Worked example.** *a* plays 1B with proficiency 60 (scale 0.8): Range 70, Reaction 50, Hands 40, ArmStrength 50, ArmAccuracy 50. At 1B: (10.5 + 10 + 20 + 2.5 + 5) × 0.8 = 38.4 → **38**. At SS: (28 + 10 + 10 + 5 + 2.5) × 0.8 = 44.4 → **44**. *b* plays SS with proficiency 50 (scale 0.75): Range 40, Reaction 50, Hands 70, ArmStrength 50, ArmAccuracy 50. At SS: 51 × 0.75 = 38.25 → **38**. At 1B: 58.5 × 0.75 = 43.875 → **44**. Gains +6 and +6, total +12: if no pair beats 12, *a* and *b* swap.
- [x] **2.4 Switch-Hitting Course.**
  1. Candidates: batters whose `bats` is `L` or `R`.
  2. Their same-side split: `VsRHP` for `R`, `VsLHP` for `L`. Lowest first; ties by lower `Contact`, then the earlier batting slot. No random draw.
  3. **Apply:** `players.bats` = `S`. No attribute changes, so no new attributes version (visible ratings don't use bats).
  4. **Eligible** when at least one batter isn't already `S`.
  5. **Ledger:** one `bats` row, `{"bats": "R"}` → `{"bats": "S"}`. Summary: `now switch-hits`. The split values are hidden and never in the summary.

  Example: the catcher (R, `VsRHP` −9, Contact 48), the left fielder (L, `VsLHP` −9, Contact 55), the pitcher (R, `VsRHP` +3). The two at −9 tie; the catcher has less Contact and becomes a switch hitter.
- [x] **2.5 New Pitch Patent.**
  1. **Eligible** when the pitcher has fewer than 5 pitches (the cap) and at least one secondary kind (`gen.SecondaryKinds()`) they don't have. A second fastball is never learned: the fastball is the velocity reference.
  2. With the item's stream, in this order: the kind, uniform among the missing secondary kinds in `SecondaryKinds()` order; the grade, `45 + r.IntN(16)` (45..60); the speed, `gen.VeloOff(r, kind)`.
  3. Usage: append the pitch with a usage equal to the mean of the existing usages, then divide every usage by the new total, so they sum to 1 again. Example: [0.5, 0.3, 0.2] + a new pitch at 1/3 → [0.375, 0.225, 0.15, 0.25].
  4. Rewrite `player_pitches` in slot order (the new pitch last), and a new attributes version (the best grade may change the visible pitching rating).
  5. **Ledger:** one `pitch` row, before/after as the repertoire (kind and grade). Summary: `learns a Slider (grade 52)`.
- [x] **2.6 Pitch Polish.**
  1. Each pitch's room: `min(100 − grade, 15 − polished)`, where `polished` is the sum of this pitcher's earlier `pitch_polish` grade deltas for that kind in the ledger (any season).
  2. Order the pitches by grade, highest first; ties by higher usage, then lower slot.
  3. Pass 1: the first pitch with room ≥ 6 gets +6. Pass 2, if none: the first pitch with room ≥ 1 gets `+room`. **Eligible** when some pitch has room ≥ 1.
  4. Update its `player_pitches.grade` and write a new attributes version.
  5. **Ledger:** one `pitch` row, `{"kind": "Curve", "grade": 64}` → `{"kind": "Curve", "grade": 70}`. Summary: `Curve grade +6`.

  Example: the best pitch is a Curve at 97: room 3. The Slider at 64 (never polished) has room 15. Pass 1 picks the **Slider**: 64 → 70.

### 3. Tests

- [x] **3.1 Per item** on E19.1's fixture league harness: the worked examples above as test cases (Mound Audition tie on Control, the batting order E, B, G, C, D, A, H, F, I, the 1B/SS swap with +6/+6, the catcher switch-hitting, the usage renormalisation, the Slider over the Curve). Each checks the players' rows, the current lineup row, the new attributes versions (visible ratings recomputed), and the ledger rows and summaries.
- [x] **3.2 Eligibility:** Mound Audition not offered when no position player out-rates the pitcher (and not when one only ties); Batting Order Rewrite not offered when the order is already right; Position Swap not offered when every pair has a loser or no gain; Switch-Hitting Course not offered for an all-`S` team; New Pitch Patent not offered at 5 pitches or with every secondary kind; Pitch Polish not offered when every pitch is at 100 or fully polished. In each case applying writes nothing.
- [x] **3.3 The Audit and the Reveal agree:** Mound Audition's chosen player and repertoire are the same when computed twice, in either order of players, and don't depend on the item stream's position.
- [x] **3.4 Valid teams after every item:** over 200 random fixture leagues (`testing.Short()`: 20), apply each item, then load the team the way the next season would (`Store.LoadTeam` on the current-lineup season) and check `Team.Validate` and `Player.Validate` pass (nine positions once each; the pitcher has pitches; at most 5 pitches).
- [x] **3.5 Boons only (property test),** same leagues: no attribute changes; no pitch is lost and no grade goes down; nobody loses an ability; Position Swap never lowers either player's visible fielding; only the receiving team changes; the closed season's `lineups` row is byte-identical before and after.
- [x] **3.6 The generator doesn't move:** `go test ./internal/domain/gen -count=1` passes with no golden update, and `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` prints the same as before the change.
- [x] **3.7 Nothing internal leaks:** no faction or origin string in any ledger row or summary.

## Out of scope

- The registry, stream, caps, attribute versioning and the ledger: **E19.1**. Creating the next season from the current league state (it must read the current lineup this story writes): **E16.3**.
- Offering candidates: **E18.4**. The draw and the Reveal text: **E19.6**.
- Upgrade, ability and cross-team items: **E19.2**, **E19.3**, **E19.5**.
- Moving players between teams (Exchange Program): not in M5 (M5 plan §17).
- Versioning `players.positions`, `bats` or `player_pitches` for past-season pages: not in M5 (see Technical notes).

## Technical notes

- **Packages / files:** six code-item files in E19.1's code-item package (placeholder `internal/offseason/items/code`), the `gen` exports in `internal/domain/gen/repertoire.go`, the current-lineup writer next to E19.1's attribute writer if E19.1 has none. Use E19.1's real names.
- **Determinism:** no map order (the `baseVeloOff` map is only indexed); players walked in batting order; randomness only from the item's stream, except the Mound Audition repertoire stream (keyed per player on purpose, rule 2.1). Same state and season seed, same result.
- **Purity:** `internal/domain/gen` stays free of I/O; the new exports only wrap existing code.
- **Games don't change:** nothing here runs during a season or touches the engine. Goldens, determinism and `make calibrate-smoke` are unchanged.
- **Past-season pages:** a past season's team page reads positions from that season's `lineups` row (unchanged), but bats and the repertoire from the player's current row. After a Switch-Hitting Course, last season's page shows `S`. That's the existing limitation of unversioned player fields, accepted for M5.
- **Abilities after a Mound Audition:** the ex-pitcher keeps their pitcher abilities, which no longer fire (they're checked only while pitching); the new pitcher keeps theirs. Nothing is taken away.
- **The guard tests** `TestNoRoleBasedStats` and `TestNothingIsOptimised` (`internal/domain/gen`) cover generation and must keep passing unchanged. These items are explicit offseason boons, not lineup optimisation by the generator.
- **Docs:** add the six items to `docs/items.md` (E19.1) with their rules and the decisions above; in `docs/generation.md`, note that positions are fixed within a season but offseason items can change them.

## Acceptance criteria

- [x] The six code items are registered with the Meta above.
- [x] Each worked example in this story is a passing test.
- [x] Mound Audition is eligible only when the best position player's pitching rating (with the audition repertoire) is strictly higher than the pitcher's; applied, the two swap positions and batting slots stay put, the new pitcher has the audition repertoire, and the old pitcher keeps theirs.
- [x] Batting Order Rewrite produces the order of rule 2.2 with the stated tie-breaks, the pitcher included.
- [x] Position Swap swaps only a valid pair (neither loses fielding), the best by total gain, and never P or C.
- [x] Switch-Hitting Course makes the batter with the lowest same-side split a switch hitter.
- [x] New Pitch Patent adds one missing secondary pitch with a grade from 45 to 60, never past 5 pitches; usages sum to 1.
- [x] Pitch Polish adds +6 (or the remaining room) to the best pitch with room, never past 100 or +15 polished in total.
- [x] Every change is written to the current lineup and player rows the next season is created from, never to the closed season's lineup; every team still validates.
- [x] The generator's output and goldens are unchanged.
- [x] Ledger rows have the kinds and public summaries above and no faction or origin.

## Test plan

- `go test ./internal/offseason/... -count=1` (E19.1's item packages; use its path).
- `go test ./internal/domain/gen -count=1` (no `-update`), and `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` before and after: identical output.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (the pre-existing SA4000 in `internal/engine/override_test.go:644` stops it early; report it as pre-existing).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
