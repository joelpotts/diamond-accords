# E20.1 — Gear: catalog, slots and play

| Field | Value |
|---|---|
| **Epic** | E20 — Gear |
| **Milestone** | M5 |
| **Points** | 8 |
| **Depends on** | E16.2, E24.4 |
| **Blocks** | E20.2, E20.3, E21.2, E22.1, E22.2 |
| **Plan refs** | M5 plan §1 (Gear), §8.7, §11.2, §12, §16 |
| **Area** | backend / engine / content |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** The product owner decided how the unread attributes will count (2026-11-26): **Clutch** is a batter attribute that counts in pressure plate appearances (E24.1); **Composure** is a pitcher attribute (E24.2); **Consistency** is everyone's per-game form spread (E24.3); **Leadership, Stamina and Durability** are never read by the engine, only by abilities that scale with them (E24.4). Revise the inert-attribute rule: `gear.InertAttrs` becomes **Leadership, Stamina, Durability** only. Clutch and Consistency may be a piece's primary bonus (the **Bottomless Cola Rally Cap** goes back to the plan's **Clutch +4, Contact +2**, plus Sugar Rush; **Grandfather's Wooden Bat**'s Consistency +2 is no longer flavour). **Composure** may be a primary bonus only on pieces whose holder is a pitcher (`for: pitcher`). Leadership, Stamina and Durability may appear only on a Prototype whose ability scales with that attribute (E24.4), e.g. **Robo-Pup Bat Boy** keeps Leadership +3 only if it carries a Leadership-scaled ability. Otherwise replace it with BaseRunning.

> **Revised 2026-12-01 (planned):** E16.2 left two hook points for starting gear: `league.BootDeps.StartingGear` (the server's first boot) and `store.FileSeedRequest.After`. `cmd/seed --league --reset` calls `SeedFileLeague` directly, not `Boot`, so pass `After` there as well.

## User story

As a fan, I want some players to carry named pieces of gear (a Piston Bat, a Living Glove that bites, Hover-Cleats) that make them a little better in games, so that the league has physical treasures that can later be stolen, crafted and lost.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **The 2026-11-26 revision is what shipped:** `gear.InertAttrs` is Leadership, Stamina and Durability, built from `domain.AbilityOnlyAttrs()` (E24.4). Clutch and Consistency may be any bonus; Composure may be the **primary** bonus only `for: pitcher` (it may be secondary anywhere, and an `upgrade.attr`); Leadership, Stamina or Durability may only be a secondary bonus of a Prototype whose ability scales with it (`Registry.ScalesWith`), never primary, never `upgrade.attr`. No shipped type carries one. The Rally Cap is **Clutch +4, Contact +2** plus Sugar Rush; Grandfather's Wooden Bat keeps Consistency +2.
- **Robo-Pup Bat Boy is BaseRunning +4, Speed +2** (was BaseRunning +3, Leadership +3). It's a Custom, so it can't carry Leadership, and "replace it with BaseRunning" would have left a single attribute, which a Custom can't have. BaseRunning stays its theme and primary.
- **Signatures:** `Upgrade` is a method, `(*Catalog).Upgrade(p, holder, r)`, since it needs the word and suffix lists (it finds the type by `p.TypeID`). `gear.Serial` returns `(string, error)`. `gear.Starting(cat, cfg, seed, teams []domain.Team) ([]NewPiece, error)`: the lineup is all it reads, so no `TeamRoster` type. `gear.Equip` takes a `gear.Usable` (`func(abilityID string, pitcher bool) bool`). `store.UpsertGearTypes` takes `[]gear.Type` (no `store.GearType`).
- **Added for E20.2/E20.3:** `gear.Event` (a `gear_events` row) and its kind constants, `store.NextGearNumber(ctx, q, typeID)`, `store.GearEvents(ctx, serial)`, `gear.SortPieces`, `gear.SourceStarting`, `gear.ErrMaxRarity`, `Catalog.CustomName`/`PrototypeName`, `gear.HandedTo`. There is no store method yet that moves, upgrades or retires a piece: E20.2 adds them.
- **Starting gear:** `league.StartingGear(cat, cfg, seed)` is the `BootDeps.StartingGear` hook and, wrapped, `FileSeedRequest.After` for `cmd/seed --league --reset`. The shipped league file gives **20 pieces** (12 types; 4 Arcade Paddles and 4 High-Score Wristbands). Unlike the rest of the league file, starting gear depends on team order (one stream, as specified); `docs/generation.md` says so.
- **`cmd/seed --reset`** now deletes `gear_events` and `gear` before the players (`resetReferenceData`); without it the RESTRICT keys would block a reseed.
- **Validation messages** name the file, line, type ID and rule number on every line ("gear.yaml:13 bat: rule 4: ..."): each problem is its own line, not a joined block. Ties for the primary bonus go to the first key alphabetically.
- **The baseline** (`internal/games/testdata/gearless.golden`, commit "test(games): record a gear-less game before gear exists") holds hashes of a stored-team game's `setup_snapshot`, `games.hooks` and narrated events, built with the server's planners. `TestGearlessGamesUnchanged` checks it with `Builder.Gear == nil`; `TestGearlessWithAGearSource` checks a game with `Builder.Gear` and `Abilities` set and every gear type stored is the same bytes. Its update flag is the package's `-update`.
- **`cmd/seed` tests** use `internal/gear/testdata/minimal` (five types using only `clutch_gene`), since their reduced ability catalog can't validate the repo's gear.
- **`make gear-check`** runs `TestRepoContent` and `TestDefinitionHasNoFactionOrOrigin`.
- **The API and events** are untouched, so they carry no gear at all (nothing to grep yet); `gear_types.definition` is checked in `internal/gear`, `internal/store` and `cmd/seed` tests.

Gear is a **thing** a player carries, unlike an ability. It has a name, it can be seen, and in later stories it moves between players (E20.2) and shows on pages and in narration (E20.3). This story builds the foundation: the catalog, the data model, the rules for names and rarity, how gear reaches a game, and the starting gear of the new league.

### Product decisions (already made)

- **Slots:** each player has three: **Bat**, **Glove** and **Kit** (anything worn or carried). One piece per slot (M5 plan §8.7).
- **Effect:** a piece gives attribute bonuses **while carried**, kept separate from base attributes. Gear bonuses don't count toward the +15 growth cap (§11.2). A single piece gives at most **+8 in total**. A rarer piece may also carry an **ability** (an existing ability ID, under the same rules as abilities).
- **Rarity** (weights for every newly made piece: 75 / 20 / 5):
  - **Standard:** one attribute, +3 to +4. Named by its serial: *Gavel Bat #0117*.
  - **Custom:** two attributes, about +6 in total. **Made for one player:** a personal name from the player and a word list (*Hot Sauce's Thunderclap Bat*), kept if the piece is stolen.
  - **Prototype:** a Custom-sized bonus plus an ability, with a sponsor's model name (*Hover-Cleats MK-II*).
- **Catalog:** data in `content/gear/`, each piece with a public name and description and an internal faction and origin. Faction and origin never reach the API, events or the database (lore §0.3, README assumption 15).
- **In the game:** a game's `setup_snapshot` records each player's gear, so replays stay exact. Bonuses are applied in the game setup, not stored in base attributes. A Prototype's ability is attached like a player ability.
- **Starting gear (decided 2026-11-26):** about 10% of generated players start with one Standard piece, so the first Heists have something to steal.
- **The Lost & Found:** a league-wide pool of gear without an owner (`holder_player_id` NULL).
- **Boons only:** bonuses are positive; nothing lowers its holder (README assumption 14).
- **Determinism and calibration:** games where nobody has gear must not change at all, byte for byte, and calibration must not move.

### How it works today

- **Attributes.** `internal/domain/attributes.go:10-46` lists the 28 attributes; `:89-116` is the registry. Standard attributes run 1-100; `VsLHP` and `VsRHP` are platoon attributes on -15..15 (`:94-95`). `domain.AttrByKey` (`:138`) looks one up by key ("Power").
- **Which attributes the engine reads.** A grep of `internal/engine` shows the engine reads Contact, Power, Eye, AvoidK, Gap, VsLHP/VsRHP, Bunting, Speed, BaseRunning, Stealing, Range, Reaction, Hands, ArmStrength, ArmAccuracy, Framing, Blocking, Velocity, Movement, Control, Holding, and Composure (only the pitcher's, with runners in scoring position: `internal/engine/pitch/resolver.go:55`). **Clutch, Stamina, Durability, Consistency and Leadership are not read by the engine.** Abilities already use some of them as flavour (Moonshot's Clutch +5, `content/abilities/starter.yaml:128`).
- **Players.** `domain.Player` (`internal/domain/player.go:12-24`) has `Attrs` and `Abilities []AbilityRef`. `Player.Clone` (`:61-72`) deep-copies.
- **Loading a team.** `store.LoadTeam(ctx, teamID, seasonID)` (`internal/store/reference.go:221-287`) loads the team, its nine players with their **current** attribute version (`loadPlayer`, `:309-361`, `GetCurrentAttributes`) and abilities, and the season's lineup.
- **Building a game.** `games.Builder` (`internal/games/setup.go:32-39`) has `Store`, `Constants` and a `Planner`. `Build` (`:144-158`) calls `b.team` for each side (`:160-173`: `LoadTeam`, then `engine.NewTeamSnapshot`), makes a `Snapshot{Away, Home, Park, Rules}` and calls `Prepare` (`:73-117`), which plans hooks (only when there's no stored manifest), builds them and calls `FromSnapshot` (`:226-233`). `FromSnapshot` copies the snapshot's teams into an `engine.Setup` unchanged. So whatever is in the snapshot's players is what the engine plays.
- **The snapshot.** `games.Snapshot` (`:178-195`) is `games.setup_snapshot`: `away`, `home`, `park`, `rules`, `definitions` (omitempty), `hookSetHash` (omitempty), and `Events` (`json:"-"`). It holds hidden attributes, so it's admin data only. Replays: `games.Service.Run` (`internal/games/service.go:155-230`) uses the stored snapshot when there is one; a stored game is never rebuilt from the teams.
- **Season games.** `league.BuilderSetups.PrepareSetup` (`internal/league/setup.go:21-24`) calls `Builder.Build` with the season's rules and events.
- **Ability hooks.** `games.RosterAbilities` (`internal/games/abilities.go:14-23`) plans one hook per entry in each snapshot player's `Abilities`, through `abilities.Registry.PlanRoster` (`internal/abilities/registry.go:271-295`). A duplicate ability on one player would give two specs with the same ID, which `hooks.NewManifest` rejects (`internal/hooks/spec.go:61-63`). `Registry.Drawable(group)` (`:233-245`) lists the abilities a group (`abilities.DrawPosition`, `abilities.DrawPitcher`) may hold.
- **Abilities in the database.** `abilities` and `player_abilities` (`migrations/00002_reference_data.sql`); the catalog is upserted by `cmd/seed` (`cmd/seed/main.go:143-152`, `store.UpsertAbilities`), not by the server.
- **Content loaders.** `abilities.LoadDir` / `Load(fs.FS, Options)` (`internal/abilities/loader.go:42-104`) and `flavor.LoadDir` are the pattern: YAML with unknown keys rejected, every problem reported with `errors.Join`, a `TestRepoContent` test and a `make abilities-check` target (`Makefile:104-105`).
- **Lore names.** `internal/domain/gen/names.go:76-88` has `bannedAnywhere` and `bannedForPeople`; `bannedWord(s, person)` (`:313-327`) is unexported.
- **Calibration.** `make calibrate-smoke` (`Makefile:210-211`) plays generated average leagues through `cmd/simcli`, never through `games.Builder` or the store, so it can't see gear.
- **League seeding.** E16.2 seeds the persistent league from `config/league.yaml` and leaves a hook point for starting gear (a no-op until this story).
- **Nothing about gear exists yet** in code, content, the schema or the web.

### Decision: how gear bonuses reach the engine

**Gear is folded into the snapshot when a new game is built, and nowhere else.** `games.Builder.Build` loads each player's gear, adds its bonuses to the player's attributes (each clamped to the attribute's max) and appends any usable Prototype ability to the player's `Abilities`, **before** `engine.NewTeamSnapshot`. The snapshot stores these effective players, plus a new `gear` field listing every piece in play. `FromSnapshot` and `Prepare` never apply gear, so a replay or a recovery from the stored snapshot can't apply it twice.

Why this and not a modifier hook:

- **The engine doesn't change at all.** No new code path, no `engine.CodeVersion` bump, no modifier tags, no hook dispatch cost. Gear is just different starting attributes, exactly like a player who was generated a bit better.
- **Gear-less games are byte-identical.** With no pieces, `Equip` returns the player unchanged and the new `gear` field is omitted (`omitempty`), so `setup_snapshot`, `games.hooks` and the event stream are the same bytes as before. A test proves it.
- **Calibration can't move.** Calibration and `simcli` never use `games.Builder` with a gear source, so they never see gear.
- **Replays stay exact.** The stored snapshot is the truth, as today.

What it costs: the snapshot's `attrs` are effective values, not base values. The base values are still in `player_attributes`, and the snapshot's `gear` list says what was added. That's acceptable: the snapshot describes the game as played.

### Decision: rarity is per piece, the catalog gives each type a native rarity

Each catalog **type** has a native rarity and bonuses that fit it. A **piece** (an instance) has its own rarity, bonuses and ability, copied from its type when made. E20.2's Custom Fitting and Workshop raise a piece's rarity with the **upgrade rule** below, so each non-Prototype type also says what it gains on an upgrade.

### Decision: other gaps

- **A Prototype ability the holder can't use is dormant.** The ability is attached only if it's in `Registry.Drawable` for the holder's group in that game (the lineup's pitcher draws `DrawPitcher`, everyone else `DrawPosition`), and the holder doesn't already have it (natively or from another piece). A dormant ability is recorded in the snapshot but plans no hook. The bonuses always apply.
- **Gear abilities don't count toward the 3-abilities cap** (M5 plan §11.2): they belong to the piece, not the player, and the three slots already cap them.
- **Gear factions** are the ability factions (`abilities.Factions`) plus the ten minor signatories of E16.1 (Glamwave, PingPoint, Safe-T Mutual, Arcadia, Dreamdeck, Litigrate, Maglev Transit, Deepcore, Sanitron, Petronix). They stay in YAML: the canonical JSON stored in `gear_types.definition` leaves out `faction` and `origin`.
- **Decision: attributes the engine doesn't read.** Verified in `internal/engine`: Clutch, Stamina, Durability, Consistency and Leadership are never read, and Composure is read only for the pitcher (`internal/engine/pitch/resolver.go:55`). A piece's **primary** bonus (its largest, or its only one) must be an attribute the engine reads for whoever the piece is handed to: Composure counts only on `for: pitcher` pieces. A non-read attribute may appear only as a **secondary** bonus (strictly smaller than or equal to the primary, never the only one), as flavour; the catalog table marks it "(flavour, not read)". So the plan's *Bottomless Cola Rally Cap* (Clutch +4, Composure +2) becomes **Contact +4, Clutch +2** plus Sugar Rush: same size and the same clutch idea, but it does something on the field. *Grandfather's Wooden Bat* (Consistency +2) and *Robo-Pup Bat Boy* (Leadership +3) keep their non-read attribute as the secondary bonus. Platoon attributes are not allowed.
- **Gear types are upserted at server start** as well as by `cmd/seed`, because E20.2 makes new pieces of any type during a Reveal, long after seeding.
- **History:** a small `gear_events` table (one row per thing that happened to a piece) makes a piece's history readable by serial (E20.3) without scanning the ledger's JSON. E20.2 links its rows to the E19.1 ledger.

## Scope

### 1. The catalog format (`content/gear/*.yaml`)

- [x] Three files: `bats.yaml`, `gloves.yaml`, `kit.yaml`, plus `custom-words.txt`, `model-suffixes.txt` and a short `README.md` (the format and the rules below, like `content/flavor/README.md`). Each YAML file is a list of types:

```yaml
- id: piston_bat                 # ^[a-z][a-z0-9_]*$, unique, never renamed
  name: "Piston Bat"             # public, unique, at most 30 characters
  noun: "Bat"                    # used in Custom names: "<Owner>'s <Word> Bat"
  description: "There's a piston in the handle. It hisses on the follow-through."   # public, at most 140
  slot: bat                      # bat, glove or kit
  rarity: custom                 # its native rarity: standard, custom or prototype
  bonuses: {Power: 4, Gap: 2}    # attribute key -> points
  for: any                       # who it's handed to: any (default), position or pitcher
  positions: []                  # optional: only these fielding positions, e.g. [C]
  ability: ""                    # prototype only: the ability it carries
  upgrade:
    attr: ""                     # standard only: the second attribute it gains as Custom
    ability: hydraulic_swing     # standard and custom: the ability it gains as Prototype
  faction: OmniDyne              # internal only, never stored or served
  origin: "OmniDyne pneumatics, sold as sporting goods."   # internal only
```

- [x] **Validation** (`gear.Load(fs.FS, Options)` and `LoadDir`; `Options` carries the ability registry), every problem reported with file, id and rule, unknown keys rejected:
  1. `id` matches `^[a-z][a-z0-9_]*$` and is unique across files; `name` is unique, 1-30 characters, no double quotes; `noun` 1-14 characters; `description` 1-140 characters.
  2. `slot` is `bat`, `glove` or `kit`; `rarity` is `standard`, `custom` or `prototype`.
  3. Bonus keys are standard attributes (`domain.AttrByKey`, range 1-100; not `VsLHP`/`VsRHP`); values are whole numbers of at least 1.
  4. **Budgets:** Standard has exactly 1 attribute worth 3-4. Custom has exactly 2 attributes, 5-7 in total. Prototype has 1-2 attributes, 5-7 in total, and an `ability`. A non-Prototype has no `ability`. Every type totals at most 8.
  5. The primary bonus (the largest; ties: the first in key order) is an attribute the engine reads: not one of `gear.InertAttrs` (Clutch, Stamina, Durability, Consistency, Leadership; keep the list with a comment pointing at the engine), and Composure only if the type is `for: pitcher`. An inert attribute may only be a secondary bonus no larger than the primary. `upgrade.attr` may not be inert.
  6. `ability` and `upgrade.ability` exist in the registry, are positive, and are drawable (`Registry.Drawable`) for at least one group the type is `for` (`any` means either group).
  7. `upgrade.attr` is required for Standard, forbidden otherwise, a standard attribute and not the type's own bonus attribute. `upgrade.ability` is required for Standard and Custom and forbidden for Prototype.
  8. `for` is `any`, `position` or `pitcher`; `positions` are fielding positions (`C`, `1B`, … `RF`) and require `for: position`.
  9. `faction` is in `gear.Factions`; `origin` is not empty.
  10. No lore character name as a whole word in `name`, `noun` or `description` (export `gen.BannedWord(s string, person bool) string` from `internal/domain/gen/names.go:313` and use it with `person = false`).
  11. **Coverage:** for every slot and each group (position, pitcher) there is at least one Standard type it can be handed; for every rarity and each group there is at least one type it can be handed (so a rolled rarity always has a choice).
  12. `custom-words.txt`: 40-120 entries, unique, 3-14 characters, letters, spaces and hyphens only, each word capitalised, no banned names. `model-suffixes.txt`: 10-40 entries, unique, 1-10 characters. One entry per line, `#` comments, order matters (picks are by index).
- [x] A table-driven test with one case per rule above, written before the content.

### 2. The catalog content (ship all of it)

The 14 pieces from M5 plan §8.7 (the Rally Cap's bonuses changed, see the Decisions) plus 19 more: **33 types**, 16 Standard, 10 Custom, 7 Prototype. Abilities are real IDs from `content/abilities/` and `internal/abilities/code`.

**Bats (`bats.yaml`)**

| id | Name | Noun | Rarity | Bonuses | Ability | for | Upgrade attr / ability | Faction | Description |
|---|---|---|---|---|---|---|---|---|---|
| `gavel_bat` | Gavel Bat | Bat | standard | Contact +3 | | any | Eye / `clutch_gene` | Litigrate | Turned from courtroom hardwood. Every hit sounds like a ruling. |
| `turbine_bat` | Turbine Bat | Bat | standard | Power +3 | | any | Gap / `night_owl` | Helios | Spins up with a whine before every swing. |
| `second_chance_bat` | Second-Chance Bat | Bat | standard | AvoidK +4 | | any | Contact / `sewer_rat` | Safe-T Mutual | Comes with a policy covering foul tips. Terms apply. |
| `arcade_paddle` | Arcade Paddle | Paddle | standard | Bunting +4 | | any | Speed / `sugar_rush` | Arcadia | Flat on one side. Plays a jingle when the ball rolls fair. |
| `piston_bat` | Piston Bat | Bat | custom | Power +4, Gap +2 | | any | – / `hydraulic_swing` | OmniDyne | There's a piston in the handle. It hisses on the follow-through. |
| `grandfathers_wooden_bat` | Grandfather's Wooden Bat | Bat | custom | Contact +4, Consistency +2 (flavour, not read) | | any | – / `clutch_gene` | Order of the Horsehide | Plain ash, no chrome, older than the league. It has never broken. |
| `spliced_ash_bat` | Spliced-Ash Bat | Bat | custom | Gap +4, Power +2 | | any | – / `third_eye` | Synthexa | Grown, not carved. The grain moves a little when nobody is looking. |
| `chain_wrapped_bat` | Chain-Wrapped Bat | Bat | prototype | Power +5 | `showboat` | any | – | Chrome Mongrels | Bats are not weapons. Even this one. |
| `hydraulic_slugger` | Hydraulic Slugger | Bat | prototype | Power +4, Contact +2 | `hydraulic_swing` | any | – | OmniDyne | Pressurized before every at-bat. Please stand clear of the hoses. |
| `night_shift_bat` | Night-Shift Bat | Bat | prototype | Contact +3, Power +3 | `night_owl` | any | – | Helios | Hums in the early innings. Glows a soft orange after the 7th. |

**Gloves (`gloves.yaml`)**

| id | Name | Noun | Rarity | Bonuses | Ability | for | Upgrade attr / ability | Faction | Description |
|---|---|---|---|---|---|---|---|---|---|
| `memory_foam_mitt` | Memory-Foam Mitt | Mitt | standard | Hands +3 | | any | Reaction / `human_vacuum` | Dreamdeck | Remembers every ball it has ever caught. Very comfortable. |
| `magnet_mitt` | Magnet Mitt | Mitt | standard | Hands +4 | | any | ArmStrength / `cannon_arm` | Deepcore | Pulled from a mine shaft. Loose change tends to wander toward it. |
| `bubblegum_glove` | Bubblegum Glove | Glove | standard | Reaction +3 | | any | Hands / `human_vacuum` | Gulp | Lightly sticky, lightly sweet. Ask before borrowing. |
| `cloud_catcher` | Cloud Catcher | Glove | standard | Range +3 | | any | Speed / `cannon_arm` | Aurelian | Stitched at altitude. Fly balls seem to drift toward it. |
| `static_mitt` | Static Mitt | Mitt | standard | Framing +4 | | position, `[C]` | Blocking / `home_cooking` | NovaCast | Every pitch it catches looks like a strike on camera. |
| `living_glove` | Living Glove | Glove | custom | Hands +4, Reaction +2 | | any | – / `human_vacuum` | Synthexa | It bites. |
| `iron_gauntlet` | Iron Gauntlet | Glove | custom | Hands +3, ArmStrength +3 | | any | – / `cannon_arm` | OmniDyne | Bolted, not stitched. Not a weapon. |
| `compactor_mitt` | Compactor Mitt | Mitt | custom | Hands +3, ArmAccuracy +3 | | any | – / `human_vacuum` | Sanitron | Whatever goes in, it takes it from here. |
| `vacuum_glove` | Vacuum Glove | Glove | prototype | Range +3, Reaction +3 | `human_vacuum` | any | – | Gulp | Factory-rated for spilled fries. Works on grounders too. |
| `recoil_glove` | Recoil Glove | Glove | prototype | ArmStrength +4, ArmAccuracy +2 | `cannon_arm` | any | – | OmniDyne | Stores the sting of every catch and gives it back on the throw. |

**Kit (`kit.yaml`)**

| id | Name | Noun | Rarity | Bonuses | Ability | for | Upgrade attr / ability | Faction | Description |
|---|---|---|---|---|---|---|---|---|---|
| `instant_replay_visor` | Instant-Replay Visor | Visor | standard | Eye +4 | | any | AvoidK / `third_eye` | NovaCast | Shows every pitch again, slower, from a better angle. |
| `glow_cleats` | Glow-Cleats | Cleats | standard | Stealing +3 | | any | Speed / `speed_demon` | Helios | Light up with every step. Easy to spot, hard to catch. |
| `firewall_chest_protector` | Firewall Chest Protector | Protector | standard | Blocking +4 | | position, `[C]` | Framing / `code_of_honor` | Byte Knights | Nothing gets through. Updates itself overnight. |
| `eternal_rosin_bag` | Eternal Rosin Bag | Rosin Bag | standard | Control +4 | | pitcher | Composure / `seventh_heaven` | Church of the Infinite Inning | It has never run out. It never will. |
| `high_score_wristbands` | High-Score Wristbands | Wristbands | standard | Gap +3 | | any | Contact / `pack_mentality` | Arcadia | Keep a running tally of extra-base hits. Very competitive. |
| `mag_lev_spikes` | Mag-Lev Spikes | Spikes | standard | Speed +3 | | any | BaseRunning / `speed_demon` | Maglev Transit | Hover a quarter-inch off the basepaths. Mind the gap. |
| `torque_arm_brace` | Torque Arm Brace | Arm Brace | standard | Velocity +3 | | pitcher | Movement / `high_voltage` | OmniDyne | Tightens with every pitch. Arms are not weapons. |
| `hover_cleats` | Hover-Cleats | Cleats | custom | Speed +4, BaseRunning +2 | | any | – / `speed_demon` | Aurelian | Lift off on the first step, land on second. |
| `robo_pup_bat_boy` | Robo-Pup Bat Boy | Bat Boy | custom | BaseRunning +3, Leadership +3 (flavour, not read) | | any | – / `pack_mentality` | Petronix | Fetches bats, wags at runs, and is loyal to one player only. |
| `monastery_cap` | Monastery Cap | Cap | custom | Control +3, Composure +3 | | pitcher | – / `strikeout_artist` | Order of the Horsehide | Woven by hand, in silence. Whoever wears it is very calm. |
| `lag_spike_cleats` | Lag-Spike Cleats | Cleats | custom | Stealing +4, Speed +2 | | any | – / `speed_demon` | PingPoint | The runner always arrives a moment before the throw does. |
| `bottomless_cola_rally_cap` | Bottomless Cola Rally Cap | Rally Cap | prototype | Contact +4, Clutch +2 (flavour, not read); plan §8.7 said Clutch +4, Composure +2, see the Decision | `sugar_rush` | any | – | Gulp | Refills itself. Nobody asks from where. |
| `overclock_sleeve` | Overclock Sleeve | Sleeve | prototype | Velocity +3, Movement +3 | `overclocked` | pitcher | – | Byte Knights | Runs hot for the first three innings. That's normal. |

- [x] Each type gets a one-sentence internal `origin` in the lore's voice (who made it and how they'd explain it with a straight face, lore §0). Origins are never shown.
- [x] `custom-words.txt` (64 words, in this order): Thunderclap, Moonbeam, Jackhammer, Lightning, Blockbuster, Afterburner, Neon, Chrome, Comet, Hot Rod, Turbo, Supernova, Wrecking Ball, Laser, Rocket, Gravity, Volcano, Disco, Platinum, Jetstream, Avalanche, Firecracker, Nitro, Starlight, Tornado, Hammerhead, Midnight, Daybreak, Overdrive, Sonic, Quantum, Bulldozer, Dynamo, Cyclone, Whirlwind, Gold Rush, Lucky Seven, Jackpot, Grand Slam, Showstopper, Heartbreaker, Earthquake, Riptide, Boomerang, Wildcat, Haymaker, Knockout, Glitter, Meteor, Satellite, Megawatt, Prime Time, Encore, Sunburst, Jukebox, Pinwheel, Kaiju, Snapdragon, Firefly, Wavelength, Hotline, Mainframe, Payday, Undertow.
- [x] `model-suffixes.txt` (24, in this order): MK-II, MK-III, MK-IV, Mark V, v2.0, v3.1, X, XL, Turbo, Prime, Ultra, 3000, 9000, Deluxe, Pro, Max, Zero, Omega, Plus, GT, EX, Neo, Elite, Infinity.

### 3. Rarity, names, serials and the upgrade rule (`internal/gear`)

- [x] `config/gear.yaml` (embedded through `config/embed.go` like the season defaults, unknown keys rejected, `Validate`):

```yaml
rarityWeights: {standard: 75, custom: 20, prototype: 5}
startingGear: {rate: 0.10}
```

- [x] `gear.RollRarity(r *rand.Rand, w Weights) Rarity`: one `r.IntN(total)` draw.
- [x] **Serials.** Every piece has a number per type, from 1 (`gear.number`), and a serial slug `<type id with hyphens>-<4 digits>`: `piston-bat-0042`. The **serial name** is `<type name> #<4 digits>`: *Piston Bat #0042*. Numbers above 9999 are an error (never expected).
- [x] **Display names** (`gear.Name`), fixed when the piece is made or upgraded and never changed by a move:
  - Standard: the serial name, *Gavel Bat #0117*.
  - Custom: `<Owner>'s <Word> <Noun>`: *Hot Sauce's Thunderclap Bat*. Owner is the player's nickname if they have one, else their last name; the possessive of a name ending in `s` is `s'` (*Jones' Moonbeam Glove*), as narration's `possessive` helper does. Word is `r.IntN(len(words))` from `custom-words.txt`. The piece records `made_for_player_id`.
  - Prototype: `<type name> <suffix>`: *Hover-Cleats MK-II*, suffix `r.IntN(len(suffixes))`.
- [x] **Making a piece:** `gear.Make(cat *Catalog, typeID string, rarity Rarity, holder domain.Player, number int, r *rand.Rand) (Piece, error)`. At its type's native rarity it copies the type's bonuses and ability. Asked for a higher rarity, it applies the upgrade rule once or twice; a lower rarity than native is an error (callers pick types of the rarity they rolled).
- [x] **The upgrade rule** (`gear.Upgrade(p Piece, t Type, holder domain.Player, r *rand.Rand) (Piece, error)`, used by E20.2):
  - Standard to Custom: the bonus attribute becomes 4 (it stays 4 if it was 4) and `upgrade.attr` is added at +2, so the total is 6. The piece gets a Custom name for `holder` and `made_for_player_id = holder`.
  - Custom to Prototype: the bonuses stay; the ability becomes `upgrade.ability`; the piece gets a Prototype name. `made_for_player_id` stays.
  - A Prototype can't be upgraded (an error).
  - Worked example: *Gavel Bat #0117* (Contact +3, upgrade Eye / `clutch_gene`) held by Rex "Hot Sauce" Calloway becomes Custom *Hot Sauce's Jackpot Bat* (Contact +4, Eye +2), then Prototype *Gavel Bat Turbo* (Contact +4, Eye +2, Clutch Gene). Its serial stays `gavel-bat-0117`.
- [x] **Strength** (`gear.Stronger(a, b Piece) bool`), for "the weaker piece goes to the Lost & Found" (E20.2) and "the weakest gear in that slot": higher rarity, then higher bonus total, then having an ability, then the lower serial.

### 4. The data model (one new goose migration, `make migrate-new name=gear`)

```sql
CREATE TABLE gear_types (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL,
    slot        TEXT NOT NULL CHECK (slot IN ('bat', 'glove', 'kit')),
    rarity      TEXT NOT NULL CHECK (rarity IN ('standard', 'custom', 'prototype')),
    definition  TEXT NOT NULL CHECK (json_valid(definition)) -- canonical JSON, without faction or origin
) STRICT;

CREATE TABLE gear (
    serial             TEXT PRIMARY KEY,                 -- 'piston-bat-0042'
    type_id            TEXT NOT NULL REFERENCES gear_types (id) ON DELETE RESTRICT,
    number             INTEGER NOT NULL CHECK (number BETWEEN 1 AND 9999),
    name               TEXT NOT NULL,                    -- display name, see the naming rules
    slot               TEXT NOT NULL CHECK (slot IN ('bat', 'glove', 'kit')),
    rarity             TEXT NOT NULL CHECK (rarity IN ('standard', 'custom', 'prototype')),
    bonuses            TEXT NOT NULL CHECK (json_valid(bonuses)),   -- {"Power": 4, "Gap": 2}
    ability_id         TEXT REFERENCES abilities (id) ON DELETE RESTRICT,
    holder_player_id   TEXT REFERENCES players (id) ON DELETE RESTRICT, -- NULL: the Lost & Found
    made_for_player_id TEXT REFERENCES players (id) ON DELETE RESTRICT, -- Custom and Prototype pieces made for someone
    acquired_season    INTEGER NOT NULL CHECK (acquired_season >= 0), -- season number the holder got it; 0 = before season 1
    source             TEXT NOT NULL,                    -- how the holder got it: 'starting' or an item ID
    retired_into       TEXT REFERENCES gear (serial),    -- melted by the Workshop (E20.2); NULL while it exists
    created_season     INTEGER NOT NULL CHECK (created_season >= 0),
    UNIQUE (type_id, number),
    UNIQUE (holder_player_id, slot)                      -- one piece per slot; NULL holders don't collide
) STRICT;

CREATE INDEX gear_lost_and_found ON gear (serial) WHERE holder_player_id IS NULL AND retired_into IS NULL;

CREATE TABLE gear_events (
    serial          TEXT NOT NULL REFERENCES gear (serial) ON DELETE CASCADE,
    seq             INTEGER NOT NULL CHECK (seq >= 1),   -- per piece, from 1
    season_number   INTEGER NOT NULL CHECK (season_number >= 0),
    kind            TEXT NOT NULL CHECK (kind IN ('issued', 'made', 'claimed', 'stolen', 'seized', 'repossessed',
                        'handed_down', 'upgraded', 'crafted', 'melted', 'lost')),
    from_player_id  TEXT REFERENCES players (id),
    to_player_id    TEXT REFERENCES players (id),
    from_team_id    TEXT REFERENCES teams (id),
    to_team_id      TEXT REFERENCES teams (id),
    source          TEXT NOT NULL,                       -- 'starting' or the item ID
    change_id       INTEGER,                             -- the E19.1 ledger row, when there is one (E20.2)
    PRIMARY KEY (serial, seq)
) STRICT;
```

- [x] Queries in `queries/gear.sql` (then `make sqlc`): upsert a gear type; insert a piece; the next number for a type (`COALESCE(MAX(number), 0) + 1`); the pieces held by a list of players; one piece by serial; the Lost & Found (holder NULL, not retired), ordered by serial; insert a gear event with the next `seq`.
- [x] Store methods (`internal/store/gear.go`): `UpsertGearTypes(ctx, []GearType)`, `PlayerGear(ctx, ids []domain.PlayerID) (map[domain.PlayerID][]gear.Piece, error)`, `LostAndFound(ctx)`, `GearBySerial(ctx, serial)`, and `InsertGear(ctx, q, piece, event)` for use inside a write transaction.
- [x] `cmd/seed` and `cmd/server` load `content/gear` at start (an invalid file stops them, like abilities) and upsert `gear_types` (the server too: see the Decisions). `make gear-check` runs `go test ./internal/gear -run TestRepoContent -count=1`.

### 5. Gear in a game

- [x] `gear.Equip(p domain.Player, pitcher bool, pieces []Piece, usable func(abilityID string, pitcher bool) bool) (domain.Player, []InPlay)`: returns a clone of `p` with every piece's bonuses added and each attribute clamped to its max (`AttrDef.Clamp`), and each Prototype ability appended to `Abilities` (as `AbilityRef{ID: id}`, after the player's own, in slot order bat, glove, kit) if `usable` says so and the player doesn't already have it; otherwise it's recorded as dormant.

```go
// InPlay is one piece as a game used it (setup_snapshot.gear).
type InPlay struct {
    Serial         string         `json:"serial"`
    Name           string         `json:"name"`
    TypeID         string         `json:"typeId"`
    Slot           Slot           `json:"slot"`
    Rarity         Rarity         `json:"rarity"`
    Bonuses        map[string]int `json:"bonuses"`
    Ability        string         `json:"ability,omitempty"`        // attached: plans a hook this game
    DormantAbility string         `json:"dormantAbility,omitempty"` // carried, but not usable by this holder here
    Source         string         `json:"source"`                   // how the holder got it (E20.3 reads it)
}
```

- [x] `games.Builder` gets `Gear GearSource` (an interface with `PlayerGear(ctx, ids []domain.PlayerID) (map[domain.PlayerID][]gear.Piece, error)`; `*store.Store` implements it) and `Abilities *abilities.Registry` for `usable` (`Registry.Drawable(DrawPitcher or DrawPosition)` contains the ID). Nil `Gear` means no gear: tests, exhibitions in tests, and every existing caller stay as they are.
- [x] `Builder.team` (`internal/games/setup.go:160`): after `LoadTeam`, load the nine players' gear, `Equip` each (the lineup's `P` is the pitcher), then `engine.NewTeamSnapshot` with the equipped players. `Build` puts every `InPlay` in `Snapshot.Gear map[domain.PlayerID][]gear.InPlay` with `json:"gear,omitempty"` (nil when nobody has gear; each list in slot order).
- [x] `FromSnapshot` and `Prepare` don't change: a stored snapshot already has effective attributes, and its players' `Abilities` already include attached gear abilities, so `RosterAbilities` plans them on replay too.
- [x] `cmd/server` wires `Gear: st` and `Abilities: abilityRegistry` into the `games.Builder` (`cmd/server/main.go:92`).

**Worked example.** Dash "Hot Sauce" Okafor (not the pitcher) has base Power 71, Gap 48, Eye 55, Contact 98, and the abilities `[clutch_gene]`. They hold *Hot Sauce's Thunderclap Bat* (Custom, Power +4, Gap +2) and *Instant-Replay Visor #0003* (Standard, Eye +4); their glove slot is empty. Their snapshot player has Power 75, Gap 50, Eye 59, Contact 98, abilities `[clutch_gene]`, and `gear["p_1042"]` lists the two pieces. If the bat were a *Chain-Wrapped Bat Pro* (Prototype, Power +5, `showboat`), Power would be 76 and abilities `[clutch_gene, showboat]`, and the game would plan the hook `ability:showboat:p_1042`. A player with Power 98 holding the same bat plays with 100.

### 6. Starting gear (E16.2's hook point)

- [x] `gear.Starting(cat *Catalog, cfg Config, leagueSeed uint64, teams []TeamRoster) []NewPiece`, pure. `r := rng.New(leagueSeed).Stream("gear:start")`. For each team **in `config/league.yaml` order**, for each lineup slot 1-9 in order: draw `r.Float64()`; if it's below `startingGear.rate`, list the Standard types the player can be handed (`for` matches pitcher or position; `positions` contains their lineup position if set), sorted by id, and pick `r.IntN(len)`. Every player gets at most one piece, so slots never collide. Numbers per type follow this order.
- [x] E16.2's seeding transaction inserts them with `source = 'starting'`, `acquired_season = 0`, `created_season = 0`, and one `gear_events` row each (`kind = 'issued'`). A fresh league has about 18 pieces among 180 players.
- [x] `cmd/seed --league ... --dry-run` prints the starting gear (player, slot, piece) and a count by type.
- [x] Random leagues (`cmd/seed` without `--league`, `simcli`, calibration) get **no** gear: the draw lives only in the league seeding path, never in `internal/domain/gen`, so `TestNamesNeverMoveAnything` and the generator goldens don't change.

### 7. Docs

- [x] New `docs/gear.md`: slots, rarity, names and serials, the upgrade rule, how gear reaches a game (the decision above), starting gear, the tables, the catalog rules, and how to add a type.
- [x] `docs/schema.md` (the three tables), `docs/hooks.md` ("Stored with the game": the snapshot's `gear` field and that attached gear abilities plan like player abilities), `docs/generation.md` (one line: random leagues have no gear).

## Out of scope

- Gear items (grants, the Workshop, the Heist, Repossession, the Lost & Found Claim, Hand-Me-Down) and the full-slot rule's Lost & Found push: E20.2.
- Gear on pages, the `/gear/{serial}` page, the Lost & Found list, rarity badges, narration: E20.3. No API field changes here.
- Gear going to the Lost & Found in a Hopper reset: E22.1.
- Gear frequency in the multi-season report: E22.2.
- Visible ratings with gear: ratings stay derived from base attributes (`player_attributes.visible`); E20.3 lists the gear's effect separately.

## Technical notes

- **Packages / files:** `internal/gear` (new: `catalog.go`, `loader.go`, `names.go`, `equip.go`, `starting.go`, `config.go`), `content/gear/`, `config/gear.yaml`, `config/embed.go`, `migrations/<n>_gear.sql`, `queries/gear.sql`, `internal/store/gear.go`, `internal/games/setup.go`, `cmd/server/main.go`, `cmd/seed/main.go`, `internal/domain/gen/names.go` (export `BannedWord`), `Makefile`.
- **Purity:** `internal/gear` does no I/O except in `LoadDir` (like `abilities`); everything else is pure and takes its `*rand.Rand`. It doesn't import `games`, `store` or `league` (the store imports `gear` for the `Piece` type, like it imports `domain`).
- **Determinism:** the starting-gear draw has its own stream (`gear:start`); naming draws come from the stream the caller passes. No map iteration reaches output (sort player IDs and type IDs).
- **Must not change:**
  - gear-less games: `setup_snapshot`, `games.hooks` and events are byte-identical;
  - calibration: `make calibrate-smoke` output identical to `main`'s;
  - generator output and goldens (`internal/domain/gen`), and every engine golden;
  - `engine.CodeVersion` (no engine code changes).
- **Gotchas:** the 3-ability cap (E19.1) counts `player_abilities` only, never gear. The `UNIQUE (holder_player_id, slot)` constraint is what enforces one piece per slot; SQLite treats NULLs as distinct, so the Lost & Found can hold many pieces of a slot.

## Acceptance criteria

- [x] `make gear-check` passes on the shipped content: 33 types (16 Standard, 10 Custom, 7 Prototype), including the 14 pieces of M5 plan §8.7 with their stated bonuses and abilities (the Rally Cap as decided above), 64 custom words and 24 suffixes.
- [x] Each validation rule of Scope §1 has a failing case in a table-driven test that names the file, id and rule.
- [x] `gear_types.definition`, `gear`, the API and events contain no `faction` or `origin` (a test greps the stored definition JSON).
- [x] `gear.Make` and `gear.Upgrade` produce the worked example's names and bonuses exactly (`gavel-bat-0117`, *Hot Sauce's Jackpot Bat* with the word index fixed by the test's stream).
- [x] `TestGearlessGamesUnchanged`: with `Builder.Gear` set and nobody holding gear, a season game's `setup_snapshot`, `games.hooks` and full event stream are byte-identical to the same game built with `Builder.Gear == nil`. The baseline is committed before the change.
- [x] A game with gear: the snapshot's players carry the effective attributes of the worked example, `gear` lists the pieces, an attached Prototype ability plans its hook, a dormant one doesn't, and a duplicate ability isn't added twice.
- [x] A stored game with gear replays from its `setup_snapshot` to the same events (`games.Service.Run` on the stored snapshot), and the replay doesn't apply the bonuses again.
- [x] Starting gear for the 20-team league seed is deterministic (the same pieces, serials and holders for the same seed), every piece is Standard and handed to an eligible player, and the count is between 8 and 30 (about 18 expected).
- [x] `make calibrate-smoke` output is identical to `main`'s.

## Test plan

- `go test ./internal/gear -count=1` (validation table, names, upgrade, strength, `Equip`, `Starting`), `make gear-check`.
- `go test ./internal/games ./internal/league ./internal/store -count=1` (builder with and without gear, replay, store round trip with `storetest.New(t)`).
- `make sqlc` then `make sqlc-check`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- `go test ./internal/domain/gen -count=1`; `go run ./cmd/seed --league config/league.yaml --dry-run` and read the starting gear aloud.
- `make calibrate-smoke` here and in a `main` worktree (`git worktree add <scratchpad>/main-wt main`), then `diff` the tables: identical.
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
