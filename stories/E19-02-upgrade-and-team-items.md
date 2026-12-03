# E19.2 — Upgrade and team-wide items

| Field | Value |
|---|---|
| **Epic** | E19 — Offseason Items |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E19.1, E18.3, E24.1, E24.3, E24.4, E24.2 |
| **Blocks** | E22.2 |
| **Plan refs** | M5 plan §8 (intro), §8.1, §8.4, §11.2, §6.2, §3.2 |
| **Area** | backend / content |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** E19.1 already ships Remedial Batting Clinic (data) and Gene Polish (code) as its worked examples, so this story ships the remaining items of plan §8.1 and §8.4 and must not redefine those two. The items that raised attributes the engine doesn't read were reworked the same day (product decision, see Context "Engine reads" and the new `requires_scaled` selector): Clutch and Consistency start counting with E24.1 and E24.3, Composure goes to pitchers only, and Leadership, Stamina and Durability only go to players whose abilities scale with them (E24.4).

## User story

As a fan, I want my team's offseason item to be a small, specific upgrade (a batting clinic for our worst hitter, matching jackets for everyone) so that the team changes a little every week in a way I can follow.

## Context

**Revised 2026-12-03 (implemented):** differences from the text below.
- **Built before E24.1, E24.2 and E24.3**, as Technical notes allow: the Clutch and Consistency raises do nothing on the field until E24.1 and E24.3 land. Composure already counts for the pitcher.
- **E19.1's format and names**, as §2 asks. The story's selectors map onto E19.1's: `{pick: lowest|highest, stat: X}` → `{pick: stat, stat: X, order: lowest|highest}`; `{pick: lowest|highest, attr: X}` → `{pick: attr, …}`; `from: position_players` → `among: position`; `{pick: position, position: P|C}` → `{pick: role, among: pitcher|catcher}`; `{pick: all}` → `{pick: everyone}`; `attrs: {K: n}` → `effects: [{attr: K, add: n}]`. Each item also has a `kind` (`upgrade` in `upgrades.yaml`, `team` in `team.yaml`).
- **Added to E19.1's data items:** `changes:` (a list of `{target, effects}` applied in order; the one-change `target`/`effects` form still works), `pick: rest`, `requires_scaled`, `Targets.Changes` (each change's players), `Context.ScalesWith(player, attr)`. Validation: `rest` and `requires_scaled` never in an item's first change (it decides eligibility), Leadership/Stamina/Durability only in a change with `requires_scaled`, and change errors are prefixed `change N:`.
- **The cap rule 1.4 is now E19.1's data-item rule** (pass 1 full amounts, pass 2 clamped, blocked never). That changed E19.1's Remedial Batting Clinic example: the worst-OPS catcher with Contact room 3 is now passed over for the next player who gets the full +5; the test covers both passes.
- **One ledger row per player per item:** a data item's changes to one player are merged into one `Change` (before = the first value, after = the last); saving writes one attributes version per player anyway (E19.1).
- **Remedial Batting Clinic and Gene Polish keep E19.1's texts** (description and origin), as the 2026-11-26 note says; the story's versions of them are not used.
- **Gene Polish is version 2:** ability-only attributes for a holder of a scaling ability, as §4.1 says (E19.1 skipped them always).
- **Ties** use E19.1's seeded hash (`offseason.tiebreak` of the season seed), not a draw from the item's stream: seeded and deterministic either way, and a ranking never draws.
- **Premium Coverage's Durability change** picks the most-hit-by-pitch Durability-ability holder, which is the story's selector as written; when the most-hit player doesn't hold one, a different holder can get the +5 ("If they have" in the description reads slightly narrower).
- **Patch Notes v2.0** records its group as `Targets.Group` (`"Hitting"`, `"Running"`, `"Fielding"`, `"Pitching"`), on the change too.
- **Stats:** all from E18.3's metrics (`ops`, `so`, `pa`, `hbp`, `lob`, `errors`, `warning_track_flyouts`); nothing new.
- **Docs** are in `docs/offseason.md` (there is no `docs/items.md`): the format additions, the cap rule and a table of all 20.
- **Tests:** per item on the `offseasontest` fixture (target, deltas, one row per player; scaled-ability cases for Altitude Training, Sleep Study, Premium Coverage and the Pep Talk Hologram), ties and random picks over seeds, the cap cases, the selectors (fallback, count 2 past a capped top, rest, requires_scaled), boons-only over 200 seeds with only the receiving team changing and no faction or origin in any row, and honest descriptions. The `player_attributes` version per changed player is E19.1's `SaveOffseasonLeague` test (one version per player per save); not repeated per item.
- **E18.4's Audit now gives every team three candidates;** its database test was tightened to 3 per team.

This story ships the 20 items of the M5 plan §8.1 (player upgrades) and §8.4 (team-wide): 18 data items in YAML and 2 code items in Go, on top of the item registry from E19.1. It adds no tables, endpoints or UI. E18.4 offers items as candidates by their tags, E19.6 draws one per team on Sunday and calls the item, and E23.x shows the ledger.

### Product decisions (already made)

- Every item is a **boon for the receiving team**. Nothing in this story lowers any attribute of any player (M5 plan §8, §8.8; README working assumption 14).
- Attribute upgrades are **small and only for the players an item selects** (M5 plan §1, "Attribute upgrades").
- **"By stats"** means the season just audited; **random** uses the season's offseason stream; **ties are seeded**. Points are on the attribute's own scale and clamped to its max (M5 plan §8).
- **Caps** (M5 plan §11.2): at most **+15 per attribute above the player's generated value**, never above the attribute's max. "An item that would exceed the cap picks another target or another attribute."
- Each item has a public name and description, tags (from the M5 plan §7 tag list), a kind (data or code), eligibility, and an internal faction and origin. **Faction and origin are never served, stored in the DB or put in an event payload** (lore.md §0.3).
- Fully random and goofy: no item is a manager decision. Items pick targets by fixed rules.

### How it works today

- **Attribute keys** are the registry in `internal/domain/attributes.go:88-117`: `Contact, Power, Eye, AvoidK, Gap, VsLHP, VsRHP, Bunting, Clutch` (group Hitting), `Speed, BaseRunning, Stealing` (Running), `Range, Reaction, Hands, ArmStrength, ArmAccuracy, Framing, Blocking` (Fielding), `Velocity, Movement, Control, Stamina, Composure, Holding` (Pitching), `Durability, Consistency, Leadership` (General). All are 1..100 except `VsLHP` and `VsRHP`, which are -15..15 (`platoon`, lines 74-84). `Attributes.Set` clamps to the range (line 177); `AttrsInGroup(g)` lists a group in registry order (lines 151-159).
- **A team** is nine players in a fixed batting order, the pitcher included (`internal/domain/team.go:11-31`). `Team.Pitcher()` returns the lineup player at P (lines 35-42). Every player has exactly one position (`internal/domain/gen/player.go:174-182`).
- **Player attributes are versioned:** `player_attributes (player_id, version, attrs, visible, valid_from)` in `migrations/00002_reference_data.sql:44-51`; the current version is the highest (`GetCurrentAttributes`, `queries/reference.sql:63-66`). `InsertPlayerAttributesVersion` (`queries/reference.sql:33-34`) writes one. E19.1 adds the helper that writes a new version with recomputed visible ratings, the caps and the `offseason_changes` ledger.
- **Season stats** (all of a season's final games):
  - `season_batting` (`migrations/00007_season_stat_totals.sql:10-21`) has per player and team `g, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf`. The view `v_season_batting` (lines 40-46) adds `avg, obp, slg, ops`. Per the Go conventions, sqlc queries read the table and rates are computed in Go or in hand-written SQL over the view (`queries/stats.sql:47-52` explains why).
  - `season_batting` has **no `lob`**: left-on-base is per game in `batting_lines.lob` (`migrations/00005_stat_lines_and_standings.sql:8-19`).
  - There is **no season fielding table**: errors are per game in `fielding_lines (game_id, player_id, team_id, position, po, a, e, dp)` (lines 41-48), one row per position played.
  - Warning-track flyouts don't exist yet: E18.1 adds the counter.
- **Engine reads (revised 2026-11-26, product decision):** today the engine reads `Composure` only for the pitcher (`internal/engine/pitch/resolver.go:55`) and never reads `Clutch`, `Consistency`, `Durability`, `Leadership` or `Stamina`. The product owner decided how each one will count, and this story's items follow it:
  - **Clutch** is a **batter** attribute that counts in pressure plate appearances (**E24.1**).
  - **Composure** is a **pitcher** attribute (today's runners-in-scoring-position rule, plus the pitcher mechanic in **E24.2**). No item gives a batter Composure.
  - **Consistency** is everyone's per-game form spread (**E24.3**).
  - **Leadership, Stamina and Durability** are never read by the engine. Only abilities scale with them (**E24.4**: Captain, Workhorse, Second Wind…). An item raises one of them **only for a player who holds an ability that scales with it** (the `requires_scaled` filter, step 2). Otherwise that change is skipped and the item's other changes still apply.

### Interfaces this story uses from E19.1

Referred to by role, since E19.1 is written alongside this story. Use E19.1's actual names.

- **The item registry:** data items loaded from YAML under `content/items/`, code items registered from Go `init` like `internal/abilities/code`. Each has **Meta**: `id`, `name`, `description`, `tags`, `kind` (`data`/`code`), eligibility, `faction`, `origin`, `version`.
- **Target helpers:** ranking players by a season stat or an attribute, random picks from the item's stream, seeded tie-breaks.
- **Caps:** `room(player, attr) = max(0, min(generated(attr) + 15, def.Max) − current(attr))`, where `generated` is the player's first attributes version.
- **Writes:** a new `player_attributes` version per changed player, and one `offseason_changes` ledger row per change.

## Scope

### 1. The rules every item in this story follows

- [x] **1.1 Who is who.** *The team* is the receiving team's nine lineup players as they are when the item applies. *The pitcher* is the lineup player at P (`Team.Pitcher()`). *The catcher* is the lineup player at C. *Position players* are the other eight. *Batters*, *hitters* and *fielders* are all nine (the pitcher bats and fields).
- [x] **1.2 Stats.** "By stats" reads the audited season (the season E19.6 is running the offseason for), only final games, only the player's lines **for this team** (`team_id` = the receiving team). The stats this story needs (add any E19.1's stats snapshot doesn't already have, with a test):

  | Stat key | Definition | Source |
  |---|---|---|
  | `ops` | OBP + SLG, computed in Go from the counts: OBP = (h+bb+hbp)/(ab+bb+hbp+sf), SLG = (h+d2b+2·d3b+3·hr)/ab. A zero denominator gives 0 | `season_batting` |
  | `so` | batter strikeouts | `season_batting.so` |
  | `pa` | plate appearances | `season_batting.pa` |
  | `hbp` | times hit by a pitch | `season_batting.hbp` |
  | `lob` | runners left on base | `SUM(batting_lines.lob)` joined to `games` (`season_id`, `status = 'final'`), by player |
  | `errors` | errors at any position | `SUM(fielding_lines.e)` joined the same way, by player |
  | `warning_track_flyouts` | flyouts caught at 370+ ft | E18.1's per-player counter; reads as 0 for everyone until E18.1 lands |

  A player with no row for a stat has 0 for it.
- [x] **1.3 Ties** in any ranking are broken by E19.1's seeded tie-break (from the item's own stream), never by map order or player ID.
- [x] **1.4 Applying an attribute change under the cap.** For one target and one item, each attribute gets `min(amount, room(attr))`. The target is **fully fitting** when every attribute gets its full amount, and **blocked** when every attribute gets 0.
  - **Ranked or random selectors** walk their order (best-ranked first; for random, the order of one shuffle of the candidates with the item's stream) in two passes. Pass 1 takes the first fully fitting targets. If pass 1 finds fewer than the selector's `count`, pass 2 fills the rest with the first targets in the same order that are not blocked, with the clamped amounts. Blocked targets are never picked.
  - **`all` and `rest`** give each player their clamped amounts. Blocked players are skipped (no version, no ledger row).
  - An item whose selectors find no unblocked target at all is **not eligible** (step 1.6).

  **Worked example (Remedial Batting Clinic: Contact +5, Eye +3).** OPS ranking, worst first: Ada (.590), Bo (.611), Cy (.640). Ada was generated with Contact 60 and has 74 now, so Contact room is 1: not fully fitting. Bo has room 15 for Contact and 9 for Eye: fully fitting. Pass 1 picks **Bo**: Contact +5, Eye +3. If Bo and Cy were capped on both attributes too, pass 2 would pick Ada with Contact +1, Eye +3.
- [x] **1.5 One version per player per item.** All of one item's changes to one player go into **one** new `player_attributes` version, and that player's ledger row lists only the attributes that changed, with before and after values. The public summary of a row is deltas only, in the item's attribute order, e.g. `Contact +5, Eye +3` (never the before/after values: those are hidden attributes, README working assumption 2).
- [x] **1.6 Eligibility** (what E18.4 checks before offering an item and E19.6 checks again before applying it): the item is eligible when its first selector finds at least one unblocked target in the current state. A later change with `requires_scaled` that finds nobody is skipped and doesn't affect eligibility. Nothing else gates these items.
- [x] **1.7 Determinism.** The same league state, audited season and season seed give the same targets, amounts and ledger rows. Random draws use only the item's stream from E19.1, in a fixed order: one shuffle per selector, in the order the item lists its changes.

### 2. Data item selectors this story needs

- [x] The data items below use these selectors. If E19.1 names a selector or key differently, use E19.1's name. If E19.1 lacks one, add it to E19.1's selector set here, with a loader test that rejects bad values (unknown stat, unknown attribute, `count` < 1, `rest` as the first change).

  | Selector (YAML) | Picks |
  |---|---|
  | `{pick: lowest, stat: ops}` | lowest value first (stats from step 1.2) |
  | `{pick: highest, stat: so, count: 2}` | highest value first; `count` defaults to 1 |
  | `{pick: highest, stat: warning_track_flyouts, fallback: random}` | as `highest`, but if **every** candidate has 0, a random candidate instead |
  | `{pick: lowest, attr: Speed}` / `{pick: highest, attr: Leadership}` | by the current value of a hidden attribute |
  | `{pick: random}` / `{pick: random, count: 2}` | random from all nine |
  | `{pick: random, from: position_players}` | random from the eight position players |
  | `{pick: position, position: P}` / `{pick: position, position: C}` | the lineup player at that position |
  | `{pick: all}` | all nine |
  | `{pick: rest}` | every player not picked by an earlier change of the same item |
  | any selector + `requires_scaled: Stamina` (or `Leadership`, `Durability`) | only candidates who hold an ability whose definition scales with that attribute (E24.4's `amount_from` / `limit_from`, or a code ability's declared `ScalesWith`). With no such candidate the change is **skipped** (no version, no ledger row). It never makes the item ineligible on its own; eligibility comes from the item's first change. Allowed only with `Leadership`, `Stamina` or `Durability`; the loader rejects any other attribute here, and rejects those three attributes in a change **without** `requires_scaled` |

### 3. The data items (full content)

- [x] **3.1** `content/items/upgrades.yaml` with the 14 data items of plan §8.1, exactly as below. (The two code items of §8.1, Gene Polish and Patch Notes v2.0, are in step 4.)

```yaml
# Offseason player upgrades (M5 plan §8.1, story E19.2). Format: E19.1 and
# docs/items.md. Amounts are starting points; E22.2 tunes them.
#
# faction and origin are internal design data (lore.md §0.3): never shown,
# served, stored in the DB or narrated.

- id: remedial_batting_clinic
  name: "Remedial Batting Clinic"
  description: "The team's lowest-OPS hitter: Contact +5, Eye +3."
  faction: Order of the Horsehide
  origin: "Monks with wooden bats and endless patience run it in the Cathedral's basement batting cage."
  tags: [contact, underdog]
  changes:
    - target: { pick: lowest, stat: ops }
      attrs: { Contact: 5, Eye: 3 }

- id: limb_lease_program
  name: "Limb Lease Program"
  description: "A random position player: Power +5, ArmStrength +3."
  faction: OmniDyne
  origin: "A twelve-month lease on an OmniDyne forearm. The paperwork is longer than the arm."
  tags: [power]
  changes:
    - target: { pick: random, from: position_players }
      attrs: { Power: 5, ArmStrength: 3 }

- id: sugar_water_sponsorship
  name: "Sugar Water Sponsorship"
  description: "A random player: Speed +5, BaseRunning +2."
  faction: Gulp
  origin: "A lifetime supply of Gulp Cola, delivered by hose."
  tags: [speed]
  changes:
    - target: { pick: random }
      attrs: { Speed: 5, BaseRunning: 2 }

- id: night_shift_bulbs
  name: "Night-Shift Bulbs"
  description: "The two hitters with the most strikeouts: Eye +4, AvoidK +3."
  faction: Helios
  origin: "Helios swaps the batting-cage lights for night-shift bulbs. Nobody blinks anymore."
  tags: [eye, contact]
  changes:
    - target: { pick: highest, stat: so, count: 2 }
      attrs: { Eye: 4, AvoidK: 3 }

- id: laugh_track_confidence
  name: "Laugh-Track Confidence"
  description: "The player who left the most runners on base: Clutch +8."
  faction: NovaCast
  origin: "NovaCast pipes a laugh track into the player's earpiece. It laughs with them, not at them."
  tags: [clutch]
  changes:
    - target: { pick: highest, stat: lob }
      attrs: { Clutch: 8 }

- id: altitude_training
  name: "Altitude Training"
  description: "The pitcher: Velocity +4, Composure +2. If the pitcher has a Stamina ability: Stamina +5."
  faction: Aurelian
  origin: "A week of throwing off a cloud-top mound, where the air is thin and the view is better."
  tags: [pitching]
  changes:
    - target: { pick: position, position: P }
      attrs: { Velocity: 4, Composure: 2 }
    - target: { pick: position, position: P, requires_scaled: Stamina }
      attrs: { Stamina: 5 }

- id: monastery_retreat
  name: "Monastery Retreat"
  description: "The pitcher: Control +5, Composure +3."
  faction: Order of the Horsehide
  origin: "A silent week in the Cathedral, throwing at a single candle until it stops flickering."
  tags: [control]
  changes:
    - target: { pick: position, position: P }
      attrs: { Control: 5, Composure: 3 }

- id: glove_blessing
  name: "The Glove Blessing"
  description: "The fielder with the most errors: Hands +6, Reaction +2."
  faction: Church of the Infinite Inning
  origin: "The Church blesses the glove in a ceremony that, by tradition, goes to extra innings."
  tags: [defense]
  changes:
    - target: { pick: highest, stat: errors }
      attrs: { Hands: 6, Reaction: 2 }

- id: hover_hog_tune_up
  name: "Hover-Hog Tune-Up"
  description: "The slowest player: Speed +6, Stealing +4."
  faction: Chrome Mongrels
  origin: "The Mongrels tune up the player's hover-hog and, somehow, the player."
  tags: [speed, underdog]
  changes:
    - target: { pick: lowest, attr: Speed }
      attrs: { Speed: 6, Stealing: 4 }

- id: sleep_study
  name: "Sleep Study"
  description: "The player with the most plate appearances: Consistency +10. Whoever on the team has a Durability ability: Durability +5."
  faction: Dreamdeck
  origin: "Eight weeks in a Dreamdeck pod with electrodes on. Rest Is a Subscription."
  tags: [stamina]
  changes:
    - target: { pick: highest, stat: pa }
      attrs: { Consistency: 10 }
    - target: { pick: highest, attr: Durability, requires_scaled: Durability }
      attrs: { Durability: 5 }

- id: premium_coverage
  name: "Premium Coverage"
  description: "The player hit by the most pitches: Consistency +8, Clutch +4. If they have a Durability ability: Durability +5."
  faction: Safe-T Mutual
  origin: "A Safe-T Mutual policy that covers being hit by baseballs. Terms apply."
  tags: [toughness]
  changes:
    - target: { pick: highest, stat: hbp }
      attrs: { Consistency: 8, Clutch: 4 }
    - target: { pick: highest, stat: hbp, requires_scaled: Durability }
      attrs: { Durability: 5 }

- id: batting_cage_arcade_pass
  name: "Batting Cage Arcade Pass"
  description: "Two random players: Contact +3, Gap +3."
  faction: Arcadia
  origin: "Unlimited tokens for the Arcade's batting cages. Insert Coin."
  tags: [contact, power]
  changes:
    - target: { pick: random, count: 2 }
      attrs: { Contact: 3, Gap: 3 }

- id: deep_core_sample
  name: "Deep Core Sample"
  description: "The hitter with the most warning-track flyouts (or a random one): Power +6."
  faction: Deepcore
  origin: "Deepcore drills into the player's swing and finds something heavier underneath."
  tags: [power]
  changes:
    - target: { pick: highest, stat: warning_track_flyouts, fallback: random }
      attrs: { Power: 6 }

- id: framing_seminar
  name: "Framing Seminar"
  description: "The catcher: Framing +5, Blocking +3."
  faction: Glamwave
  origin: "Glamwave teaches the catcher to present every pitch as if it were on the runway."
  tags: [pitching, defense]
  changes:
    - target: { pick: position, position: C }
      attrs: { Framing: 5, Blocking: 3 }
```

- [x] **3.2** `content/items/team.yaml` with the 4 team-wide items of plan §8.4:

```yaml
# Team-wide offseason items (M5 plan §8.4, story E19.2). Format: E19.1 and
# docs/items.md. faction and origin are internal only (lore.md §0.3).

- id: team_building_retreat
  name: "Team-Building Retreat"
  description: "Everyone: Clutch +2. The pitcher: Composure +3."
  faction: Synthexa
  origin: "A weekend at a Synthexa wellness retreat. Everyone comes back calm and nobody says why."
  tags: [team, composure]
  changes:
    - target: { pick: all }
      attrs: { Clutch: 2 }
    - target: { pick: position, position: P }
      attrs: { Composure: 3 }

- id: matching_jackets
  name: "Matching Jackets"
  description: "Everyone: Consistency +6."
  faction: Glamwave
  origin: "Glamwave fits the whole team in matching jackets. Be Seen. Always."
  tags: [team]
  changes:
    - target: { pick: all }
      attrs: { Consistency: 6 }

- id: commuter_rail_pass
  name: "Commuter Rail Pass"
  description: "Everyone: BaseRunning +2."
  faction: Maglev Transit
  origin: "A season pass on the Maglev for the whole roster. Mind the Gap."
  tags: [speed, team]
  changes:
    - target: { pick: all }
      attrs: { BaseRunning: 2 }

- id: pep_talk_hologram
  name: "The Pep Talk Hologram"
  description: "Everyone: Clutch +2. The team's captain (the highest-Leadership player with a Leadership ability): Leadership +6."
  faction: NovaCast
  origin: "A NovaCast hologram of the team's loudest voice, playing in the clubhouse on a loop."
  tags: [team, clutch]
  changes:
    - target: { pick: all }
      attrs: { Clutch: 2 }
    - target: { pick: highest, attr: Leadership, requires_scaled: Leadership }
      attrs: { Leadership: 6 }
```

  No item in this content uses `rest` any more (the Pep Talk Hologram was reworked on 2026-11-26), but keep the selector: Settlements and later content may use it.
- [x] **3.3** The factions used here must be in E19.1's faction list: the plan §4 sponsors `Safe-T Mutual`, `Arcadia`, `Dreamdeck`, `Deepcore`, `Glamwave` and `Maglev Transit` are new next to the ability factions (`internal/abilities/def.go:45-49`). Add them there if E19.1 doesn't.

### 4. The code items (full behaviour)

Both live in the package E19.1 registers code items from (one file each, e.g. `internal/offseason/items/code/gene_polish.go` and `patch_notes.go`), registered from `init` with this Meta:

| id | name | description | tags | faction | origin |
|---|---|---|---|---|---|
| `gene_polish` | Gene Polish | "A random player: +3 to their three lowest attributes." | `underdog, oddity` | Synthexa | "A Synthexa touch-up for whatever was weakest. Side effects are listed in the brochure." |
| `patch_notes_v2` | Patch Notes v2.0 | "A random player: +2 to every attribute in one random group (hitting, running, fielding or pitching)." | `team, oddity` | Byte Knights | "The Byte Knights push an overnight update. The changelog just says 'improvements'." |

- [x] **4.1 Gene Polish.**
  1. Candidates: all nine, in one shuffle with the item's stream.
  2. For a candidate, take the attributes on the 1..100 scale (all except `VsLHP` and `VsRHP`) whose room is at least 1, **leaving out** `Leadership`, `Stamina` and `Durability` unless the candidate holds an ability that scales with that attribute (the same test as `requires_scaled`), and leaving out `Composure` for anyone not at P. That way a polish never lands on an attribute that does nothing for that player. Sort them by current value, lowest first; ties in registry order (`internal/domain/attributes.go:11-45`). Take the first three.
  3. Each of the three gets `min(3, room)`. A candidate with fewer than three such attributes gets the ones it has. A candidate with none is blocked; go to the next in the shuffle.
  4. The first candidate that isn't blocked is the target. One attributes version, one ledger row, e.g. `Bunting +3, Holding +3, Framing +2`.
  5. Eligible when at least one of the nine isn't blocked.

  Example: a shortstop's lowest attributes are Holding 22, Framing 25 (room 2), Velocity 25 and Bunting 31. Velocity and Framing tie at 25; Framing comes first in registry order. Result: `Holding +3, Framing +2, Velocity +3`.
- [x] **4.2 Patch Notes v2.0.**
  1. Candidates: all nine, in one shuffle with the item's stream.
  2. For a candidate, the groups with any room are those of Hitting, Running, Fielding and Pitching (`domain.GroupHitting` … `GroupPitching`; never General) where at least one attribute has room ≥ 1. A candidate with none is blocked; go to the next.
  3. Draw one of those groups uniformly with the item's stream. Every attribute in the group gets `min(2, room)`; the platoon attributes `VsLHP`/`VsRHP` count as Hitting and get +2 on their own -15..15 scale.
  4. One attributes version, one ledger row listing the changed attributes in registry order, e.g. `Speed +2, BaseRunning +2, Stealing +1`. The row also records the group (`"group": "Running"`), so the Reveal can say "a Running patch".
  5. Eligible when at least one of the nine isn't blocked.

### 5. Tests

- [x] **5.1 Content loads.** Both YAML files load through E19.1's loader with no errors. Every item has a name, a description, tags from the plan §7 list, a faction from E19.1's list and an origin. The IDs are unique across `content/items/` and code items.
- [x] **5.2 Descriptions are honest.** For each data item, the description contains `<Key> +<amount>` for every attribute it changes (a table-driven test over the loaded items). So a changed amount in YAML can't leave a stale description.
- [x] **5.3 One test per item** on E19.1's fixture league harness: the target picked, the amounts, the new `player_attributes` version (attrs and recomputed `visible`), and the ledger row (kind, player, team, item, before/after of the changed keys only, the public summary). Fixtures set the deciding stats or attributes so the expected target is known; one case per item has a tie, and asserts that the same seed picks the same player twice and that a different seed can pick the other.
- [x] **5.4 Caps.** A table-driven test of rule 1.4: the worked example above (Ada skipped for Bo); pass 2 (everyone capped on one attribute, so the first unblocked target gets clamped amounts); a fully blocked team (the item is not eligible and applying it is a no-op that writes nothing); `all` skips a blocked player; attribute max (an attribute at 98, generated at 95, gets +2).
- [x] **5.5 Selectors.** `fallback: random` (all `warning_track_flyouts` 0 → a random player; one player with 1 → that player); `count: 2` with a blocked top-ranked player (the 2nd and 3rd are picked); `rest` after a blocked first change (all nine are picked); `requires_scaled` (no holder → the change is skipped and the item still applies its first change; a holder → only the holder changes; the loader rejects `requires_scaled: Contact` and a bare `Stamina` change).
- [x] **5.6 Boons only (property test).** For every item in this story and 200 random fixture leagues (`testing.Short()`: 20), apply the item: no attribute of any player goes down, no attribute ends above its max or more than 15 over its generated value, only the receiving team's players change, and the number of ledger rows equals the number of players whose attributes changed.
- [x] **5.7 Nothing internal leaks.** The ledger rows and public summaries this story writes contain no `faction` or `origin` value (a test greps every row's JSON for every faction name and origin string).

## Out of scope

- The item registry, selectors' core, caps, attribute versioning and the ledger table: **E19.1**.
- Offering items as candidates by tag: **E18.4**. Drawing one, the order of the Reveal and its text: **E19.6**.
- Ability, role/lineup/pitch and cross-team items: **E19.3**, **E19.4**, **E19.5**. Gear items: **E20.2**. Settlements (Out-of-Court Settlement reuses these upgrades): **E21.2**.
- Tuning amounts against league offense: **E22.2**.
- Showing items and upgrade history on pages: **E23.1**, **E23.3**.

## Technical notes

- **Packages / files:** `content/items/upgrades.yaml`, `content/items/team.yaml`, two code-item files in E19.1's code-item package, tests next to them. Use E19.1's paths and names wherever this story guesses (`internal/offseason/items` is a placeholder).
- **Purity and determinism:** items run in the offseason step (E19.6), outside the engine, so they may use the store. They must not use `time.Now`, the global `math/rand`, or map iteration where order reaches the output. Randomness comes only from the item's stream (`internal/engine/rng`, a named stream per item and team from E19.1). Iterate attributes in registry order (`domain.AllAttrs()`, `AttrsInGroup`), players in lineup order.
- **No game reads this:** items change the league between seasons. A game never reads standings, stats or the ledger (each game replays from its `setup_snapshot` and `hooks`), so engine determinism, goldens and calibration don't change. `make calibrate-smoke` output stays identical (no generator or engine change here).
- **Attributes with no engine effect yet:** Clutch counts once **E24.1** lands, Consistency once **E24.3** lands. Until then the Clutch and Consistency parts of Laugh-Track Confidence, Premium Coverage, Sleep Study, Matching Jackets, the Team-Building Retreat and the Pep Talk Hologram do nothing on the field. That's acceptable because E24 is meant to land before item tuning (E22.2). Leadership, Stamina and Durability changes only ever reach players whose abilities read them (`requires_scaled`), so they never land on an attribute that does nothing. Document the rule in `docs/items.md`.
- **Hidden attributes:** before/after attribute values are hidden data. The public summary and the item description give deltas only. Whatever E23.x serves from the ledger must do the same.
- **Docs:** add the items to E19.1's `docs/items.md` (or create the section): a table of item, target rule, change, tags, and the cap rule from step 1.4.

## Acceptance criteria

- [x] `content/items/upgrades.yaml` and `content/items/team.yaml` ship the 18 data items above, and `gene_polish` and `patch_notes_v2` are registered code items: 20 items in all, with the IDs, names, descriptions, tags and amounts listed here.
- [x] Each item picks its target as specified, with seeded ties: same state and seed, same result; tested per item.
- [x] The cap rule of step 1.4 holds, including the worked example, pass 2, blocked players and attribute maxima.
- [x] An item with no unblocked target is not eligible, and applying it writes nothing.
- [x] Each changed player gets exactly one new `player_attributes` version per item with recomputed visible ratings, and one ledger row with only the changed keys.
- [x] The boons-only property test passes: no attribute of any player goes down, and only the receiving team changes.
- [x] No faction or origin appears in any ledger row or summary.
- [x] Every data item's description names each changed attribute and its amount.

## Test plan

- `go test ./internal/offseason/... -count=1` (E19.1's item packages; use its path): loader, per-item, cap, selector and property tests.
- E19.1's content check (`make items-check`, if it adds one, like `make abilities-check`).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (it stops on the pre-existing SA4000 in `internal/engine/override_test.go:644`; report it as pre-existing).
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` stays green with no `-update`: nothing here touches a game.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
