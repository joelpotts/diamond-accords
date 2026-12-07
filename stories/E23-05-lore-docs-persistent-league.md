# E23.5 — Lore and docs for the persistent league

| Field | Value |
|---|---|
| **Epic** | E23 — Persistent League UI and Lore |
| **Milestone** | M5 |
| **Points** | 2 |
| **Depends on** | — |
| **Blocks** | — |
| **Plan refs** | M5 plan §1, §2, §3, §9, §11, §14 |
| **Area** | content / docs |
| **Status** | Done |

> **Revised 2026-12-07 (implemented):** Shipped as written, with these differences:
> - **Leftovers fixed beyond the listed sections** (the acceptance criterion's search): §1's year row ("Season 63 of the Accords" → "the Accords' 45th year; seasons are numbered from the Founding Shuffle"), and §7.4's Shuffle Day lines (betting's biggest day is now Reveal Sunday; a star stays with their team until a third crown; the festival is the weekend, and a Founding Shuffle card is worth a fortune). §2.6's first paragraph about the Shuffle is now in the past tense, so it no longer says the Hopper spins "before every season". §3.5's rule of thumb says "a Draw from the Hopper" instead of the Mid-Season Draw §2.6 no longer describes. Left alone on purpose: §4.4's "the 2160 Accord Series" (Old Ledger history, and still the regular season's name) and the "every season" in a character's description.
> - **§2.6's Game connection** keeps its last two sentences ("any attempt to 'optimize' a roster is a treaty violation"; corps now complain about the Hopper rather than the Shuffle) after the new sentence.
> - **`docs/league.md`** already had a section called "The persistent league (E16.2)" (the league file and boot). The new closing section, "The persistent league (M5)", is the overview the story gives, with links to the sections that hold each part's detail (E16.2, E16.3, E16.4, E17.1, E18.2, E21.1, E21.3, E22.1, `offseason.md`), the caps written out, and a line on what the site shows (the Offseason and History pages, the badges and history on Standings, Team and Player).
> - **`stories/README.md`:** the working assumptions' intro now reads "These hold until the product owner decides otherwise. For M5 stories, the persistent-league plan is the source of truth, alongside the exceptions recorded below and in each story's Revised notes:".
> - No new character names; `go test ./internal/domain/gen` passes unchanged. E16.1 had already added §4.8 (Litigrate included), so §3.1 cross-references it.

## User story

As a content writer or a coding agent, I want the lore bible, the backlog's working assumptions and the league docs to describe the persistent league, so that new narration, items and pages are written for the world as it now works and nobody follows the old "no progression" rule.

## Context

M5 changes how the world works: the Shuffle happened once, teams keep their players season after season, the weekend has an Audit and a Reveal, Grievances are filed, and a third title sends a team back into the Hopper. `lore.md` still says the Shuffle runs before every season and the Accord Series is a playoff; the backlog README still says there is no progression. This story updates the three documents. It writes no code.

**Product decisions (already made):**

- Lore updates (M5 plan §14): §2.6 the Shuffle happened **once** (the Founding Shuffle); since then the Hopper takes only dynasties ("the third crown") and later exiles, and now and then sends an old face back out. §3.1: per-game Stakes are joined by a season **Grievance**, decided on Saturday (the Audit), with Settlements paid on Sunday (the Reveal). §3.4: Article III revised and a new Article for the third crown (name and slogan only in-game). §3.1: the **Diamond Scepter** stays: the best record wins it, a seat at the head of the Accord Table and the right to choose the colour of next season's sky; there are no Accord Series games, the name refers to the regular season. New minor signatories get a short paragraph each.
- Backlog README: working assumption 1 (weekends are now defined) and working assumption 3 (no progression) is replaced by the M5 plan (M5 plan §14).
- The champion is the best record at Friday's close; no postseason (M5 plan §1). Three titles in total send a team into the Hopper; its players go into the pool; a new player has a small chance (5%) of being a pool player (M5 plan §1, §11.1). No automatic removals; no Comeback Capsule item and no player trades in M5 (M5 plan §1, §8.8, §16).
- The game references the lore but never explains it (lore §0.3). The lore bible is behind the scenes, so it may explain; the in-game text it inspires may not.
- No lore character names in generated content or narration. New lore paragraphs here name no new characters, so the banned list in `internal/domain/gen/names.go:79-88` doesn't grow.

**Decision (the season count):** lore §2.8 says the present day is "Season 63 (2187)", but the persistent league counts from Season 1 (E16.3). The Founding Shuffle restarts the count: the COMMISSIONER numbers seasons from it, and everything before is "the Old Ledger". §2.8 drops "Season 63".

**Decision (the minor signatories' paragraphs):** E16.1 adds them as lore §4.8 together with their sponsors. This story only cross-references them (§3.1). If E16.1 hasn't landed, leave §4.8 to it.

### How it works today

- `lore.md` (1,380 lines): §2.6 "The Superteam Crisis and The Shuffle (2151)" (lines 157-178: the Shuffle before **every** season, Mid-Season Draws); §2.8 "The Present Day: Season 63 (2187)" (lines 197-203); §3.1 "How It Works" (lines 209-221: sponsors, Stakes, the Accord Series at Accord Field, the Diamond Scepter); §3.2 C.O.M.M.I.S.S.I.O.N.E.R. ("THE ACCORDS ARE OBSERVED."); §3.4 "Article Highlights" (lines 248-262: Articles I, III, VI, IX, XII, XIV, XX, XXIII); §3.5 "Leaving the Roster (and Coming Back)" (lines 264-300, "Game connection" at the end); §9.1 Accord Field ("Home of the Accord Series", line 1221).
- `stories/README.md`, "Working assumptions": 1 (league size and the Monday-to-Friday season; "Sundays and Saturdays are reserved for something else, still to be defined") and 3 ("There is no aging, progression or transactions across seasons.").
- `docs/league.md` (92 lines): the season config, derived values, structure, creating a season, the schedule, slots and seeds, running a season (E11.4). Nothing on the persistent league. E16.2-E16.5 each add their own detail to it when they land.

## Scope

### 1. `lore.md`

- [x] **§2.6:** retitle "The Superteam Crisis, The Shuffle and the Founding Shuffle (2151–2187)". Keep the first two paragraphs (the 2150 Ironclad Juggernauts, the Great Hopper). Replace the rest of the section, up to the Game connection, with:

```markdown
For thirty-six seasons the Hopper spun before every season. Then, in 2187, the COMMISSIONER ran it
one last time, the **Founding Shuffle**, and sealed the rosters: **"THE NINE ARE BOUND."** Since
then a team keeps its nine. They grow, get strange and hold grudges, season after season.

The Hopper still turns, just less often. It takes back **dynasties**: a team that wins its third
Diamond Scepter goes back into the drum (Article XXIX, §3.4), and nine new capsules come out. The
old nine wait in their glowing capsules, perfectly fine and mildly bored. Whenever the league needs a
new player, the Hopper may send one of them back out instead, to any team, looking exactly as they
did when they left. The Hopper isn't required to send anyone who looks like the player who left.
A team that loses its catcher may get an Aurelian debutante who has never seen a mitt. That's the
Hopper's will.
```

  Update the Game connection: *"This is why all player generation is fully random, why there are no archetypes, and why teams aren't optimized. Since the Founding Shuffle, rosters only change through the Hopper: a third crown (M5) and, later, exiles."*
- [x] **§2.8:** retitle "The Present Day (2187)". First sentence: *"The Accords have held for 45 years, and the season count started again at the Founding Shuffle: the COMMISSIONER numbers seasons from it, and everything before is the Old Ledger."* Keep the rest.
- [x] **§3.1:** replace the Stakes and championship bullets with:

```markdown
- Every team is **sponsored** by a megacorp, a subsidiary, a minor signatory (§4.8) or (rarely) a
  licensed independent faction. A team's name usually combines a sponsor and a mascot.
- Each game has **Stakes** filed with the COMMISSIONER before first pitch: a city block, a patent,
  a snack recipe, the right to put a billboard on a specific cloud. Most stakes are tiny.
- Each season, every team also files one **Grievance** against a division rival (drafted, as often
  as not, by Litigrate). The season series between them decides it. A Grievance names something
  absurd and specific ("the rights to the color teal") and never says why.
- **The week.** Games run Monday to Friday, and all week **THE LEDGER IS SEALED**: the season's
  numbers are kept from everyone. Friday's close locks the standings. On Saturday comes **the
  Audit**, when the COMMISSIONER opens the ledger, publishes every number, hands
  out awards nobody asked for, rules on the Grievances and names three candidate changes for every
  team. On Sunday comes **the Reveal**: every team receives one change at once, winning plaintiffs
  collect their **Settlements**, and gear changes hands. **"THE ACCORDS ARE OBSERVED."** On Monday,
  the next season begins.
- The **Accord Series** is the regular season itself; nobody remembers when it last had extra
  games. The best record at Friday's close wins the **Diamond Scepter**, a glowing trophy that
  grants a seat at the head of the Accord Table for a year, a **crown** on the team's banner, and
  the right to choose the official color of next season's sky. The runner-up gets a **grudge**; the
  last-place team gets nothing to lose.
```

- [x] **§3.4:** change Article III's summary to: *"Whatever the Hopper gives you (at the Founding Shuffle, after a third crown, or in a Draw) cannot be appealed, traded, refused or 'accidentally misplaced.' When a roster spot opens, the Hopper fills it before the next first pitch. The Hopper may send back any capsule it holds."* Add a row after XXIII:

```markdown
| XXIX | The Third Crown | A team that wins its third Diamond Scepter is returned to the Hopper at the next Reveal: its nine go back into the drum and nine new capsules come out. The titles stay on the banner; the crowns do not. Slogan: *"Three Crowns, Back to the Drum."* |
```

  Add to the Game connection under the table: *"Article XXIX maps to the Hopper reset (M5): in-game, only its name and slogan are ever used."*
- [x] **§3.5:** add to the Game connection: *"M5 (the persistent league) sends nobody away: the only roster change is a Hopper reset after a third crown, and Hopper returns come through the Hopper Draw. Sent Away events, recalls and the Comeback Capsule are a later milestone."*
- [x] **§3.6 (new) "The Lost & Found":** one short paragraph: *"Gear doesn't belong to a team; it belongs to whoever is holding it. A bat left behind by a Hoppered player, or pushed out of a full kit bag, goes to the COMMISSIONER's Lost & Found, a warehouse under the Accord Table where things wait, labelled and serialized, to be claimed. Nobody knows who sorts it."*
- [x] **§9.1:** "Home of the Accord Series." becomes "Where the Diamond Scepter is presented."

### 2. `stories/README.md` working assumptions

- [x] Replace the last sentence of assumption 1 ("Sundays and Saturdays are reserved for something else, still to be defined.") with: *"The weekend is the offseason (M5, [persistent-league-plan.md](../persistent-league-plan.md) §2): Friday's close locks the standings, Saturday 00:00 UTC is the Audit (stats unseal, awards, Grievance verdicts, candidates), Sunday 12:00 UTC the Reveal (every team's change at once), and the next season starts Monday 00:00 UTC. Times are configurable (E16.4)."*
- [x] Replace assumption 3 with: *"**The persistent league** (M5, decided 2026-11-26, [persistent-league-plan.md](../persistent-league-plan.md)): the same 20 teams from `config/league.yaml` play season after season. Teams change only through the weekly offseason: one item per team (boons for the receiver; items may take from teams that finished above), Settlements, gear, team abilities (the Grudge, the Underdog), with caps (+15 per attribute over generated, 3 abilities, 5 pitches). A third title sends a team into the Hopper (nine new players). There is still no aging, no injuries, no automatic removals and no player trades. Cumulative season stats are sealed until the Audit."*
- [x] Add a short note under the working assumptions' intro that the M5 plan is the source of truth for M5 stories, alongside the existing exceptions.

### 3. `docs/league.md`, "The persistent league (M5)"

- [x] Add a section at the end. Ship this text (later stories add their details under it when they land):

```markdown
## The persistent league (M5)

The same teams play season after season ([persistent-league-plan.md](../persistent-league-plan.md)).
This is the overview; each part's detail is in its own section or doc.

- **The league file.** `config/league.yaml` (`config/league.dev.yaml`: 6 teams) lists the leagues,
  divisions and 20 teams: a stable slug ID, prefix, mascot, abbreviation, colours, park, and a
  sponsor that stays behind the scenes. Players aren't in it: they're generated from the seed and
  the team ID ([generation.md](generation.md)). A fresh database is seeded from it on the server's
  first boot; later boots apply cosmetic edits and refuse structural ones (E16.1, E16.2).
- **Seasons.** Season N is `S<N>`, named "Season N", seeded `hash(leagueSeed, N)`, linked to season
  N-1, and gets its rosters and lineups from the league's current state, snapshotted (E16.3). Every
  random part of a season uses its own named stream of that seed.
- **The week** (UTC, configurable; E16.4):

  | When | What |
  |---|---|
  | Monday 00:00 – Friday ~18:00 | Season N: 114 game-days, hourly. Season stats are sealed. |
  | Friday, after the last game | The close: final standings, champion, runner-up, last place (E18.2). |
  | Saturday 00:00 | The Audit: stats unseal, awards, Grievance verdicts, three candidates per team (E18.4, E21.2). |
  | Sunday 12:00 | The Reveal: every team's item, Settlements, gear, team abilities, the Hopper last (E19.6). |
  | Monday 00:00 | Season N+1: new schedule, Grievances, team abilities (E16.3, E21.1, E21.3). |

  The server runs this as a crash-safe state machine (`running → closed → audited → revealed →
  running`), one transaction per step; a restart resumes where it stopped and catches up.
  `make cycle` runs a whole week in half an hour (E16.5).
- **What changes between seasons.** Only what the offseason does: items, Settlements, gear and
  team abilities, under caps; after a third crown, the Hopper reset. No aging, injuries, trades or
  removals.
- **What a game may read.** Its own `setup_snapshot` and `hooks`, which include any team ability.
  Never live standings or other games, so every game replays by itself.
- **Random leagues** (`cmd/seed --teams`, `make demo`, `make season`) still work and never run the
  cycle.
```

## Out of scope

- The minor signatories' paragraphs and sponsor entries: E16.1.
- Narration lines for crowns, the Hopper and the offseason: E23.4. Grievance stakes text: E21.1.
- Each mechanic's own docs (cycle config keys, seeding rules, stats sealing): the stories that build them.

## Technical notes

- **Files:** `lore.md`, `stories/README.md`, `docs/league.md`. No code, no content files read by the game.
- **Lore stays behind the scenes:** lore.md may explain; in-game text never does. Article XXIX's name and slogan and phrases like "THE LEDGER IS SEALED." may appear in-game (E23.4); the reasons never do.
- **No new character names:** the new text names only existing characters' institutions (the COMMISSIONER), so the banned-name list doesn't change.
- **Story files never move**; this story edits `stories/README.md`'s assumptions only, not story rows.

## Acceptance criteria

- [x] `lore.md` §2.6, §2.8, §3.1, §3.4, §3.5, §3.6 and §9.1 read as above; no other section contradicts them (search for "every season", "Shuffle Day", "Accord Series", "Season 63" and fix any leftover).
- [x] `stories/README.md` assumptions 1 and 3 are replaced as above.
- [x] `docs/league.md` ends with "The persistent league (M5)".
- [x] `go test ./internal/domain/gen -count=1` still passes (the banned-name list is unchanged).

## Test plan

- Read the changed sections aloud against the M5 plan §1, §2, §11 and §14.
- `grep -n "every season\|Shuffle Day\|Season 63\|Accord Series" lore.md` shows only the new wording.
- `go test ./internal/domain/gen -count=1`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
