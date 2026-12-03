# E19.3 — Ability items

| Field | Value |
|---|---|
| **Epic** | E19 — Offseason Items |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E19.1 |
| **Blocks** | E22.2 |
| **Plan refs** | M5 plan §8 (intro), §8.2, §11.1, §11.2, §12 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-12-03 (implemented):** differences from the text below.
> - **Package:** the six items are in `internal/offseason/items` (one file each: `capsule_gift.go` ... `heirloom.go`) on a shared `abilityItem` (`ability_items.go`): an order of players, the abilities a player can receive, and (Heirloom) the ref to give. `items.Shipped` lists them. There is no `docs/items.md`: the rules are in `docs/offseason.md` "Ability perks (E19.3)".
> - **Core helpers** in `internal/offseason/ability.go`: `Context.DrawGroup`, `Holds`, `Receivable`, `AllReceivable`; `Context.GiveAbilityRef` (GiveAbility with params, cloned) in `apply.go`.
> - **`HopperHistory` is pure and on the Context**, not a `ctx`/`error` interface: items run inside the pure Audit and Reveal and can't read the database. `offseason.HopperHistory{ LastReset() ([]HopperPlayer, bool) }`, each `HopperPlayer` carrying the abilities (and params) the player holds now, since reset players may not be in the league. `Context.Hopper` nil (and `NoHopperHistory`) means no reset; E22.1 sets it in the Audit and the Reveal.
> - **Ledger shape is E19.1's:** the learned ability is `targets.ability` and the forgotten one `targets.params.forgot` (no separate `learned`/`forgot` keys); Heirloom's holder is `after.extra.fromPlayerId`. The public "learns X, forgets Y" is E19.6's `ability` + `forget` change entries (`dto.OffseasonChanges`).
> - **Params:** abilities from items have no params (`null`), as the generator's do, except Heirloom's copy of its holder's.
> - **Stats:** `chances` (putouts + assists) added to `PlayerStats`, the `OffseasonPlayerErrors` query and the player metrics (`errors` and `rbi_one_run` already existed). The fixture's chances come from a seeded hash, not the stats stream, so no other fixture stat moved.
> - **Signature Move / Clutch tables** are exported (`items.SignatureSkills`, `items.ClutchSet`, `items.GloveFits`, `items.GloveEveryPosition`) for the table tests; ability lists are sorted so the uniform pick is over a defined order.
> - **Apply re-checks** the player can still receive the ability from this item; if not (or `ErrAbilityHeld`/`ErrNotABoon`), it's `ErrNoTarget` and changes nothing, so E19.6's Reveal falls back.
> - **Tests that need content abilities:** the harness's `offseasontest.Context` has only the code abilities, so `TestEveryItem` now runs with the repo's abilities and a fake Hopper reset, and `simcli items`/`simcli offseason` load `content/abilities`. Skip cases lift `Caps.Abilities` to let a player hold every ability they could get (impossible under the cap of 3 with today's content). The negative-ability case uses the repo catalog plus a fixture `test_negative` ability.
> - Measured over 50 seeds on the fixture: Capsule Gift reached several players and abilities (asserted > 1 of each).

> **Revised 2026-11-26 (planned):** E24.4 adds abilities that scale with Leadership, Stamina or Durability (Captain, Workhorse, Second Wind, and one more). They're drawable like any other, so Capsule Gift and Pitcher's Secret can hand them out. Signature Move's best-attribute table may map Clutch to them as well as Clutch Gene. Clutch now counts in the engine (E24.1).

## User story

As a fan, I want an offseason item to teach one of my team's players a new ability (a signature move for our best hitter, a secret for our pitcher) so that players pick up new tricks over the seasons.

## Context

This story ships the six ability items of the M5 plan §8.2 as code items on the E19.1 item registry: Capsule Gift, Signature Move, Pitcher's Secret, Glove Relic, Heirloom and Clutch Inheritance. Each gives **one** player **one** ability they don't have, under the cap of 3 abilities per player. It adds no tables, endpoints or UI.

### Product decisions (already made)

- **Boons only.** Items never give a `negative` ability (README working assumption 14). Abilities that hurt *opponents* (Grudge Holder) are fine.
- **Cap:** at most **3 abilities per player**. A 4th replaces the **oldest**, and the Reveal shows it: *"…forgets Night Owl"* (M5 plan §11.2).
- `player_abilities` gains `acquired_season` and `source` (generated / item ID) in E19.1, for "forgets the oldest" and history (M5 plan §12).
- "By stats" uses the audited season; random uses the item's stream; **ties are seeded** (M5 plan §8).
- **Heirloom is unavailable until the first Hopper** (M5 plan §8.2). Hoppered players keep their attributes and abilities in the pool (M5 plan §11.1).
- Faction and origin are internal only: never served, stored in the DB or put in an event payload (lore.md §0.3).

### How it works today

- **Abilities on a player:** `Player.Abilities []AbilityRef` (`internal/domain/player.go:22`); `AbilityRef{ID, Params}` (lines 40-46). Stored in `player_abilities (player_id, ability_id, slot, params)` with `PRIMARY KEY (player_id, ability_id)` and `UNIQUE (player_id, slot)` (`migrations/00002_reference_data.sql:74-81`). Written with `DeletePlayerAbilities` + `InsertPlayerAbility` and read in slot order with `ListPlayerAbilities` (`queries/reference.sql:43-47, 77-79`).
- **The generator** gives a new player 0, 1 or 2 different abilities from the pool for their kind (`internal/domain/gen/player.go:94-119`). The pools come from `Registry.Drawable(abilities.DrawPosition)` and `Registry.Drawable(abilities.DrawPitcher)` (`cmd/seed/main.go:125`, `cmd/simcli/league.go:79`).
- **The ability registry:** `Registry.Drawable(group)` (`internal/abilities/registry.go:234-246`) lists, sorted, the non-negative abilities whose `draw_for` has the group. `Registry.Info(id)` (lines 221-232) gives `Name`, `Owner`, `DrawFor`, `Polarity`. Owners are `batter`, `pitcher`, `fielder`, `runner`, `any` (`internal/abilities/def.go:18-26`); draw groups `position` and `pitcher` (lines 28-32). `draw_for` defaults from the owner: pitcher → `[pitcher]`; fielder, runner → `[position]`; batter, any → both (lines 131-140).
- **Today's abilities** (`content/abilities/starter.yaml`, `catalog-1.yaml`, `internal/abilities/code/`):

  | Owner | Abilities | Drawable for |
  |---|---|---|
  | batter | `clutch_gene`, `night_owl`, `moonshot`, `hydraulic_swing`, `third_eye`, `sewer_rat`, `showboat`, `pack_mentality`, `code_of_honor`, `home_cooking`, `sugar_rush` | position, pitcher |
  | batter | `two_way_threat` | pitcher only |
  | runner | `speed_demon` | position |
  | fielder | `human_vacuum` (infield ground balls), `cannon_arm` (outfield throws) | position |
  | pitcher | `strikeout_artist`, `bases_loaded_calm`, `high_voltage`, `overclocked`, `grudge_holder` | pitcher |
  | any | `seventh_heaven` | position, pitcher |
- **In a game,** each player's abilities become hooks built from the definitions stored with the game (E8.5, `docs/abilities.md` "In a game"). A new ability takes effect from the next game set up after it's written, which is next season: nothing here changes a played or running game.
- **Stats:** `season_batting` (`migrations/00007_season_stat_totals.sql:10-21`) has the counts for OPS; per-game `batting_lines` (`rbi`) and `fielding_lines` (`e`, `po`, `a`) are in `migrations/00005_stat_lines_and_standings.sql:8-48`; final scores are `games.home_score`/`away_score` (`migrations/00004_games_and_events.sql:35-36`).
- **The Hopper pool** doesn't exist yet: E22.1 adds it.

### Interfaces this story uses from E19.1

Use E19.1's actual names. **The item registry** (code items registered from `init`, with **Meta**: id, name, description, tags, kind, eligibility, internal faction and origin), **target helpers** (rank by a season stat, random from the item's stream, seeded ties), **the ability cap** helper (give an ability; on a 4th, forget the oldest by `acquired_season`, then lowest slot), the `player_abilities.acquired_season`/`source` columns, and the **`offseason_changes` ledger**.

## Scope

### 1. Rules for every ability item

- [x] **1.1 Who is who.** *The pitcher* is the lineup player at P (`Team.Pitcher()`, `internal/domain/team.go:35-42`); *position players* are the other eight; *batters* are all nine. A player's **draw group** is `pitcher` if they're the lineup's P, else `position`.
- [x] **1.2 What a player can receive.** An ability can go to a player only if it is in `Registry.Drawable(<their draw group>)` and the player doesn't already hold it. So a pitcher never gets Speed Demon, a position player never gets Two-Way Threat, and nobody gets a `negative` ability.
- [x] **1.3 The cap.** Give the ability with E19.1's cap helper: with 3 already, the oldest is forgotten (lowest `acquired_season`, with generated abilities as E19.1 fills them in; then lowest slot). Write `source` = the item ID and `acquired_season` as E19.1 defines it. Params are `{}` except for Heirloom (it copies the source's params).
- [x] **1.4 Ledger.** One `offseason_changes` row per item applied: kind `ability` (or E19.1's name), the player and team, `before: {"abilities": [...]}` and `after: {"abilities": [...]}` (IDs in slot order), plus `learned` and, when the cap forgot one, `forgot`. Public summary, with names from `Registry.Info`: `learns Moonshot` or `learns Moonshot, forgets Night Owl`.
- [x] **1.5 Stats** (audited season, final games, the player's lines for this team, as in E19.2):
  - `ops` from `season_batting` counts: OBP = (h+bb+hbp)/(ab+bb+hbp+sf), SLG = (h+d2b+2·d3b+3·hr)/ab, 0 for a zero denominator.
  - `errors` = `SUM(fielding_lines.e)` and `chances` = `SUM(fielding_lines.po + fielding_lines.a)`, joined to `games` on `season_id` and `status = 'final'`.
  - `rbi_one_run` = `SUM(batting_lines.rbi)` over the same games where `abs(home_score - away_score) = 1`.

  Add any that E19.1's stats snapshot lacks, with a test.
- [x] **1.6 Fallthrough.** When the first-choice target can't receive anything (rule 1.2), the item moves to the next player in its order. **Eligible** = at least one player in the order can receive at least one ability. Applying an ineligible item writes nothing.
- [x] **1.7 Determinism.** Random choices use only the item's stream, in this order: one shuffle of the candidate players (when the item has a random order), then one uniform pick from the sorted list of abilities the chosen player can receive. Ties in a ranking use E19.1's seeded tie-break.

### 2. The six items (full behaviour)

Each is a code item, one file in E19.1's code-item package (e.g. `internal/offseason/items/code/capsule_gift.go`), with this Meta:

| id | name | description (public) | tags | faction | origin (internal) |
|---|---|---|---|---|---|
| `capsule_gift` | Capsule Gift | "A random player learns a random ability." | `oddity` | Accord League | "A spare capsule from the Great Hopper, delivered unopened. Something useful was inside." |
| `signature_move` | Signature Move | "The team's best hitter by OPS learns an ability that fits their best skill." | `power, contact, speed` | NovaCast | "NovaCast gives the team's best hitter a signature move, and a camera angle to go with it." |
| `pitchers_secret` | Pitcher's Secret | "The pitcher learns a random pitching ability." | `pitching, control` | Phreak Show | "Someone at the Phreak Show whispers a trick to the pitcher. It cost a ticket." |
| `glove_relic` | Glove Relic | "The fielder with the fewest errors learns a fielding ability." | `defense` | Church of the Infinite Inning | "A glove relic from the Church's vault, lent for one season at a time, forever." |
| `heirloom` | Heirloom | "A random player learns an ability once held by the last team to go into the Hopper." | `oddity` | Order of the Horsehide | "Something left behind when a dynasty went back into the Hopper, kept and handed on." |
| `clutch_inheritance` | Clutch Inheritance | "The player with the most RBIs in one-run games learns Clutch Gene, or another clutch ability." | `clutch` | Synthexa | "A Synthexa splice taken from whoever drove in the big runs. The clinic calls it an inheritance." |

- [x] **2.1 Capsule Gift.** Order: all nine, shuffled. The ability: uniform among everything the player can receive (rule 1.2).
- [x] **2.2 Signature Move.**
  1. Order: all nine by `ops`, highest first (seeded ties).
  2. For a player, rank these attributes by current value, highest first, ties in this list's order: `Contact, Power, Eye, AvoidK, Gap, Speed, Clutch`.
  3. Each attribute maps to abilities:

     | Best skill | Abilities |
     |---|---|
     | Contact | `sugar_rush`, `home_cooking` |
     | Power | `moonshot`, `hydraulic_swing`, `showboat` |
     | Eye | `third_eye` |
     | AvoidK | `sewer_rat` |
     | Gap | `pack_mentality` |
     | Speed | `speed_demon` |
     | Clutch | `clutch_gene`, `night_owl`, `code_of_honor` |
  4. Take the first attribute whose mapped abilities include at least one the player can receive (rule 1.2), and pick uniformly among those. A player with none for any of the seven is skipped (rule 1.6).
  5. A test checks that every mapped ID exists in the ability registry, so renaming an ability can't silently empty a row.

  **Worked example.** The best OPS (.912) belongs to the shortstop, with Contact 58, Power 71, Eye 49, AvoidK 52, Gap 71, Speed 44, Clutch 60. Power and Gap tie at 71; Power comes first in the list. They already hold `moonshot`, so the pick is between `hydraulic_swing` and `showboat`. If the best OPS were the pitcher's and their best skill were Speed, `speed_demon` isn't drawable for pitchers, so their next-best skill decides.
- [x] **2.3 Pitcher's Secret.** Target: the pitcher only (no fallthrough to other players). The ability: uniform among abilities the pitcher can receive whose `Info.Owner` is `pitcher` (today `strikeout_artist`, `bases_loaded_calm`, `high_voltage`, `overclocked`, `grudge_holder`). Not eligible when the pitcher holds all of them.
- [x] **2.4 Glove Relic.**
  1. Order: the eight position players by `errors`, fewest first; ties by `chances`, most first; then seeded.
  2. Fielder abilities are those whose `Info.Owner` is `fielder`. Each must fit the player's lineup position:

     | Ability | Fits |
     |---|---|
     | `human_vacuum` | 1B, 2B, 3B, SS (its condition is `actor.IsInfielder`) |
     | `cannon_arm` | LF, CF, RF (it acts on outfield throws) |
     | any later fielder ability not in this table | every position |
  3. The ability: uniform among the fielder abilities the player can receive (rule 1.2) that fit their position. Catchers get nothing today, so they're skipped.
  4. A test fails if a new fielder ability lands without a decision: it lists the fielder abilities in the registry and checks each is in the table or deliberately marked "every position".
- [x] **2.5 Heirloom.**
  1. **The pool** is every ability currently in `player_abilities` of the players who went into the Hopper pool in the **most recent Hopper reset**, wherever those players are now, with each holder's params. Read it through a small interface:

     ```go
     // HopperHistory tells Heirloom who left in the latest Hopper reset.
     // E22.1 provides the real one; until then, ok is false.
     type HopperHistory interface {
         LastResetPlayers(ctx context.Context) (players []domain.PlayerID, ok bool, err error)
     }
     ```

     Ship a default implementation that returns `ok = false`. **E22.1 replaces it** with one that reads its reset records.
  2. Order: all nine, shuffled. The ability: uniform among the pool's abilities the player can receive (rule 1.2). The new row copies the params of the pool player who holds it (the lowest player ID among holders, if several, so it's deterministic).
  3. **Eligible** only when `ok` is true and some player can receive a pool ability. So it is never offered before the first Hopper reset.
  4. Ledger: as rule 1.4, plus `fromPlayerId` (the holder) in `after`. The source keeps the ability (a copy).
- [x] **2.6 Clutch Inheritance.**
  1. Order: all nine by `rbi_one_run`, most first (seeded ties; if everyone has 0, that's a seeded order of all nine).
  2. The ability: `clutch_gene` if the player can receive it. Otherwise uniform among the ones they can receive of `night_owl`, `code_of_honor`, `pack_mentality`, `seventh_heaven`, `bases_loaded_calm` (the "clutch" set; `bases_loaded_calm` only reaches a pitcher, by rule 1.2).
  3. A player who can receive none of them is skipped (rule 1.6).

### 3. Tests

- [x] **3.1 Per item,** on E19.1's fixture league harness: the target, the ability, the `player_abilities` rows (slot order, `source`, `acquired_season`, params), and the ledger row and summary. One case per item where the first-choice player is skipped (already holds everything they could get).
- [x] **3.2 The cap:** a player with 3 abilities learns a 4th; the oldest by `acquired_season` is forgotten (and the lowest slot on a tie); the ledger has `forgot` and the summary says `forgets <Name>`; the player still has exactly 3.
- [x] **3.3 Draw groups:** a pitcher never receives `speed_demon`, `human_vacuum` or `cannon_arm`; a position player never receives a pitcher-owned ability or `two_way_threat`; a test ability with `polarity: negative` in a fixture catalog is never given.
- [x] **3.4 Heirloom:** with the default `HopperHistory` it's never eligible and applying it writes nothing; with a fake history it copies an ability and its params from a named player, who keeps it.
- [x] **3.5 Determinism:** applying each item twice on a fresh copy of the same fixture gives identical rows; over 50 seeds, Capsule Gift reaches more than one player and more than one ability.
- [x] **3.6 Boons only (property test):** for every item and 200 random fixture leagues (`testing.Short()`: 20), no player outside the receiving team changes, nobody ends with more than 3 abilities or a duplicate, nobody gets a negative ability or one outside their draw group, and nothing but `player_abilities` changes.
- [x] **3.7 Nothing internal leaks:** no faction or origin string appears in any ledger row or summary.

## Out of scope

- The registry, the ability cap helper, the new `player_abilities` columns and the ledger: **E19.1**.
- The Hopper pool and its reset records, and the real `HopperHistory`: **E22.1**.
- Offering candidates by tag: **E18.4**. The draw and the Reveal text: **E19.6**.
- Intellectual Property (a Settlement that copies a defendant's ability): **E21.2**. Gear abilities: **E20.1**.
- New abilities, or tags on abilities: not in M5. The "clutch" set and the Signature Move map are constants in this story.
- Showing ability history on the player page: **E23.3**.

## Technical notes

- **Packages / files:** six files in E19.1's code-item package (placeholder `internal/offseason/items/code`), tests beside them, and the `HopperHistory` interface with its default in the same package (or E19.1's item context, if it has a place for such dependencies). Use E19.1's real names.
- **Determinism:** no map iteration where order matters: sort ability IDs (`Drawable` already returns them sorted) and walk players in a defined order. Randomness only from the item's stream.
- **No game reads this:** abilities reach games through each game's setup and `hooks` (E8.5), so goldens, determinism and calibration are unchanged.
- **Known oddity:** a player keeps their abilities when Mound Audition (E19.4) moves them off the mound, so an ex-pitcher's pitcher abilities stop firing. That's accepted: nothing is taken away.
- **Docs:** add the six items to `docs/items.md` (E19.1): target rule, ability rule, the Signature Move map, the Glove Relic fit table and the clutch set.

## Acceptance criteria

- [x] The six code items are registered with the Meta above (IDs, names, public descriptions, tags, faction, origin).
- [x] Each picks its target and ability as specified, with seeded ties and the fallthrough of rule 1.6.
- [x] No item gives a player an ability they hold, a negative ability, or one outside their draw group.
- [x] A 4th ability forgets the oldest, and the ledger and summary say which.
- [x] Heirloom is not eligible until a `HopperHistory` reports a reset; with one, it copies an ability and its params.
- [x] Each application writes the `player_abilities` changes and one ledger row with `learned` (and `forgot` when the cap acts), and no faction or origin.
- [x] The boons-only property test passes.

## Test plan

- `go test ./internal/offseason/... -count=1` (E19.1's item packages; use its path).
- `make abilities-check` stays green (no ability content changes here).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (the pre-existing SA4000 in `internal/engine/override_test.go:644` stops it early; report it as pre-existing).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
