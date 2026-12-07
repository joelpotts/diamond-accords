# E22.3 — Balance the item pool against offense inflation

| Field | Value |
|---|---|
| **Epic** | E22 — Crowns and the Hopper |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E22.2 (the multi-season report and gate); E19.2 (the data items) |
| **Blocks** | — |
| **Plan refs** | M5 plan §1 (boons only, small), §8.1, §8.4, §11.3 |
| **Area** | content / backend |
| **Status** | To do |

## User story

As the developer tuning the persistent league, I want the offseason's perks to make teams better on both sides of the ball, so that a league that runs for years keeps scoring like a baseball league instead of creeping towards slow-pitch.

## Context

**Product decisions (already made):**
- Teams *should* improve over the seasons: perks are boons only (M5 plan §1). What they shouldn't do is improve **only the hitting**, because then the whole league's scoring moves instead of the teams' strength.
- 2026-12-07: offense drift in `config/multiseason.yaml` is a **warning**, not a failure; the per-season bounds (runs/team/game in [3.5, 6.5]) are the hard limit. This story makes the drift small enough that the warning is the exception.
- The calibration of a single game (`config/sim.yaml`, `make calibrate`) is not touched: this is item content, not engine constants.
- Reference the lore, never explain it (lore.md §0.3): new items get public names and one-sentence descriptions of their effect; `faction` and `origin` are internal.

**What E22.2 measured** (docs/calibration.md, "Forty seasons: where the raises land"):
- At seed 20260101, runs/team/game with the offseason on minus off grows about 0.017 a season and doesn't level off: +0.42 at seasons 16-20, +0.66 at 36-40. It's power (SLG .444 → .511, HR/PA 3.8% → 4.9%); K% and BB% don't move. The quality spread doesn't widen.
- The ledger's raise points over 40 offseasons: hitting about 3,970 (Clutch 1,445), running 970, fielding 910, Consistency 890, the pitching core (Velocity, Movement, Control) 180. As the games saw them, batters' core hitting went 50.0 → 52.6; pitchers' core stayed at about 48.
- **The cause is the attribute perks.** 20-season runs at seed 20260101 with one family of perks left out (a throwaway filter, not committed), runs/team/game at seasons 16-20 (baseline 5.40, full offseason 5.82):

  | left out | upgrade and team items | ability items | gear items | the Settlements that raise attributes |
  |---|---|---|---|---|
  | R/G 16-20 | 4.94 | 5.69 | 5.81 | 5.62 |

  Without the attribute perks the rest of the offseason (pitches, roles, gear, abilities) holds scoring flat, slightly below the baseline.
- **Why the attribute perks lean to hitting:** the Audit picks candidates by the tags of a team's known-for categories (E18.4), and the category pool's tags are mostly offensive (contact 7, power 6, clutch 6, eye 4 against pitching 3, defense 4, control 2, composure 1, stamina 1). Of the 20 data items only Altitude Training and Monastery Retreat raise the pitching core, and both carry pitching-only tags, so they're drawn 10 and 6 times in 40 seasons against Night-Shift Bulbs' 60. Random targets (Batting Cage Arcade Pass, Sugar Water Sponsorship) can hand a hitting raise to the pitcher, where it's wasted.

**How it works today:**
- Data items are `content/items/upgrades.yaml` and `content/items/team.yaml` (format in docs/offseason.md "Data items"); code items are in `internal/offseason/items`. `make items-check` runs every item through the harness; a test checks each description names every attribute and amount it raises.
- `simcli seasons` (E22.2) reports per-season offense and the gate; the ledger (`offseason_changes`, kind `attributes`) holds every raise's before and after.

## Scope

### 1. The report shows where raises land

The multi-season report gains two things, so this balance can be watched without ad-hoc scripts:
- **Raises** (run totals, offseason on only): the ledger's positive attribute deltas of kind `attributes`, summed by attribute group (Hitting, Running, Fielding, Pitching, General; `domain` groups) and by receiver (the lineup's pitcher, or a position player) in the audited season's lineup. JSON `raises: [{group, batters, pitchers}]`, in group order.
- **As played** (per season): the mean of the batters' core hitting (Contact, Power, Eye, AvoidK, Gap), of their fielding (Range, Reaction, Hands, ArmStrength, ArmAccuracy) and of the pitchers' core (Velocity, Movement, Control), as the game sees them (gear included), from each team's first setup of the season (the setup quality already uses). JSON on each season: `batHitting`, `batFielding`, `pitching`. A text and Markdown column each.

No new gate rule: these are for reading.

### 2. The item content

The goal: run prevention gets about as much as hitting, measured on the field (section 1's "as played" lines move together) and in runs (below). Levers, in the order to try them:

1. **Answer items:** new upgrade items that carry offense tags (power, contact, eye, clutch) but raise the team's run prevention, so the most common categories also offer pitching and defence. For example: the pitcher who gave up the most home runs gets Movement and Velocity (tags power); the pitcher gets Control and Movement (contact, eye); the position players with the lowest Range get Range and Reaction (contact, defense); the pitcher gets Composure and Control (clutch, composure).
2. **Team items on both sides:** a team item that raises hitting for everyone also gives the pitcher something, as Team-Building Retreat already does.
3. **No wasted raises:** hitting items with random targets pick among position players.
4. **Smaller hitting items:** reduce the amounts or target counts of the most-drawn hitting items (Night-Shift Bulbs, Laugh-Track Confidence, Batting Cage Arcade Pass) if 1-3 aren't enough.

Every changed item's `version` goes up by one; every description stays one sentence naming every attribute and amount. New items follow the data-item rules (factions from `offseason.ItemFactions`, no lore names). docs/offseason.md's perk table lists them.

### 3. Tune and record

Iterate with `simcli seasons` at seed 20260101: 20 seasons with the offseason off and on, compare runs/team/game in seasons 16-20; then confirm at 40 seasons and at seeds 2 and 3. Record each run and the final numbers in docs/calibration.md (a changelog entry and the section that holds the 40-season table).

## Out of scope

- Engine constants, `config/sim.yaml`, the gate's thresholds.
- Ability, role, gear and Settlement perks (the experiment above shows they aren't the cause); the category pool's tags (categories describe what a team was known for and stay as they are).
- Making perks hurt anyone: boons only.

## Technical notes

- The as-played means use the same `engine.TeamSnapshot` the quality uses; attributes are effective values with gear, without form.
- Group membership comes from `domain` (the attribute groups), not a list in the report.
- A new item changes the Audit's candidates and every stream after it in a Reveal: runs before and after this story aren't comparable season by season, only in aggregate. Run the off baseline once; it doesn't change (items aren't used with the offseason off).
- The multiseason test fixtures (seed 2, the dev league) name a champion and a Hoppered team per season; new items may change them. Update those expectations, and say so.

## Acceptance criteria

1. `simcli seasons` prints a Raises section and the as-played means per season, in text, Markdown and JSON; `--from` renders an old report without them.
2. At seed 20260101, 40 seasons: runs/team/game with the offseason on minus off, seasons 36-40, is at most **0.25** (was +0.66) and at least −0.25; SLG on minus off at most **.015**.
3. At seed 20260101, 20 seasons, and at seeds 2 and 3, 20 seasons: on minus off at seasons 16-20 within ±0.25 runs/team/game.
4. Over the 40-season run, the pitchers' as-played core gains at least half as much as the batters' core hitting (first season to the last 5).
5. The spread rules pass at every run in 2 and 3 (the gate's spread, as E22.2 measured it).
6. `make items-check` passes; every changed item has a higher version; descriptions match the effects; no lore character names.
7. `make calibrate-smoke` is unchanged from main's (single games aren't affected).
8. docs/calibration.md and docs/offseason.md record the numbers and the new and changed items.

## Test plan

- Unit: the Raises sum over a fixture ledger (a pitcher's and a batter's raise, a lowered attribute ignored); the as-played means over a fixture snapshot; render goldens updated; `--from` an E22.2 report.
- Content: `make items-check`, the description test, a harness run of each new item.
- Integration: `TestRun` (dev league, seed 2) still passes with updated expectations; the CI smoke (`multiseason-smoke`) passes.
- Tuning runs as in section 3, recorded in docs/calibration.md.

## Definition of Done

As stories/README.md, plus: the numbers of every tuning run that informed the final content are in docs/calibration.md.

