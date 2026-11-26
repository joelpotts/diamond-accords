# M5 Plan: The Persistent League

**Status:** draft, 2026-11-26. Brainstormed with the product owner; nothing here is a story yet. Once the open questions (§16) are settled, stories are written from this plan (§15). When a story and this plan disagree, fix the story or the plan, never leave both.

**Goal:** the same 20 teams play season after season, indefinitely. Each season takes one working week (Mon–Fri). The weekend is the offseason: on **Saturday** the season's numbers are revealed and each team's candidate changes are announced, and on **Sunday** the changes are revealed. Teams grow, get strange, settle grudges and, after three titles, go back into the Great Hopper.

This builds on the current implementation (single server, SQLite, the E11.4 scheduler). The Vercel migration plan is **not** assumed.

---

## 1. Decisions so far

| Topic | Decision |
|---|---|
| Teams | A fixed list of 20 teams in a config file. Same file, same league, after any restart or rebuild. |
| No duplicate sponsors | Each of the 20 teams has a different sponsor (no two Gulp teams). |
| Weekend | Saturday: **the Audit** (stats revealed, candidates announced). Sunday: **the Reveal** (changes applied). |
| Champion | **Best record at Friday's close.** No postseason. |
| Items per team | Every team gets exactly one offseason item, drawn from its 3 Saturday candidates. |
| Candidates | Come from the team's season stats, through a large pool of serious and goofy **categories**. A different subset is drawn each offseason. |
| Grievances | Each team files a Grievance against a division rival. The head-to-head record decides it. **Only the plaintiff** benefits: a winning plaintiff gets a **Settlement** item. |
| Runner-up | Gets the **Grudge** team ability for one season: active only in games against the champion, announced before first pitch. |
| Last place | Gets an **Underdog** team ability for one season that fires only while they're losing. No consolation item. |
| Dynasties | **Three titles in total** (not in a row): the team goes into the Hopper. Its nine players are replaced at random, and boons and upgrades are reset. |
| Returning players | Hoppered players go into the Hopper's pool. **Whenever a new player is generated, there's a small chance a pool player is drawn instead**, for any team (§11.1). |
| Roster churn | Kept low: no item moves players between teams or replaces a player. The only roster change in M5 is a Hopper reset. |
| Removals | **No** automatic removal of bad players. Underdogs and bad players stay. |
| Attribute upgrades | Small, and only for the players an item selects, not everyone. |
| Bloat | Capped (§11). |
| Voting | **None** for now (maybe a later milestone). |
| Stats | Cumulative season stats are **sealed until Saturday** (§5). |
| Taking from others | Items **may steal** from other teams (stats, players, gear), not only copy. |
| Reveal pacing | **Everything at once** on Sunday. |
| Sponsors | The ten invented minor sponsors are fine. |
| Starting data | **A fresh database** seeded with the 20 new teams. The current seeded league isn't carried over. |
| Unread attributes | Decided 2026-11-26. **Clutch** becomes a batter mechanic in pressure plate appearances (E24.1). **Composure** stays a pitcher attribute, with a new pitcher mechanic: **Rattled**, a per-game rattle level that rises with damage and falls with outs, lowering Control and Movement less for high-Composure pitchers (E24.2). **Consistency** becomes a small per-game form spread (E24.3). **Leadership, Stamina and Durability** are never read by the engine, only by abilities that scale with them (E24.4). Boons raise those three only for players holding such an ability. |
| Gear | Some boons are **physical items** (a cybernetic bat, glowing cleats) that players carry, and that can be stolen or crafted (§8.7). |

---

## 2. The weekly cycle (UTC)

```
Mon 00:00 ─────────────── Fri ~18:00 │ Fri → Sat 00:00 │ Sat 00:00     │ Sun 12:00             │ Mon 00:00
Season N: 114 game-days, hourly      │ quiet           │ THE AUDIT     │ THE REVEAL            │ Season N+1
Stats sealed. Standings, results,    │ final standings │ stats unseal, │ every team at once:   │ new schedule,
head-to-head and Grievances visible. │ locked          │ awards,       │ items, Settlements,   │ new Grievances,
Grudge/Underdog abilities active.    │                 │ verdicts,     │ gear moves, team      │ team abilities
                                     │                 │ candidates    │ abilities, Hopper     │ attached
```

- **Friday close:** the last game-day ends at about 18:00, followed by six spare slots. Standings are locked. Champion, runner-up and last place are decided (ties: head-to-head, then a COMMISSIONER coin flip, seeded; run differential stays sealed, so it's not a tiebreaker).
- **Saturday 00:00, the Audit:** all at once. Season stats unseal. The drawn categories and their award winners, Grievance verdicts, the champion's crown count and every team's 3 candidates are published.
- **Sunday, the Reveal:** **everything at once**, at a configurable time (default 12:00 UTC). The Offseason page lists every team's drawn item, Settlement, gear changes and team ability, in standings order from last place to the champion. A champion's third crown, and its Hopper reset, is listed last.
- **Monday 00:00:** the next season starts automatically. It gets new rosters (snapshots of the changed league), a schedule, Grievances and team abilities.

The server runs this cycle as a **crash-safe state machine**: `season_running → season_closed → audited → revealing → revealed → next season`. Each step is idempotent and runs in one transaction, so a restart mid-step resumes cleanly, like E3.4. A **dev cycle config** squeezes everything into minutes (6 teams, 5-minute slots, 2-minute Audit and Reveal) so it can be watched locally.

---

## 3. The persistent league

### 3.1 The config file

`config/league.yaml` defines the league's **starting state and identity**:

```yaml
seed: 20261130            # the league seed: players, parks and every season seed derive from it
leagues:
  - name: Skyline League
    divisions:
      - name: Uptown
        teams:
          - id: aurelian-zephyrs       # stable forever: URLs, history and the DB key on it
            prefix: Aurelian
            mascot: Zephyrs
            sponsor: aurelian           # behind the scenes: colours and park pool only
            park: Cloudtop Park
            colors: ["#9CC9F0", "#D4AF37"]
          # ...
```

- **Players are not in the file.** They're generated from `hash(seed, teamID, lineupSlot)`, so the file stays short and the starting rosters are still fixed.
- **Park physics** come from the seed, constrained to the park name's `fits` (as today).
- **M5 starts from a fresh database** seeded from this file. The current randomly seeded league and its seasons aren't migrated.
- **First boot:** the league is seeded from the file. **Later boots:** the server checks that the DB league matches the file's team IDs. Cosmetic edits (names, colours) are applied; adding, removing or moving teams is refused with a clear error.
- `cmd/seed --league config/league.yaml --dry-run` prints the league.
- `content/names/teams.yaml` and random leagues stay for simcli, tests and calibration.

### 3.2 State and history

- **Current state** lives in the existing league tables: `teams`, `players`, `player_attributes` (already versioned: each upgrade adds a version), `player_pitches`, `player_abilities`.
- **Per-season snapshots** already exist: `roster_entries` and `lineups` per season, and each game's `setup_snapshot` and `hooks`. So old games still replay exactly after the players change.
- **New:** an `offseason_changes` ledger. One row per applied change (season, team, kind, item ID, targets, before/after JSON, reveal order, revealed_at). This ledger is the team and player history pages.
- **Determinism:** with no votes, every offseason is a pure function of (league state, season results, season seed). Rebuilding from the config file and replaying every season reproduces the league, for the same engine version.

### 3.3 Season seeds

Season *N*'s seed = `hash(leagueSeed, N)`. The schedule, Grievance pairings, category draw, candidate picks, Sunday draws and Hopper draws each use their own named stream from it (the E2.1 stream discipline).

---

## 4. The 20 teams (draft, to refine together)

Every team has a **different sponsor**. The six megacorps and four licensed independents keep one flagship team each. Ten new **minor signatories** are invented in the lore's voice (smaller licensed corps; they don't need lore sections, but get a `teams.yaml` entry for colours and parks). Sponsors stay behind the scenes as today; the prefix is the team's public brand.

| League / Division | Team | Sponsor (internal) | Park | Sponsor flavour |
|---|---|---|---|---|
| Skyline / Uptown | Aurelian Zephyrs | Aurelian | Cloudtop Park | "Above It All." |
| Skyline / Uptown | NovaCast Primetimers | NovaCast | Spectacle Stadium | "Stay Tuned. Forever." |
| Skyline / Uptown | Glamwave Sequins | Glamwave *(new)*: fashion | The Runway | "Be Seen. Always." |
| Skyline / Uptown | PingPoint Lag Spikes | PingPoint *(new)*: telecom | The Uplink | "Always Connected. Mostly." |
| Skyline / Uptown | Safe-T Mutual Actuaries | Safe-T Mutual *(new)*: insurance | Premium Park | "You're Covered. Terms Apply." |
| Skyline / Downtown | Synthexa Chimeras | Synthexa | The Greenhouse | "Life, Improved." |
| Skyline / Downtown | Arcadia High Scores | Arcadia *(new)*: arcades and toys | The Arcade | "Insert Coin." |
| Skyline / Downtown | Dreamdeck Snoozers | Dreamdeck *(new)*: sleep pods | The Pillow (dome) | "Rest Is a Subscription." |
| Skyline / Downtown | Litigrate Gavels | Litigrate *(new)*: grievance law | The Courthouse | "Sue Responsibly." |
| Skyline / Downtown | Maglev Commuters | Maglev Transit *(new)*: transit | Terminal Park | "Mind the Gap." |
| Canyon / Uptown | OmniDyne Ironclads | OmniDyne | The Foundry | "Tomorrow, Bolted Down." |
| Canyon / Uptown | Helios Blackout | Helios | The Reactor | "We Keep the Lights On." |
| Canyon / Uptown | Gulp City Snackhawks | Gulp | The Snack Bowl | "Gulp It Down!" |
| Canyon / Uptown | Free Blocks Byte Knights | Byte Knights | The Server Farm | "Honor in the Code." |
| Canyon / Uptown | Junkyard Mongrels | Chrome Mongrels | The Junkyard | "Ride Loud, Steal Bases." |
| Canyon / Downtown | Cathedral Friars | Order of the Horsehide | The Cathedral | "As It Was Played." |
| Canyon / Downtown | Infinite Inning Vigils | Church of the Infinite Inning | Memorial Diamond | "The Game Never Ends." |
| Canyon / Downtown | Deepcore Drillers | Deepcore *(new)*: undercity mining | The Quarry | "Dig Deeper." |
| Canyon / Downtown | Sanitron Scrubbers | Sanitron *(new)*: waste robots | The Compactor | "We'll Take It From Here." |
| Canyon / Downtown | Petronix Robo-Hounds | Petronix *(new)*: robot pets | The Kennel | "Love, Uploaded." |

A dedicated story ("Define the 20 league teams", §15) is where we review names, mascots, parks, colours and divisions together before they're locked in. After launch, IDs never change.

---

## 5. Sealed stats

**During the season (visible):**
- Standings: W, L, PCT, GB, streak, last 10, the **crowns** badge (titles toward the Hopper), and the team ability badge (Grudge / Underdog).
- Results and the schedule; a **head-to-head** record for every pair of teams.
- The **Grievance tracker**: each plaintiff vs its defendant, series score so far.
- Each game: box score, line score, play-by-play, replay. A single game's numbers are part of watching it.
- Career numbers **through last season**.

**Sealed until the Audit (Saturday 00:00):**
- `GET /seasons/{id}/leaders` for the running season returns `sealed` (`{sealed: true, unsealsAt}`).
- Team and player pages: no season lines, no season team totals, no RS/RA. They show *"This season: sealed until the Audit."* (lore flavour: "THE LEDGER IS SEALED.")
- A player's per-game log for the running season (it's the season line in pieces).
- The spray chart's season view (a single game's stays).
- Live game batter and pitcher cards show this game's line and last season's line.

**Computation:** keep computing stats as today (E6.4 end-of-game summaries, E12.1 totals). It's already built and cheap, and the Audit reads it. Only the **API** seals. Someone could add up box scores by hand, and that's accepted.

---

## 6. The Audit (Saturday)

### 6.1 What's published

1. Final standings, champion, runner-up and last place.
2. Every season stat (leaders, lines, team totals).
3. **This week's categories:** 8 drawn from the pool (§7), with the winning team or player of each as an **award**.
4. **Grievance verdicts.**
5. **Each team's 3 candidates**, with why: *"Known for: Most Foul Balls, Most Triples, Fewest Errors."*
6. Crowns: *"Third crown. The Hopper calls."* if it applies. The UI never explains why (lore rule).

### 6.2 Picking candidates

1. Draw **8 categories** from the pool, weighted so roughly half are goofy, with no category repeated from last week.
2. Rank all 20 teams in each drawn category (team totals, or a team's best player for player categories).
3. Each team is **"known for"** its 3 drawn categories with its **best rank** (ties seeded). Every team, even the worst, is relatively good at something.
4. Each "known for" category has **tags**. Draw one eligible item (§8) matching each tag: **3 candidates**, no two the same.
5. **Sunday:** one of the 3 is drawn uniformly at random.

Goofy and "bad" categories mostly map to items that **fix the weakness** (most errors → a fielding item). So stats shape what kind of help a team gets without making strong teams stronger.

---

## 7. The category pool

About 36 to start; 8 drawn each week. **Serious** reward good play; **goofy** reward odd, bad or unlucky play. The award name is public; tags pick items. `†` = needs a new counter in the end-of-game summaries; the rest come from existing tables (`batting_lines`, `pitching_lines`, `fielding_lines`, `standings`, `games`).

| Category | Kind | Award | Tags |
|---|---|---|---|
| Most home runs | serious | The Moonshot Medal | power |
| Highest team batting average | serious | The Contact Lens | contact |
| Most doubles | serious | The Gap Finder | power, contact |
| Most triples | serious | The Three-Bagger Bauble | speed |
| Most stolen bases | serious | The Getaway Car | speed |
| Most walks drawn | serious | The Patience Plaque | eye |
| Fewest batter strikeouts | serious | The Bat-on-Ball Bell | contact |
| Most runs scored | serious | The Scoreboard Operator's Grudge | contact, power |
| Most strikeouts thrown | serious | The Whiff Wreath | pitching |
| Fewest walks allowed | serious | The Strike Zone Deed | control |
| Fewest runs allowed | serious | The Padlock | pitching, defense |
| Fewest errors | serious | The Clean Glove | defense |
| Most double plays turned | serious | The Two-for-One Coupon | defense |
| Most one-run wins | serious | The Nail-Biter Trophy | clutch |
| Longest win streak | serious | The Hot Streak Lamp | team |
| Longest single home run | serious | The Orbital Delivery Award | power |
| Most errors | goofy | The Butterfingers Bucket | defense |
| Most batter strikeouts | goofy | The Air Conditioner | contact, eye |
| Most runners left on base | goofy | The Stranded Motorist | clutch |
| Most hit-by-pitches taken | goofy | The Human Target | toughness |
| Most wild pitches / HBP thrown | goofy | The Loose Cannon | control |
| Most home runs allowed | goofy | The Souvenir Stand | pitching |
| Most times caught stealing | goofy | The Brave Attempt | speed |
| Longest losing streak | goofy | The Rain Cloud (in a city with no rain) | underdog |
| Most extra-inning games | goofy | The Infinite Inning Commendation | stamina, clutch |
| Most walk-off losses | goofy | The Heartbreak Hotel Keycard | clutch, composure |
| Biggest blowout loss | goofy | The Participation Trophy | team |
| Most comeback wins (trailing by 3+) | goofy | The Lazarus Cup | clutch |
| Most foul balls † | goofy | The Almost | contact, eye |
| Most pitches seen † | goofy | The Long Day at the Office | eye |
| Most flyouts to the warning track † | goofy | The So-Close Plaque | power |
| Most bunts | goofy | The Small Ball Society | contact |
| Most sacrifice flies | goofy | The Selfless Sky Award | team |
| Most games decided by exactly 1 run (any result) | goofy | The Photo Finish | clutch |
| Fewest home runs | goofy | The Ground Floor Award | power |
| Most ability triggers | goofy | The Special Effects Budget | oddity |

Tags: `power, contact, eye, speed, defense, pitching, control, clutch, composure, stamina, toughness, team, underdog, oddity`.

---

## 8. Offseason items (the boon pool)

An **item** is one offseason change. Like abilities, items are registered with metadata (id, name, public description, tags, eligibility, kind, internal faction and origin) and are either data (YAML attribute changes) or code (anything that moves players or reads stats). All items are **boons for the receiving team**. Items marked ⚖ also **take** something from another team (decided: stealing is allowed). Thefts target only teams that **finished above** the receiver (or, for Settlements, the defendant), so stealing works as a catch-up mechanic and never hits teams that are already behind.

Selection terms: **"by stats"** uses the season just audited; **random** uses the season's offseason stream; ties are seeded. Attribute points are on the attribute's own scale and are clamped to its max.

### 8.1 Player upgrades

| Item | Effect | Tags | Presenter (internal) |
|---|---|---|---|
| Remedial Batting Clinic | The team's **worst batter by OPS**: Contact +5, Eye +3 | contact, underdog | Order of the Horsehide |
| Limb Lease Program | A random position player: Power +5, ArmStrength +3 | power | OmniDyne |
| Sugar Water Sponsorship | A random player: Speed +5, BaseRunning +2 | speed | Gulp |
| Night-Shift Bulbs | The 2 batters with the most strikeouts: Eye +4, AvoidK +3 | eye, contact | Helios |
| Gene Polish | A random player: +3 to their three lowest attributes | underdog, oddity | Synthexa |
| Laugh-Track Confidence | The player with the most runners left on base: Clutch +8 | clutch | NovaCast |
| Altitude Training | The pitcher: Velocity +4, Composure +2; Stamina +5 if they have a Stamina ability | pitching | Aurelian |
| Monastery Retreat | The pitcher: Control +5, Composure +3 | control | Order of the Horsehide |
| The Glove Blessing | The fielder with the **most errors**: Hands +6, Reaction +2 | defense | Church of the Infinite Inning |
| Patch Notes v2.0 | A random player: +2 to every attribute in one random group (hitting, running, fielding or pitching) | team, oddity | Byte Knights |
| Hover-Hog Tune-Up | The **slowest** player: Speed +6, Stealing +4 | speed, underdog | Chrome Mongrels |
| Sleep Study | The player with the most plate appearances: Consistency +10; whoever has a Durability ability: Durability +5 | stamina | Dreamdeck |
| Premium Coverage | The player hit by the most pitches: Consistency +8, Clutch +4; Durability +5 if they have a Durability ability | toughness | Safe-T Mutual |
| Batting Cage Arcade Pass | Two random batters: Contact +3, Gap +3 | contact, power | Arcadia |
| Deep Core Sample | The batter with the most warning-track flyouts (or random): Power +6 | power | Deepcore |
| Framing Seminar | The catcher: Framing +5, Blocking +3 | pitching, defense | Glamwave |

### 8.2 Abilities

| Item | Effect | Tags |
|---|---|---|
| Capsule Gift | A random player gets a random ability they may roll | oddity |
| Signature Move | The team's **best batter by OPS** gets a batter ability matching their best stat (power → Moonshot/Hydraulic Swing, speed → Speed Demon…) | power, contact, speed |
| Pitcher's Secret | The pitcher gets a random pitcher ability | pitching, control |
| Glove Relic | The fielder with the **fewest** errors gets a fielder ability | defense |
| Heirloom | A random player gets a copy of an ability held by a player from the most recently Hoppered team. Unavailable until the first Hopper | oddity |
| Clutch Inheritance | The player with the most RBIs in one-run games gets Clutch Gene (or a random clutch-tagged ability) | clutch |

### 8.3 Roles and lineup

| Item | Effect | Tags |
|---|---|---|
| Mound Audition | The **position player with the best pitching attributes** becomes the pitcher, and the old pitcher takes their field position. The new pitcher gets a generated repertoire. Only offered if they'd rate higher than the current pitcher | pitching |
| Batting Order Rewrite | The lineup is re-sorted by season OBP (top) and SLG (cleanup), the pitcher included | team, contact |
| Position Swap | The two fielders who'd gain the most fielding rating by swapping positions swap | defense |
| Switch-Hitting Course | The batter with the worst split becomes a switch hitter (`bats: S`) | contact, oddity |
| New Pitch Patent | The pitcher learns a pitch they don't have (grade 45–60) | pitching |
| Pitch Polish | The pitcher's best pitch +6 grade | pitching, control |

### 8.4 Team-wide

| Item | Effect | Tags |
|---|---|---|
| Team-Building Retreat | Everyone: Clutch +2; the pitcher: Composure +3 | team, composure |
| Matching Jackets | Everyone: Consistency +6 | team |
| Commuter Rail Pass | Everyone: BaseRunning +2 | speed, team |
| The Pep Talk Hologram | Everyone: Clutch +2; the captain (highest Leadership with a Leadership ability): Leadership +6 | team, clutch |

### 8.5 Cross-team ⚖

These involve another team, always one that **finished above** the receiver. Gear thefts are in §8.7.

| Item | Effect | Tags |
|---|---|---|
| Talent Subpoena | A random player **copies** one attribute group from the best batter of a team above them (the copy is a boon; the source keeps theirs) | underdog |
| Hostile Takeover (of Stats) ⚖ | A random player **swaps** one attribute group with the best batter on a team above them (the product owner's example) | underdog |

### 8.6 Settlements (Grievance winners only)

A winning plaintiff gets **one extra item** from this pool, on top of its candidate draw. Settlements always involve **the defendant**:

| Item | Effect |
|---|---|
| Damages Awarded | The plaintiff's worst batter copies the defendant's best batter's best attribute (copy, no loss) |
| Injunction | For the next season, the plaintiff's pitcher gets Composure +6 in games against the defendant |
| Punitive Damages ⚖ | One random attribute point transfer: up to 4 points of one attribute from the defendant's best player to the plaintiff's worst |
| Intellectual Property | The plaintiff copies one ability held by a defendant player (to a random eligible player, under the cap) |
| Out-of-Court Settlement | A plain random upgrade from §8.1 |
| Seized Property ⚖ | The plaintiff takes one piece of the defendant's gear (§8.7) |

### 8.7 Gear

**Gear** is a physical item a player carries: a cybernetic bat, a glove that bites, cleats that glow. Unlike an ability, gear is a **thing**. It has a name, it can be seen on the player's page, and it can **move**: it can be stolen, seized in a Settlement, crafted from other gear, or left in the Lost & Found.

**How gear works**

- **Slots:** each player has three: **Bat**, **Glove** and **Kit** (anything worn or carried: cleats, visor, rally cap, arm brace). One piece per slot, so gear is self-capping.
- **Effect:** a piece gives **attribute bonuses while carried**, kept separate from base attributes. Gear bonuses don't count toward the +15 growth cap, but a single piece gives at most +8 in total. A rarer piece may also carry an **ability** (an existing ability ID, under the same rules as abilities).
- **Rarity:**
  - **Standard** (common, about 75% of new pieces): one attribute, +3 to +4. A catalog name and a serial: *Gavel Bat #0117*.
  - **Custom** (rare, about 20%): two attributes, about +6 in total. **Made for one player:** it gets a generated personal name from the player and a word list, e.g. *Hot Sauce's Thunderclap Bat*, and keeps that name if it's stolen ("the stolen Hot Sauce's Thunderclap Bat").
  - **Prototype** (very rare, about 5%): a Custom-sized bonus plus an ability, and a sponsor's model name: *Hover-Cleats MK-II*.
  - **Making Custom and Prototype pieces feel special:** they're listed first in the Reveal with a rarity badge, called out in their own Reveal line (*"A CUSTOM PIECE: the Gulp City Snackhawks' Rex 'The Piston' Calloway receives Hot Sauce's… "*), and the first time they matter in a game, narration mentions them. Rarity weights apply to every gear item, and the Workshop is the only guaranteed way up a rarity.
- **Catalog:** pieces are data in `content/gear/`, each with a public name and description and an internal faction and origin. Each instance gets a **serial name** so a stolen piece can be followed around the league: *"Piston Bat #0042"*.
- **In the game:** a game's `setup_snapshot` records each player's gear, so replays stay exact. Narration sometimes mentions a piece: *"…swinging the Piston Bat."* The lore joke from Article VI works without explanation: *"Bats are not weapons. Even this one."*
- **When a slot is full,** a newly gained piece replaces the weaker one, which goes to the **Lost & Found**.
- **The Lost & Found:** a league-wide pool of gear without an owner: gear replaced in a full slot, plus gear left behind by Hoppered players. Some items draw from it.
- **The Hopper:** when a team is Hoppered, its players' gear goes to the Lost & Found (the new players arrive with empty hands).

**Example pieces** (more in the catalog story)

| Piece | Slot | Rarity | Effect | Internal |
|---|---|---|---|---|
| Piston Bat | Bat | Custom | Power +4, Gap +2 | OmniDyne |
| Living Glove (it bites) | Glove | Custom | Hands +4, Reaction +2 | Synthexa |
| Instant-Replay Visor | Kit | Standard | Eye +4 | NovaCast |
| Hover-Cleats | Kit | Custom | Speed +4, BaseRunning +2 | Aurelian |
| Bottomless Cola Rally Cap | Kit | Prototype | Clutch +4, Contact +2, plus Sugar Rush | Gulp |
| Glow-Cleats | Kit | Standard | Stealing +3 | Helios |
| Firewall Chest Protector | Kit | Standard | Blocking +4 (catchers) | Byte Knights |
| Grandfather's Wooden Bat | Bat | Custom | Contact +4, Consistency +2 | Order of the Horsehide |
| Eternal Rosin Bag | Kit | Standard | Control +4 | Church of the Infinite Inning |
| Chain-Wrapped Bat | Bat | Prototype | Power +5, plus Showboat | Chrome Mongrels |
| Gavel Bat | Bat | Standard | Contact +3 | Litigrate |
| Memory-Foam Mitt | Glove | Standard | Hands +3 | Dreamdeck |
| High-Score Wristbands | Kit | Standard | Gap +3 | Arcadia |
| Robo-Pup Bat Boy | Kit | Custom | BaseRunning +3, Leadership +3 | Petronix |

**Gear items** (added to the item pool and drawn like any other; tag `gear`)

| Item | Effect |
|---|---|
| Equipment Grant | A random player gets a new Standard piece for an empty slot (or one better than what they hold) |
| Sponsor Prototype | A random player gets a Prototype piece |
| The Workshop | **Crafting:** two of the team's pieces are melted into one piece of the next rarity, keeping the better bonuses. The team needs at least two pieces; with fewer it gets an Equipment Grant |
| Custom Fitting | One of the team's pieces is upgraded one rarity |
| Lost & Found Claim | The team claims a random piece from the Lost & Found |
| The Heist ⚖ | A random piece is **stolen** from a team that finished above them and handed to the receiver's player with the weakest gear in that slot |
| Repossession ⚖ | The receiver takes the **best** piece from the team that finished **directly above** them in their division |
| Hand-Me-Down | The team's best-geared player passes one piece to the player with the least gear |

Categories that should lead to gear items: Most ability triggers (oddity), Most foul balls (bats), Most errors (gloves), Most stolen bases (kit), plus a gear tag on a few others.

**Starting gear (decided):** about 10% of generated players start with one Standard piece, so the first Heists have something to steal.

### 8.8 Left out on purpose

- **Replacing a player with a Hopper capsule** (the Comeback Capsule) and **Exchange Program** (players swapping teams): liked, but deferred to keep roster churn and complexity down (§17).
- **Park changes:** park features are scrapped (2026-11-11).
- **Anything that lowers the receiver's own attributes:** boons only.

---

## 9. Grievances

- **On Monday**, each team files a Grievance against **a team in its own division** (about 12–13 games together under the current opponent weights). The pairing is a seeded random cycle within each division, so every team is a plaintiff once and a defendant once, and nobody sues themselves.
- The stakes are generated flavour text from a content file: *"Grievance vs. the Litigrate Gavels: the rights to the color teal."* It never explains, and it names no sponsors.
- **Verdict (Saturday):** the plaintiff wins if it won the head-to-head series. Ties go to the defendant ("dismissed").
- **Plaintiff wins** → one Settlement item (§8.6) on Sunday. Defendant: nothing either way.
- Visible all week on standings and team pages as a running series score.

---

## 10. Team abilities

New concept: an ability attached to a **team for one season**, applying to all nine players. Team abilities don't count toward the per-player cap. They are stored in the season config and written into each game's `hooks` (E8.5), so replays stay exact.

### 10.1 The Grudge (runner-up)

- **Who:** last season's runner-up. Passes to the new runner-up each season (or stays if they're 2nd again).
- **When:** only in games against **last season's champion**.
- **Announcement:** a `team_ability_active` event before first pitch, with a narration line: *"The Helios Blackout haven't forgotten last season. They're out for revenge."*
- **Effect (decided: a fixed boost):** batters get Contact +6 and Clutch +6, the pitcher Composure +6, for the game, whatever the champion's crown count. The numbers get tuned with an A/B run like `simcli abilities`.
- **If the champion is Hoppered:** the team still exists, so the Grudge still applies (against new players: "it's about the jersey").

### 10.2 The Underdog (last place)

- **Who:** last season's last-place team (worst record; ties as in §2).
- **When:** **only while trailing** in the game. Pure in-game state.
- **Pool** (one drawn each season so it varies):
  - *Nothing to Lose:* trailing by 3+, the batting team gets Eye +10 and Contact +5.
  - *Rally Caps:* trailing in the 7th inning or later, Contact +6 and Clutch +10.
  - *Scrappy:* while trailing, Speed +6 and Stealing +8.
  - *Chip on the Shoulder:* while trailing, the pitcher gets Control +6 and Movement +6.
- Announced when it first triggers each game: *"Nothing to lose for the Sanitron Scrubbers."*

### 10.3 Design rule

A team ability reads only the game's own state and last season's results. It never reads the live standings or other games, so every game replays by itself.

---

## 11. Crowns, the Hopper and caps

### 11.1 Crowns

- A title adds a **crown**. The badge shows next to the team everywhere: 👑, 👑👑.
- **Third crown** → at the end of Sunday's Reveal (the final, climactic reveal), the team is **Hoppered**:
  - its nine players go into the **capsule pool** (they keep their attributes and abilities);
  - **nine new players** replace them, through the Hopper Draw below (almost always newly generated);
  - the team keeps its name, park, colours and **all-time titles**; **crowns reset to 0**;
  - the team skips its candidate item that Sunday (the Hopper replaces it);
  - its players' **gear goes to the Lost & Found** (§8.7). The new players arrive empty-handed.
- **The capsule pool:** Hoppered players are kept, marked as in the Hopper, with their attributes, abilities and career history (their gear goes to the Lost & Found).
- **The Hopper Draw:** every time the league needs a new player (in M5, only the nine slots of a Hopper reset; later, Mid-Season Draws too), one function decides who arrives:
  - each slot has a small chance (`hopper.returnChance`, proposed **5%**, about one return every two resets) of drawing a **pool player** instead of generating one;
  - the draw is uniform over the pool, for any team, including a player's old team, excluding players who entered the pool in the same Reveal (no instant bounce-backs);
  - the pitcher slot only draws former pitchers (they have a repertoire). A field slot draws any former position player, who plays the slot's position whatever they played before. As the lore says, the Hopper isn't required to send anyone who looks like the player who left;
  - a drawn player returns **as they left** (attributes, abilities, history; no gear) and leaves the pool;
  - an empty pool, or no eligible player, means a newly generated player.
  - The Reveal calls it out: *"FROM THE HOPPER: Rex 'The Piston' Calloway, last seen with the OmniDyne Ironclads in Season 3."*

### 11.2 Caps

- **Abilities:** at most 3 per player. A 4th replaces the oldest (shown on the Reveal: *"…forgets Night Owl"*).
- **Attribute growth:** at most +15 per attribute above the player's generated value, and never above the attribute's max. An item that would exceed the cap picks another target or another attribute.
- **Pitches:** at most 5 in a repertoire.

### 11.3 Multi-season balance check

Add a simcli/calibration mode that plays **N seasons back to back** in fast mode with the full offseason, reporting:
- league offense per season, compared with the calibration targets;
- how often teams reach 3 crowns and get Hoppered;
- the spread of team quality (is the gap between best and worst growing?);
- how often each item, category and team ability fires.

This becomes the gate for tuning item sizes. It's the multi-season version of E13.

---

## 12. Data model (sketch)

- `league_meta`: league seed, config hash, current season number, cycle state.
- `teams` + `crowns`, `titles` (or derived from a `season_results` table).
- `season_results`: season, team, final rank, W, L, champion / runner-up / last flags.
- `grievances`: season, plaintiff, defendant, stakes text, verdict.
- `offseason_categories`: season, category ID, award winner.
- `offseason_candidates`: season, team, slot 1–3, item ID, targets, reason category.
- `offseason_changes`: the ledger (§3.2), including Settlements, team abilities and Hopper events, with `reveal_at`.
- `capsule_pool`: player, left team, season, reason.
- `player_abilities` + `acquired_season`, `source` (generated / item ID) for "forgets the oldest" and history.
- Seasons gain a `number` and a link to the previous season.
- `gear_types`: loaded from `content/gear/` (like `abilities`).
- `gear`: one row per piece: serial, type, rarity, bonuses JSON, optional ability; `holder_player_id` (NULL = in the Lost & Found), `slot`, `acquired_season`, `source`.
- Gear moves are recorded in `offseason_changes`, so a piece's history (made, stolen, crafted, lost) can be read back.

---

## 13. UI (static pages, no animations)

- **Offseason page** (`/offseason`, the home page's focus over the weekend): Saturday's Audit (awards, verdicts, candidates per team), then Sunday's Reveal, published all at once and listed from last place to the champion (Hopper last).
- **History page:** champions per season, crowns, Hopper events, records.
- **Standings:** crowns badges, team ability badge, Grievance column, head-to-head matrix.
- **Team page:** crowns and titles, the current team ability and Grievance, offseason history (the ledger), all-time record, the sealed season block.
- **Player page:** career lines by season and team, ability and upgrade history ("Season 3: Remedial Batting Clinic, Contact +5"), Hopper history, and **gear** (three slots, each piece's name, rarity, effect and where it came from: "stolen from the Helios Blackout, Season 4").
- **Gear page** (`/gear/{serial}`): a piece's history, and the Lost & Found list.
- **Live game:** the Grudge pre-game banner line, Underdog trigger lines in the feed.
- **Admin:** cycle status, a "run next step now" control (dev only), and failed-step reporting.

All of it follows the existing rules: pointer cursor on clickables, no tall side panels.

---

## 14. Narration and lore

**Narration** (one neutral voice, reference but never explain):
- Grudge pre-game lines, Underdog trigger lines.
- Crown references: "the two-time champion Ironclads".
- Hopper resets: "nine brand-new faces in Ironclads grey today".
- Returns: "back from the Hopper, now in Snoozers lavender".
- Occasional gear mentions: "…swinging the Piston Bat", "the stolen Hover-Cleats are paying off".
- Offseason copy for the Audit and Reveal: "THE LEDGER IS SEALED." / "THE ACCORDS ARE OBSERVED."

**Lore updates** ([lore.md](lore.md)):
- §2.6: the Shuffle happened **once** (the Founding Shuffle). Since then the Hopper takes only dynasties ("the third crown") and (later) exiles, and now and then sends an old face back out.
- §3.1: Stakes per game are joined by a season **Grievance**, decided on Saturday ("the Audit"), with Settlements paid on Sunday ("the Reveal").
- §3.4: Article III revised; a new Article for the third crown. Name and slogan only in-game.
- §3.1: the **Diamond Scepter** stays (decided): the best record wins it, along with a seat at the head of the Accord Table and the right to choose the official colour of next season's sky. In-game: the Reveal announces *"Next season's sky: Warning-Light Red"*, drawn from the champion's colours, and the site shows it as text all next season. There are no Accord Series games; the name refers to the regular season.
- New minor signatories (§4) get a short paragraph each in the lore (behind the scenes).

**Backlog README:**
- Working assumption 1: weekends are now defined.
- Working assumption 3 (no progression) is replaced by this plan.

---

## 15. Epics and stories

The stories were written 2026-11-26; the index is in [stories/README.md](stories/README.md) (M5). E15 is skipped (reserved by the abandoned Vercel plan).

| Epic | Stories |
|---|---|
| **E16 Persistent League Foundation** | E16.1 The 20 league teams (review together) · E16.2 Seed the league from the config file · E16.3 Season numbers and the next season · E16.4 The weekly cycle · E16.5 Dev cycle and admin controls |
| **E17 Sealed Stats** | E17.1 Seal season stats in the API · E17.2 Head-to-head records · E17.3 Sealed stats in the UI and career lines |
| **E18 The Audit** | E18.1 New end-of-game counters · E18.2 Close the season · E18.3 The category pool · E18.4 The Audit: awards and candidates |
| **E19 Offseason Items** | E19.1 The item registry · E19.2 Upgrade and team-wide items · E19.3 Ability items · E19.4 Role, lineup and pitch items · E19.5 Cross-team items · E19.6 The Reveal |
| **E20 Gear** | E20.1 Gear: catalog, slots and play · E20.2 Gear items · E20.3 Gear in the UI and narration |
| **E21 Grievances & Team Abilities** | E21.1 Grievances · E21.2 Verdicts and Settlements · E21.3 Team abilities · E21.4 The Grudge · E21.5 The Underdog |
| **E22 Crowns & the Hopper** | E22.1 The Hopper reset and the Hopper Draw · E22.2 Multi-season balance report |
| **E24 Pressure & Form** (engine) | E24.1 Clutch in pressure situations · E24.2 Composure: Rattled · E24.3 Consistency: daily form · E24.4 Ability-scaled attributes (Leadership, Stamina, Durability) · E24.5 Abilities that scale with Leadership, Stamina and Durability |
| **E23 Persistent League UI & Lore** | E23.1 The Offseason page · E23.2 The History page · E23.3 Badges, ledgers and history · E23.4 Persistent league narration · E23.5 Lore and docs |

---

## 16. Open questions

None right now. New ones go here as stories get written.

**Decided 2026-11-26:**
- Stealing from other teams is allowed.
- The Reveal is published all at once, at Sunday 12:00 UTC.
- The new sponsors are fine.
- M5 starts from a fresh database.
- Gear is part of M5, with rarities, and Custom pieces should feel special.
- The Grudge is a fixed boost.
- A Hoppered team gets nine newly generated players. Old players stay in the pool and any team may draw them later.
- The attribute cap is +15 over generated.
- About 10% of players start with one Standard piece.
- The 20 teams get reviewed in story A1.
- The Diamond Scepter and sky-colour lore stay.
- No Comeback Capsule item and no items that move players between teams in M5.
- Hoppered players go into the pool. Every newly needed player has a small chance (about 5%) of being drawn from it instead, for any team.

## 17. Out of scope for M5

**Later milestone candidate: roster churn ("Sent Away").** These ideas fit together, so they're better built as one milestone:
- **Sent Away events:** after a game ends, a specific event sends a player to one of the lore §3.5 destinations (the Gulp Lunar Call Center, the Synthexa "Wellness Retreat", the OmniDyne Recalibration Bay…), temporarily, for a number of games or until recalled. A Mid-Season Draw fills the spot before the next first pitch. They're only lore today: no triggers, events or code exist, and the triggers are still undecided.
- **Recalls:** the sent-away player returns, possibly changed by the trip (lore: "glowing freckles", "very shiny"). This fits the boons-only rule as an upgrade.
- **The Comeback Capsule** as a boon (a deliberate swap). Pool returns through the Hopper Draw are already in M5.
- **Exchange Program:** players swapping teams.

- Fan voting (maybe a later milestone).
- Automatic player removal.
- Postseason games.
- The Vercel/Turso migration.
- Park features.
- Aging and injuries.
