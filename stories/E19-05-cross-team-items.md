# E19.5 — Cross-team items

| Field | Value |
|---|---|
| **Epic** | E19 — Offseason Items |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E19.1 |
| **Blocks** | E22.2 |
| **Plan refs** | M5 plan §8 (intro), §8.5, §8.8, §11.2, §17 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-12-03 (implemented):** differences from the text below.
> - **No `FinalRanks` interface:** E18.2 and E19.6 landed first, so the Audit and the Reveal already put each team's final rank on `offseason.Team.FinalRank`, and `Context.Above(team)` lists the teams above, best first. The items use it; tests set `FinalRank` directly.
> - **Package:** both items in `internal/offseason/items/cross_team.go` (one `crossTeam` type, `swap` for the takeover), reusing Patch Notes' group list (Hitting, Running, Fielding, Pitching). Docs in `docs/offseason.md` "Cross-team perks (E19.5)" (no `docs/items.md`).
> - **Ledger:** kind `attributes`; the receiver's row has `other_team_id` = the source's team, `targets.team`/`targets.others`/`targets.group`, and `after.extra` = `{group, otherPlayerId, otherTeamId}`. The takeover's second row sets its own `TeamID` (the source's team) and `OtherTeamID` (the receiver's); the Reveal keeps both rows in the receiver's block. "Summaries" are the public change entries (`dto.OffseasonChanges`): the loss shows as the source player's negative deltas with `from` naming the receiver.
> - **Reveal view:** `store.OffseasonReveal` now groups ledger rows by reveal order (the block), not team, so the source's loss row appears in the receiver's entry.
> - **Worked example** on a 20-team fixture: T14 receives; every other T14 player is capped and every team above is floored except T05, whose left fielder is its best hitter. Only Running helps there, so the draw has one group to pick (the story's "say Hitting and Fielding help too" isn't reproduced). It doubles as the search test (only the catcher and T05 can work).
> - **Property test** uses 8-team fixtures with shuffled final ranks.

## User story

As a fan of a team that finished low, I want an offseason item that borrows (or takes) a group of skills from the best hitter of a team that finished above us, so that the offseason helps teams catch up.

## Context

This story ships the two cross-team items of the M5 plan §8.5 as code items on the E19.1 item registry: **Talent Subpoena** (a copy) and **Hostile Takeover (of Stats)** ⚖ (a swap). Both involve another team, always one that **finished above** the receiver. Gear thefts are E20.2; Settlements against a defendant are E21.2. **Exchange Program is not in M5** (M5 plan §17).

### Product decisions (already made)

- **Taking from other teams is allowed in M5** (M5 plan §1, §16). Every item is still a boon for the receiving team: the receiver never loses anything (M5 plan §8).
- **Thefts target only teams that finished above the receiver,** so stealing is a catch-up mechanic and never hits teams already behind (M5 plan §8).
- Talent Subpoena: *a random player copies one attribute group from the best batter of a team above them (the copy is a boon; the source keeps theirs).* Hostile Takeover: *a random player swaps one attribute group with the best batter on a team above them* (M5 plan §8.5, the product owner's example).
- **Caps** (M5 plan §11.2): at most +15 per attribute above the player's generated value, never above the attribute's max; an item that would exceed the cap picks another target or another attribute.
- "By stats" uses the audited season; random uses the item's stream; **ties are seeded** (M5 plan §8).
- No item moves players between teams in M5 (M5 plan §16).
- Faction and origin are internal only (lore.md §0.3).

### How it works today

- **Attribute groups** (`internal/domain/attributes.go:11-45, 88-117`): Hitting `Contact, Power, Eye, AvoidK, Gap, VsLHP, VsRHP, Bunting, Clutch`; Running `Speed, BaseRunning, Stealing`; Fielding `Range, Reaction, Hands, ArmStrength, ArmAccuracy, Framing, Blocking`; Pitching `Velocity, Movement, Control, Stamina, Composure, Holding`; General `Durability, Consistency, Leadership`. `AttrsInGroup(g)` lists a group in registry order (lines 151-159). All are 1..100 except `VsLHP`/`VsRHP` (-15..15, lines 74-84).
- **Attributes are versioned** in `player_attributes` (`migrations/00002_reference_data.sql:44-51`); E19.1 adds the writer, the caps and the ledger.
- **Season stats:** `season_batting` counts per player and team (`migrations/00007_season_stat_totals.sql:10-21`), rates as in `v_season_batting` (lines 40-46).
- **Standings** (`migrations/00005_stat_lines_and_standings.sql:51-63`) hold W and L per team and season, but no final rank or tiebreaks. E18.2 locks the final standings (head-to-head, then a seeded coin flip; never run differential) in `season_results` with each team's final rank.

### Interfaces this story uses

From **E19.1** (use its actual names): the item registry and code-item **Meta** (id, name, description, tags, kind, eligibility, internal faction and origin), the item's stream and seeded ties, the attribute **cap** (`room(player, attr) = max(0, min(generated + 15, max) − current)`), writing a new `player_attributes` version, and the **`offseason_changes` ledger**.

From **E18.2**: each team's **final league-wide rank** in the audited season (1 = champion). This story reads it through a small interface so it can be tested with a fixture before E18.2 lands:

```go
// FinalRanks gives each team's final rank in a season, 1 = the champion.
type FinalRanks interface {
    Ranks(ctx context.Context, season string) (map[domain.TeamID]int, error)
}
```

### Decisions

- **Decision: "finished above" means a better final rank across the whole league** (E18.2's rank over all 20 teams, the same ranking that decides the champion), not within a division.
- **Decision: the group is drawn at random among the groups that would help.** The plan says "one attribute group" without saying which. Drawing uniformly among the groups where the receiver would gain at least one point keeps it random and guarantees a real boon. Groups are Hitting, Running, Fielding and Pitching (General is left out, as in Patch Notes v2.0, E19.2).
- **Decision: a swap only exchanges the attributes where the source is better,** and the source loses exactly what the receiver gains. Without a cap in the way, that's a straight swap of those values. With the receiver's cap in the way, it's a partial swap, so no points vanish. Attributes where the receiver is already better don't move, so the receiver never loses anything.

## Scope

### 1. Shared rules

- [x] **1.1 Teams above.** From `FinalRanks` for the audited season: the teams whose rank is lower (better) than the receiver's. The champion has none, so **neither item is eligible for the champion**.
- [x] **1.2 The source player** on a team above: its best batter by OPS in the audited season (final games, their lines **for that team**; OBP + SLG from `season_batting` counts, 0 for a zero denominator), ties by E19.1's seeded tie-break. The source is chosen by stats, but attribute values are read from the current state when the item applies (an earlier item in the same Reveal may already have changed them).
- [x] **1.3 The gain of a group** for receiver *r* and source *s*: the sum over the group's attributes, in registry order, of `gain(attr) = max(0, min(s[attr] − r[attr], room(r, attr)))`. A group **helps** when its gain is at least 1.
- [x] **1.4 The search.** With the item's stream, in this order: shuffle the receiving team's nine; shuffle the teams above. For each receiver in that order, and for each team above in that order, find the source (rule 1.2) and the groups that help (rule 1.3). The first (receiver, team) with at least one helping group wins; draw the group uniformly among the helping groups, in the order Hitting, Running, Fielding, Pitching. **Eligible** when such a pair exists. Applying an ineligible item writes nothing.
- [x] **1.5 Ledger** rows have kind `attributes` (or E19.1's name), the changed keys only, before/after values, the item ID, and in `after`: `group`, the other player's ID and the other team's ID. Public summaries give deltas only, never before/after values (hidden attributes, README working assumption 2).

### 2. The two items (full behaviour)

Code items, one file each in E19.1's code-item package (e.g. `internal/offseason/items/code/talent_subpoena.go`), with this Meta:

| id | name | description (public) | tags | faction | origin (internal) |
|---|---|---|---|---|---|
| `talent_subpoena` | Talent Subpoena | "A random player copies one group of skills from the best hitter of a team that finished above them." | `underdog` | Litigrate | "Litigrate serves the subpoena at the other clubhouse. Compliance is mandatory and remarkably fast." |
| `hostile_takeover` | Hostile Takeover (of Stats) | "A random player swaps one group of skills with the best hitter of a team that finished above them. Only the better skills change hands." | `underdog` | OmniDyne | "A small, legal, extremely hostile takeover. Accounting never stopped fighting the Takeover Wars." |

- [x] **2.1 Talent Subpoena (copy).** For each attribute of the drawn group, the receiver gets `+gain(attr)` (rule 1.3). The source doesn't change. One new attributes version for the receiver; one ledger row. Summary: `copies Running from Rex Calloway (Helios Blackout): Speed +10, Stealing +12`.
- [x] **2.2 Hostile Takeover (swap).** For each attribute of the drawn group with `gain(attr) ≥ 1`: the receiver gets `+gain`, the source gets `−gain`. Attributes with no gain don't move. One new attributes version for each of the two players; **two ledger rows**: the receiver's (receiving team) and the source's (the source's team; same item ID and reveal order as the receiver's). Summaries: `takes Running from Rex Calloway (Helios Blackout): Speed +10, Stealing +12` and `loses Running to Ana Lindqvist (Sanitron Scrubbers): Speed −10, Stealing −12`.

**Worked example.** The receiving team is 14th. Teams above: ranks 1–13. Shuffles give the receiver's catcher first and the 5th-placed team first. That team's best OPS belongs to their left fielder. Values (generated in brackets for the catcher):

| | Speed | BaseRunning | Stealing |
|---|---|---|---|
| Catcher (receiver) | 45 (40) | 60 (58) | 38 (35) |
| Left fielder (source) | 70 | 55 | 50 |

Running gain: Speed `min(25, 55 − 45 = 10)` = 10; BaseRunning 0 (the source is lower); Stealing `min(12, 50 − 38 = 12)` = 12. Total 22: Running helps. Say Hitting and Fielding help too; the draw picks Running among the three.
- Talent Subpoena: the catcher ends with Speed 55, Stealing 50; the left fielder is unchanged.
- Hostile Takeover: the catcher ends with Speed 55, Stealing 50; the left fielder ends with Speed 60, BaseRunning 55, Stealing 38. With no cap in the way, Stealing is a straight swap (50 ↔ 38). Speed is partial (the catcher's cap allows +10, so the left fielder loses 10, not 25).

### 3. Tests

- [x] **3.1** The worked example as a test for each item (fake `FinalRanks`, E19.1's fixture league harness): the values above, the attributes versions, the ledger rows (one for the subpoena, two for the takeover, the source's row on the source's team) and the summaries.
- [x] **3.2 Eligibility:** the champion is never eligible; a team whose players are better than every above-team source in every group (or capped everywhere) is not eligible; applying either then writes nothing.
- [x] **3.3 Only teams above:** over 200 random fixture leagues with random ranks (`testing.Short()`: 20), the source's team always has a better rank than the receiver's, and no team at or below the receiver changes.
- [x] **3.4 Boons for the receiver (property test),** same leagues: no attribute of any receiving-team player goes down, none ends above its cap or max; the subpoena changes nobody else; the takeover changes exactly one other player, whose total loss equals the receiver's total gain, attribute by attribute.
- [x] **3.5 The search:** a fixture where the first shuffled receiver has no helping group against any team above, so the second receiver is used; one where the first team above has nothing to give, so the next team is used. Same seed, same result.
- [x] **3.6 Nothing internal leaks:** no faction or origin string in any ledger row or summary.

## Out of scope

- The registry, stream, caps, attribute writer and ledger: **E19.1**. Final ranks and tiebreaks: **E18.2**.
- Offering candidates: **E18.4**. The draw, the Reveal order (last place to champion) and its text: **E19.6**.
- Gear thefts (The Heist, Repossession): **E20.2**. Settlements against the defendant (Damages Awarded, Punitive Damages, Intellectual Property, Seized Property): **E21.2**.
- **Exchange Program** (players swapping teams) and any item that moves a player between teams: not in M5 (M5 plan §17).

## Technical notes

- **Packages / files:** two code-item files in E19.1's code-item package (placeholder `internal/offseason/items/code`), the `FinalRanks` interface beside them (or in E19.1's item context), with E18.2's store implementation wired in where E19.6 builds the context. Use E19.1's and E18.2's real names.
- **Determinism:** iterate groups and attributes in registry order and teams by the seeded shuffle, never map order (`FinalRanks` returns a map: sort its keys before shuffling). Randomness only from the item's stream, in the order of rule 1.4.
- **Order inside the Reveal:** E19.6 applies items from last place to the champion, so a team above may already have been changed by its own or another team's item. These items read attributes at apply time and stats from the audited season, so the result depends only on the league state at that point, which is itself deterministic.
- **Games don't change:** nothing here touches the engine or a played game. Goldens, determinism and calibration are unchanged.
- **Docs:** add both items to `docs/items.md` (E19.1) with the "teams above", group and swap rules.

## Acceptance criteria

- [x] `talent_subpoena` and `hostile_takeover` are registered code items with the Meta above.
- [x] Both pick a source only from a team with a better final rank, and are never eligible for the champion.
- [x] Talent Subpoena raises the receiver's attributes in one helping group up to the source's values, within the cap, and changes nobody else.
- [x] Hostile Takeover moves points from the source to the receiver only in attributes where the source is better; the source loses exactly what the receiver gains.
- [x] The worked example passes as written.
- [x] Ledger rows: one for the subpoena, two for the takeover (the source's on its own team), with deltas-only summaries and no faction or origin.
- [x] The property tests pass: receivers never lose, teams at or below the receiver never change.

## Test plan

- `go test ./internal/offseason/... -count=1` (E19.1's item packages; use its path).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (the pre-existing SA4000 in `internal/engine/override_test.go:644` stops it early; report it as pre-existing).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
