# E19.6 — The Reveal

| Field | Value |
|---|---|
| **Epic** | E19 — Offseason Items |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E18.4, E19.1, E16.4 |
| **Blocks** | E20.2, E21.2, E21.3, E22.1, E22.2, E23.1, E23.3 |
| **Plan refs** | M5 plan §1, §2 (Sunday), §3.2, §3.3, §8, §11.1, §12, §13 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-12-03 (implemented):** differences from the text below.
> - **Worked example with shipped items:** Talent Subpoena (E19.5), Glove Relic and Pitch Polish (E19.3/E19.4) don't exist yet, so `TestRevealWorkedExample` (`internal/offseason/items/reveal_test.go`) uses the Commuter Rail Pass for the Commuters and The Glove Blessing as the Robo-Hounds' fallback, with candidate lists arranged so seed 7's real draws (`offseason.draw:<team>`: T06 0, T05 2, T04 1, T03 0) land on the story's items. Teams are the fixture's `T01`..`T06`, not the dev league's names.
> - **`Draw.Slot`** is the drawn candidate's own `Candidate.Slot` (a team's slots can skip a number while the pool is small), and the fallback order is the other candidates by slot. `Draw.Fallback()` is a helper; `offseason.DrawStream(seed, team)` is exported for tests and tools.
> - **No half-apply, enforced:** besides E19.1's harness, the Reveal clones the league before each `Apply` and restores it in place when `Apply` returns `ErrNoTarget` (or no changes), so a careless item can't leave a partial change.
> - **Step sources:** a `TeamStep` change without a `Source` gets the step's own (`settlement`, `team_ability`); the Hopper's changes are always `hopper` and must set `TeamID`. A non-Hoppered team with no candidates is an error (the Audit and the Hopper must agree).
> - **`weekend.Revealer`** has `Run`, `RunTx` and `Step()` like the `Auditor` (`Step` records the cycle's due time as `revealed_at`). The cycle's `CycleSteps.Reveal` is wired in `cmd/server`.
> - **Store:** `store.IsRevealed`, `store.RevealCandidates`, `store.SaveReveal`, `(*Store).OffseasonReveal` returning `RevealView` (teams in reveal order with their item rows decoded, every team's `TeamRef` and every ability's name). Queries: also `ListOffseasonCandidateNames` (`drawnFrom`) and `ListAbilityNames`; `ListOffseasonDraws` also returns the drawn item's description (shown when nothing applied).
> - **API:** `dto.RevealDTO` with `Hopper any` (null), `Gear []any`, `TeamAbility any`; `dto.OffseasonChanges(changes, teams, abilityNames, names)` for E23.3; attribute entries come in `domain.AllAttrs()` order; `position`'s label is the first position the change added (else the first listed). The web type `OffseasonDTO.reveal` stays `unknown` until E23.1 types it.
> - **`simcli offseason`** prints the Audit (awards, known-for, candidates) and the Reveal in order with each row's `seq` and deltas.

> **Revised 2026-11-26 (planned):** From E21.2/E21.3: `Steps.Settlement` calls E21.2's `ApplySettlements`, which writes a `settlement_skipped` ledger row for a plaintiff being Hoppered; `Steps.TeamAbility` calls E21.3's `AwardTeamAbilities` (idempotent, also called by E16.3). From E20.2: gear state goes through `Revealer.Extensions`.

> **Revised 2026-12-03 (planned):** From E18.4 (implemented): a team may have fewer than 3 candidates while the item pool is small (before E19.2): draw uniformly from the ones it has. The weekend package is `internal/offseason/weekend` with the `Auditor` pattern (`RunTx` on the cycle's queries, `Run` in its own transaction, `Step()` for `league.CycleSteps`); give the Revealer the same shape. `offseason.ItemStream(seed, team, item)` exists; candidates are read with `ListOffseasonCandidates` (stored `targets` are Saturday's preview).

## User story

As a fan, I want Sunday's Reveal to draw one of each team's three candidates and apply every change at once, from last place to the champion, so that the league visibly changes before Monday's new season and I can see exactly what each team got.

## Context

### Product decisions (already made)

- **Sunday, the Reveal, everything at once** (M5 plan §2), at a configurable time (default 12:00 UTC; E16.4 owns the clock). The Offseason page lists every team's drawn item, Settlement, gear changes and team ability, **in standings order from last place to the champion**. A champion's third crown, and its Hopper reset, is listed **last**.
- **Every team gets exactly one item**, drawn from its 3 Saturday candidates, **uniformly at random** (M5 plan §1, §6.2 step 5).
- **A Hoppered team skips its candidate item** (M5 plan §11.1) **and its Settlement** (E22.1's decision: its players are about to leave); its reset happens at the end of the Reveal. Other teams' items may still take from it earlier in the Reveal.
- **The ledger** (M5 plan §3.2, §12): one `offseason_changes` row per applied change, including Settlements, team abilities and Hopper events, with the reveal order.
- **Determinism** (M5 plan §3.2, §3.3): every offseason is a pure function of (league state, season results, season seed); the Sunday draws and the Hopper draws use their own named streams.
- **Crash safety** (M5 plan §2): each step is idempotent and runs in one transaction, so a restart mid-step resumes cleanly (E16.4 retries it).
- **Thefts only from teams above** (M5 plan §8): the items enforce it (E19.5, E20.2); the Reveal's last-to-first order means a lower team takes from a higher team **before** that team's own item is applied, which is the intended catch-up.
- **Old games replay exactly** (M5 plan §3.2): the Reveal changes the current league only, never season N's rosters, lineups or game snapshots.
- **Hidden attributes stay admin-only** (README working assumption 2): the public Reveal shows attribute deltas and visible ratings, never raw values (E19.1 Decision).
- **UI is static** (E23.1 builds the page); this story ships the data and the endpoint.

**Decision: extension points are typed steps with no-op defaults.** Later stories plug in without touching the Reveal's loop:

| Extension | Story | What it plugs in | Runs |
|---|---|---|---|
| `Steps.Settlement` (`TeamStep`) | E21.2 | the Settlement item for a winning plaintiff, `Context.Defendant` set | in each team's block, after its item |
| Gear items (`KindGear`) | E20.2 | ordinary items in the registry; no Reveal change | as the team's item |
| `Revealer.Extensions` (`StateExtension`) | E20.1/E20.2 | load gear into the `League` before, save it after, in the same transaction | around the pure Reveal |
| `Steps.TeamAbility` (`TeamStep`) | E21.3 (E21.4 Grudge, E21.5 Underdog) | next season's team ability for the runner-up and last place, as a ledger row | in each team's block, last |
| `Steps.Hopper` (`HopperStep`) | E22.1 | which teams are Hoppered (they skip their item and Settlement) and the reset itself | once, after every team |

Each step is built per Reveal by `Revealer.Steps`, a function that can read what it needs (verdicts, crowns, standings) in the Reveal's transaction. Until those stories land, the function is nil and every step is a no-op.

**Decision: fallback when the drawn item can't apply.** Saturday's eligibility can be stale by Sunday: a lower team's theft may have taken the target, or a cap is now full. The Reveal tries the drawn candidate; if it isn't eligible or returns `ErrNoTarget`, it tries the team's other candidates in slot order; if none applies, it writes one `none` row for the drawn item ("nothing happened"). The draw itself is never redone, so the published "drawn" item is always the uniform pick. This keeps "exactly one item per team" true without a fourth random draw.

**Decision: `Apply` must not half-apply.** An item that returns `ErrNoTarget` must not have changed anything (E19.1's harness checks every item for it: on `ErrNoTarget` the league JSON is unchanged). Any other error aborts the whole Reveal and rolls back the transaction.

**Decision: streams per team.** Draw: `offseason.draw:<teamID>` (one `IntN(len(candidates))`). Item targets: E18.4's `ItemStream(seed, team, itemID)` (`offseason.item:<team>:<item>`), the same stream Saturday's preview used. Settlement: `offseason.settlement:<teamID>`. Team ability: `offseason.team_ability:<teamID>`. Hopper: `offseason.hopper`. A change in one team's block never moves another team's draws.

**Decision: `offseason_reveals` marks a published Reveal**, as `offseason_audits` marks an Audit. The Reveal runs at the reveal time and publishes in the same transaction, so there is no separate "publish" flag.

### How it works today

- **E19.1** (`internal/offseason`): `Item`, `Registry`, `Context` (with `Caps`, `Defendant`), `League`/`Team`/`Player` with `Dirty` flags, `Change` (`Seq`, `RevealOrder`, `Source`, `ItemID`, `TeamID` filled by the caller), `ChangeNone`, `Source*` constants, `ErrNoTarget`; store functions `LoadOffseasonLeague`, `SaveOffseasonLeague` (one attributes version per changed player, lineups to the current-league roster season), `InsertOffseasonChanges`, `UpsertOffseasonItems`; the `offseason_changes` and `offseason_items` tables; `offseasontest` (fixture league, stats, `Apply` with invariants).
- **E18.4:** `offseason_audits`, `offseason_categories`, `offseason_known_for`, `offseason_candidates` (season, team, slot, item, preview targets); `ItemStream`; `weekend.Auditor` (the pattern this story copies); `GET /seasons/{id}/offseason` returning `reveal: null`; `internal/api/offseason.go`, `dto/offseason.go`, `OffseasonReader`.
- **E18.2** (`league.CloseSeason`): `season_results.final_rank` per team, unique (ties broken by head-to-head, then a seeded coin flip; `internal/league/standings.Order`), `teams.crowns`, and next season's sky on the closed season (`seasons.sky_name`, `sky_hex`), which this story publishes with the Reveal.
- **E16.3:** the next season is created on Monday from the current league (the roster season `CreateSeason` copies from, `internal/league/season.go:31-33, 56-113`), so whatever the Reveal saves there is next season's roster and lineup.
- **E16.4:** calls an injected Reveal step at the reveal time; retries on failure.
- **Game setups** read current attributes (`internal/store/reference.go:221-288`, `LoadTeam`) when a game starts and store them in `setup_snapshot`, so the Reveal only affects season N+1's games.
- **Exact-key tests:** `internal/api/league_test.go:529` (`TestLeagueResponseKeys`) is the pattern.

## Scope

### 1. The pure Reveal (`internal/offseason/reveal.go`)

```go
// TeamCandidates is one team's Saturday candidates, slot order.
type TeamCandidates struct {
	TeamID     domain.TeamID
	Candidates []Candidate // E18.4; empty for a team the Audit marked HopperCalls
}

// Draw is one team's Sunday draw.
type Draw struct {
	TeamID      domain.TeamID
	RevealOrder int    // 1 = last place ... n = champion
	FinalRank   int
	Slot        int    // the candidate drawn, 1..3; 0 when Hoppered
	ItemID      string // the drawn item; "" when Hoppered
	AppliedID   string // the item that changed something (a fallback may differ); "" when none did
	Hoppered    bool
}

// TeamStep is an extra stage in each team's block (Settlements, team abilities).
type TeamStep interface {
	Name() string
	// Apply runs for team after its item; returning no changes is fine. It
	// sets Source and ItemID on its changes; the Reveal sets the rest.
	Apply(c *Context, team domain.TeamID, r *rand.Rand) ([]Change, error)
}

// HopperStep is the Hopper (E22.1).
type HopperStep interface {
	// Hoppered lists the teams reset this Reveal, sorted; they skip their item and Settlement.
	Hoppered(c *Context) []domain.TeamID
	// Apply resets them, after every team's block.
	Apply(c *Context, teams []domain.TeamID, r *rand.Rand) ([]Change, error)
}

// Steps are the Reveal's extension points; nil fields are no-ops.
type Steps struct {
	Settlement  TeamStep   // E21.2
	TeamAbility TeamStep   // E21.3-E21.5
	Hopper      HopperStep // E22.1
}

type RevealResult struct {
	Draws   []Draw   // reveal order
	Changes []Change // Seq 1..len, in reveal order
}

// Reveal draws and applies every team's item, then the steps. cands must
// cover every team in c.League; FinalRanks must be 1..n with no repeats.
func Reveal(c *Context, reg *Registry, cands []TeamCandidates, steps Steps) (RevealResult, error)
```

- [x] **Algorithm:**
  1. Check every team has a unique `FinalRank` in 1..n and exactly one `TeamCandidates` entry.
  2. `order`: teams by `FinalRank` descending (last place first); `RevealOrder` = position + 1.
  3. `hoppered := steps.Hopper.Hoppered(c)` (empty if nil).
  4. For each team in `order`, its **block**:
     1. **Item.** If hoppered: `Draw{Hoppered: true}`, no item. Else `r := rng.New(c.Seed).Stream("offseason.draw:" + team)`, `slot := r.IntN(len(cands)) + 1`, then try the candidates starting with the drawn one and continuing in slot order (drawn, then the others 1→3 skipping it): the first item that is `Eligible`, whose `ChooseTargets(c, team, ItemStream(c.Seed, team, id))` succeeds and whose `Apply` returns changes, is `AppliedID`. If none: one `Change{Kind: ChangeNone}` for the drawn item. Every change gets `Source: SourceItem`, `ItemID` = the applied (or drawn) item.
     2. **Settlement:** unless hoppered, `steps.Settlement.Apply(c, team, Stream("offseason.settlement:" + team))`. The Reveal does the skip, so E21.2's step never has to know about the Hopper.
     3. **Team ability:** `steps.TeamAbility.Apply(c, team, Stream("offseason.team_ability:" + team))`.
     4. Each change in the block: `RevealOrder` = the team's; `TeamID` = the team if the step left it empty.
  5. **Hopper:** if any team is hoppered, `steps.Hopper.Apply(c, hoppered, Stream("offseason.hopper"))`, `RevealOrder = n + 1`, `Source: SourceHopper`.
  6. Number every change `Seq` 1..len in that order; check every `Kind` is valid; `c.League.Validate()`.
- [x] Each team block uses a fresh `rng.New(c.Seed)` for its stream (streams are memoized per `RNG`; a fresh one per call keeps blocks independent and cheap).

### 2. Worked example: a 6-team dev league

Final ranks: 1 Dreamdeck Snoozers, 2 Litigrate Gavels, 3 Petronix Robo-Hounds, 4 Deepcore Drillers, 5 Sanitron Scrubbers, 6 Maglev Commuters. No Hopper, no steps yet.

| Reveal order | Team | Candidates (E18.4) | Draw | Applied |
|---|---|---|---|---|
| 1 | Maglev Commuters (6th) | Talent Subpoena, Commuter Rail Pass, Gene Polish | `IntN(3) = 0` → Talent Subpoena | Talent Subpoena: copies a group from a team above (all five are above) |
| 2 | Sanitron Scrubbers (5th) | The Glove Blessing, Hover-Hog Tune-Up, Night-Shift Bulbs | `IntN(3) = 1` → Hover-Hog Tune-Up | Hover-Hog: the slowest player (their pitcher) Speed +6, Stealing +4 |
| 3 | Deepcore Drillers (4th) | Deep Core Sample, Pitch Polish, Matching Jackets | `IntN(3) = 2` → Matching Jackets | everyone Consistency +2: nine rows, one per player who moved |
| 4 | Petronix Robo-Hounds (3rd) | Remedial Batting Clinic, Glove Relic, Pep Talk Hologram | `IntN(3) = 0` → Remedial Batting Clinic | **fallback:** their worst-OPS batters are all at the Contact and Eye cap, so `ErrNoTarget`; slot 2 Glove Relic applies |
| 5 | Litigrate Gavels (2nd) | ... | ... | ... |
| 6 | Dreamdeck Snoozers (1st) | ... | ... | ... |

Ledger rows: Commuters seq 1; Scrubbers seq 2; Drillers seq 3-11; Robo-Hounds seq 12 (`item_id = glove_relic`, `source = item`; the draw row records `item_id = remedial_batting_clinic`, `applied_item_id = glove_relic`); and so on. With E22.1, if the Snoozers had just won their third crown, their block would have no item and the Hopper's rows would follow at `reveal_order = 7`.

### 3. Storage (one new goose migration, `make migrate-new name=offseason_reveal`)

```sql
-- +goose Up
-- Sunday's Reveal (E19.6). A row in offseason_reveals means the Reveal
-- ran and is published; it never runs again for that season.
CREATE TABLE offseason_reveals (
    season_id     TEXT PRIMARY KEY REFERENCES offseason_audits (season_id) ON DELETE CASCADE,
    revealed_at   TEXT NOT NULL,     -- RFC3339 UTC
    items_version TEXT NOT NULL      -- Registry.Version()
) STRICT;

-- One row per team: what was drawn and what applied.
CREATE TABLE offseason_draws (
    season_id       TEXT NOT NULL REFERENCES offseason_reveals (season_id) ON DELETE CASCADE,
    team_id         TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    reveal_order    INTEGER NOT NULL CHECK (reveal_order >= 1),
    final_rank      INTEGER NOT NULL CHECK (final_rank >= 1),
    slot            INTEGER CHECK (slot BETWEEN 1 AND 3),            -- NULL when Hoppered
    item_id         TEXT REFERENCES offseason_items (id) ON DELETE RESTRICT, -- drawn; NULL when Hoppered
    applied_item_id TEXT REFERENCES offseason_items (id) ON DELETE RESTRICT, -- NULL when nothing applied
    hoppered        INTEGER NOT NULL DEFAULT 0 CHECK (hoppered IN (0, 1)),
    PRIMARY KEY (season_id, team_id),
    UNIQUE (season_id, reveal_order),
    CHECK ((hoppered = 1) = (slot IS NULL AND item_id IS NULL))
) STRICT;

-- +goose Down
DROP TABLE offseason_draws;
DROP TABLE offseason_reveals;
```

- [x] `queries/offseason_reveal.sql`: `InsertOffseasonReveal`, `InsertOffseasonDraw`, `GetOffseasonReveal`, `ListOffseasonDraws` (joined to `offseason_items` for names), `ListOffseasonCandidatesForReveal` (season → team, slot, item, targets), and the ledger read for the API (explicit columns; it may select `before`/`after` because the DTO turns them into deltas, but never `SELECT *`).
- [x] `internal/store/offseason_reveal.go`: `SaveReveal(ctx, q, season string, res offseason.RevealResult, revealedAt time.Time, itemsVersion string) error` (the reveal row, the draws, then `InsertOffseasonChanges`); `(s *Store) OffseasonReveal(ctx, season) (*RevealView, error)` (nil before the Reveal).

### 4. The Sunday step (`internal/offseason/weekend/reveal.go`)

```go
// StateExtension loads and saves state a later story adds to the League
// (E20.1/E20.2: gear), inside the Reveal's transaction.
type StateExtension interface {
	Name() string
	Load(ctx context.Context, q *db.Queries, l *offseason.League) error
	Save(ctx context.Context, q *db.Queries, season string, l *offseason.League) error
}

type Revealer struct {
	Store        *store.Store
	Items        *offseason.Registry
	Abilities    *abilities.Registry
	Weights      ratings.Weights
	RosterSeason string
	Now          func() time.Time
	// Steps builds the extension steps for this Reveal from the DB (E21.2
	// verdicts, E18.2 standings and crowns). nil: no steps.
	Steps      func(ctx context.Context, q *db.Queries, season string, c *offseason.Context) (offseason.Steps, error)
	Extensions []StateExtension
	Log        *slog.Logger
}

var ErrNotAudited = errors.New("weekend: the season hasn't been audited")

// Run reveals season in one write transaction. Idempotent: a revealed season returns nil.
func (r *Revealer) Run(ctx context.Context, season string) error
```

- [x] `Run`, inside one `r.Store.WriteTx`:
  1. `offseason_reveals` has the season → return nil.
  2. No `offseason_audits` row → `ErrNotAudited`.
  3. Read the season config (seed, number), `LoadOffseasonStats` (items choose "by stats" targets from it), final ranks, `LoadOffseasonLeague(RosterSeason)` with `FinalRank` set, each extension's `Load`, and the candidates.
  4. Build the `Context` (`Caps: offseason.DefaultCaps`), the `Steps` (if set), and call `offseason.Reveal`.
  5. `UpsertOffseasonItems`; `SaveOffseasonLeague`; each extension's `Save`; `SaveReveal` with `r.Now().UTC()`.
  6. Log season, teams, changes, fallbacks, duration.
- [x] `cmd/server` builds the `Revealer` next to the `Auditor` and hands `Run` to E16.4 as the Reveal step.

### 5. Public API: the reveal part of `GET /api/v1/seasons/{id}/offseason`

- [x] `reveal` is `null` until the Reveal has run, then, matching E23.1's contract (`RevealDTO`):

```json
"reveal": {
  "publishedAt": "2026-12-06T12:00:00Z",
  "sky": {"name": "Hazard Tape Yellow", "color": "#F7D117"},
  "teams": [
    {"team": {"id": "maglev-commuters", "...": "..."}, "rank": 6,
     "item": {"itemId": "talent_subpoena", "name": "Talent Subpoena", "description": "...",
              "drawnFrom": ["Talent Subpoena", "Commuter Rail Pass", "Gene Polish"],
              "changes": [
                {"kind": "attribute", "player": {"id": "p_0101", "...": "..."},
                 "from": {"team": {"id": "dreamdeck-snoozers", "...": "..."}, "player": {"id": "p_0007", "...": "..."}},
                 "label": "Speed", "delta": 7},
                {"kind": "attribute", "player": {"id": "p_0101", "...": "..."}, "label": "Stealing", "delta": 9}
              ]},
     "settlement": null, "gear": [], "teamAbility": null}
  ],
  "hopper": null
}
```

  - `teams` in reveal order (last place first); `rank` = `final_rank`. `item` is `null` for a Hoppered team. `settlement` (E21.2), `gear` (E20.2) and `teamAbility` (E21.3) are `null`/`[]` until those stories fill them; `hopper` is `null` until E22.1.
  - `sky` from the closed season's `sky_name`/`sky_hex` (E18.2); omitted when not set.
  - **`item`** (`RevealChangeDTO`): the item that applied (`applied_item_id`), or the drawn one when nothing applied. `drawnFrom` is the names of the team's three candidates in slot order. **Addition to E23.1's contract:** `fallbackFrom?: string`, the drawn item's name, present only when a fallback applied a different candidate (E23.1 may show "(… couldn't apply)" or ignore it).
  - **`ChangeDTO`** `{kind, player?, from?: {team, player?}, label, delta?, detail?}`, built from ledger rows by `dto.OffseasonChanges` (shared with E23.3). One ledger row can give several DTO entries:
    - `attributes` row → one `{kind: "attribute", label: <attribute key, e.g. "Contact">, delta: after - before}` per changed attribute (non-zero only). Never the raw values;
    - `ability` row → `{kind: "ability", label: <ability name>}`, plus `{kind: "forget", label: <forgotten ability's name>}` when one was forgotten;
    - `pitch` row → `{kind: "pitch", label: <pitch name, e.g. "Slider">, detail: "grade 52"}` (grades are already public on the player page);
    - `bats` → `{kind: "bats", label: "Bats", detail: "S"}`; `positions` → `{kind: "position", label: <new primary position>}`; `lineup` → `{kind: "lineup", label: "Batting order"}` (the new order is on the team page);
    - `none` → `{kind: "none", label: "No change"}`;
    - `from` is set when the row has `other_team_id` (⚖ and copies), with the source player when the targets name one;
    - kinds added later (gear, team ability, Hopper) go to their own DTO fields, never into `changes`.
- [x] Exact-key tests for `reveal`, a team entry, `item` and every change kind; a test checks no response contains raw attribute values from the ledger's `before`/`after`, `faction` or `origin`.
- [x] `docs/api.md`, `docs/offseason.md` (the Reveal: order, streams, fallback, extension points). TypeScript types: E23.1 owns them; add `fallbackFrom?` to E23.1's `RevealChangeDTO` if E23.1 has landed.

### 6. A dev view: `simcli offseason`

- [x] `go run ./cmd/simcli offseason [--seed 7] [--teams 6]`: an in-memory Audit and Reveal on E19.1's fixture league (`offseasontest.League` and `Stats`) with the repo's categories and items, printing the awards, each team's known-for and candidates, then the Reveal in order with deltas. No database. Document it in `cmd/simcli/README.md`. E22.2 builds its multi-season run on the same pieces.

## Out of scope

- The Settlement pool and verdicts: E21.2 (`Steps.Settlement`).
- Gear state and gear items: E20.1, E20.2 (`Extensions`, `KindGear` items).
- Team abilities: E21.3–E21.5 (`Steps.TeamAbility`); E21.3 also decides how next season's config learns about them.
- The Hopper and the Hopper Draw: E22.1 (`Steps.Hopper`, `Auditor.HopperCalls`).
- When the Reveal runs and retries: E16.4. Creating season N+1: E16.3.
- The Offseason page: E23.1. Ledger history on team and player pages: E23.3. Narration: E23.4.

## Technical notes

- **Packages / files:** `internal/offseason/reveal.go`, `internal/offseason/weekend/reveal.go`, a new migration, `queries/offseason_reveal.sql`, `internal/store/offseason_reveal.go`, `internal/api/offseason.go`, `internal/api/dto/offseason.go`, `cmd/server/main.go`, `cmd/simcli/offseason.go`, `docs/api.md`, `docs/offseason.md`, `web/src/types/api.ts`.
- **Determinism:** the same database state, season seed and content give identical `offseason_draws`, `offseason_changes` (apart from `revealed_at`) and identical new `player_attributes` values. Iterate `League.Teams` and slices only; every draw comes from the per-team streams above.
- **Purity:** `offseason.Reveal` is pure; steps receive the `Context` and a stream, never the store. Anything a step needs from the DB is read by `Revealer.Steps` before the pure part runs.
- **One transaction:** load, apply, save league, extensions, ledger and draws all inside one `WriteTx`. A crash before commit leaves nothing; E16.4's retry then runs it from scratch and gets the same result.
- **No games during the Reveal:** E16.4 runs it between seasons. The Reveal doesn't lock against running games itself; it never touches `games`, season N's `roster_entries` or `lineups`.
- **Size:** 20 teams, a few dozen changes, up to ~60 new attribute versions: one short transaction.

## Acceptance criteria

- [x] The 6-team worked example is a test: reveal order 6th → 1st, the draws from `offseason.draw:<team>` for a chosen seed, Matching Jackets writing one row per player who moved, and the Robo-Hounds' fallback recorded as drawn `remedial_batting_clinic`, applied `glove_relic`.
- [x] Every non-Hoppered team has exactly one draw row and at least one ledger row (a real change or one `none` row); `Seq` is contiguous from 1 (property test over 100 seeds on a 20-team fixture with the full item registry).
- [x] With a fake `HopperStep` that hoppers the champion: the champion's draw is `hoppered`, it has no item and no Settlement rows (even with a fake Settlement step that would give it one), and the Hopper's rows come last with `reveal_order = n + 1`.
- [x] With fake `Settlement` and `TeamAbility` steps, their rows appear in each team's block after the item, in that order, with their own `source`.
- [x] An item returning an unexpected error rolls back everything: no reveal, draw, ledger or attribute rows.
- [x] `Revealer.Run` before the Audit returns `ErrNotAudited`; a second `Run` changes nothing.
- [x] After the Reveal, `LoadTeam` for the current-league roster season returns the changed attributes, and season N's `roster_entries`, `lineups` and every stored `setup_snapshot` are byte-identical to before.
- [x] Two runs on identical databases give identical rows apart from `revealed_at`.
- [x] `GET /seasons/{id}/offseason` has `reveal: null` before and the full reveal after; attribute fields are deltas only, never raw values; exact-key tests pass.
- [x] `go run ./cmd/simcli offseason --seed 7` prints a full Audit and Reveal for 6 teams.

## Test plan

- `go test ./internal/offseason/... -count=1` (pure Reveal, worked example, fakes for the steps, property test).
- `go test ./internal/offseason/weekend ./internal/store ./internal/api -run 'Offseason|Reveal' -count=1` (`storetest.New(t)`: seed a 6-team league, play a short season in fast mode, close (E18.2), audit (E18.4), reveal).
- `make sqlc` then `make sqlc-check`; `make items-check`; `make categories-check`.
- `go run ./cmd/simcli offseason --seed 7`.
- Web types only: `npm --prefix web run type-check`.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (stops early on the pre-existing SA4000 in `internal/engine/override_test.go:644`; report it).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
