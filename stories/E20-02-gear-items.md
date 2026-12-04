# E20.2 — Gear items

| Field | Value |
|---|---|
| **Epic** | E20 — Gear |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E20.1, E19.1, E19.6 |
| **Blocks** | E21.2, E22.2, E23.1 |
| **Plan refs** | M5 plan §8 (intro), §8.7 (Gear items), §11.2, §12 |
| **Area** | backend / content |
| **Status** | Done |

> **Revised 2026-12-03 (planned):** From E19.5 (implemented): a change to another team's player (a theft's victim, a defendant) sets its own `TeamID` (the Reveal keeps it) and `OtherTeamID`; `store.OffseasonReveal` groups ledger rows by block (reveal order), so it shows in the receiver's entry. Pick victims with `Context.Above(team)` (teams that finished above, best first) and reuse `items.source`-style best-OPS picks with `Context.ByStat`.

> **Revised 2026-12-04 (planned):** From E20.1 (implemented): upgrades are a method, `cat.Upgrade(piece, holder, r)` (`gear.ErrMaxRarity` for a Prototype); `gear.Make(cat, typeID, rarity, holder, number, r)`; there is no `gear.Name` (names are set by `Make`/`Upgrade`, through `Catalog.CustomName`/`PrototypeName`). Numbers come from `store.NextGearNumber(ctx, q, typeID)`; new pieces go in with `store.InsertGear(ctx, q, piece, gear.Event{...})` inside the Reveal's transaction. **No store method yet moves, upgrades or retires a piece**, or appends an event to an existing one (the `InsertGearEvent` query does, with the next `seq`): add them here. Items are pure, so the league's gear (`store.PlayerGear` for the rosters, `store.LostAndFound`) goes on `offseason.Context`, loaded in **both** `weekend.Auditor.RunTx` and `weekend.Revealer.RunTx`. Weights: `gear.DefaultConfig().RarityWeights` with `gear.RollRarity`. Robo-Pup Bat Boy is BaseRunning +4, Speed +2.

## User story

As a fan following the offseason, I want teams to win, craft, claim and steal named gear, so that a stolen Piston Bat can be followed around the league season after season.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **No store-backed `gear.Receive(q, ...)`.** E19.1's items are pure, so gear lives in memory on `offseason.League.Gear` (`*offseason.GearState`: every live piece, the next numbers, the serials made this offseason, and an ordered log of gear events). It's cloned and restored with the league, so the Reveal's rollback of an item covers its gear. The full-slot rule is `Context.GiveGear(piece, player, kind, source)`; the other helpers are `MakeGear`, `UpgradeGear`, `RecordGear` (the Workshop), `WeakestHolder`, `BestGeared`/`LeastGeared` (`PieceScore`), `CanHand`, `AbilityUsable`, `Fits`, `Improves`, `GearOf`, `TypesOf`, `Prospect`. `items.DirectlyAbove` and `items.CraftBonuses` are exported for tests.
- **Loading and saving:** `store.LoadOffseasonGear` and `store.SaveOffseasonGear`, called by `weekend.Auditor` and `weekend.Revealer` when their new `Gear` catalog is set (`GearWeights` for rarity rolls); `cmd/server` sets both. Not through `StateExtension`: saving needs the ledger rows' `seq`. Saving inserts new pieces, clears then rewrites every touched piece (`UNIQUE (holder, slot)` is checked per statement) and appends `gear_events`.
- **`change_id` is the ledger row's `seq`** within that season's `offseason_changes` (its key is `(season_id, seq)`, there's no integer ID). Each gear event is exactly one ledger row of the new kind `gear` (`offseason.ChangeGear`), matched one to one in order; a mismatch rolls the Reveal back.
- **Ledger row shape:** `before`/`after` carry the piece in `extra` (`offseason.GearSnapshot`: `serial`, `name`, `slot`, `rarity`, `bonuses`, `ability`, `holderPlayerId`, `holderTeamId`; `after.event` names the gear event; `after.retiredInto` for a melted piece). `targets.gear` is the serial. A piece pushed to the Lost & Found, and the Workshop's melted piece, get their own rows (`lost`, `melted`).
- **No slot hint:** items don't see the category behind their candidate (`ChooseTargets(c, team, r)`), so Equipment Grant picks any slot. Its candidates are (player, type) pairs: empty slots first, else pieces stronger than what's held (a per-pair comparison rather than "weaker than the weakest type would make"). Eligible when a Standard pair exists, so the Standard fallback always works.
- **Tags:** Equipment Grant has `gear, contact, defense` (an item has at most 3 tags; `speed` dropped). Public names have no "⚖" ("The Heist", "Repossession"), like Hostile Takeover.
- **The Heist** prefers pieces that would be held by the receiver; when none would, any piece of a team above (it then goes to the Lost & Found).
- **Names** are drawn in `Apply` from `offseason.GearNameStream(seed, team, item)` (`offseason.gearnames:<team>:<item>`): `Apply` gets no stream. The Workshop's worked example uses seed 194, whose T02 stream draws *Encore* first.
- **The Workshop** renames the result by its new rarity even when both inputs were Prototypes (a new suffix), and sets made-for to the holder when it was unset.
- **Added: the public Reveal's gear.** `reveal.teams[].gear` (documented in `docs/api.md` as filled by E20.2, shape from E23.1) is `[]dto.GearChangeDTO`: `{kind, serial, name, rarity, slot, to?, from?, bonuses, ability?}` with kinds `granted`, `crafted`, `upgraded`, `claimed`, `stolen`, `repossessed`, `handed_down`, `lost`. Melted pieces aren't listed; gear rows aren't repeated in `item.changes`. The web types stay as they are (E23.1 types the Reveal).
- **simcli `items` and `offseason`** give their fixture league content/gear with starting gear at a 30% rate (every fourth piece in the Lost & Found), and print gear changes.
- **Tests:** `internal/offseason/items/gear_items_test.go` (each item, the worked example, `CraftBonuses`, eligibility, a property test over 40 random leagues with shuffled standings, determinism), `TestEveryItem` with random gear, and `internal/offseason/weekend/gear_test.go` (a Reveal of gear items saved and linked, the Audit with gear, idempotence).

E20.1 built the gear catalog, the `gear` table, names, serials and the upgrade rule. E19.1 built the item registry (data items and code items, with metadata, eligibility, target helpers, caps and the `offseason_changes` ledger). This story adds the eight gear items of M5 plan §8.7 as **code items** in that registry, plus the one rule every gear move follows: a full slot pushes the weaker piece to the Lost & Found.

### Product decisions (already made)

- Gear items join the item pool and are drawn like any other (M5 plan §8.7, tag `gear`). All items are boons for the receiving team; ⚖ items also take from another team, always one that **finished above** the receiver (§8 intro).
- **When a slot is full,** a newly gained piece replaces the weaker one, which goes to the **Lost & Found**.
- **Rarity weights apply to every newly made piece** (75 / 20 / 5, `config/gear.yaml`, E20.1).
- Custom pieces keep their personal name when they move (*the stolen Hot Sauce's Thunderclap Bat*).
- Gear moves are recorded in `offseason_changes`, so a piece's history (made, stolen, crafted, lost) can be read back (§12).
- No item moves players between teams (§1, Roster churn). Gear moves; players don't.

The eight items (§8.7):

| Item | Effect |
|---|---|
| Equipment Grant | A random player gets a new piece for an empty slot (or one better than what they hold) |
| Sponsor Prototype | A random player gets a Prototype piece |
| The Workshop | Two of the team's pieces are melted into one piece of the next rarity, keeping the better bonuses. With fewer than two pieces, the team gets an Equipment Grant instead |
| Custom Fitting | One of the team's pieces is upgraded one rarity |
| Lost & Found Claim | The team claims a random piece from the Lost & Found |
| The Heist ⚖ | A random piece is stolen from a team that finished above, and handed to the receiver's player with the weakest gear in that slot |
| Repossession ⚖ | The receiver takes the best piece from the team that finished directly above them in their division |
| Hand-Me-Down | The team's best-geared player passes one piece to the player with the least gear |

### How it works today

- **E20.1 (`internal/gear`):** `Catalog` and `Type` (slot, native rarity, bonuses, `for`, `positions`, `ability`, `upgrade.attr`, `upgrade.ability`), `RollRarity`, `Make`, `Upgrade` (Standard → Custom → Prototype), `Stronger(a, b)` (rarity, then bonus total, then having an ability, then lower serial), `Name`. Tables `gear` (`holder_player_id` NULL = the Lost & Found, `retired_into` set when melted, `source`, `acquired_season`, `UNIQUE (holder_player_id, slot)`) and `gear_events` (`kind` in `issued, made, claimed, stolen, seized, repossessed, handed_down, upgraded, crafted, melted, lost`; `change_id` for the ledger row). Store: `PlayerGear`, `LostAndFound`, `GearBySerial`, `InsertGear`.
- **E19.1:** the item registry: code items registered in Go with metadata (id, public name and description, tags, kind, eligibility, internal faction and origin), the target selection helpers, the caps, and the `offseason_changes` ledger (one row per change with before/after JSON). Use the names E19.1 shipped; where this story says "the item's context" it means what E19.1 hands a code item when it's applied (the receiving team, the season just audited, final standings, an RNG for the item).
- **E19.6** applies one drawn item per team in the Reveal, from last place to the champion, in one transaction.
- **Final standings** (E18.2) give each team's rank in the league and in its division.

### Decisions

- **Decision: Equipment Grant rolls the rarity.** The plan's table says "a new Standard piece", but its rule says rarity weights apply to every gear item. The grant makes one new piece with the rarity rolled 75 / 20 / 5, so it's usually Standard and now and then a surprise. Sponsor Prototype is always a Prototype (that's its point).
- **Decision: Custom Fitting upgrades one step, as its row says** (Standard → Custom, Custom → Prototype). The plan also calls the Workshop "the only guaranteed way up a rarity"; read that as the only way to turn two pieces into one better one. A team with only Prototypes can't be fitted (ineligible).
- **Decision: the Workshop keeps the stronger input's serial.** The melted piece gets `retired_into = <kept serial>` and leaves play; the kept piece's history continues, with a `crafted` event.
- **Decision: "finished above"** means a better final rank in the whole league (E18.2's rank, ties already broken). "Directly above in their division" is the team one place better in the division's final order.
- **Decision: slot hint.** If the item's context carries the reason tag of the candidate (E18.4 records the "known for" category behind each candidate), Equipment Grant uses it to choose the slot: `contact`, `power`, `eye` → bat; `defense` → glove; `speed` → kit. Without a usable hint, any slot.

## Scope

### 1. One rule for every gear move: `gear.Receive`

- [x] `gear.Receive(q, piece, player, season, kind, source, changeID)` in a store-backed service (`internal/gear/moves.go` with the SQL in `queries/gear.sql`): gives `piece` to `player` in the piece's slot.
  - Empty slot: the piece is held.
  - Full slot: compare with `gear.Stronger`. The weaker of the two goes to the **Lost & Found** (`holder_player_id = NULL`, a `lost` event). If the new piece is the weaker, it goes straight to the Lost & Found (selection below avoids that where it can).
  - Every move updates `holder_player_id`, `source` (the item ID) and `acquired_season`, and writes one `gear_events` row with the from/to player and team and the ledger row's ID.
- [x] **"Weakest gear in that slot"** for a team and slot: the team's players ordered by their piece in that slot, weakest first (an empty slot is weakest of all), ties by lineup slot. Helper `gear.WeakestHolder(team, slot)`.
- [x] **"Best-geared"** and **"least gear"** for a player: the sum over their pieces of (rarity rank × 10 + bonus total), Standard = 1, Custom = 2, Prototype = 3. Ties by lineup slot.

### 2. The eight items (code items in E19.1's registry, kind `gear`)

Each item writes one ledger row per change (kind `gear`, before/after JSON: `{"serial", "name", "rarity", "bonuses", "ability", "holderPlayerId", "holderTeamId"}`; `null` before a piece exists) and the matching `gear_events`. Each draws only from the RNG E19.1 hands it. Each has an eligibility check: an ineligible item is never offered as a candidate (E18.4), so the Reveal never meets one.

| id | Name | Tags | Faction (internal) | Eligible when |
|---|---|---|---|---|
| `equipment_grant` | Equipment Grant | gear, contact, defense, speed | Accord League | always |
| `sponsor_prototype` | Sponsor Prototype | gear, oddity | OmniDyne | always (some Prototype type fits some player) |
| `the_workshop` | The Workshop | gear, oddity | Chrome Mongrels | always (falls back to Equipment Grant) |
| `custom_fitting` | Custom Fitting | gear, team | Aurelian | the team holds a Standard or Custom piece |
| `lost_and_found_claim` | Lost & Found Claim | gear, underdog | Runoffs | the Lost & Found has a piece that would improve one of the team's slots |
| `the_heist` | The Heist ⚖ | gear, underdog | Phreak Show | a team that finished above holds any piece |
| `repossession` | Repossession ⚖ | gear, underdog | Gulp | the team isn't first in its division and the team directly above holds a piece |
| `hand_me_down` | Hand-Me-Down | gear, team | Order of the Horsehide | the team has at least two players and a pass would improve the receiver's slot |

Public descriptions (shown on the Offseason page; no reasons, no backstory):

- Equipment Grant: "A player gets a brand-new piece of gear."
- Sponsor Prototype: "A player is handed something experimental."
- The Workshop: "Two pieces of the team's gear go in. One better piece comes out."
- Custom Fitting: "One piece of the team's gear is refitted, one rarity up."
- Lost & Found Claim: "The team claims something from the Lost & Found."
- The Heist: "A piece of gear goes missing from a team above. It turns up here."
- Repossession: "The best piece of the team directly above changes hands."
- Hand-Me-Down: "The best-equipped player passes a piece to a teammate."

Each gets a one-sentence internal origin in the lore's voice.

### 3. Algorithms

- [x] **Equipment Grant.** Roll the rarity. Choose the slot: the hint's slot if any, else any. Candidates: players with that slot empty; if none, players whose piece in that slot is weaker than the weakest type of the rolled rarity would make. Pick a candidate uniformly; pick a type of that rarity and slot (any slot if none was fixed) the player can be handed (`for`, `positions`; for a Prototype, its ability drawable for them), sorted by id, uniformly. `gear.Make` it (next number for the type) and `Receive` it (`made` event). If no player can take any piece of the rolled rarity, re-roll once with Standard.
- [x] **Sponsor Prototype.** List (player, Prototype type) pairs where the player can be handed the type and the ability is usable by them; pick one pair uniformly (players in lineup order, types by id). Make it at Prototype and `Receive` it (`made`).
- [x] **The Workshop.** With fewer than two pieces on the team: apply `equipment_grant` instead (the ledger row says `the_workshop` with `"fallback": "equipment_grant"`). Otherwise take the team's **two weakest** pieces (by `Stronger`); A is the stronger, B the weaker. The result keeps A's serial, type, slot and holder, and its rarity is one above the higher of the two (capped at Prototype). Bonuses: the per-attribute maximum of A's and B's, then trimmed to the new rarity's budget: keep the two largest (ties by attribute key), and if the total is over 7, lower the smaller one until it's 7. A Custom result needs two attributes: if only one is left (both inputs had the same single attribute), add A's type's `upgrade.attr` at +2 (B's if A's type has none). If the total is under 5, raise the larger bonus until it's 5. A Prototype result keeps an ability from A, else from B, else gets A's type's `upgrade.ability` (if A's type is natively Prototype, its own ability). It's renamed by the new rarity's rule for its holder. B gets `retired_into = A`, `holder_player_id = NULL`, a `melted` event; A gets a `crafted` event.
  - Worked example: A = *Gavel Bat #0117* (Standard, Contact +3), B = *Memory-Foam Mitt #0009* (Standard, Hands +3). Result: Custom, Gavel Bat type, held by A's holder, bonuses {Contact 3, Hands 3} (total 6, within 5-7), named *Hot Sauce's Encore Bat*. The mitt is melted into `gavel-bat-0117`.
- [x] **Custom Fitting.** Pick uniformly among the team's Standard and Custom pieces (by serial); `gear.Upgrade` it for its holder (`upgraded` event).
- [x] **Lost & Found Claim.** For each Lost & Found piece (by serial), the team's weakest holder in its slot, among players who can be handed its type; the piece is a candidate if it's stronger than what that player holds there. Pick a candidate uniformly and `Receive` it (`claimed`).
- [x] **The Heist ⚖.** All pieces held by players of teams that finished above the receiver, sorted by serial; pick one uniformly. The receiver's weakest holder in that slot gets it (`stolen` event; the victim's team in `from_team_id`). The piece keeps its name.
- [x] **Repossession ⚖.** The team directly above in the division; its strongest piece (`Stronger`). The receiver's weakest holder in that slot gets it (`repossessed`).
- [x] **Hand-Me-Down.** Giver: the best-geared player; receiver: the least-geared other player. Among the giver's pieces, the ones stronger than the receiver's piece in the same slot; pass the one with the largest gain (strength difference), ties by slot order. `handed_down` event.

### 4. Content and docs

- [x] Register the eight items in `internal/items/gear/` (or wherever E19.1 keeps code items), with their metadata and tests.
- [x] `docs/gear.md`: the items, `Receive`, the full-slot rule, and the history events. The E19.1 items doc lists them.

## Out of scope

- Seized Property (a Settlement that takes a defendant's piece): E21.2, using `gear.Receive`.
- Gear going to the Lost & Found in a Hopper reset: E22.1.
- Gear on pages and in narration, and the Reveal's rarity badges and "A CUSTOM PIECE" lines: E20.3 and E23.1.
- Which categories map to gear items (the plan suggests most ability triggers, most foul balls, most errors, most stolen bases): E18.3 owns the category tags. This story only gives the items the tags in the table above.

## Technical notes

- **Packages / files:** `internal/gear/moves.go`, `queries/gear.sql` (move, retire, weakest holder), E19.1's code-item package for the eight items, `docs/gear.md`.
- **Determinism:** every choice sorts its candidates (players in lineup order, pieces by serial, types by id) before one `IntN` on the item's RNG. No map iteration reaches a choice.
- **Transactions:** everything runs inside the Reveal's single write transaction (E19.6); `Receive` takes the transaction's `*db.Queries`.
- **Boons only:** the receiving team never loses a piece to its own item. The Workshop melts two of the team's pieces into one stronger piece (net gain by construction); Hand-Me-Down moves a piece inside the team only when the receiver gains. A piece pushed to the Lost & Found is always the weaker one.
- **Games:** nothing changes in the engine. Moved gear reaches games through E20.1's builder at the next season's games.

## Acceptance criteria

- [x] Each item has a test on a fixture league (E19.1's harness) that checks the pieces moved, the ledger rows and the `gear_events`, including the Workshop's worked example exactly.
- [x] A full slot always ends with the stronger piece held and the weaker in the Lost & Found, whichever arrived; a property test over many random fixture leagues checks one piece per slot, no piece held twice, and melted pieces never held.
- [x] Thefts only ever take from teams that finished above the receiver (Heist) or directly above in the division (Repossession); a property test checks it over random standings.
- [x] Eligibility: Custom Fitting on a team with only Prototypes, Repossession for a division leader, the Heist for the champion and Lost & Found Claim with an empty Lost & Found are ineligible; the Workshop with one piece applies an Equipment Grant.
- [x] The same league state, results and seed give the same gear changes (run twice, compare the tables).
- [x] No API response, event or table gets a faction or origin.

## Test plan

- `go test ./internal/gear/... ./internal/items/... -count=1` (or E19.1's item packages), with `storetest.New(t)` fixture leagues.
- `make sqlc` then `make sqlc-check`.
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
