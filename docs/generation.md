# Generated names

`internal/domain/gen` generates leagues, teams, parks and players from a seed (E1.3, E1.4). Their **names** follow [lore.md](../lore.md) (E1.7): the teams belong to the Sprawl's megacorps and factions, the parks to them, and players sound like action figures. This page covers where the names come from and the rules they follow.

**Random leagues have no gear** (E20.1): starting gear is drawn only when the persistent league is seeded from its file ([gear.md](gear.md#starting-gear)), never in `internal/domain/gen`.

**Abilities are drawn uniformly from the pool** (`gen.AbilityConfig`: one ability with probability 0.20, two with 0.03; all-average players none). The pool is every drawable ability for the player's kind (`abilities.Registry.Drawable`, filtered by `draw_for`), so each new ability makes every other one a little rarer: E24.4 added four scaled abilities and E24.5 twelve more, so a generated player now draws from 16 more abilities than before E24.4. A league seed's abilities change when the pool does; ratings and everything else don't.

**Names never move anything else.** For a seed, ratings, positions, hands, traits, repertoires, abilities, batting orders and park physics are the same whatever the name files say. Names are drawn from their own random streams, after the things they describe. `TestNamesNeverMoveAnything` pins three leagues with every name blanked; calibration is unaffected.

## Files: `content/names/`

| File | What |
|---|---|
| `teams.yaml` | Sponsors (their prefixes, mascots, colours and parks), league and division names, the neutral park, park-name templates |
| `first.txt` | First names: everyday names from everywhere, all genders, plus retro action-figure ones (Rex, Dash, Roxy) |
| `last.txt` | Surnames in the lore's flavours (§8.2): hard consonants, tech, food, nature and mutant, ritzy, neon, Old World, and a few ordinary ones |
| `nicknames.txt` | Nicknames (§8.2, slang from §7.8, toy features, corporate gear): "Hot Sauce", "The Piston", "Buffet Tier" |

Text files have one entry per line; `#` starts a comment. **Order matters** in every file: picks are by index, so editing a file renames the teams and players generated afterwards (never existing ones, which live in the database: reseed with `go run ./cmd/seed --reset` to see a change).

`gen.LoadNames(dir)` reads and validates them all; `cmd/seed`, `cmd/simcli` and the tests call it. A problem names the file and the entry.

## Teams

A team is **`<prefix> <mascot>`** of one **sponsor**: *OmniDyne Ironclads*, *Forge-Tek Smelters*, *Rustline Riveters*, *Gulp City Snackhawks*. The prefix is the brand, one of its subsidiaries or one of its districts, and is stored in `Team.City` (the JSON `city`): the first part of the name, not a place. The mascot is `Team.Name`.

**The sponsor is behind-the-scenes data** (lore stays behind the scenes): it picks the names and colours and is then dropped. It isn't on `domain.Team`, in the database, the API, events or the UI. Only `seed --dry-run` (a developer tool) prints it. Players don't depend on it: the Great Hopper assigns players at random, so an OmniDyne team can field a Gulp fry cook.

Sponsors in `teams.yaml`: the six megacorps (`kind: corp`: OmniDyne, Synthexa, NovaCast, Aurelian, Gulp, Helios) and four licensed independents (`kind: independent`: the Byte Knights, the Order of the Horsehide, the Church of the Infinite Inning, the Chrome Mongrels). The Runoffs, Null Pointers, Phreak Show and Bleacher Battalions sponsor no team on purpose (the file says why).

Ten **minor signatories** (`kind: minor`, lore §4.8: Glamwave, PingPoint, Safe-T Mutual, Arcadia, Dreamdeck, Litigrate, Maglev, Deepcore, Sanitron, Petronix) sponsor one team each in the persistent league (`config/league.yaml`, below) and are **never dealt to a random league**: `Deal` skips them, their draw weight is 0, the "mascots used up" fallback skips them, and the 64-mascot limit doesn't count them. They come last in `teams.yaml`, so every random league (`seed --teams`, simcli, calibration, the goldens) has exactly the teams it had before they existed.

**Dealing sponsors** (`TeamGenerator.Deal`). A league of *n* teams with at least 6 corps' worth of teams gets every corp once first, in a shuffled order; the rest come from a shuffled deck of `ceil(n / corps)` cards per corp (minus the one dealt) plus one per independent. So every corp has a team, no corp has more than `ceil(n / corps)`, and no independent more than one. A 20-team league has 2–4 teams per corp and usually 2–3 independents; 6 teams give one per corp. A team generated on its own (simcli `game`, engine tests) draws a sponsor by weight: 1 per corp, 0.25 per independent.

**Mascots** are unique in a league; the prefix is drawn uniformly from the sponsor's. A league can have at most as many teams as there are mascots (64 now).

**Abbreviations** (3 letters A–Z, unique: `teams.abbrev` is `UNIQUE`): the initials of the prefix's words, where a capital after a lower-case letter starts a new word and an all-capital word gives every letter, then the mascot's initials, cut to 3 or padded with the mascot's next letters. *OmniDyne Ironclads* → ODI, *Gulp City Snackhawks* → GCS, *Helios Blackout* → HBL, *Gridwatch Linemen* → GLI. If that's taken: the first letter plus any two later letters, in order (*VitaOoze Helix* → VIT when VOH is taken).

**Colours**: two different colours from the sponsor's palette (lore §4: OmniDyne gunmetal and warning red, Gulp ketchup, mustard and cola…). Teams of one sponsor may share colours.

## Parks

Park **physics** are random as before (fences, factors, dome, wind profile: `dome`, `sheltered`, `open`, `gusty`, `exposed`). The **name** is chosen after them: an unused park of the team's sponsor whose `fits` include the park's profile, so *The Greenhouse* is always a dome and *Cloudtop Park* is always the windiest kind. With none left, the profile's template with the team's prefix (`{prefix} Field` → *Rustline Field*); a numeral makes a repeat unique (*Rustline Field II*). Park names are unique in a league. Every neutral (calibration) park is *Accord Field*, the symmetrical neutral ground.

The park stream still makes the draw the old name used, so physics for a seed didn't change.

## Leagues and divisions

League names are the layers of the Sprawl: *Skyline League*, *Canyon League*, *Street League*, *Undercity League* (then numbered). Divisions: *Uptown*/*Downtown*, *Uptown*/*Midtown*/*Downtown*, *Uptown*/*Downtown*/*Eastside*/*Westside* (other counts numbered). They aren't corporate Zones: teams land in divisions by order, not by sponsor.

## Players

First name, surname, and for about 30% of players (`gen.Config.NicknameRate`, lore §8.2: "often") a nickname. The nickname is the player's short name in narration and on Live Board tiles (`First "Nick" Last` in full), so it reads as a sentence subject and is at most 18 characters.

## Rules checked when loading

- `teams.yaml`: unknown keys are errors. At least 6 corps. Every sponsor has a unique key, `kind` corp, independent or minor, at least 2 prefixes, at least 8 mascots for a corp (4 for an independent or a minor), at least 2 `#rrggbb` colours (no repeats), and at least 1 park. Mascots and park names are unique across sponsors. A sponsor's prefix and mascot never share a whole word ("Rivet City Riveters" is fine: *rivet* isn't *riveters*). Prefixes and mascots are at most 20 characters (so a team name is at most 41), park names at most 30, none with quotes; prefixes have an ASCII letter. `fits` and templates use the five profiles, and every profile has a template containing `{prefix}`.
- Text files: no duplicates, no double quotes; nicknames at most 18 characters.
- **No lore character names** (narration names no lore characters). Never, in any name: Kragg, Hydraulix, Splice, Gnash, Vexa, Spectrum, Aurel, Cirrus, Vane, Stratos, Gulpman, Gulpy, Overseer, Ampère, Kernel, Fungo, Segfault, Whiskers, Tusk, Throttle, Malarkey, Rivetti. Never as a first or last name (fine for places, mascots and nicknames): Rivet, Volume, Marge, Pixel, Brisket, Sevens, Firewall, Brownout, Knuckle, Bunt. Whole words, any case.

## The persistent league file

`config/league.yaml` (E16.1) is the persistent league (M5): the same 20 teams, season after season. `config/league.dev.yaml` is a 6-team copy for local work (2 leagues of 1 division, six of the twenty with the same IDs). E16.2 seeds a fresh database from the file; nothing reads it before that. `gen.LoadLeagueFile` decodes it (unknown keys are errors at every level) and `LeagueFile.Validate(names.Teams)` checks it, reporting every problem at once, each naming the file and the team, league or division.

```yaml
seed: 20261130
leagues:
  - name: Skyline League
    divisions:
      - name: Uptown
        teams:
          - {id: aurelian-zephyrs, prefix: Aurelian, mascot: Zephyrs, abbrev: AZE, sponsor: aurelian, park: Cloudtop Park, colors: ["#9CC9F0", "#D4AF37"]}
```

- **`id`** is stable forever: URLs, history and the database key on it. By convention the slug of `<prefix> <mascot>` (lower case, runs of other characters become one `-`), but it never changes even if the team is renamed.
- **`abbrev`** is written in the file, not derived at seed time, so renaming one team can't change another's. The shipped values are what the abbreviation rule above gives in file order (a test checks it).
- **`sponsor`** is behind the scenes, like every sponsor: it picks the name lists, colours and park pool, and is never stored, sent or shown.
- League and division IDs stay positional (`L1`, `L1-D1`…), as in a random league.

The rules:

1. `seed` is set (not 0).
2. At least one league; league names are non-empty, at most 20 characters and unique; every league has the same number of divisions (at least 1).
3. Division names are non-empty, at most 20 characters and unique within their league; every division has at least 2 teams, and all have the same number.
4. `id` is lower-case words of `a-z0-9` joined by single hyphens, at most 40 characters, unique.
5. `sponsor` is a key in `teams.yaml`, and no two teams share one.
6. `prefix` is one of the sponsor's prefixes and `mascot` one of its mascots (so every `teams.yaml` name rule applies).
7. `abbrev` is three letters A-Z, unique.
8. `park` is one of the sponsor's parks (so park names are unique, and E16.2 knows its `fits`).
9. `colors` is two different entries of the sponsor's colours (case-insensitive).

## Seeding the persistent league

`gen.GenerateFromFile` (E16.2) turns a league file into a league; `cmd/seed --league config/league.yaml --dry-run` prints it (teams, parks with their wind profile, sponsors, the attribute report). Leagues and divisions get positional IDs (`L1`, `L1-D1`…) and the file's names; teams keep the file's IDs, names, abbreviations, colours and park names. Everything random depends only on the file's `seed` and the team's ID, never on file order or the other teams:

- **Players**: slot *k* of a team (0 = P, 1 = C, … 8 = RF) is generated by a player generator seeded with `rng.Hash64(seed, "player", teamID, k)`, the same distributions as any random player. Its ID is `p_` and the top 48 bits of `rng.Hash64(seed, "player-id", teamID, k)` in 12 hex digits (`aurelian-zephyrs` slot 0 with seed 20261130: `p_754baf4d5d59`). IDs name no team and never collide with a random league's `p_<n>`.
- **Park physics**: `gen.ParkFor(stream(seed, "park", teamID), fits)`: the same fence, wall and factor draws as a random park, then the wind profile drawn only among the park name's `fits`, by share renormalised. *The Foundry* (open, gusty, exposed: 0.40 + 0.20 + 0.05) is open 61.5% of the time, gusty 30.8%, exposed 7.7%; *Cloudtop Park* (exposed) is always exposed; *The Pillow* (dome) always a dome. `gen.ProfileOf(park)` reads the profile back from a stored park.
- **Batting order**: slot order, shuffled by `stream(seed, "lineup", teamID)`.

Random parks are unchanged: `park` still makes its draws exactly as before.

## Adding things

- **A mascot or prefix**: add it to the sponsor in `teams.yaml`, in the sponsor's voice (lore §12: `[sponsor or district] + [mascot that fits the industry]`). Check it shares no word with the sponsor's other prefixes and mascots.
- **A park**: add `{name, fits}` to the sponsor. Pick `fits` from what the name promises: a dome name fits only `dome`, a sky park `exposed`.
- **A sponsor**: a new entry with every field. Ask the lore's three questions first (§0): which faction would make this, how would they explain it with a straight face, would it fit in a toy commercial.
- **Player names**: add lines to the text files. A pick is an index into the whole list, so any change to a list's length renames newly generated players, wherever you add.

`go test ./internal/domain/gen` checks everything above; `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` prints a league's teams, parks and sponsors to read aloud.

## Positions between seasons

The generator gives each player one position with a random proficiency, and positions, the batting order, batting hands and repertoires are fixed within a season. Offseason items (E19.4: Mound Audition, Batting Order Rewrite, Position Swap, Switch-Hitting Course, New Pitch Patent, Pitch Polish; see [offseason.md](offseason.md#role-lineup-and-pitch-perks-e194)) may change them between seasons. A player who changes position keeps their proficiency. `gen.Repertoire`, `gen.SecondaryKinds` and `gen.VeloOff` are exported for those items; they wrap the generator's own code and move no generated draw.
