# E1.7 — Lore-aligned generated names (teams, parks, leagues, players)

| Field | Value |
|---|---|
| **Epic** | E1 — Domain Model & Data Generation |
| **Milestone** | M4 |
| **Points** | 5 |
| **Depends on** | E1.3, E1.4, E1.5, E4b.1 (all Done) |
| **Blocks** | — |
| **Plan refs** | [lore.md](../lore.md) §2.6, §3.1, §4, §5, §7.1, §8.2, §9, §12; README working assumptions 4, 6, 15 |
| **Area** | backend, content |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5 (E16.1): `teams.yaml` gains ten sponsors of a new `kind: minor`. Dealing and the single-team draw skip them, so random leagues are unchanged.

## User story

As a fan, I want the teams, ballparks, leagues and players to sound like they belong to the world of the Sprawl (the *OmniDyne Ironclads* playing at *The Foundry*, a shortstop called Rex "Hot Sauce" Voltz) instead of real-world cities and generic names, so that the league feels like the goofy corporate-cartoon world the game is built on.

## Context

**Revised 2026-11-19 (implemented):** differences from the text below.
- **Park names may be up to 30 characters** (prefixes and mascots stay at 20). The lore's own *Gulp Field at MegaMart Plaza* is 28, and park names aren't part of a team's name.
- **NovaCast prefix "Channel Zero" became "JumboTron"** (another NovaCast subsidiary, lore §4.3): "Channel Zero" shares a word with the lore mascot *Channel Surfers*, which the loader rejects.
- **Nicknames.** "The Duchess's Mistake" (lore §8.2) is left out: 21 characters, over the 18 limit. "Ace" and "Tank" aren't nicknames because they are also first names. Real-world references were avoided (no "Kung-Fu Grip", "Bam-Bam"). Two person-only banned words were added beyond the story's list: Knuckle and Bunt (Sister Knuckle, Brother Bunt, lore §5.2).
- **First names** were rewritten rather than kept: the old list was all men's names and included one that points at a famous player. The new list has 210 names, all genders, plus retro action-figure names.
- **The fallback `game_start` line has no place:** "The {{.Home.Name}} host the {{.Away.Name}} tonight." Fallbacks fire in any situation, so they don't depend on a park name. The other six place lines use `{{.Home.Park}}`.
- **"Only text changed" is a test**, `TestNamesNeverMoveAnything`: three leagues (20 teams normal, 30 spread, 6 calibration) with every name blanked, recorded from the generator before this story (its own commit) and unchanged after. The gen goldens changed only in `city`, `name`, `abbrev`, `colors`, park `name` and player names; the engine goldens only in `parkName`, `displayName` and `shortName`; the narration golden only in names (same template picked for every line). `make calibrate-smoke` prints exactly what it printed on `main`.
- **`GeneratedLeague.Sponsors`** (`json:"-"`) carries the sponsor keys for the seed dry run and tests; `seed --dry-run` prints the teams, their parks and sponsor counts (`gen.TeamsReport`).
- **Capacity is 64 teams** (the mascot count); 70 fails with an error.
- **Web test fixtures** (`leagueFixtures.ts` and friends) still use the old invented names. Only `web/src/test/fixtures/game.ndjson` was regenerated (`go test ./internal/games -run TestWebFixture -update`), because a test requires it. Renaming the others would only churn assertions, and the unmerged E12.4 branch touches the same files.

Generation today (E1.3, E1.4) draws from real-world-flavoured lists in `content/names/`:

| File | Used for | Today |
|---|---|---|
| `cities.txt` | `Team.City`; the abbreviation is its first 3 letters | 50 real cities (Amsterdam, Austin…) |
| `teams.txt` | `Team.Name` (the mascot) | 49 generic mascots (Anchors, Badgers…) |
| `first.txt`, `last.txt` | player names | real-world first and last names |
| `nicknames.txt` | `Player.Nickname`, 10% of players (`gen.Config.NicknameRate`) | generic (Ace, Bam-Bam…) |
| hard-coded in `internal/domain/gen/park.go` | `Park.Name` = `<City> Park/Field/Stadium` | "Austin Field" |
| hard-coded in `internal/domain/gen/league.go` | league names `Atlantic League`, `Pacific League`…; divisions East/West… | |
| hard-coded in `internal/domain/gen/team.go` | `teamColors`, one palette for everyone | |

This story replaces all of that with content that follows [lore.md](../lore.md). **Read lore.md §2.6, §3.1, §4 (the six megacorps), §5 (the independent factions), §8.2 (naming) and §9 (stadiums) before you start.** The tone is 1980s–90s Saturday-morning cartoon: earnest, branded, chrome and neon (lore §0.1–0.2). No real-world brands, people or teams.

### Product decisions (already made: don't reopen them)

1. **A team's name is `<prefix> <mascot>`, and the prefix is a mix** (user decision, 2026-11-19). Each team draws a **sponsor** (a megacorp or a licensed independent faction), then a prefix from that sponsor's list, which mixes the brand itself, its subsidiaries and its home districts, and a mascot from the sponsor's mascots. Examples: *OmniDyne Ironclads*, *Forge-Tek Smelters*, *Rustline Riveters*, *Gulp City Snackhawks*, *Gridwatch Linemen*.
2. **The prefix stays in the existing `City` field** (Go `domain.Team.City`, column `teams.city`, JSON `city`). No rename: it touches the schema, sqlc, every DTO and the web types for no user-visible gain. Its meaning changes from "a city" to "the first part of the team's name: a sponsor, subsidiary or district". Document that in the code comment and `docs/api.md`.
3. **The sponsor is behind-the-scenes data** (README assumption 15). It is a generation-time choice only: **not** stored on `domain.Team`, not in the DB, the API, events or the UI. The public names (team, park) may carry a brand, because that is the team's in-world name, but nothing ever says "sponsor: OmniDyne" or "faction: …". The `seed --dry-run` report (CLI, developers only) may print sponsor counts.
4. **Players are not tied to their team's sponsor.** The Great Hopper assigns players to teams completely at random (lore §2.6), so a player's name never depends on the team, and an OmniDyne team may field a Gulp fry cook. Name pools are shared by everyone.
5. **No lore character names** in team, park or player names (README assumption 6: narration names no lore characters). Two lists, matched as whole words, case-insensitive, and enforced by a test (see Acceptance criteria):
   - **Never, in any generated name** (team prefix, mascot, park, league, division, first name, last name, nickname): Kragg, Hydraulix, Splice, Gnash, Vexa, Spectrum, Aurel, Cirrus, Vane, Stratos, Gulpman, Gulpy, Overseer, Ampère, Kernel, Fungo, Segfault, Whiskers, Tusk, Throttle, Malarkey, Rivetti.
   - **Never as a first or last name** (fine in places, mascots and nicknames): Rivet, Volume, Marge, Pixel, Brisket, Sevens, Firewall, Brownout, Knuckle, Bunt. So *Rivet City*, the *Firewalls* and the nickname "Brownout" are fine; a player called Pixel or Sam Brisket is not. (Lore §8.2 suggests Kragg and Brisket as surnames; they are excluded here because they are characters.)
6. **Parks keep their physics.** Park names are matched to the park's existing random wind profile (a dome gets a dome-like name, the most exposed parks can be *Cloudtop Park*), but the physics distribution (fences, factors, dome, wind) is **unchanged** and still random (memory: no stadium features; parks keep the existing knobs). Names follow physics, never the other way round.
7. **Same seed, same everything except text.** For a given seed, ratings, positions, hands, traits, repertoires, abilities, batting orders and park physics must be byte-identical to today. Only names, abbreviations and colours change. Calibration (`make calibrate-smoke`, all-average players, neutral parks) is untouched.

### How generation works today (read the code)

- `internal/domain/gen/names.go`: `Names{First, Last, Nicknames, Cities, Teams}` loaded by `LoadNames(dir)` from the `.txt` files (comments with `#`; file order matters because picks are by index).
- `internal/domain/gen/team.go`: `TeamGenerator.Team()` calls `identity(stream("identity"), &t)` (city, name, abbreviation, colours), then `park(stream("park"), t.City)`, then 9 players, then shuffles the lineup. `pickUnique` probes forward for unused entries; `abbrev` derives a 3-letter code from the city.
- `internal/domain/gen/park.go`: `park()` **first** draws `r.IntN(len(parkSuffixes))` for the name, then the fences, factors and wind (`parkWind` picks one of the profiles `dome`, `sheltered`, `open`, `gusty`, `exposed`). `NeutralPark(name)` is the calibration park.
- `internal/domain/gen/player.go`: `names(g.stream(n, "names"), &p)` already has its own stream, so changing name lists never moves a rating.
- `internal/domain/gen/league.go`: `GenerateLeague` builds leagues, divisions and `opts.Teams` teams (`tg.Team()` one at a time), and checks there are enough cities and nicknames.
- Readers of the names: `cmd/seed`, `cmd/simcli` (`game`, `calibrate`), `internal/store/storetest/games.go` (loads the real `content/names`), `internal/narration/data.go` (`Team{City, Name, Abbrev}`), `internal/engine/game.go` (display name `First "Nick" Last`, short name = nickname or last name), the API DTOs and the web.
- Narration treats `City` as a place in 7 lines: `content/narration/gameflow.yaml` lines 12, 13, 15, 16, 82, 83 and `content/narration/fallback.yaml` line 9 ("Welcome to {{.Home.City}}, where the…", "72 degrees in {{.Home.City}}", "A final from {{.Home.City}}"). With prefixes like *Forge-Tek*, those read wrong and must change (Scope, Narration).

## Scope

### 1. Team content: `content/names/teams.yaml` (replaces `cities.txt` and `teams.txt`)

A YAML file loaded by `gen.LoadNames` with unknown keys rejected (match how `content/abilities` and `content/flavor` are loaded and validated). Suggested shape:

```yaml
# Sponsors of Accord League teams (lore §3.1, §4, §5). Behind-the-scenes data:
# the sponsor key never leaves the generator. Order matters (picks are by
# index): editing this file renames newly generated teams.
leagues: [Skyline League, Canyon League, Street League, Undercity League]
divisions:
  1: [""]
  2: [Uptown, Downtown]
  3: [Uptown, Midtown, Downtown]
  4: [Uptown, Downtown, Eastside, Westside]
neutralPark: Accord Field
parkTemplates:            # fallback when a sponsor has no unused park that fits
  dome: "{prefix} Dome"
  sheltered: "{prefix} Yard"
  open: "{prefix} Field"
  gusty: "{prefix} Park"
  exposed: "{prefix} Skypark"
sponsors:
  - key: omnidyne
    kind: corp            # corp | independent
    prefixes: [OmniDyne, Forge-Tek, Rustline, Rivet City]
    mascots: [Ironclads, Juggernauts, Piston Pounders, Riveters, Smelters, Steel Fists, Hammerheads, Gearbreakers]
    colors: ["#4A4F55", "#D7262E", "#1C1F22"]
    parks:
      - {name: The Foundry, fits: [open, gusty, exposed]}
      - ...
```

**The content to ship** (from lore §4–§5, §9; you may add entries in the same voice, but keep every entry below):

| Sponsor (key, kind) | Prefixes | Mascots | Colours (primary first) | Parks (name: fits) |
|---|---|---|---|---|
| `omnidyne`, corp (lore §4.1) | OmniDyne, Forge-Tek, Rustline, Rivet City | Ironclads, Juggernauts, Piston Pounders, Riveters, Smelters, Steel Fists, Hammerheads, Gearbreakers | gunmetal `#4A4F55`, warning red `#D7262E`, black `#1C1F22` | The Foundry: open, gusty, exposed · Forge-Tek Yards: sheltered, open, gusty · Rivet Park: sheltered, open · The Kiln: dome |
| `synthexa`, corp (§4.2) | Synthexa, VitaOoze, Greenbelt | Splicers, Mutagens, Helix, Greenhouse Gators, Petri Dishes, Hybrids, Chimeras, Lab Rats | lime `#8BD52A`, lab white `#F5F7F2`, purple `#6B2FA0` | The Greenhouse: dome · The Bio-Dome: dome · Helix Garden: sheltered, open · Petri Park: open, gusty |
| `novacast`, corp (§4.3) | NovaCast, SSN, Channel Zero, Broadcast Row, Holo-Hype | Spectacles, Primetimers, Ratings, Broadcasters, Highlights, Static Kings, Channel Surfers, Reruns | magenta `#E0218A`, cyan `#00B7EB`, static white `#F4F4F4` | Spectacle Stadium: dome · The Soundstage: dome · Starlight Studios Park: sheltered, open · Section 404 Park: open, gusty |
| `aurelian`, corp (§4.4) | Aurelian, Orbital, Heights, Skyline | Skyward, Zephyrs, Cloudkings, Gold Wings, Ascendants, High Society, Jet Set, Hover-Yachts | sky blue `#9CC9F0`, gold `#D4AF37`, white `#FFFFFF` | Cloudtop Park: exposed · Skyline Terrace: gusty, exposed · Goldwing Field: open, gusty · The Pavilion: sheltered · The Orbital Atrium: dome |
| `gulp`, corp (§4.5) | Gulp, Gulp City, MegaMart, Gulp Express | Snackhawks, Nacho Kings, Colas, Franks, Big Gulps, Meatballs, Crew, Combo Meals | ketchup `#C8102E`, mustard `#FFC72C`, cola `#4E2A1E` | The Snack Bowl: sheltered, open · Gulp Field at MegaMart Plaza: open, gusty · The Pipeline: sheltered, open, gusty · The Lunchbox: dome |
| `helios`, corp (§4.6) | Helios, Gridwatch, Solaris, Gridiron | Blackout, Surge, Voltage, Neon Knights, Linemen, Live Wires, Generators, Static Shock | midnight navy `#14213D`, sodium orange `#F28C28`, electric yellow `#FFE500` | The Reactor: gusty, exposed · The Grid: open, gusty · Neon Stadium: sheltered, open · The Dynamo: dome |
| `byteknights`, independent (§5.1) | Free Blocks, Cursor | Byte Knights, Paladins, Firewalls, Modems | chrome blue `#2F6DB5`, silver `#C0C7CE` | The Server Farm: dome, sheltered · Free Blocks Field: open, gusty |
| `horsehide`, independent (§5.2) | Cathedral, Horsehide | Friars, Flannels, Pinstripes, Monks | flannel grey `#8A8D8F`, pinstripe navy `#1F2A44` | The Cathedral: dome (underground, so no wind, lore §9.8) |
| `church`, independent (§5.6) | Infinite Inning, Eternal Game | Ushers, Extra Innings, Stretchers, Vigils | stadium white `#F5F5F0`, infield orange `#C1652F` | Memorial Diamond: sheltered, open, gusty |
| `mongrels`, independent (§5.5) | Junkyard, Sky-Highway | Mongrels, Hover-Hogs, Road Dogs, Burnouts | chrome `#A8A9AD`, flame `#E25822`, black `#111111` | The Junkyard: open, gusty, exposed |

Not sponsors, on purpose: the **Runoffs** (the Underleague is illegal and unlicensed; a legal team is their unmet goal, lore §5.4), the **Null Pointers** (no plan, no licence), the **Phreak Show** (they rig games; the COMMISSIONER would never license them) and the **Bleacher Battalions** (fans, not owners). Their flavour reaches the game through abilities and flavor events, not teams.

**Content rules, validated when loading** (`gen.LoadNames` returns an error naming the file, sponsor and entry):

- Every sponsor has at least 2 prefixes, at least 4 mascots (corps: at least 8), at least 2 colours, and at least 1 park. Colours are `#rrggbb`. `kind` is `corp` or `independent`. Keys are unique.
- At least 6 corps (the deck below relies on it).
- A prefix and a mascot of the same sponsor never share a whole word, case-insensitive (so no "Ironclad Ironclads"; *Rivet City Riveters* is fine because "Rivet" ≠ "Riveters"). Check every pair.
- Mascots are unique across all sponsors; park names are unique across all sponsors.
- Prefixes, mascots and park names are printable, contain no `"`, and are at most 20 characters each, so a full team name `<prefix> <mascot>` is at most 41 characters. Prefixes contain at least one ASCII letter (abbreviations need them).
- `fits` values are from `dome, sheltered, open, gusty, exposed`. Every profile has a template in `parkTemplates`, each containing `{prefix}`.
- No banned lore character word (decision 5) appears as a whole word in any prefix, mascot or park name.

### 2. Team identity: `internal/domain/gen/team.go`

- **Choosing sponsors: the deck.** `GenerateLeague` knows the team count `n`, so it deals sponsors from a generator-level stream (`rng` stream `"sponsors"` derived from the seed, not any team's stream):
  1. With `n ≥ 6`, the first 6 picks are the six corps in a shuffled order: every megacorp has at least one team.
  2. The rest come from a shuffled deck of `ceil(n/6)` copies of each corp, minus the copy each already used, plus one copy of each independent. Take cards in order.
  3. With `n < 6`, deal `n` corps from the shuffled corps (no independents).
  4. If a sponsor's mascots are used up (or prefix × mascot combinations), skip to the next card.

  For 20 teams that gives every corp 2–4 teams and about 2–3 independent teams; for 6 teams exactly one team per corp. Pass the dealt sponsor to `Team()` (e.g. a new `TeamOptions.Sponsor` index). A standalone `Team()` call without one (simcli `game`, tests) draws a sponsor with weights corp 1.0, independent 0.25 from the team's identity stream.
- **Name.** Prefix uniformly from the sponsor's prefixes, mascot uniformly from its **unused** mascots (mascots are unique in the league). Draw from the team's existing `"identity"` stream.
- **Abbreviation** (3 letters A–Z, unique in the league: `teams.abbrev` is `UNIQUE`). Candidates in order, the first unused wins:
  1. initials of the prefix's words, splitting on spaces, hyphens and camel-case humps (*OmniDyne* → O, D; *Gulp City* → G, C; *Forge-Tek* → F, T; *SSN* → S, S, N; *Helios* → H), followed by the mascot's initials, cut to 3 (*OmniDyne Ironclads* → ODI, *Gulp City Snackhawks* → GCS, *Forge-Tek Smelters* → FTS);
  2. if that gives fewer than 3 letters, pad with the mascot's following letters (*Helios Blackout* → H + B + L = HBL, *Gridwatch Linemen* → GLI, *Gulp Franks* → GFR);
  3. then the existing fallback (first letter plus later letters of prefix+mascot, in order).
  Accents and non-letters are dropped (`É` → skip, or transliterate; any deterministic rule is fine).
- **Colours.** Primary uniformly from the sponsor's colours, secondary uniformly from the others (so a team never has two equal colours). Two teams of the same sponsor may share colours. Remove the global `teamColors` palette.

### 3. Parks: `internal/domain/gen/park.go`

- Physics unchanged (decision 7). The name is chosen **after** the physics, from a new stream (`stream("parkname")`), so it can depend on the drawn profile. To keep every later draw of the `"park"` stream where it is today, **keep the old first draw** `r.IntN(3)` as a discarded draw with a comment saying why (E1.7: park physics for a seed must not change). Have `parkWind` (or `park`) also return the profile name.
- Name: uniformly from the sponsor's parks whose `fits` include the profile and which no other team in the league has; if none, the profile's template with the team's prefix (*Rustline Field*, *Gulp City Dome*); if that is taken too, add a numeral (*Rustline Field II*). Park names are unique in a league.
- `NeutralPark` (calibration, `--mode average`): every neutral park is named `neutralPark` from the YAML ("Accord Field", lore §9.1: the symmetrical neutral park). Sharing one name is fine; it's the neutral ground.

### 4. Leagues and divisions: `internal/domain/gen/league.go`

- League names from `leagues` in the YAML (the four layers of the Sprawl, lore §7.1: Skyline, Canyon, Street, Undercity); beyond the list, `League N` as today.
- Division names from `divisions` (Uptown/Downtown…); other counts are numbered as today. Divisions are not named after corporate Zones (Rustline, Greenbelt…): teams land in divisions by order, so a zone name would imply an affiliation that isn't there.
- The capacity check changes: a league needs at most as many teams as there are mascots in total, and the deck must be able to deal `n` (error, e.g. `gen: 70 teams need more mascots than content/names/teams.yaml has (64)`). The current content supports at least 48 teams; test 6, 20, 30 and 48.

### 5. Player names: `content/names/first.txt`, `last.txt`, `nicknames.txt`

Lore §8.2: *"Players should sound like action figures. Mix real-sounding first names with punchy surnames and, often, a nickname."* Keep the file formats (one per line, `#` comments, order matters).

- **`first.txt`**: real-sounding first names, all genders, many cultures (the current list is a fine base), plus about 40 retro action-figure names: Rex, Dash, Chip, Duke, Roxy, Jett, Ace, Blaze, Lance, Brick, Max, Vic, Dutch, Tank, Sly, Nova, Zara, Cass, Trixie, Gus, Ike, Moe, Lola, Dot, Sonny, Buck, Rocco… At least 180 names. No famous athletes' full names may come out of a first × last pair you'd recognise; use judgement.
- **`last.txt`**: **replace** the real surnames with punchy invented ones, about 220, balanced across the lore's categories (group them under `#` comments):
  - hard consonants: Stryker, Voltz, Brax, Dagger, Riggs, Krunch, Thorne, Kade, Rax, Grint, Slade, Brock, Krull, Torque…
  - tech: Byteman, Circuit, Diode, Gearhart, Router, Cathode, Transistor, Bitwell, Datastrom, Socket…
  - food (Gulp-flavoured): Mustard, Pickles, Saltine, McNugget, Pretzel, Gravy, Crouton, Nachez, Sprinkles, Fritter…
  - nature and mutant: Fang, Gator, Moth, Hornbill, Mantis, Badgerly, Clawson, Scales, Quill, Talon…
  - ritzy (Aurelian): Vandersky, Goldwing, St. Cloud, Highcastle, Featherstone, Ascot, Silverspire, Montclair…
  - neon and grid: Neonowski, Sparks, Ampley, Wattson, Glowman, Flicker, Kilowatt…
  - a few ordinary-sounding ones for contrast (Miller, Okafor, Silva), at most 20%.
  At least 200 entries, no duplicates, no banned word (decision 5). Surnames may repeat a team mascot's theme; that's fine (the Hopper is random).
- **`nicknames.txt`**: **replace** with about 80, in the voice of §8.2: "The Piston", "Hot Sauce", "Two-Step", "Static", "Brownout", "Moonshot", "Big Gulp", "Old Flannel", "Turbo", "Sky Daddy", "The Duchess's Mistake", plus your own (toy features, slang from §7.8, faction gear): "Buffet Tier", "Repo", "Iron Arm", "Seven-Seven", "Hopper Luck", "Kilowatt", "Chrome Dome", "The Firewall", "Breakfast Soup", "Overclock", "Cheese Flood"… (no real-world brands, people, films or songs). **At most 18 characters**: the nickname is the player's short name in narration and on Live Board tiles (`internal/engine/game.go`: short = nickname). No `"` characters. Each must read as a sentence subject ("Hot Sauce grounds out to short").
- **`gen.DefaultConfig`**: `NicknameRate` 0.10 → **0.30** ("often a nickname"). Names have their own stream, so this changes no rating.

### 6. Narration: the place lines

`City` is no longer a place. Give narration the park and rewrite the 7 lines to use it:

- `internal/narration/data.go`: `type Team struct{ City, Name, Abbrev, Park string }`, filled from `t.Park.Name` in `NewDirectory`. Add `Park` wherever narration's template field schema or lint lists team fields (check `internal/narration/tagschema.go` and the template validation tests).
- `content/narration/gameflow.yaml` and `fallback.yaml`, for example:
  - "Welcome to {{.Home.Park}}, where the {{.Home.Name}} host the {{.Away.Name}}."
  - "It's a night in the Sprawl, and the {{.Away.Name}} have come to {{.Home.Park}} to face the {{.Home.Name}}."
  - "72 degrees at {{.Home.Park}}, as always, and the {{.Home.Name}} are ready for the {{.Away.Name}}."
  - "Time for baseball: the {{.Away.Name}} against the {{.Home.Name}} at {{.Home.Park}}."
  - "All done at {{.Home.Park}}: the {{.Winner.Name}} get the win."
  - "A final from {{.Home.Park}}. {{.Away.Abbrev}} {{.Score.Away}}, {{.Home.Abbrev}} {{.Score.Home}}."
  Park names keep their capital "The" mid-sentence ("Welcome to The Foundry"): they are proper names. Keep the neutral voice (README assumption 6).
- Grep all of `content/narration` for other `.City` uses and judge each. Lines that use `{{.X.Name}}` with plural verbs ("the {{.Winner.Name}} win") stay: singular mascots such as *Blackout*, *Helix* or *Crew* take plural verbs like real club names do ("the Blackout win").
- Bump the narration version if the package has one, and update the golden file on purpose (`go test ./internal/narration -run Golden -update`), reviewing the diff.

### 7. Everything that reads the names

- `cmd/seed`: works unchanged through `gen.LoadNames`; the dry-run report (`internal/domain/gen/report.go`) gains sponsor counts and a few sample team and park names.
- `cmd/simcli`, `internal/store/storetest` and `internal/engine/enginetest`: check they still build and pass. `enginetest/setup.go` and `internal/domain/fixtures_test.go` hard-code "Barcelona"-style fixtures; switch them to lore-style names (any, e.g. *OmniDyne Ironclads* at *The Foundry*) so examples in test output match the world. Engine goldens must not change apart from those names.
- Web test fixtures (`web/src/test/teamFixtures.ts`, `leagueFixtures.ts`, `web/src/types/game.ts` doc examples, the specs that assert "Barcelona Comets") may stay invented, but update them to lore-style names for consistency. Assertions change with them.
- Existing databases keep their old names until reseeded. Document: `go run ./cmd/seed --reset` (then `make season`) to get a lore league. No data migration.

### 8. Docs

- New `docs/generation.md`: what is generated and from which files; the `teams.yaml` format and validation rules; the sponsor deck; abbreviations; park naming by profile; the "names never move a rating" guarantee; the banned-word list; how to add a sponsor, mascot or park.
- `docs/api.md`: in `TeamRef`, say that `city` is the first part of the team's name (a sponsor, subsidiary or district), shown before `name`.
- `cmd/simcli/README.md` (the "Files in `content/names`" row) and `stories/README.md` working assumptions: add one line under assumption 15 that generated names follow lore.md (E1.7).

## Out of scope

- Renaming the `City` field, column or JSON key (decision 2).
- Storing or exposing a team's sponsor or a player's origin (decision 3).
- Any change to park physics, park features or home-field effects (decision 6; memory: no stadium features).
- Tying player ratings, abilities or names to a team or faction: generation stays fully random (README assumption 4).
- Season names ("Demo Season", "Exhibition") and season IDs. The lore's "Season 63 of the Accords" could be a later story.
- Renaming teams in existing databases.
- New narration lines beyond the place lines (lore hints in narration are E4b's area).

## Technical notes

- **Determinism.** Same seed → same league, byte for byte, as before this story except for: `city`, `name`, `abbrev`, `colors`, `park.name`, league and division names, and player `firstName`, `lastName`, `nickname`. The golden files `internal/domain/gen/testdata/team_seed7.golden.json` and `players_seed42.golden.json` show exactly that when regenerated with `-update`. Review the diff field by field; anything else changing is a bug (most likely a moved draw in the park stream).
- **Map order.** Load the YAML into slices, not maps, or iterate maps sorted (`slices.Sorted(maps.Keys(...))`); the deck and every pick must not depend on map order.
- **Purity.** `internal/domain/gen` stays pure (no `os` beyond the existing `LoadNames(dir)` wrapper, no `time`, no global `math/rand`): use the generator's seeded streams (`rng.New(seed).Stream("sponsors")` or the existing `g.players.stream` helper).
- **Guard tests** `TestNoRoleBasedStats` and `TestNothingIsOptimised` must pass unchanged.
- **Where the names show:** team pages (`/teams/:id` header "`{city} {name}`"), standings, schedule pickers ("`ABBR · {city} {name}`"), Live Board tiles (abbreviation, short names), the game page (scorebug, lineups), narration. Look at `make demo` after reseeding: nothing should overflow at 375 px (full names up to 41 characters, abbreviations 3).
- **Lore check.** For each new entry ask the lore's three questions (§0): which faction would make this, how would they explain it with a straight face, would it fit in a toy commercial.

## Acceptance criteria

- [x] `content/names/teams.yaml` exists with at least the sponsors, prefixes, mascots, colours and parks in the table above; `cities.txt` and `teams.txt` are deleted, and nothing reads them.
- [x] Loading rejects, each with a message naming the entry: an unknown key, a bad colour, a duplicate mascot or park, a prefix and mascot sharing a word, a too-long or quoted entry, an unknown `fits` profile, a missing template, fewer than 6 corps, and a banned lore character word. Table-driven test, one case each.
- [x] Over 200 seeds and league sizes 6, 20, 30 and 48: full team names, mascots, abbreviations and park names are unique; abbreviations are 3 letters A–Z; with ≥ 6 teams every corp has a team; with 6 teams there is one team per corp and no independent; no sponsor has more than `ceil(n/6)` teams; every team's colours are two different colours of one sponsor's palette; every park name fits its park (a dome never gets *Cloudtop Park*, and *Cloudtop Park* is only ever an `exposed` park).
- [x] The prefix and mascot of every generated team come from the same sponsor (test via the loaded content).
- [x] Regenerated goldens for seeds 7 and 42 differ from the current ones only in the fields listed in Technical notes (a test compares the non-name fields of a fresh league with a committed copy of today's, or the reviewer checks the `-update` diff and records it in the story's Revised note).
- [x] `make calibrate-smoke` passes with the same numbers as before (calibration uses neutral parks, now named *Accord Field*).
- [x] Player names: `last.txt` ≥ 200 unique entries, `first.txt` ≥ 180, `nicknames.txt` ≥ 60 with none over 18 characters or containing `"`; `NicknameRate` is 0.30 and roughly 30% of 10,000 generated players have a nickname (±3 points).
- [x] No generated team, park or player name, over 200 seeds, contains a banned lore character word (decision 5).
- [x] No API response, event payload, DB column or web type gains a sponsor or faction field (the existing exact-key tests in `internal/api` keep passing unchanged).
- [x] Narration: no template uses `.City` as a place; the 7 lines use `.Park`; the narration golden is updated on purpose and reads correctly; template validation knows `Park`.
- [x] League names are Skyline/Canyon/Street/Undercity League; division names follow the YAML.
- [x] `docs/generation.md` exists; `docs/api.md`, `cmd/simcli/README.md` and `stories/README.md` are updated.
- [x] `go run ./cmd/seed --reset --teams 20 --leagues 2 --divisions 2` then `make demo`: the league reads as the Sprawl (screenshot the standings and a team page at 375 and 1280 px; nothing overflows).

## Test plan

- Unit (`internal/domain/gen`): content validation (table-driven), the deck (counts and coverage over many seeds and sizes), abbreviations (examples above plus uniqueness), park naming by profile, the banned-word scan, nickname rate, and the "only text changed" comparison.
- Golden: `go test ./internal/domain/gen -run Golden -update`, `go test ./internal/narration -run Golden -update`; review both diffs.
- Engine: `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` (only fixture names may change).
- Calibration: `make calibrate-smoke`.
- Full checks from the feature-development skill: `go test ./... -count=1`, `go test -race -short ./...`, `make lint`, the web checks if fixtures changed.
- Manual: `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` and read the names aloud. If one makes you wince for the wrong reason, change it.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
