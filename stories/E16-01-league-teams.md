# E16.1 — The 20 league teams (review together)

| Field | Value |
|---|---|
| **Epic** | E16 — Persistent League Foundation |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | — |
| **Blocks** | E16.2 |
| **Plan refs** | M5 plan §1, §3.1, §4, §14 |
| **Area** | content / backend |
| **Status** | Done |

## User story

As the product owner, I want the persistent league's 20 teams written down in one validated file, with their sponsors, parks, colours and divisions, and reviewed with me before they're locked, so that the same league comes back after every restart or rebuild and its names fit the world.

## Context

**Revised 2026-12-01 (implemented):** the product owner approved the 20 teams, the ten sponsors, the dev league's six and the lore paragraphs on 2026-12-01 with no changes; team IDs are frozen from that date. Differences from the text below:

- `Validate` prefixes each problem with the name of the file it was loaded from (`league.dev.yaml: ...` for the dev file), not always `league.yaml: `; the whole error is wrapped as `gen: league file: ...`. A `LeagueFile` built in code (no file name) uses `league.yaml`.
- Rule 4 also gives "repeated id" its own message (`id also used by team N`), and rule 2/3's "same number" checks compare against the first league or division.
- `sponsor()`'s weighted draw stops at the last sponsor with a weight above 0 (not `len-1`), and the "mascots used up" fallback skips minors unless the key was given explicitly. Both keep random draws identical to before.
- Extra test `TestLeagueIDsAreSlugs` checks every ID is the slug of `<prefix> <mascot>`, and `TestRandomLeaguesHaveNoMinorSponsors` also checks single random teams, `mascotCount() == 64`, and that an explicit minor key still works.
- Proof that nothing random moved: `cmd/seed --dry-run` for seeds 1-3 at 6, 20, 48 and 64 teams is byte-identical to `main`, and every golden passes without `-update`.
- `config/league*.yaml` are not embedded (`config/embed.go`); E16.2 decides how the server reads them.

M5 replaces the randomly generated league with a fixed one: the same 20 teams play season after season (M5 plan §1, §3). This story writes that league down and checks it. It does not seed anything: E16.2 seeds the database from the file, E16.3 and E16.4 run seasons on it.

**Product decisions (already made):**

- A fixed list of 20 teams in `config/league.yaml`. Same file, same league, after any restart or rebuild (M5 plan §1, §3.1).
- Every team has a **different sponsor** (no two Gulp teams). The six megacorps and four licensed independents keep one flagship team each. Ten new **minor signatories** are invented in the lore's voice and get a `content/names/teams.yaml` entry for colours and parks (M5 plan §4). The new sponsors are approved (M5 plan §16).
- The sponsor stays behind the scenes, as today: it is never stored, sent over the API or shown. The prefix is the team's public brand (`docs/generation.md`, "Teams"; lore §0.3).
- **Team IDs are slugs** (`aurelian-zephyrs`) and are stable forever: URLs, history and the database key on them. They never change after launch (M5 plan §3.1, §4).
- Players are **not** in the file: E16.2 generates them from `hash(seed, teamID, slot)` (M5 plan §3.1).
- `content/names/teams.yaml` and random leagues stay for simcli, tests and calibration (M5 plan §3.1). Random leagues must not change.
- The new minor signatories get a short lore paragraph each, behind the scenes (M5 plan §14). Lore is referenced, never explained (lore §0.3).
- The 20 teams are reviewed together with the product owner in this story before the content is final (M5 plan §4, §16).

**Decision (minor sponsors are never dealt to random leagues):** the ten new sponsors get a new `kind: minor`. `TeamGenerator.Deal` and the weighted single-team draw skip them, so every random league (`cmd/seed --teams`, simcli, calibration, the engine goldens) keeps exactly the teams it has today. A `minor` sponsor follows the same minimums as an independent (2 prefixes, 4 mascots, 2 colours, 1 park). The alternative, `kind: independent`, would put ten more cards in `Deal`'s deck and rename teams in every random league and golden file.

**Decision (the abbreviation is in the file):** each team's 3-letter abbreviation is written in `config/league.yaml` (`abbrev`), not derived at seed time. Derived abbreviations depend on file order when two collide, so renaming one team could change another's. The shipped values are what the documented algorithm (`docs/generation.md`, "Abbreviations") gives in file order; the table below lists them.

**Decision (names come from the sponsor's lists):** a team's `prefix` must be one of its sponsor's `prefixes`, its `mascot` one of the sponsor's `mascots`, its `park` one of the sponsor's `parks`, and its two `colors` two different entries of the sponsor's `colors`. So every name rule `teams.yaml` already enforces (length, quotes, lore names, prefix and mascot sharing no word, uniqueness across sponsors) applies to the league for free, and E16.2 knows each park's `fits`.

**Decision (league and division IDs stay positional):** the file names leagues and divisions; their stored IDs stay `L1`, `L2`, `L1-D1` … by position, as `gen.GenerateLeague` makes them today (`internal/domain/gen/league.go:64-81`), because `ListDivisionsWithTeams` orders by them (`queries/seasons.sql:23-29`) and slugs would sort *Canyon* before *Skyline*.

### How it works today

- **Sponsors and names.** `content/names/teams.yaml` (148 lines) lists 10 sponsors: six `kind: corp` (lines 36-106) and four `kind: independent` (lines 109-144), each with `key`, `prefixes`, `mascots`, `colors` and `parks` (`{name, fits}`). `gen.LoadNamesFS` (`internal/domain/gen/names.go:97-126`) decodes it with `KnownFields(true)` and `TeamNames.Validate` (`names.go:168-294`) checks it. The kinds are constants `KindCorp`, `KindIndependent` (`names.go:58-61`); `Validate` rejects any other kind (`names.go:226-233`) and sets the mascot minimum (8 for a corp, 4 otherwise, `names.go:225-239`).
- **Dealing.** `TeamGenerator.Deal` (`internal/domain/gen/team.go:110-136`) splits sponsors into corps and "everything else" (`team.go:113-119`): every non-corp is an independent card. `sponsor()` draws a single team's sponsor by `kindWeight` (1 for a corp, 0.25 for anything else, `team.go:141-170`) and, when a sponsor's mascots are used up, moves on to the next sponsor in file order (`team.go:156-161`). `TeamNames.mascotCount` (`names.go:298-304`) counts every sponsor's mascots as the most teams a random league can have (`league.go:55-57`).
- **Abbreviations.** `TeamGenerator.abbrev`, `initials` and `letters` (`team.go:237-303`) implement the documented rule.
- **Readers of `teams.yaml` and the kinds:** `cmd/seed/main.go:97`, `cmd/simcli` (league and game commands), `internal/store/storetest/games.go:82`, the gen tests (`lore_test.go:100-101` for kinds, `lore_test.go:143-230` `TestLeaguesFollowTheLore` counts teams per kind, `team_test.go`), and `TestNamesNeverMoveAnything`. `internal/engine/enginetest` is pure and carries its own fixtures.
- **Lore.** `lore.md` §4 has the six megacorps (§4.1-§4.7), §5 the independents (§5.1-§5.9), §12 the extrapolation guide (a new subsidiary: "a cheerful slogan that hides one sinister detail"; a new team: `[sponsor or district] + [mascot that fits the industry]`; a new stadium: one signature feature, one practical mechanic, one rumour). The banned lore names are in `names.go:79-88` and `docs/generation.md` ("Rules checked when loading").
- **No league file exists.** `config/` holds `season.default.yaml`, `season.dev.yaml` (6 teams, 2 leagues of 1 division), `sim.yaml`, `ratings.yaml`, `events.yaml`, `calibration.yaml`, `ability_balance.yaml`; `config/embed.go` embeds the season and events files.

## Scope

### 1. The minor sponsor kind

- [x] Add `KindMinor = "minor"` next to `KindCorp` and `KindIndependent` (`internal/domain/gen/names.go:58-61`) and accept it in `TeamNames.Validate` with the independent minimums (2 prefixes, 4 mascots, 2 colours, 1 park). Update the error to `kind %q, want corp, independent or minor`.
- [x] `Deal` collects corps and **independents only** (skip `KindMinor`); `kindWeight(KindMinor)` is 0, so the single-team draw never picks one; the "mascots used up" fallback in `sponsor()` skips minor sponsors. `mascotCount` counts corp and independent mascots only (the random-league limit stays 64).
- [x] Add the ten sponsors below at the **end** of `teams.yaml`'s `sponsors` list (before the closing "Not sponsors" comment), so no existing index moves.
- [x] `TestNamesNeverMoveAnything`, `TestLeaguesFollowTheLore`, `TestTeamGolden` and every engine and narration golden pass **without `-update`**: random leagues are byte-identical. Add a test that 200 random leagues of 6, 20, 30 and 48 teams never contain a minor sponsor.

### 2. The ten new sponsors (`content/names/teams.yaml`)

Ship exactly this (the review in section 5 may change names; record changes in the Revised note):

```yaml
  # Minor signatories (kind: minor, lore §4.8): licensed corps that sponsor
  # one team each in the persistent league (config/league.yaml). Never dealt
  # to a random league.

  # §4.8 "Be Seen. Always." Hot pink, sequin silver, velvet night.
  - key: glamwave
    kind: minor
    prefixes: [Glamwave, Catwalk]
    mascots: [Sequins, Supermodels, Trendsetters, Shoulder Pads]
    colors: ["#FF4FA3", "#C9C9D6", "#2B1B3D"]
    parks:
      - {name: The Runway, fits: [open, gusty]}
      - {name: The Dressing Room, fits: [dome]}

  # §4.8 "Always Connected. Mostly." Signal green, dial-tone blue, hold-music grey.
  - key: pingpoint
    kind: minor
    prefixes: [PingPoint, Signal Hill]
    mascots: [Lag Spikes, Dropped Calls, Roamers, Dial Tones]
    colors: ["#39D353", "#1F6FEB", "#6E7681"]
    parks:
      - {name: The Uplink, fits: [gusty, exposed]}
      - {name: Dead Zone Park, fits: [dome, sheltered]}

  # §4.8 "You're Covered. Terms Apply." Policy blue, deductible beige, fine-print grey.
  - key: safetmutual
    kind: minor
    prefixes: [Safe-T Mutual, Fine Print]
    mascots: [Actuaries, Adjusters, Underwriters, Deductibles]
    colors: ["#1D3F8F", "#E8DCC2", "#8C8C8C"]
    parks:
      - {name: Premium Park, fits: [sheltered, open]}
      - {name: The Policy Vault, fits: [dome]}

  # §4.8 "Insert Coin." Cabinet purple, joystick red, pixel yellow.
  - key: arcadia
    kind: minor
    prefixes: [Arcadia, Token Town]
    mascots: [High Scores, Joysticks, Extra Lives, Claw Machines]
    colors: ["#7B2CBF", "#E63946", "#FFD60A"]
    parks:
      - {name: The Arcade, fits: [dome, sheltered]}
      - {name: Bonus Round Park, fits: [open, gusty]}

  # §4.8 "Rest Is a Subscription." Lavender, midnight blue, nightlight amber.
  - key: dreamdeck
    kind: minor
    prefixes: [Dreamdeck, Pod City]
    mascots: [Snoozers, Sleepwalkers, Pillow Fighters, Dozers]
    colors: ["#B497D6", "#1B1F3B", "#F2B880"]
    parks:
      - {name: The Pillow, fits: [dome]}
      - {name: The Snooze Yard, fits: [sheltered]}

  # §4.8 "Sue Responsibly." Legal-pad yellow, mahogany, ink navy.
  - key: litigrate
    kind: minor
    prefixes: [Litigrate, Docket Row]
    mascots: [Gavels, Objections, Paralegals, Bailiffs]
    colors: ["#F7E87A", "#5C2A1D", "#1C2541"]
    parks:
      - {name: The Courthouse, fits: [sheltered, open]}
      - {name: Appellate Field, fits: [open, gusty]}

  # §4.8 "Mind the Gap." Line orange, platform grey, tunnel black.
  - key: maglev
    kind: minor
    prefixes: [Maglev, Line 9]
    mascots: [Commuters, Conductors, Rush Hour, Transfers]
    colors: ["#F37021", "#9DA3A6", "#121417"]
    parks:
      - {name: Terminal Park, fits: [sheltered, open]}
      - {name: The Platform, fits: [gusty, exposed]}

  # §4.8 "Dig Deeper." Ore brown, headlamp yellow, slate.
  - key: deepcore
    kind: minor
    prefixes: [Deepcore, Bedrock]
    mascots: [Drillers, Canaries, Prospectors, Tunnel Rats]
    colors: ["#6B4F2A", "#F5C518", "#3A3F44"]
    parks:
      - {name: The Quarry, fits: [sheltered, open]}
      - {name: The Mineshaft, fits: [dome]}

  # §4.8 "We'll Take It From Here." Hazard green, bin grey, warning orange.
  - key: sanitron
    kind: minor
    prefixes: [Sanitron, Curbside]
    mascots: [Scrubbers, Recyclers, Dumpster Divers, Mop Bots]
    colors: ["#7AC943", "#5F6B73", "#FF8C1A"]
    parks:
      - {name: The Compactor, fits: [sheltered, open]}
      - {name: Landfill Field, fits: [gusty, exposed]}

  # §4.8 "Love, Uploaded." Bubblegum pink, chrome, LED blue.
  - key: petronix
    kind: minor
    prefixes: [Petronix, Pet Plaza]
    mascots: [Robo-Hounds, Cyber-Kittens, Fetch Units, Lapdogs]
    colors: ["#FF8FB1", "#BFC9D1", "#2EC4F1"]
    parks:
      - {name: The Kennel, fits: [sheltered, open]}
      - {name: The Dog Run, fits: [open, gusty]}
```

Checked by hand against `docs/generation.md` (the loader re-checks all of it):

- Every prefix and mascot is at most 20 characters, every park at most 30, none has a quote, every prefix has an ASCII letter (`Line 9` → `L`).
- No sponsor's prefix and mascot share a whole word (e.g. *Pet Plaza* / *Robo-Hounds*, *Token Town* / *High Scores*).
- No mascot or park repeats any existing one (*Extra Lives* is not *Extra Innings*; *Tunnel Rats* is not *Lab Rats*; *The Dog Run* is not *Road Dogs*: uniqueness is per whole name).
- No banned lore name appears (`names.go:79-88`). The paragraphs below name no characters, so the banned list doesn't grow.
- *Lag Spikes* echoes a Null Pointers trait in lore §5.3 as a plain word, which is fine: it's not a character name and the sponsor is PingPoint.
- Park `fits` follow the names: *The Pillow*, *The Policy Vault*, *The Mineshaft* and *The Dressing Room* are domes; *The Uplink* (on a tower), *The Platform* (elevated) and *Landfill Field* are windy; *The Quarry* (a pit) and *The Snooze Yard* are sheltered.

### 3. `config/league.yaml` (the 20 teams)

- [x] Ship exactly this file (subject to the review in section 5):

```yaml
# The persistent league (M5, E16.1): the same 20 teams, season after
# season. E16.2 seeds a fresh database from this file and checks it on
# every boot.
#
# - id: stable forever (URLs, history and the database key on it). Never
#   change or reuse one after launch.
# - prefix, mascot, park, colors: one of the sponsor's in
#   content/names/teams.yaml. Cosmetic: editing them renames the team on
#   the next boot. The park's physics never change after seeding.
# - abbrev: three letters A-Z, unique. Cosmetic.
# - sponsor: behind the scenes (names, colours and park pool only); never
#   stored, sent or shown.
# - Moving a team to another division or league, or adding or removing
#   one, is refused once the league is seeded.
# Players aren't listed: they're generated from the seed and the team ID.
seed: 20261130

leagues:
  - name: Skyline League
    divisions:
      - name: Uptown
        teams:
          - {id: aurelian-zephyrs, prefix: Aurelian, mascot: Zephyrs, abbrev: AZE, sponsor: aurelian, park: Cloudtop Park, colors: ["#9CC9F0", "#D4AF37"]}
          - {id: novacast-primetimers, prefix: NovaCast, mascot: Primetimers, abbrev: NCP, sponsor: novacast, park: Spectacle Stadium, colors: ["#E0218A", "#00B7EB"]}
          - {id: glamwave-sequins, prefix: Glamwave, mascot: Sequins, abbrev: GSE, sponsor: glamwave, park: The Runway, colors: ["#FF4FA3", "#C9C9D6"]}
          - {id: pingpoint-lag-spikes, prefix: PingPoint, mascot: Lag Spikes, abbrev: PPL, sponsor: pingpoint, park: The Uplink, colors: ["#1F6FEB", "#39D353"]}
          - {id: safe-t-mutual-actuaries, prefix: Safe-T Mutual, mascot: Actuaries, abbrev: STM, sponsor: safetmutual, park: Premium Park, colors: ["#1D3F8F", "#E8DCC2"]}
      - name: Downtown
        teams:
          - {id: synthexa-chimeras, prefix: Synthexa, mascot: Chimeras, abbrev: SCH, sponsor: synthexa, park: The Greenhouse, colors: ["#8BD52A", "#6B2FA0"]}
          - {id: arcadia-high-scores, prefix: Arcadia, mascot: High Scores, abbrev: AHS, sponsor: arcadia, park: The Arcade, colors: ["#7B2CBF", "#FFD60A"]}
          - {id: dreamdeck-snoozers, prefix: Dreamdeck, mascot: Snoozers, abbrev: DSN, sponsor: dreamdeck, park: The Pillow, colors: ["#B497D6", "#1B1F3B"]}
          - {id: litigrate-gavels, prefix: Litigrate, mascot: Gavels, abbrev: LGA, sponsor: litigrate, park: The Courthouse, colors: ["#5C2A1D", "#F7E87A"]}
          - {id: maglev-commuters, prefix: Maglev, mascot: Commuters, abbrev: MCO, sponsor: maglev, park: Terminal Park, colors: ["#F37021", "#121417"]}
  - name: Canyon League
    divisions:
      - name: Uptown
        teams:
          - {id: omnidyne-ironclads, prefix: OmniDyne, mascot: Ironclads, abbrev: ODI, sponsor: omnidyne, park: The Foundry, colors: ["#4A4F55", "#D7262E"]}
          - {id: helios-blackout, prefix: Helios, mascot: Blackout, abbrev: HBL, sponsor: helios, park: The Reactor, colors: ["#14213D", "#F28C28"]}
          - {id: gulp-city-snackhawks, prefix: Gulp City, mascot: Snackhawks, abbrev: GCS, sponsor: gulp, park: The Snack Bowl, colors: ["#C8102E", "#FFC72C"]}
          - {id: free-blocks-byte-knights, prefix: Free Blocks, mascot: Byte Knights, abbrev: FBB, sponsor: byteknights, park: The Server Farm, colors: ["#2F6DB5", "#C0C7CE"]}
          - {id: junkyard-mongrels, prefix: Junkyard, mascot: Mongrels, abbrev: JMO, sponsor: mongrels, park: The Junkyard, colors: ["#A8A9AD", "#E25822"]}
      - name: Downtown
        teams:
          - {id: cathedral-friars, prefix: Cathedral, mascot: Friars, abbrev: CFR, sponsor: horsehide, park: The Cathedral, colors: ["#8A8D8F", "#1F2A44"]}
          - {id: infinite-inning-vigils, prefix: Infinite Inning, mascot: Vigils, abbrev: IIV, sponsor: church, park: Memorial Diamond, colors: ["#F5F5F0", "#C1652F"]}
          - {id: deepcore-drillers, prefix: Deepcore, mascot: Drillers, abbrev: DDR, sponsor: deepcore, park: The Quarry, colors: ["#6B4F2A", "#F5C518"]}
          - {id: sanitron-scrubbers, prefix: Sanitron, mascot: Scrubbers, abbrev: SSC, sponsor: sanitron, park: The Compactor, colors: ["#7AC943", "#5F6B73"]}
          - {id: petronix-robo-hounds, prefix: Petronix, mascot: Robo-Hounds, abbrev: PRH, sponsor: petronix, park: The Kennel, colors: ["#2EC4F1", "#FF8FB1"]}
```

The teams at a glance (for the review; the "fits" column is what E16.2 draws the park's wind profile from):

| # | ID | Team (Abbrev) | Sponsor (internal) | Park (fits) | Colours |
|---|---|---|---|---|---|
| 1 | aurelian-zephyrs | Aurelian Zephyrs (AZE) | aurelian | Cloudtop Park (exposed) | #9CC9F0 pale sky, #D4AF37 gold |
| 2 | novacast-primetimers | NovaCast Primetimers (NCP) | novacast | Spectacle Stadium (dome) | #E0218A magenta, #00B7EB cyan |
| 3 | glamwave-sequins | Glamwave Sequins (GSE) | glamwave *(new)* | The Runway (open, gusty) | #FF4FA3 hot pink, #C9C9D6 sequin silver |
| 4 | pingpoint-lag-spikes | PingPoint Lag Spikes (PPL) | pingpoint *(new)* | The Uplink (gusty, exposed) | #1F6FEB dial-tone blue, #39D353 signal green |
| 5 | safe-t-mutual-actuaries | Safe-T Mutual Actuaries (STM) | safetmutual *(new)* | Premium Park (sheltered, open) | #1D3F8F policy blue, #E8DCC2 beige |
| 6 | synthexa-chimeras | Synthexa Chimeras (SCH) | synthexa | The Greenhouse (dome) | #8BD52A toxic lime, #6B2FA0 purple |
| 7 | arcadia-high-scores | Arcadia High Scores (AHS) | arcadia *(new)* | The Arcade (dome, sheltered) | #7B2CBF cabinet purple, #FFD60A pixel yellow |
| 8 | dreamdeck-snoozers | Dreamdeck Snoozers (DSN) | dreamdeck *(new)* | The Pillow (dome) | #B497D6 lavender, #1B1F3B midnight |
| 9 | litigrate-gavels | Litigrate Gavels (LGA) | litigrate *(new)* | The Courthouse (sheltered, open) | #5C2A1D mahogany, #F7E87A legal-pad yellow |
| 10 | maglev-commuters | Maglev Commuters (MCO) | maglev *(new)* | Terminal Park (sheltered, open) | #F37021 line orange, #121417 tunnel black |
| 11 | omnidyne-ironclads | OmniDyne Ironclads (ODI) | omnidyne | The Foundry (open, gusty, exposed) | #4A4F55 gunmetal, #D7262E warning red |
| 12 | helios-blackout | Helios Blackout (HBL) | helios | The Reactor (gusty, exposed) | #14213D navy, #F28C28 sodium orange |
| 13 | gulp-city-snackhawks | Gulp City Snackhawks (GCS) | gulp | The Snack Bowl (sheltered, open) | #C8102E ketchup, #FFC72C mustard |
| 14 | free-blocks-byte-knights | Free Blocks Byte Knights (FBB) | byteknights | The Server Farm (dome, sheltered) | #2F6DB5 chrome blue, #C0C7CE silver |
| 15 | junkyard-mongrels | Junkyard Mongrels (JMO) | mongrels | The Junkyard (open, gusty, exposed) | #A8A9AD chrome, #E25822 flame |
| 16 | cathedral-friars | Cathedral Friars (CFR) | horsehide | The Cathedral (dome) | #8A8D8F flannel grey, #1F2A44 pinstripe navy |
| 17 | infinite-inning-vigils | Infinite Inning Vigils (IIV) | church | Memorial Diamond (sheltered, open, gusty) | #F5F5F0 stadium white, #C1652F infield orange |
| 18 | deepcore-drillers | Deepcore Drillers (DDR) | deepcore *(new)* | The Quarry (sheltered, open) | #6B4F2A ore brown, #F5C518 headlamp yellow |
| 19 | sanitron-scrubbers | Sanitron Scrubbers (SSC) | sanitron *(new)* | The Compactor (sheltered, open) | #7AC943 hazard green, #5F6B73 bin grey |
| 20 | petronix-robo-hounds | Petronix Robo-Hounds (PRH) | petronix *(new)* | The Kennel (sheltered, open) | #2EC4F1 LED blue, #FF8FB1 bubblegum |

**Abbreviations, worked out** with `docs/generation.md`'s rule (prefix initials, where a capital after a lower-case letter starts a hump; then mascot initials; cut to 3 or padded with the mascot's next letters), in file order. All 20 are first choices; none collides, so no fallback is needed:

| Team | Prefix initials | Mascot initials | Candidate | Abbrev |
|---|---|---|---|---|
| Aurelian Zephyrs | A | Z | AZ + EPHYRS | AZE |
| NovaCast Primetimers | NC | P | NCP | NCP |
| Glamwave Sequins | G | S | GS + EQUINS | GSE |
| PingPoint Lag Spikes | PP | LS | PPLS | PPL |
| Safe-T Mutual Actuaries | STM (`Safe`, `T`, `Mutual`) | A | STMA | STM |
| Synthexa Chimeras | S | C | SC + HIMERAS | SCH |
| Arcadia High Scores | A | HS | AHS | AHS |
| Dreamdeck Snoozers | D | S | DS + NOOZERS | DSN |
| Litigrate Gavels | L | G | LG + AVELS | LGA |
| Maglev Commuters | M | C | MC + OMMUTERS | MCO |
| OmniDyne Ironclads | OD | I | ODI | ODI |
| Helios Blackout | H | B | HB + LACKOUT | HBL |
| Gulp City Snackhawks | GC | S | GCS | GCS |
| Free Blocks Byte Knights | FB | BK | FBBK | FBB |
| Junkyard Mongrels | J | M | JM + ONGRELS | JMO |
| Cathedral Friars | C | F | CF + RIARS | CFR |
| Infinite Inning Vigils | II | V | IIV | IIV |
| Deepcore Drillers | D | D | DD + RILLERS | DDR |
| Sanitron Scrubbers | S | S | SS + CRUBBERS | SSC |
| Petronix Robo-Hounds | P | RH | PRH | PRH |

Full names are 15 to 24 characters (*Free Blocks Byte Knights* is the longest), under the 41 the name limits allow. IDs are the slug of `<prefix> <mascot>`: lower case, every run of characters other than `a-z0-9` replaced by one `-`, no leading or trailing `-` (`Safe-T Mutual Actuaries` → `safe-t-mutual-actuaries`).

### 4. `config/league.dev.yaml` (6 teams, for local work)

- [x] Ship a 6-team league with the shape of `config/season.dev.yaml` (2 leagues of 1 division, 3 teams each), reusing six of the twenty teams with the same IDs, so a dev database looks like a small copy of the real one:

```yaml
# A 6-team persistent league for local work (E16.5's dev cycle): the shape
# of config/season.dev.yaml (2 leagues of 1 division). Same rules as
# config/league.yaml; the teams are six of its twenty, with the same IDs.
seed: 20261201

leagues:
  - name: Skyline League
    divisions:
      - name: Uptown
        teams:
          - {id: aurelian-zephyrs, prefix: Aurelian, mascot: Zephyrs, abbrev: AZE, sponsor: aurelian, park: Cloudtop Park, colors: ["#9CC9F0", "#D4AF37"]}
          - {id: glamwave-sequins, prefix: Glamwave, mascot: Sequins, abbrev: GSE, sponsor: glamwave, park: The Runway, colors: ["#FF4FA3", "#C9C9D6"]}
          - {id: dreamdeck-snoozers, prefix: Dreamdeck, mascot: Snoozers, abbrev: DSN, sponsor: dreamdeck, park: The Pillow, colors: ["#B497D6", "#1B1F3B"]}
  - name: Canyon League
    divisions:
      - name: Uptown
        teams:
          - {id: omnidyne-ironclads, prefix: OmniDyne, mascot: Ironclads, abbrev: ODI, sponsor: omnidyne, park: The Foundry, colors: ["#4A4F55", "#D7262E"]}
          - {id: gulp-city-snackhawks, prefix: Gulp City, mascot: Snackhawks, abbrev: GCS, sponsor: gulp, park: The Snack Bowl, colors: ["#C8102E", "#FFC72C"]}
          - {id: sanitron-scrubbers, prefix: Sanitron, mascot: Scrubbers, abbrev: SSC, sponsor: sanitron, park: The Compactor, colors: ["#7AC943", "#5F6B73"]}
```

### 5. Loader and validation (`internal/domain/gen/leaguefile.go`)

The plan calls it `LoadLeague`; it lives in `gen` because it validates against `TeamNames` and E16.2 generates the league from it there (`internal/league` imports `store`, which imports `gen`, so `gen` can't import `league`).

- [x] Types:

```go
// LeagueFile is config/league.yaml: the persistent league's starting state and identity (M5 plan §3.1).
type LeagueFile struct {
	Seed    uint64        `yaml:"seed"`
	Leagues []LeagueEntry `yaml:"leagues"`
}

// LeagueEntry is a league and its divisions, in file order.
type LeagueEntry struct {
	Name      string          `yaml:"name"`
	Divisions []DivisionEntry `yaml:"divisions"`
}

// DivisionEntry is a division and its teams, in file order.
type DivisionEntry struct {
	Name  string      `yaml:"name"`
	Teams []TeamEntry `yaml:"teams"`
}

// TeamEntry is one team. Sponsor is behind-the-scenes data: it picks the
// name lists, colours and park pool, and is never stored or sent.
type TeamEntry struct {
	ID      string   `yaml:"id"`
	Prefix  string   `yaml:"prefix"`
	Mascot  string   `yaml:"mascot"`
	Abbrev  string   `yaml:"abbrev"`
	Sponsor string   `yaml:"sponsor"`
	Park    string   `yaml:"park"`
	Colors  []string `yaml:"colors"`
}

// LoadLeagueFile reads and decodes a league file (unknown keys are errors). It
// doesn't validate: call Validate with the loaded names.
func LoadLeagueFile(path string) (LeagueFile, error)
// ParseLeagueFile is LoadLeagueFile for bytes; name is used in errors.
func ParseLeagueFile(name string, data []byte) (LeagueFile, error)
// Validate reports every problem, each naming the file's team, league or division.
func (f LeagueFile) Validate(names TeamNames) error
// Teams lists every team in file order (league, division, team).
func (f LeagueFile) Teams() []TeamEntry
// Shape is the league's size, for the season config: teams, leagues, divisions per league.
func (f LeagueFile) Shape() (teams, leagues, divisionsPerLeague int)
```

- [x] `Validate` reports **every** problem with `errors.Join`, each prefixed `league.yaml: ` and naming the entry (`league.yaml: team 4 (pingpoint-lag-spikes): mascot "Lag Spike" is not one of pingpoint's mascots`). The rules:
  1. `seed` is not 0 (0 means it's missing).
  2. At least one league; every league has a non-empty name (at most 20 characters) and the same number of divisions (at least 1); league names are unique.
  3. Every division has a non-empty name (at most 20 characters) and at least 2 teams; division names are unique within their league; every division in the file has the same number of teams.
  4. Team `id` matches `^[a-z0-9]+(-[a-z0-9]+)*$`, is at most 40 characters and is unique in the file.
  5. `sponsor` is a key in `teams.yaml`; no two teams share a sponsor.
  6. `prefix` is one of the sponsor's prefixes; `mascot` one of its mascots.
  7. `abbrev` matches `^[A-Z]{3}$` and is unique.
  8. `park` is one of the sponsor's park names (so park names are unique too, since `teams.yaml` makes them unique across sponsors).
  9. `colors` has exactly 2 entries, both in the sponsor's `colors` (compared case-insensitively), and different.
- [x] A test loads `config/league.yaml` and `config/league.dev.yaml` with the real `content/names` and expects no error; checks the first has 20 teams, 2 leagues, 2 divisions per league (`Shape()` = 20, 2, 2) and the second `Shape()` = 6, 2, 1 (matching `config/season.default.yaml` and `config/season.dev.yaml`); and checks every dev team appears in the full file with the same fields.
- [x] A test pins the abbreviation table above: for each team of `config/league.yaml`, a fresh `TeamGenerator`'s `abbrev(prefix, mascot)` called in file order returns the `abbrev` in the file. (This keeps the shipped values honest; editing an abbreviation later means editing this test's expectation, which is fine.)
- [x] A table-driven test with one case per rule above (and unknown keys at each level, via `ParseLeagueFile`), starting from a small valid file and changing one thing.

### 6. Lore paragraphs (`lore.md`, new §4.8)

- [x] Add `### 4.8 The Minor Signatories` after §4.7 (behind the scenes, like the rest of the bible). Ship this text; it names no characters, so no lore name joins the banned list:

```markdown
### 4.8 The Minor Signatories

Not every corp is a megacorp. The **minor signatories** are smaller licensed corps that signed the
Accords late, pay their dues on time and sponsor exactly one team each. The megacorps treat them like
younger cousins at a wedding: tolerated, seated near the kitchen, expected to bring a gift.

- **GLAMWAVE** — *"Be Seen. Always."* Hot pink, sequin silver, velvet night. The fashion house that
  dresses the Skyline. Every outfit has a tracking sequin, "so you're never lost in a crowd." Licenses
  its runway shows to NovaCast and sneers at Synthexa's living fabrics. **The Runway** is a long,
  narrow, open-air park whose outfield is a catwalk; rumor says no foul ball has ever been allowed to
  touch the carpet. Team: the **Glamwave Sequins**.
- **PINGPOINT** — *"Always Connected. Mostly."* Signal green, dial-tone blue, hold-music grey. Runs
  the Sprawl's phone towers and its customer service, which is routed to the Gulp Lunar Call Center.
  The word "Mostly" is trademarked. **The Uplink** sits on top of a transmission tower, open to every
  wind; the scoreboard is said to show the score from three seconds ago. Team: the **PingPoint Lag
  Spikes**.
- **SAFE-T MUTUAL** — *"You're Covered. Terms Apply."* Policy blue, deductible beige, fine-print
  grey. Insures mechs, blimps and Static outages. The policy is nine hundred pages long, and page
  nine hundred is blank "for your protection." The only company in the Sprawl that profits when
  OmniDyne loses. **Premium Park** has a padded outfield wall and a claims desk behind home plate;
  the foul poles are insured for more than the players. Team: the **Safe-T Mutual Actuaries**.
- **ARCADIA** — *"Insert Coin."* Cabinet purple, joystick red, pixel yellow. Arcades and toys: every
  Sprawl kid's first loyalty card. Batteries sold separately; batteries also by subscription.
  **The Arcade** is half indoors, with a giant claw machine over center field. The claw has never won
  anything. Team: the **Arcadia High Scores**.
- **DREAMDECK** — *"Rest Is a Subscription."* Lavender, midnight blue, nightlight amber. Rents sleep
  pods by the minute in the Neon Canyons. Dreams come with ads, licensed from NovaCast; Helios
  powers the pods and bills for the snoring. **The Pillow** is a dome with a soft ceiling and a
  lullaby organ; nobody has ever finished the seventh-inning stretch awake. Team: the **Dreamdeck
  Snoozers**.
- **LITIGRATE** — *"Sue Responsibly."* Legal-pad yellow, mahogany, ink navy. The firm that files most
  of the Sprawl's grievances, billed by the second. The COMMISSIONER is the only client it has never
  invoiced, and it is a little afraid to ask. **The Courthouse** is a ballpark in a courthouse
  rotunda, the jury box is the bleachers, and every called third strike may be appealed. None has
  ever succeeded. Team: the **Litigrate Gavels**.
- **MAGLEV TRANSIT** — *"Mind the Gap."* Line orange, platform grey, tunnel black. Runs the trains
  between the Sprawl's layers and is never late, by its own clocks. Aurelian owns the top stops and
  charges a view tax. **Terminal Park** is a ballpark inside a station concourse; a train passes
  behind the outfield every four minutes, and a home run once rode the 9 line down to the Undercity
  and came back with a ticket. Team: the **Maglev Commuters**.
- **DEEPCORE** — *"Dig Deeper."* Ore brown, headlamp yellow, slate. Mines the Undercity for Old World
  copper and sells it to OmniDyne by the ton. Has an ongoing tunnel dispute with the Runoffs that both
  sides enjoy. **The Quarry** is a ballpark at the bottom of an open pit, sheltered from the wind by
  its own walls; the warning track is still being mined. Team: the **Deepcore Drillers**.
- **SANITRON** — *"We'll Take It From Here."* Hazard green, bin grey, warning orange. Waste robots
  that collect everything the Skyline drops. The robots never forget what they collect, and nobody
  asks what happens to it. **The Compactor** is a sheltered park ringed by humming machines; the
  lost-and-found desk is the size of a hangar. Team: the **Sanitron Scrubbers**.
- **PETRONIX** — *"Love, Uploaded."* Bubblegum pink, chrome, LED blue. Robot pets on monthly affection
  plans. When a plan lapses, the pet keeps waiting by the door. Synthexa calls them "toys"; Petronix
  calls Synthexa's pets "beta." **The Kennel** is an open park where a robot dog fetches every foul
  ball. They're not allowed to fetch home runs, and they're upset about it. Team: the **Petronix
  Robo-Hounds**.
```

### 7. Review checkpoint with the product owner (before the content is locked)

- [x] When sections 1-6 pass `go test ./internal/domain/gen`, **stop and ask the product owner to review** the team table in section 3, the ten sponsor entries and the lore paragraphs. Show the table, not the YAML. Ask about, in one message: names and mascots, parks and their winds, colours, which teams share a division, the dev league's six, and the lore paragraphs.
- [x] Apply the changes, re-run the tests (the abbreviation test catches a renamed team whose abbreviation must change), and record every change and the date of the approval in this story's `Revised <date> (implemented)` note.
- [x] Only then finish the story. **Team IDs are frozen from the approval on**: they key URLs, history and the database (E16.2 refuses an ID change on a seeded league).

### 8. Docs

- [x] `docs/generation.md`: the `minor` kind (never dealt to a random league, the independent minimums), and a new "The persistent league file" section: the format, the nine rules, IDs and abbreviations in the file, sponsors behind the scenes, and that E16.2 seeds from it.

## Out of scope

- Seeding the database from the file, park physics within `fits`, the boot check, `cmd/seed --league`: E16.2.
- Season numbers, seeds and the next season: E16.3. The weekly cycle: E16.4. The dev cycle and its make target: E16.5.
- The other lore changes from M5 plan §14 (the Founding Shuffle, the Audit and the Reveal, the third crown, Grievances): E23.5.
- Gear names per sponsor (the Gavel Bat, the Memory-Foam Mitt…): E20.1.

## Technical notes

- **Packages / files:** `content/names/teams.yaml`, `internal/domain/gen/names.go`, `internal/domain/gen/team.go`, new `internal/domain/gen/leaguefile.go` and `leaguefile_test.go`, `config/league.yaml`, `config/league.dev.yaml`, `lore.md`, `docs/generation.md`.
- **Content-file conventions** (feature-development skill): YAML decoded with `dec.KnownFields(true)` at every level, validated on load with every problem reported, a table-driven test with one case per rule. Write the validation before the content.
- **Nothing random changes.** No new draw anywhere; minors are appended after every existing sponsor and skipped by dealing. Prove it: `TestNamesNeverMoveAnything` and every golden must pass without `-update`, and `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` must print exactly what `main` prints (diff the two outputs).
- **Lore stays behind the scenes:** the `sponsor` key and `kind` never leave `gen`. Nothing in this story touches the database, the API or the web.
- **Go 1.23**, errors as `fmt.Errorf("gen: league file: ...: %w", err)`, lower case, no trailing punctuation.

## Acceptance criteria

- [x] `content/names/teams.yaml` has the ten `kind: minor` sponsors above and `gen.LoadNames("content/names")` accepts it; a `kind: minor` entry with 3 mascots is rejected with a message naming it.
- [x] No random league contains a minor sponsor (test over 200 seeds × 4 sizes), and `TestNamesNeverMoveAnything`, `TestTeamGolden`, the engine goldens and the narration golden pass without `-update`.
- [x] `config/league.yaml` and `config/league.dev.yaml` load and validate with the real names; shapes are (20, 2, 2) and (6, 2, 1).
- [x] Every rule in section 5 has a failing case in the table test, and an invalid file reports all its problems at once (a test with three problems sees three).
- [x] The abbreviation test confirms every `abbrev` in `config/league.yaml` equals the documented algorithm's output in file order.
- [x] `lore.md` has §4.8 with the ten paragraphs; no lore character name is introduced.
- [x] The product owner approved the teams; the date and any changes are in the Revised note.

## Test plan

- `go test ./internal/domain/gen -count=1` (the new loader tests, the minor-kind tests, the existing name and lore tests).
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` and `go test ./internal/narration -count=1`: unchanged without `-update`.
- `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` on this branch and on `main` (a worktree in the scratchpad): identical output.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (note the pre-existing SA4000 finding in `internal/engine/override_test.go:644`).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
