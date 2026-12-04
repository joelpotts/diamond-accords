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

A league-wide pool of pieces without a holder (`holder_player_id` NULL, not melted): `store.LostAndFound`. A piece lands there when a stronger one takes its slot (E20.2) or its holder is Hoppered (E22.1).

## Gear items (E20.2)

Eight offseason items (code items in `internal/offseason/items/gear.go`, kind `gear`, M5 plan §8.7). Like every item they're pure: they change the league's gear in memory through `offseason.Context` helpers, and the Reveal saves it.

**The gear state.** `offseason.League.Gear` (`*offseason.GearState`) holds every piece not melted, held or in the Lost & Found, each type's next number, the serials made this offseason, and a log of every gear event in order. It's cloned and restored with the league, so an item the Reveal rolls back (`ErrNoTarget` from `Apply`) rolls its gear back too. `store.LoadOffseasonGear` fills it; both `weekend.Auditor` and `weekend.Revealer` load it when their `Gear` catalog is set, so the Audit offers a gear item only when the Reveal could apply it. With no catalog (`Gear` nil) gear items are never eligible.

**One rule for every move: `Context.GiveGear(piece, player, kind, source)`.** It gives the piece to the player in its slot. An empty slot holds it. A full slot keeps the stronger piece (`gear.Stronger`) and sends the weaker, whichever arrived, to the Lost & Found with a `lost` event. Every move sets the piece's `source` (the item) and `acquired_season` (the season just played). The items choose receivers so the new piece is the stronger one wherever they can.

**Rankings:**
- *Weakest gear in a slot* (`Context.WeakestHolder`): the team's players ordered by their piece in that slot, weakest first; an empty slot is the weakest of all; ties by batting order. Only players who can be handed the piece's type count.
- *Best-geared* and *least gear* (`BestGeared`, `LeastGeared`): the sum over a player's pieces of `PieceScore` = (rarity rank + 1) × 10 + bonus total (Standard 1, Custom 2, Prototype 3); ties by batting order.
- *Finished above*: a better final rank league-wide (`Context.Above`). *Directly above in the division* (`items.DirectlyAbove`): the division's team with the next better league rank.

| Item | Tags | Eligible when | What it does |
|---|---|---|---|
| Equipment Grant | gear, contact, defense | a Standard piece would be held by someone | Rolls the rarity (75/20/5). Pairs (player, type of that rarity) the player can be handed, whose ability (a Prototype's) they could use, and that would be held: empty slots first, else pieces stronger than what they hold. One player (batting order), then one of their types (by ID). A rarity nobody can take falls back to Standard. Makes it (`made`) |
| Sponsor Prototype | gear, oddity | some Prototype pair works | One pair (player, Prototype type) uniformly, same conditions. Makes it (`made`) |
| The Workshop | gear, oddity | two pieces, or a grant would work | The team's two weakest pieces: A (stronger) and B. A keeps its serial, type, slot and holder; its rarity is one above the higher of the two (capped at Prototype); bonuses by `items.CraftBonuses` (per-attribute maximum, two largest, at most 7, a Custom with one attribute gains A's or B's type's `upgrade.attr` at +2, at least 5); a Prototype keeps A's ability, else B's, else gets A's type's. Renamed for its holder. B is melted into A (`retired_into`, `melted`); A gets `crafted`. With fewer than two pieces: an Equipment Grant, its rows marked `"fallback": "equipment_grant"` |
| Custom Fitting | gear, team | a Standard or Custom piece | One of them (by serial) is upgraded one rarity for its holder (`upgraded`) |
| Lost & Found Claim | gear, underdog | a Lost & Found piece would improve a slot | One such piece (by serial) to the team's weakest holder in its slot (`claimed`) |
| The Heist | gear, underdog | a team above holds a piece | One piece held by a team that finished above (by serial; only pieces that would be held when there are any) to the receiver's weakest holder in that slot (`stolen`, `from_team_id` the victim). It keeps its name |
| Repossession | gear, underdog | not first in its division, and the team directly above holds a piece | That team's strongest piece to the receiver's weakest holder in that slot (`repossessed`) |
| Hand-Me-Down | gear, team | a pass would improve the receiver's slot | The best-geared player passes the least-geared other player the piece that gains them the most (`PieceScore` difference over what they hold there), ties by slot (`handed_down`) |

Every choice sorts its candidates (players in batting order, pieces by serial, types by ID) before one `IntN` on the item's stream. Names (a Custom's word, a Prototype's suffix) are drawn in `Apply` from `offseason.GearNameStream` (`offseason.gearnames:<team>:<item>`), since `Apply` gets no stream. The equipment grant's slot hint from the candidate's category isn't used: items don't see the category behind their candidate.

**The ledger.** Each gear event is one `offseason_changes` row of kind `gear` with the piece in `before`/`after` `extra` (`serial`, `name`, `slot`, `rarity`, `bonuses`, `ability`, `holderPlayerId`, `holderTeamId`, and in `after` the `event`), `targets.gear` the serial, the player it went to (or left, for `lost` and `melted`), and `other_team_id` when it came from another team. A new piece has no `before`.

**Saving** (`store.SaveOffseasonGear`, in the Reveal's transaction): new pieces are inserted, changed ones updated, and every logged event is appended to `gear_events` with `change_id` set to its ledger row's `seq` in that season's `offseason_changes`. The log and the `gear` ledger rows match one to one, in order; a mismatch rolls the Reveal back. Because `UNIQUE (holder_player_id, slot)` is checked per statement, every touched piece's holder is cleared before the final rows are written.

**In the Reveal API**, `reveal.teams[].gear` lists the gear changes ([api.md](api.md)).

## On the pages (E20.3)

- **API:** `GET /players/{id}` lists the player's `gear`; `GET /gear/{serial}` is a piece and its history; `GET /gear/lost-and-found` pages the Lost & Found ([api.md](api.md)). Store views: `store.PlayerGearViews`, `GearView`, `LostAndFoundViews`; the wording of provenance and history lives in `dto.Provenance` and `dto.EventText`.
- **Player page:** a Gear section after Abilities, in the same column: Bat, Glove and Kit, each a `GearItem` (name linking to the piece, a rarity badge, the serial name under a Custom or Prototype name, the effect, the provenance) or "Empty", and a link to the Lost & Found.
- **`/gear/:serial`:** the piece's name as the h1, its badge, slot, serial and type names, description, effect, holder (player and team links) or "In the Lost & Found", and the history as a plain list. An unknown serial gets the themed "No such piece of gear".
- **`/gear`:** the Lost & Found as a table (slot, name with badge, effect, since), 50 a page with Previous and Next (`?page=`), and "Nothing here. Everything has been claimed." when empty.
- Static: text badges (`GearRarityBadge`: Standard plain, Custom accent, Prototype accent-2), no animation, a pointer on every link.

## Gear moments (E20.3)

The first time in a game a Custom or Prototype piece helps its holder, the broadcast mentions it. `games.GearMoments` plans one hook (ID `gear`, kind `gear`, factory `gear.moments` v1, priority 200) when the snapshot's `gear` has any such piece, with one params entry per piece (`playerId`, `side`, `serial`, `name`, `ref`, `rarity`, `slot`, `moment`, `stolen`) in player-ID then slot order. A game with only Standard gear, or none, gets no hook and stays byte-identical.

The moment is the piece's primary bonus's (`gear.MomentFor`):

| Primary bonus | Moment |
|---|---|
| Contact, Power, Gap, Bunting, Clutch, Consistency | the holder's first hit or home run |
| Eye, AvoidK | the holder's first walk, hit or home run |
| Speed, BaseRunning, Stealing | the holder's first stolen base or run scored |
| Hands, Range, Reaction, ArmStrength, ArmAccuracy (and Framing/Blocking off the catcher) | the first out whose fielders include the holder |
| Framing, Blocking, held by the catcher | the first strikeout while the holder's team is in the field |
| Velocity, Movement, Control, Composure, Holding | the holder's first strikeout as pitcher |

The hook runs on those events, draws nothing, and emits one `gear_moment` custom event per piece per game (`events.GearMoment`: `serial`, `name`, `ref`, `rarity`, `slot`, `playerId`, `side`, `stolen`), importance 1 (2 for a Prototype), tags `gear` and `gear:<rarity>`, narration key `gear.<slot>` or `gear.<slot>.stolen` (a piece got by the Heist, Repossession or a seizure reads as stolen). Lines are in `content/narration/gear.yaml` ([narration.md](narration.md)).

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
