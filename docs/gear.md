# Gear (E20.1)

Gear is a **thing** a player carries: a *Piston Bat*, a *Living Glove* that bites, *Hover-Cleats*. Unlike an ability, it has a name, it can be seen, and (from E20.2) it moves between players. While carried, a piece makes its holder a little better in games.

Code: `internal/gear` (pure, except `LoadDir`). Content: `content/gear/` (format and rules in its [README](../content/gear/README.md)). Config: `config/gear.yaml` (embedded). Tables: `gear_types`, `gear`, `gear_events` ([schema.md](schema.md#gear-e201)).

## Slots and effects

- Three slots per player: **bat**, **glove** and **kit** (anything worn or carried). One piece per slot: `UNIQUE (holder_player_id, slot)` enforces it.
- A piece adds attribute bonuses while carried, at most **+8** in total. Bonuses are never stored in base attributes and don't count toward the +15 growth cap. Visible ratings stay derived from base attributes.
- A Prototype also carries an **ability**. It doesn't count toward the 3-abilities cap: it belongs to the piece.
- Boons only: every bonus is positive.

## Rarity

Every newly made piece rolls its rarity with `gear.RollRarity` (one `r.IntN` over `rarityWeights`, 75 / 20 / 5).

| Rarity | Bonuses | Name |
|---|---|---|
| Standard | one attribute, +3 to +4 | its serial name: *Gavel Bat #0117* |
| Custom | two attributes, 5-7 in total (about +6) | made for one player: *Hot Sauce's Thunderclap Bat* |
| Prototype | Custom-sized, plus an ability | a sponsor's model name: *Hover-Cleats MK-II* |

Each catalog **type** has a native rarity; a **piece** has its own rarity, bonuses and ability, copied from its type when made (`gear.Make`).

## Names and serials

- **Number:** per type, from 1 (`store.NextGearNumber`); above 9999 is an error.
- **Serial:** `<type id with hyphens>-<4 digits>`: `piston-bat-0042`. Never changes.
- **Serial name:** `<type name> #<4 digits>`: *Piston Bat #0042*.
- **Display name** (`gear.name`), fixed when the piece is made or upgraded, never changed by a move:
  - Standard: the serial name.
  - Custom: `<Owner>'s <Word> <Noun>`. Owner is the nickname, else the last name; a name ending in *s* takes *s'* (*Jones' Moonbeam Glove*). The word is `r.IntN` over `custom-words.txt`. The piece records `made_for_player_id` and keeps its name if it's stolen.
  - Prototype: `<type name> <suffix>`, the suffix `r.IntN` over `model-suffixes.txt`.

Name draws come from the stream the caller passes.

## The upgrade rule

`Catalog.Upgrade(piece, holder, r)` (E20.2's Custom Fitting and Workshop) raises a piece one rarity:

- **Standard to Custom:** its bonus becomes 4 (it stays 4 if it was 4) and the type's `upgrade.attr` is added at +2 (total 6). A Custom name for `holder`, made for them.
- **Custom to Prototype:** the bonuses stay; it gains the type's `upgrade.ability` and a Prototype name. Made-for stays.
- A Prototype can't be upgraded (`gear.ErrMaxRarity`).

`gear.Make` at a rarity above the type's native one applies the rule once or twice; below it is an error.

Worked example: *Gavel Bat #0117* (Contact +3; upgrade Eye / `clutch_gene`) held by Rex "Hot Sauce" Calloway becomes *Hot Sauce's Jackpot Bat* (Contact +4, Eye +2), then *Gavel Bat Turbo* (Contact +4, Eye +2, Clutch Gene). The serial stays `gavel-bat-0117`.

**Strength** (`gear.Stronger`): higher rarity, then a higher bonus total, then having an ability, then the lower serial. The weaker piece is the one that goes to the Lost & Found (E20.2).

## How gear reaches a game

**Gear is folded into the snapshot when a new game is built, and nowhere else.**

- `games.Builder.Build` loads each player's pieces (`Builder.Gear`, a `GearSource`: `*store.Store`) and calls `gear.Equip` **before** `engine.NewTeamSnapshot`: every bonus is added to the player's attributes (each clamped to its range), and each Prototype ability is appended to the player's `Abilities` (after their own, in slot order).
- An ability is **attached** only if the holder's draw group may draw it (`Builder.Abilities.Drawable`: the lineup's pitcher draws `DrawPitcher`, everyone else `DrawPosition`) and the holder doesn't already have it, natively or from another piece. Otherwise it's **dormant**: recorded, but it plans no hook. Bonuses always apply.
- `setup_snapshot.gear` lists every piece in play by holder, in slot order (`gear.InPlay`: `serial`, `name`, `typeId`, `slot`, `rarity`, `bonuses`, `ability` or `dormantAbility`, `source`). It's left out when nobody carries gear.
- `Prepare` and `FromSnapshot` never apply gear. A replay or a recovery plays the stored snapshot's effective attributes, so bonuses can't apply twice, and attached abilities plan their hooks like any player ability (`games.RosterAbilities`).

Why not a modifier hook: the engine doesn't change at all (no new code path, no `engine.CodeVersion` bump), a game where nobody carries gear is byte-identical to one built before gear existed (`TestGearlessGamesUnchanged`, `TestGearlessWithAGearSource`), and calibration can't move, because calibration and `simcli` never build games through `games.Builder` with a gear source. The cost: the snapshot's `attrs` are effective values; base values stay in `player_attributes`, and `gear` says what was added.

## Starting gear

A new persistent league gets starting gear, so the first Heists have something to steal. `gear.Starting(catalog, config, leagueSeed, teams)` (pure) draws from `rng.New(leagueSeed).Stream("gear:start")`:

1. For each team **in `config/league.yaml` order**, for each lineup slot 1-9: one `r.Float64()`.
2. Below `startingGear.rate` (0.10), the player gets one Standard piece: the Standard types they can be handed (`for` matches pitcher or position; `positions` contains their lineup position if set), sorted by ID, pick `r.IntN(len)`.

Every player gets at most one piece; numbers per type follow this order. Unlike the rest of the league file's randomness, starting gear depends on team order: it's one stream.

`league.StartingGear` inserts the pieces inside E16.2's seed transaction (`league.BootDeps.StartingGear` on the server's first boot, `store.FileSeedRequest.After` for `cmd/seed --league --reset`) with `source = 'starting'`, seasons 0, and one `issued` event each. The shipped league file gives **20 pieces** among 180 players. `cmd/seed --league config/league.yaml --dry-run` lists them and a count by type.

**Random leagues get no gear:** the draw lives only in the league seeding path, never in `internal/domain/gen`, so `cmd/seed --teams`, `simcli`, calibration and the generator goldens are unchanged.

## The Lost & Found

A league-wide pool of pieces without a holder (`holder_player_id` NULL, not melted): `store.LostAndFound`. Nothing puts pieces there yet (E20.2, E22.1).

## Where things are loaded

- The server and `cmd/seed` load `content/gear` at start (an invalid catalog stops them) and upsert `gear_types` (`store.UpsertGearTypes`). The server does it on every boot, since a Reveal can make a piece of any type long after seeding.
- `gear_types.definition` is the type's canonical JSON **without** faction or origin (`Type.Definition`); faction and origin never reach the database, the API or events.
- `make gear-check` validates the shipped catalog.

## The catalog

33 types: 16 Standard, 10 Custom, 7 Prototype. Two attributes the engine reads only for some players need care:

- **Composure** is read only for the pitcher, so it may be a piece's primary bonus only `for: pitcher` (*Monastery Cap*, *Eternal Rosin Bag*'s upgrade).
- **Leadership, Stamina and Durability** are never read by the engine (E24.4). A piece may carry one only as a secondary bonus of a Prototype whose ability scales with it (`Registry.ScalesWith`). None of the shipped types does.

| Type | Slot | Rarity | Bonuses | Ability | For | Upgrade |
|---|---|---|---|---|---|---|
| Gavel Bat | bat | standard | Contact +3 | | any | Eye / `clutch_gene` |
| Turbine Bat | bat | standard | Power +3 | | any | Gap / `night_owl` |
| Second-Chance Bat | bat | standard | AvoidK +4 | | any | Contact / `sewer_rat` |
| Arcade Paddle | bat | standard | Bunting +4 | | any | Speed / `sugar_rush` |
| Piston Bat | bat | custom | Power +4, Gap +2 | | any | `hydraulic_swing` |
| Grandfather's Wooden Bat | bat | custom | Contact +4, Consistency +2 | | any | `clutch_gene` |
| Spliced-Ash Bat | bat | custom | Gap +4, Power +2 | | any | `third_eye` |
| Chain-Wrapped Bat | bat | prototype | Power +5 | `showboat` | any | |
| Hydraulic Slugger | bat | prototype | Power +4, Contact +2 | `hydraulic_swing` | any | |
| Night-Shift Bat | bat | prototype | Contact +3, Power +3 | `night_owl` | any | |
| Memory-Foam Mitt | glove | standard | Hands +3 | | any | Reaction / `human_vacuum` |
| Magnet Mitt | glove | standard | Hands +4 | | any | ArmStrength / `cannon_arm` |
| Bubblegum Glove | glove | standard | Reaction +3 | | any | Hands / `human_vacuum` |
| Cloud Catcher | glove | standard | Range +3 | | any | Speed / `cannon_arm` |
| Static Mitt | glove | standard | Framing +4 | | catchers | Blocking / `home_cooking` |
| Living Glove | glove | custom | Hands +4, Reaction +2 | | any | `human_vacuum` |
| Iron Gauntlet | glove | custom | Hands +3, ArmStrength +3 | | any | `cannon_arm` |
| Compactor Mitt | glove | custom | Hands +3, ArmAccuracy +3 | | any | `human_vacuum` |
| Vacuum Glove | glove | prototype | Range +3, Reaction +3 | `human_vacuum` | any | |
| Recoil Glove | glove | prototype | ArmStrength +4, ArmAccuracy +2 | `cannon_arm` | any | |
| Instant-Replay Visor | kit | standard | Eye +4 | | any | AvoidK / `third_eye` |
| Glow-Cleats | kit | standard | Stealing +3 | | any | Speed / `speed_demon` |
| Firewall Chest Protector | kit | standard | Blocking +4 | | catchers | Framing / `code_of_honor` |
| Eternal Rosin Bag | kit | standard | Control +4 | | pitcher | Composure / `seventh_heaven` |
| High-Score Wristbands | kit | standard | Gap +3 | | any | Contact / `pack_mentality` |
| Mag-Lev Spikes | kit | standard | Speed +3 | | any | BaseRunning / `speed_demon` |
| Torque Arm Brace | kit | standard | Velocity +3 | | pitcher | Movement / `high_voltage` |
| Hover-Cleats | kit | custom | Speed +4, BaseRunning +2 | | any | `speed_demon` |
| Robo-Pup Bat Boy | kit | custom | BaseRunning +4, Speed +2 | | any | `pack_mentality` |
| Monastery Cap | kit | custom | Control +3, Composure +3 | | pitcher | `strikeout_artist` |
| Lag-Spike Cleats | kit | custom | Stealing +4, Speed +2 | | any | `speed_demon` |
| Bottomless Cola Rally Cap | kit | prototype | Clutch +4, Contact +2 | `sugar_rush` | any | |
| Overclock Sleeve | kit | prototype | Velocity +3, Movement +3 | `overclocked` | pitcher | |

## Adding a type

1. Add it to `bats.yaml`, `gloves.yaml` or `kit.yaml` following [the rules](../content/gear/README.md#rules): a new `id` (never renamed later), a public name and description that reference the lore without explaining it, a faction and a straight-faced origin.
2. Give a Standard type an `upgrade.attr` and an `upgrade.ability`, a Custom type an `upgrade.ability`.
3. Run `make gear-check`. Update the counts in `TestRepoContent` and the table above.
4. Words and suffixes: append to the end of the text lists (picks are by index).
