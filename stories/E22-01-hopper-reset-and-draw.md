# E22.1 — The Hopper reset and the Hopper Draw

| Field | Value |
|---|---|
| **Epic** | E22 — Crowns and the Hopper |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E19.6, E18.2, E20.1 (and E16.2, E16.3, E19.1 through them) |
| **Blocks** | E22.2, E23.2, E23.3, E23.4 |
| **Plan refs** | M5 plan §1 (Dynasties, Returning players, Roster churn), §2 (the Reveal), §8.7 (the Hopper and gear), §11.1, §12 (`capsule_pool`), §16 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** Provide the real `HopperHistory` that E19.3's Heirloom reads (its default says no reset has happened, so Heirloom is never eligible before this story).

> **Revised 2026-12-03 (planned):** From E19.6 (implemented): plug in through `weekend.Revealer.Steps` (return `offseason.Steps{Hopper: ...}`) and set `Auditor.HopperCalls` to agree with it: a team with no candidates that `HopperStep.Hoppered` doesn't name fails the Reveal. Every change `HopperStep.Apply` returns must set `TeamID` (the Reveal errors otherwise); it gets `Source: hopper` and `reveal_order = n + 1`. A Hoppered team's `offseason_draws` row has `hoppered = 1` and no slot or item; its team-ability step still runs. Fill `RevealDTO.Hopper` (`internal/api/dto/reveal.go`, typed `any`, `null` today).

> **Revised 2026-12-03 (planned):** From E19.3 (implemented): `HopperHistory` is pure, on the item context: `offseason.HopperHistory{ LastReset() (players []offseason.HopperPlayer, ok bool) }`, each `HopperPlayer{ID, Abilities []domain.AbilityRef}` with the abilities the player holds now (they may not be in `Context.League`, so the history carries them). Load it from the reset records and set `Context.Hopper` in **both** the Audit (`weekend.Auditor`, so Heirloom can be offered) and the Reveal (`weekend.Revealer`); nil means no reset yet.

> **Revised 2026-12-04 (planned):** From E20.1 (implemented): sending a Hoppered player's gear to the Lost & Found means setting `holder_player_id` to NULL and appending a `lost` event; E20.1 has no store method for either (E20.2 adds moves). `cmd/seed --reset` already deletes `gear_events` and `gear` before players; a Hopper that deletes players must move their gear first (the foreign keys are RESTRICT).

> **Revised 2026-12-04 (planned):** From E20.2 (implemented): in the Reveal, gear is on `c.League.Gear`; a Hoppered player's piece goes to the Lost & Found by setting `Holder = ""` and logging it (`c.RecordGear(c.Snap(p) /* before the change */, p, gear.EventLost, player, "hopper")`), which also gives the matching `gear` ledger row. `store.SaveOffseasonGear` saves it with the Reveal.

## User story

As a fan, I want a team that wins its third crown to go back into the Great Hopper at the end of the Reveal, and to see now and then an old face come back out of it, so that dynasties end and the league's history keeps turning up.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **No `store.HopperReset`.** The reset is a pure `hopper.Step` (`internal/league/hopper/step.go`) implementing E19.6's `offseason.HopperStep`: it swaps the team's nine in memory (arrivals added to `League.Players`, departed players left with no team), moves their gear to the Lost & Found through E20.2's helpers, and returns the ledger rows. `weekend.HopperSteps(genCfg)` builds it as `Revealer.Steps` when a team has three crowns (crowns, pool and `returnChance` loaded from the database). The Revealer saves the league (`store.SaveOffseasonLeague`, which now rewrites a team's roster entries when the new `offseason.Team.RosterChanged` is set), the gear, then `store.SaveHopper`, which derives the `hopper_pool` inserts and deletes and the crown reset from the Hopper ledger rows.
- **Arrival IDs follow E16.2's scheme, not `p-h<N>-<team>-<slot>`:** `p_` + 12 hex digits of `rng.Hash64(seasonSeed, "hopper-player-id", teamID, order)` (`hopper.IDFor`). E16.2 made league IDs name no team because a player can leave through the Hopper; a team-named Hopper ID would carry that problem straight back. The season seed is part of the hash, so a team Hoppered twice gets different IDs.
- **Signatures:** `hopper.Generate` returns `(domain.Player, error)` and `hopper.Draw` returns `([]Arrival, error)`; `Draw` sets a new player's ID. `PoolEntry` also carries `Generated` (attributes version 1) and `AbilityMeta`, so a returning player keeps their growth-cap base and abilities' meta. `Slot.TeamID` is a `domain.TeamID`.
- **Settlements:** E19.6's Reveal already skips a Hoppered team's item *and* Settlement (and runs its team ability), so neither E19.6 nor E21.2 needs another "skip this team" check.
- **Ledger order:** `hopper_reset`, the nine `hopper_out`, the `gear` rows of the pieces they held (source `hopper`), then the nine `hopper_in`; all with source `hopper` and reveal order n + 1. Numbers in `extra` read back as JSON numbers.
- **A returning field player** gets a new attributes version only when their visible ratings change for the new position (`savePlayerWith`'s rule: attributes are unchanged).
- **Config:** besides `config/season.dev.yaml`, the dev cycle's `config/cycle.dev.yaml` sets `hopper.returnChance: 0.5`: persistent-league seasons are built from `season.default.yaml` plus the cycle's overrides, so that's where the dev cycle reads it. A season stored before E22.1 uses 0.05. It's not one of the public config keys.
- **`GET /hopper`'s** `arrived` entries also carry `order`. `Auditor.HopperCalls` is `weekend.ThirdCrown`; Heirloom's history is `store.LoadHopperHistory`, set as `Context.Hopper` in both the Audit and the Reveal.
- **The worked example's `u` values** are illustrative; the tests check the rules (`TestDrawProperties` over 2,000 seeds, `TestReturnShare` over 100,000 slots, the edge cases), the step on a fixture league (`TestStep`, `TestStepInTheReveal`, where a Talent Subpoena that copied from the champion earlier in the Reveal still applies) and a full Audit and Reveal on a database (`TestHopperReset`, `TestHopperResetIsDeterministic`, with three forced returns).
- **Readers:** `store.Players` lists only players on a roster in the season, so pool players drop out of player lists; `GET /players/{id}` already handles a player with no team. `cmd/seed --reset` deletes `hopper_pool` with the players.

**Product decisions (already made):**
- **Three titles in total** (not in a row) send a team into the Hopper (M5 plan §1, §11.1). A title adds a crown at Friday's close (E18.2). The Hopper reset happens **at the end of Sunday's Reveal**, as its last and climactic step (§2, §11.1).
- The team's nine players go into the **pool**. They keep their attributes, abilities and career history. Their **gear goes to the Lost & Found** (§8.7). **Crowns reset to 0**; the team keeps its name, park, colours and **all-time titles**. The team **skips its candidate item** that Sunday (§11.1).
- **The Hopper Draw** is the one player-supply function for every new player the league needs (in M5 only the nine slots of a reset; later Mid-Season Draws). Per slot, a small chance `hopper.returnChance` (**5%**) draws a pool player instead of generating one. Uniform over the pool, any team's players (a player's old team included), **excluding players who entered the pool in the same Reveal**. The pitcher slot only draws former pitchers. A field slot draws any former position player, who plays the slot's position whatever they played before. A drawn player returns **as they left** (attributes, abilities, history; no gear) and leaves the pool. An empty pool, or no eligible player, means a newly generated player (§11.1, §16).
- The Reveal calls a return out: *"FROM THE HOPPER: Rex 'The Piston' Calloway, last seen with the OmniDyne Ironclads in Season 3."* The text is E23.4's and the page is E23.1's; this story provides the data.
- No item moves players between teams in M5; the Hopper reset is the only roster change (§1, §16).
- Reference the lore, never explain it: the API never says *why* a team was Hoppered. Factions and origins never appear. They/them for players.
- Determinism: the reset is a pure function of the league state and the season seed (§3.2, §3.3). New randomness gets its own named streams.

**How it works today:**
- **Generation** (`internal/domain/gen/player.go`): `PlayerGenerator` (lines 58-72) numbers players with a counter and names them `p_<n>` (line 79). Each section of a player draws from its own stream, `g.stream(n, section)` (line 127): hands, attrs, positions, pitches (pitchers only, line 85-87), traits, names, abilities (lines 82-90). `abilities` (lines 97-119) gives none, one (20%) or two (3%) random abilities from `Config.Abilities.Pool` (`config.go` lines 30-57). `positions` (lines 176-182) gives exactly one position with a random proficiency. Nobody changes position during play: the lineup slot decides where a player fields.
- **E16.2** replaces the counter for the league with deterministic players from `hash(seed, teamID, slot)` (its league player function). **E20.1** gives about 10% of *seeded* players one Standard gear piece.
- **Teams and rosters** (`migrations/00002_reference_data.sql`): `players` has **no team column** (lines 29-39). Team membership is `roster_entries` (lines 94-103, `UNIQUE (player_id, season_id)`: one team per season) and the fixed batting order is `lineups.slots`, a JSON array of nine `{player_id, position}` (lines 107-112). `player_attributes` is versioned (lines 44-51, the current version is the highest); `player_pitches` and `player_abilities` hang off the player.
- **The current roster:** `league.CreateSeason` (`internal/league/season.go` lines 56-114) copies every team's roster and lineup into the new season from `CreateOptions.RosterFrom`, by default `league.DefaultRosterSeason` = `"exhibition"` (lines 31-33), with `CopyRoster`/`CopyLineup` (`queries/seasons.sql` lines 31-40). E16.3 creates season N+1 from the **current** league state the same way. That current roster is what the Reveal changes; a past season's `roster_entries` and `lineups` are history and are never edited.
- **Saving a player:** `store.savePlayer` (`internal/store/reference.go` lines 112-191) upserts `players`, adds a `player_attributes` version when attributes or visible ratings change, and rewrites `player_pitches` and `player_abilities`. `saveRoster` (lines 194-218) replaces a team's roster and lineup for a season. Both run inside a caller's transaction.
- **Reading a player:** `store.Player` (`internal/store/league.go` line 350) returns the player with the team they play for in the season, *if any*. `GET /players/{id}` (`internal/api/league.go` lines 217-260) already works for a player with no team (`PlayerSummary.team` is optional, `web/src/types/api.ts` line 530).
- **Seeds:** `rng.Hash64(root, parts...)` and `rng.New(seed).Stream(name)` (`internal/engine/rng/rng.go` lines 82 and 52). Season N's seed is `hash(leagueSeed, N)` (E16.3).
- **Planned by the stories this depends on** (use their names and code as built):
  - **E18.2** stores each team's crown count and all-time titles and adds +1 at the close. **E18.4** publishes "Third crown. The Hopper calls." at the Audit.
  - **E19.1** owns the `offseason_changes` ledger (one row per change: season, team, kind, item ID, targets, before/after JSON, reveal order, revealed_at), the attribute-version writer, and the `acquired_season` and `source` columns on `player_abilities`.
  - **E19.6** runs the Reveal in one transaction, ordered from last place to the champion, with an extension point for **the Hopper, last**. It publishes `GET /seasons/{id}/offseason` (reveal part).
  - **E20.1** owns `gear` (`holder_player_id` NULL = the Lost & Found); **E20.2** records gear moves in the ledger.

**Decisions (where the plan and the code leave a gap):**
- **Decision: the pool is a table, `hopper_pool`.** The plan's sketch (§12) calls it `capsule_pool`; the M5 breakdown says `hopper_pool` or a player status. A table keeps the eligibility data (position when they left, season they entered) next to the player without touching `players`. It holds a row **only while the player is in the pool**; who entered and left, and when, is the ledger (`offseason_changes`), so history survives a return.
- **Decision: the Hopper rewrites the current roster only.** It writes the team's new nine into the roster season E16.3 copies the next season from (today `league.DefaultRosterSeason`), with `saveRoster`. It never edits season N's `roster_entries` or `lineups`.
- **Decision: each arrival takes the departing player's batting-order slot and position.** The lineup's shape (who bats where, at which position) is unchanged; only the faces change. No reshuffle.
- **Decision: replacement player IDs are `p-h<N>-<teamID>-<slot>`**, e.g. `p-h9-dreamdeck-snoozers-4` (N = the season whose Reveal it is, slot 1-9 in batting order). A team is Hoppered at most once per Reveal, so the ID is unique; E16.2's IDs never start with `p-h`, and a test checks that no generated ID collides.
- **Decision: a newly generated replacement uses E16.2's league player function** with the seed `rng.Hash64(seasonSeed, "hopper", teamID, strconv.Itoa(slot))`, the slot's position, normal mode and the same ability pool and rates as seeding (E9.3), and then gets its `p-h…` ID. It gets **no starting gear**: E20.1's 10% Standard piece is for seeding only (§8.7: "the new players arrive empty-handed"). Its abilities are written with `source = 'generated'` and `acquired_season = N`.
- **Decision: a returning field player keeps their proficiency and takes the slot's position.** Their `players.positions` becomes `[{Position: slotPosition, Proficiency: theirOldProficiency}]`, and a new `player_attributes` version (attributes unchanged, visible ratings re-derived for the new position) is written with E19.1's version writer. A returning pitcher is already at P. Past games are unaffected: they replay from their `setup_snapshot`.
- **Decision: a former pitcher is a pool player who was at P in the lineup when they left** (`hopper_pool.position = 'P'`). A field slot draws only players with `position <> 'P'`. A former fielder who holds pitches (an old Mound Audition, E19.4) is still a fielder.
- **Decision: the Hoppered team also skips its Settlement** (E21.2), not only its candidate item. Its players leave at the end of the Reveal, so a Settlement would only hand something to players about to go into the pool, or take something from the defendant for nothing. It can still be the **source** of other teams' Reveal changes (a Heist or Talent Subpoena that targets it runs earlier in the Reveal, against the players it had then). E19.6 and E21.2 need a "skip this team" check: list it in your report.
- **Decision: `hopper.returnChance` is a season-config key** (`hopper: { returnChance: 0.05 }` in `config/season.default.yaml`), read from season N's stored config, validated to 0..1. `config/season.dev.yaml` sets it to **0.5**, so returns are visible in the dev cycle (E16.5). The crown count that triggers a reset is a constant, 3.

## Scope

- [x] **Migration** `migrations/000NN_hopper_pool.sql` (`make migrate-new name=hopper_pool`):
  ```sql
  -- Players in the Great Hopper's pool (E22.1). A row exists only while the
  -- player is in the pool; entering and leaving are in offseason_changes.
  CREATE TABLE hopper_pool (
      player_id      TEXT PRIMARY KEY REFERENCES players (id) ON DELETE RESTRICT,
      left_team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
      position       TEXT NOT NULL,          -- their lineup position when they left: 'P' makes them a former pitcher
      entered_season INTEGER NOT NULL CHECK (entered_season >= 1), -- the season number whose Reveal sent them
      entered_at     TEXT NOT NULL           -- RFC3339 UTC, the Reveal's time
  ) STRICT;
  CREATE INDEX hopper_pool_eligible ON hopper_pool (position, entered_season);
  ```
  Queries in `queries/hopper.sql` (`make sqlc`): `InsertPoolPlayer`, `DeletePoolPlayer`, `ListPool` (ordered by `player_id`), `CountPool`.
- [x] **Config:** `league.SeasonConfig` gains `Hopper HopperConfig` (`returnChance float64`, default 0.05; `config/season.default.yaml`, dev 0.5 in `config/season.dev.yaml`). `Validate` rejects a value outside 0..1. `GET /seasons/{id}` keeps it out of the public `config` (it isn't one of the public keys).
- [x] **The Hopper Draw** in a new package `internal/league/hopper` (pure: no `store`, `os`, clock or `database/sql` imports; add it to the purity rules in `.golangci.yml` next to `league/schedule`):
  ```go
  // Slot is one place in a team's lineup that needs a player.
  type Slot struct {
      TeamID   string
      Order    int             // 1-9, batting order
      Position domain.Position // where the arrival will play
  }

  // PoolEntry is a player waiting in the pool.
  type PoolEntry struct {
      Player        domain.Player
      LeftTeamID    string
      Position      domain.Position // when they left
      EnteredSeason int
  }

  // Arrival is who fills a slot.
  type Arrival struct {
      Slot     Slot
      Player   domain.Player // a pool player as they left (position set to the slot's), or a new one
      FromPool *PoolEntry    // nil for a newly generated player
  }

  // Generate makes a new player for a slot from a seed (E16.2's league player function, wrapped).
  type Generate func(seed uint64, slot Slot) domain.Player

  // Draw fills slots in order. Pure and deterministic: same inputs, same arrivals.
  func Draw(seasonSeed uint64, season int, returnChance float64, slots []Slot, pool []PoolEntry, gen Generate) []Arrival
  ```
  The algorithm, for each slot in the order given (batting order 1-9):
  1. `r := rng.New(seasonSeed).Stream("hopper:" + slot.TeamID + ":" + strconv.Itoa(slot.Order))`: one stream per slot, so a slot's draw never depends on another's.
  2. Eligible = pool entries with `EnteredSeason < season`, not drawn earlier in this call, and `Position == P` for the pitcher slot or `Position != P` for a field slot; sorted by player ID (never map order).
  3. `u := r.Float64()` (always drawn). If `u < returnChance` and eligible is not empty: `i := r.IntN(len(eligible))`, the arrival is `eligible[i]` as they left, with `Positions` set to `[{slot.Position, their old proficiency}]` (a pitcher already has P). Otherwise the arrival is `gen(rng.Hash64(seasonSeed, "hopper", slot.TeamID, strconv.Itoa(slot.Order)), slot)`.
- [x] **The generator wrapper** (`internal/league/hopper` or `cmd/server` wiring): calls E16.2's league player function with that seed and the slot's position, in normal mode with the ability pool from `abilities.Registry.Drawable` (as `cmd/seed` does), then sets `ID = "p-h<season>-<teamID>-<order>"`. No gear.
- [x] **The reset step** `store.HopperReset(ctx, q, in HopperResetInput)` (or the equivalent in the package that holds E19.6's steps), run **inside E19.6's Reveal transaction, after every other Reveal change**, for each team whose crown count is 3 (at most one per Reveal: one champion per season):
  1. Load the team's current nine (roster and lineup of the current roster season) and the whole pool.
  2. For each of the nine, in batting order: insert a `hopper_pool` row (`left_team_id`, lineup `position`, `entered_season = N`, `entered_at` = the Reveal time); move every gear piece they hold to the Lost & Found (`holder_player_id = NULL`) with E20.2's gear-move ledger row.
  3. `hopper.Draw` for the nine slots (team ID, order, position), with season N's seed and `returnChance`, and the pool as loaded in step 1 (the nine who just entered are excluded by `EnteredSeason < N` anyway).
  4. For each arrival: a new player is saved with `savePlayer` (attributes version 1, pitches, abilities with `source = 'generated'`, `acquired_season = N`); a returning player has their `hopper_pool` row deleted and, for a field slot, their position and a new attributes version written.
  5. Replace the team's current roster and lineup with `saveRoster` (each arrival at the departing player's slot and position). `domain.Team.Validate` must pass (nine players, every position once).
  6. Reset the team's crowns to 0 in E18.2's storage. All-time titles are unchanged.
  7. Write the ledger rows (E19.1's `offseason_changes`), after every other change of the Reveal in `reveal order`:
     - one `hopper_reset` row for the team: before `{"crowns": 3, "players": [nine IDs in batting order]}`, after `{"crowns": 0, "players": [nine IDs]}`;
     - one `hopper_out` row per departing player, in batting order: before `{"teamId", "order", "position"}`, after `{"pool": true}`;
     - one `hopper_in` row per arrival, in batting order: after `{"teamId", "order", "position", "source": "generated"|"pool"}` plus, for a pool player, `"lastTeamId"` and `"lastSeasonNumber"` (the season number their old team's Reveal sent them, i.e. `entered_season`).
- [x] **E19.6 integration:** the Hoppered team gets no candidate item and no Settlement (Decisions above); its Reveal entry says so. Plug the reset into E19.6's Hopper extension point (a no-op until now).
- [x] **API** (`internal/api`, DTOs in `internal/api/dto`, documented in `docs/api.md`, types in `web/src/types/api.ts`, exact-key tests):
  - `GET /seasons/{id}/offseason` (E19.6's): `reveal.hopper` is `null` or
    `{team: TeamRef, crownsBefore: 3, departed: [{player: PlayerRef, order, position}], arrived: [{player: PlayerRef, order, position, fromHopper: boolean, lastTeam?: TeamRef, lastSeasonNumber?: number}]}`, both lists in batting order.
  - `GET /hopper` (new, `max-age=60`): `{pool: {count: number, players: [{player: PlayerSummary, lastTeam: TeamRef, enteredSeasonNumber: number}]}, resets: [{seasonId, seasonNumber, team: TeamRef, returns: number, arrived: [{player: PlayerRef, position, fromHopper, lastTeam?, lastSeasonNumber?}]}]}`, the pool ordered by `enteredSeasonNumber` then player ID, the resets newest first. No `returnChance` (a hidden knob).
  - `GET /players/{id}`: a new optional `hopper` object, present only for a player who has ever been in the pool: `{inPool: boolean, events: [{seasonNumber, kind: "entered"|"returned", team: TeamRef}]}`, oldest first, from the ledger. `entered` names the team they left; `returned` the team they joined. A player in the pool has no `team` (already optional).
- [x] **Docs:** `docs/league.md` gets a "The Hopper (E22.1)" section: when a reset happens, the draw algorithm with the worked example below, `hopper_pool`, the ledger kinds and the config key. `docs/schema.md` gets the table.

### Worked example

Season 9 closes. The Dreamdeck Snoozers win their third crown. The pool holds 8 players from the OmniDyne Ironclads' reset in Season 3 (their pitcher and 7 fielders; the eighth fielder already came back in Season 6). `returnChance` is 0.05.

At the end of Season 9's Reveal:
1. The Snoozers' nine go into the pool with `entered_season = 9`; their 4 gear pieces go to the Lost & Found. Pool: 17 rows, 8 eligible (entered in Season 3).
2. The draw, slot by slot (each slot its own stream `hopper:dreamdeck-snoozers:<order>`):

   | Order | Position | `u` | Eligible | Result |
   |---|---|---|---|---|
   | 1 | 2B | 0.613 | 7 fielders | generated `p-h9-dreamdeck-snoozers-1` |
   | 2 | P | 0.031 | 1 pitcher | `0.031 < 0.05`: the Ironclads' old pitcher returns, at P |
   | 3 | CF | 0.420 | 7 fielders | generated |
   | 4 | SS | 0.048 | 7 fielders | `0.048 < 0.05`: `IntN(7)` = 4, the 5th by ID: Rex "The Piston" Calloway (left as LF, proficiency 61) returns at SS, `positions = [{SS, 61}]`, a new attributes version |
   | 5-9 | … | all ≥ 0.05 | | generated |

   (Two returns is unusually lucky: the expected number is 0.45 per reset.)
3. The Snoozers' current lineup: the same nine slots and positions, seven new faces, two returns. Crowns 3 → 0; titles stay 3. Ledger: `hopper_reset`, 9 × `hopper_out`, 9 × `hopper_in` (two with `source: "pool"`, `lastTeamId: "omnidyne-ironclads"`, `lastSeasonNumber: 3`).
4. E23.1 shows *"FROM THE HOPPER: Rex 'The Piston' Calloway, last seen with the OmniDyne Ironclads in Season 3."*

## Out of scope

- Mid-Season Draws, Sent Away events and the Comeback Capsule (M5 plan §17): later milestone. `hopper.Draw` is the function they will call.
- The Reveal itself, its order and its transaction: E19.6. The Audit's "Third crown" line: E18.4. Crowns and titles at the close: E18.2.
- The Heirloom item (copies an ability from the most recently Hoppered team): E19.3, which reads this story's `hopper_reset` ledger rows.
- The Offseason page's Hopper section: E23.1. History page: E23.2. Player page Hopper history: E23.3. Narration ("nine brand-new faces", "back from the Hopper"): E23.4.
- The multi-season report's Hopper counts: E22.2.

## Technical notes

- **Packages / files:** `internal/league/hopper` (new, pure), `internal/store` (reset step, `queries/hopper.sql`), `internal/league` (config), `internal/api` + `dto`, `migrations/`, `config/season.default.yaml`, `config/season.dev.yaml`, `docs/league.md`, `docs/api.md`, `docs/schema.md`, `web/src/types/api.ts`.
- **Determinism:** the draw reads the pool sorted by player ID, one named stream per slot, `Float64` always drawn. The generator seed is `rng.Hash64(seasonSeed, "hopper", teamID, order)`. Same league state and season seed, same arrivals, byte for byte. Nothing iterates a map while drawing.
- **One transaction:** the reset is part of E19.6's Reveal transaction, so a crash mid-Reveal leaves either everything or nothing (E16.4 resumes the step).
- **Grudge:** unaffected. It keys on the champion's team ID, which stays ("it's about the jersey", §10.1).
- **Readers to check** (`grep -rn` over `internal cmd content web/src web/e2e docs`): everything that assumes a player is on a roster in the current season (`store.Players`, the player page's team link, `cmd/recompute-stats`), and every `domain.Team.Validate` caller.
- **Hidden data:** `hopper_pool` and the ledger hold no faction or origin. `GET /hopper` shows visible ratings only (`PlayerSummary`), never attributes, and never `returnChance`.

## Acceptance criteria

- [x] A team that reaches 3 crowns at a close is Hoppered at the end of that season's Reveal: its nine players are in `hopper_pool`, its current roster and lineup hold nine other players in the same slots and positions, its crowns are 0 and its titles unchanged, and its departing players hold no gear (every piece they held is in the Lost & Found).
- [x] The Hoppered team has no candidate item and no Settlement in that Reveal; another team's Reveal change that took from it earlier in the Reveal still applies.
- [x] Season N's `roster_entries` and `lineups` are unchanged by the reset (byte-identical before and after).
- [x] `hopper.Draw` property test over 2,000 seeds and random pools: the pitcher slot only gets former pitchers or a new player; field slots never get a former pitcher; nobody who entered in the same season is drawn; nobody is drawn twice; an empty pool or no eligible player always generates.
- [x] Over 100,000 slot draws with an eligible pool and `returnChance` 0.05, the return share is 0.05 ± 0.003. With `returnChance` 0 nobody returns; with 1 every slot with an eligible player is a return.
- [x] A returning player keeps their attributes, abilities and pitches exactly (compared with the row before they entered the pool), has no gear, is removed from `hopper_pool`, and at a field slot plays the slot's position with their old proficiency.
- [x] A generated arrival has ID `p-h<N>-<teamID>-<order>`, abilities with `source = 'generated'` and `acquired_season = N`, and no gear; no ID collides with another player's.
- [x] Same database state and season seed, same arrivals and the same ledger rows (run twice on copies of one database; compare).
- [x] The ledger has one `hopper_reset`, nine `hopper_out` and nine `hopper_in` rows, after every other row of the Reveal in reveal order, with the before/after JSON above.
- [x] `GET /seasons/{id}/offseason` has the `reveal.hopper` object (or `null`); `GET /hopper` lists the pool and the resets; `GET /players/{id}` has `hopper` for a player who has been in the pool and none otherwise; exact-key tests cover each; no response holds an attribute, a faction, an origin or `returnChance`.
- [x] `returnChance` outside 0..1 fails season-config validation with the key named.

## Test plan

- `go test ./internal/league/hopper -count=1`: table-driven draw cases (the worked example as a fixture, empty pool, only pitchers in the pool, same-season exclusion, chance 0 and 1) and the property and share tests.
- `go test ./internal/store ./internal/league ./internal/api -count=1`: the reset step on a `storetest.New(t)` database with a seeded fixture league (crowns set to 3), the roster-history check, the ledger rows, the exact-key API tests.
- `make sqlc` then `make sqlc-check`.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (and the web checks it stops before: `npm --prefix web run type-check`).
- Play is unchanged (no engine change): `make calibrate-smoke` output identical to `main`'s.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
