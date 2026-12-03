# E19.1 — The item registry

| Field | Value |
|---|---|
| **Epic** | E19 — Offseason Items |
| **Milestone** | M5 |
| **Points** | 8 |
| **Depends on** | E16.3, E24.4 |
| **Blocks** | E18.4, E19.2, E19.3, E19.4, E19.5, E19.6, E20.2, E21.2 |
| **Plan refs** | M5 plan §3.2, §8 (intro), §8.1, §8.8, §11.2, §12 |
| **Area** | backend / content |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** From E21.2: the item `Context` needs an `Opponent` field (the defendant, for Settlements), and items need a kind `settlement` that is never drawn as a candidate. From E20.1/E20.2: gear items are ordinary items of kind `gear`, and their factions include the ten minor sponsors. Gear factions and origins stay out of `gear_types.definition`.

> **Revised 2026-11-26 (planned):** E19.2 adds a selector filter, `requires_scaled: <Leadership|Stamina|Durability>`: a change applies only to a player who holds an ability that scales with that attribute, and is skipped when nobody does. The loader rejects those three attributes in any change without it. The registry needs a way to ask whether a player's ability scales with an attribute: E24.4's data-ability `amount_from`/`limit_from`, or a code ability's declared `ScalesWith`. The worked example Gene Polish also skips those three attributes, and Composure for non-pitchers (see E19.2 §4.1).

## User story

As the league, I want every offseason item registered in one place, as YAML data or Go code, with shared helpers that pick targets, respect the caps and record every change, so that item stories only write content and the Reveal can apply any item the same way.

## Context

**Revised 2026-12-03 (implemented):** differences from the text below.
- **Built as specified:** `internal/offseason/{item,league,context,targets,apply,change,itemdef,itemloader,registry}.go` (`Base` is in `item.go`), `internal/offseason/items` with Gene Polish, `content/items/upgrades.yaml` with Remedial Batting Clinic, `offseasontest`, migration `00014_offseason_items.sql` (copied from this file), the queries, `internal/store/offseason.go`, `configfiles.RatingsYAML`, `simcli items`, `make items-check` and the docs.
- **The defendant is `Context.Defendant`**, as in the scope; the 2026-11-26 note's `Opponent` is the same field.
- **Settlements:** a `settlement` item defaults to `pool: settlement`, and a `settlement` item in the candidate pool is refused (`Register` panics, `LoadItems` reports it), so one can never be a candidate.
- **`League.Validate(caps)`** takes the caps and checks abilities, pitches, attribute ranges, rosters and ability meta; it doesn't check the growth cap, since a swap can bring a value above it. The harness (`offseasontest.Apply`) checks raises against the cap.
- **Extra helpers:** `Context.Ceiling` (the growth ceiling, used by `Headroom` and `SetAttrs`), `Registry.Impl`, `offseason.Kinds`, `offseason.Sources` with `Source.Valid`, `offseason.SourceGenerated`, `store.OffseasonChanges` (reads the ledger back), the `ListOffseasonItems` query, and in the harness `NewContext` (for `simcli items`), `Stream` (the Reveal's stream name, `offseason.item:<team>:<item>`) and `Weights`.
- **Helper details:** `SetAttrs` with `capped` never lowers a value already above the ceiling, and returns `ErrNoTarget` when nothing changes; `AddPitch` on a kind the player already throws is `ErrNoTarget`; `SetPitchGrade` that wouldn't raise is `ErrNoTarget`; `SetLineup` returns a team-level change (no player).
- **Data items default `version` to 1**, like abilities.
- **Gene Polish follows the E19.2 note now:** `lowestThree` also skips the ability-only attributes (Leadership, Stamina, Durability) and Composure for non-pitchers, besides the platoon attributes.
- **`savePlayer` takes ability meta** through `savePlayerWith` (seeding passes none: `0, generated`), and `LoadTeam`'s body became `loadTeam` on a caller's queries so `LoadOffseasonLeague` can run in one transaction. `savePlayer`'s doc says seeding must not run on a league that has had a Reveal.
- **Worked examples** are tests on a hand-adjusted fixture (team `T06` of a 6-team `offseasontest` league, enginetest player IDs) rather than the Sanitron Scrubbers: Remedial Batting Clinic picks the catcher with the lowest OPS and raises Contact 50 → 53 (clamped at 38 + 15) and Eye 41 → 44; Gene Polish picks the pitcher (the only player with headroom) and raises Speed 12, Stealing 14 and Bunting 19 by 3, and with Speed at its cap picks Stealing, Bunting and Gap.
- **Not wired into the server yet:** nothing loads `content/items` at startup; the Audit (E18.4) and the Reveal (E19.6) do, through `LoadItems` and `NewRegistry`.

### Product decisions (already made)

- **An item is one offseason change** (M5 plan §8): registered with metadata (id, name, public description, tags, eligibility, kind, internal faction and origin), and either **data** (YAML attribute changes) or **code** (anything that moves players or reads stats). Like abilities (E9.1, E9.2).
- **Boons only for the receiving team** (M5 plan §8, §8.8; README working assumption 14). Items may **take** from other teams (marked ⚖, decided 2026-11-26), and only from teams that finished above the receiver, or from the defendant for Settlements.
- **Selection terms** (M5 plan §8): "by stats" uses the season just audited; "random" uses the season's offseason streams; ties are seeded. Attribute points are on the attribute's own scale and clamped to its max.
- **Caps** (M5 plan §11.2): at most **3 abilities** per player (a 4th replaces the oldest: "…forgets Night Owl"); at most **+15 per attribute above the player's generated value**, never above the attribute's max (an item that would exceed the cap picks another target or another attribute); at most **5 pitches**.
- **State and history** (M5 plan §3.2): current state stays in the league tables (`player_attributes` gets a new version per upgrade). A new `offseason_changes` ledger has one row per applied change (season, team, kind, item, targets, before/after JSON, reveal order, revealed_at); it is the team and player history.
- **`player_abilities` gains `acquired_season` and `source`** (M5 plan §12) for "forgets the oldest" and history.
- **Determinism** (M5 plan §3.2): the offseason is a pure function of (league state, season results, season seed).
- **Lore data stays behind the scenes:** an item's faction (the plan's "Presenter (internal)") and origin are content only. Never in the DB, API, events or the ledger (lore.md §0.3).
- **Roster churn stays low** (M5 plan §1): no item moves players between teams.

**Decision: one package, pure.** The item core lives in `internal/offseason` with E18.3's categories, and follows the same purity rules (no store, clock, global randomness). Code items live in `internal/offseason/items` and register from `init`, like `internal/abilities/code`. Store reads and writes are package-level functions in `internal/store` that take a `*db.Queries`, so E19.6 can do everything in one transaction.

**Decision: targets and apply are separate.** `ChooseTargets` never changes the league, so the Audit (E18.4) can preview Saturday's targets with the same stream the Reveal uses, and `Apply` only does what the targets say.

**Decision: item factions.** Ability factions (`abilities.Factions`, `internal/abilities/def.go:45-49`) don't include the ten minor signatories, and several §8.1 presenters are minor signatories (Safe-T Mutual, Dreamdeck, Glamwave...). Items validate against `offseason.ItemFactions` = `abilities.Factions` plus the ten minor sponsors from M5 plan §4: `Glamwave`, `PingPoint`, `Safe-T Mutual`, `Arcadia`, `Dreamdeck`, `Litigrate`, `Maglev Transit`, `Deepcore`, `Sanitron`, `Petronix` (spelled as E16.1 spells them in `content/names/teams.yaml`).

**Decision: the ledger stores hidden values, the API shows deltas.** `before`/`after` hold the real attribute values (like `games.setup_snapshot`, never selected by a public read). Public responses (E19.6, E23.x) show only per-attribute deltas ("Contact +5", the plan's own UI copy, M5 plan §13) and the visible ratings before and after (README working assumption 2).

**Decision: data items can't use the platoon attributes.** `VsLHP`/`VsRHP` run from -15 to 15 (`internal/domain/attributes.go:74-84`), so "+5" means something else there. Data items are refused if they name them; a code item that needs them says why.

**Decision: where team changes go.** The league's current rosters and lineups live in the roster season that `CreateSeason` copies from (`league.DefaultRosterSeason = "exhibition"`, `internal/league/season.go:31-33`; E16.3 may rename it). `SaveOffseasonLeague` writes lineup changes there, so E16.3's next season copies them. Season N's own `roster_entries`/`lineups` are never touched, so old games stay as they were.

**Decision: E19.1 ships two real items as its worked examples**, Remedial Batting Clinic (data) and Gene Polish (code), both from M5 plan §8.1. E19.2 ships the rest of §8.1 and §8.4.

### How it works today

- **Abilities as the model** (E9.1, E9.2):
  - `internal/abilities/def.go:55-75`: `Def`, the YAML data ability; `normalize` (`:107-151`) fills defaults; `validate` (`:155-226`) collects every problem; `unknownKeys` (`:248-273`) rejects unknown keys with line numbers.
  - `internal/abilities/loader.go:44-104`: `Load(fsys, opts)` reads every `*.yaml`, reports `file:line id: problem` for all of them with `errors.Join`, and rejects duplicate IDs.
  - `internal/abilities/registry.go:34-45`: code abilities' `Meta`; `:61-77`: `Register(id, f, meta)` panics on an invalid Meta or a duplicate (programmer errors); `:191-212`: `Registry`/`NewRegistry` merges data and code and refuses an ID used by both; `:234-246`: `Drawable` filters out `negative` abilities (boons only).
  - `internal/abilities/code/code.go`: one file per code ability, each registering in `init`; `Shipped` lists them and a test checks the registry has exactly those.
  - `Makefile:104-105`: `abilities-check` runs `TestRepoContent`.
- **Players** (`internal/domain/player.go:12-24`): `Player` has `Bats`, `Positions`, `Attrs` (`domain.Attributes`, an array indexed by `AttrID`), `Pitches`, `Abilities []AbilityRef` (`:40-46`). `Clone()` (`:60-72`) deep-copies.
- **Attributes** (`internal/domain/attributes.go`): 28 `AttrID`s in five groups (`:11-47`); most run 1..100 with default 50 (`std`, `:62-72`); `VsLHP`/`VsRHP` run -15..15 (`platoon`, `:74-84`). `AttrByKey` (`:138`), `AttrsInGroup` (`:150`), `Attributes.Set` clamps (`:176`).
- **Teams** (`internal/domain/team.go:20-31`): `Roster` and a fixed `Lineup [9]LineupSlot`; `Pitcher()` (`:35-42`).
- **Tables** (`migrations/00002_reference_data.sql`): `player_attributes` (`:44-51`) is versioned, `(player_id, version)` primary key, the current version is the highest; version 1 is the generated one. `player_pitches` (`:53-63`), `abilities` (`:65-72`), `player_abilities` (`:74-81`, primary key `(player_id, ability_id)`, unique `(player_id, slot)`), `roster_entries` and `lineups` per season (`:94-112`).
- **Saving players** (`internal/store/reference.go:112-191`, `savePlayer`): upserts the player, adds an attributes version only when attrs or visible ratings changed (`:140-160`), replaces pitches and abilities wholesale (`:162-189`). `InsertPlayerAbility` (`queries/reference.sql`) writes `(player_id, ability_id, slot, params)`.
- **Loading players** (`internal/store/reference.go:221-288` `LoadTeam`, `:309-362` `loadPlayer`): always the **current** attributes. Game setups are built from these at game time (`internal/league/setup.go`, `BuilderSetups`), and each game keeps its own `setup_snapshot`, so a new attributes version changes only future games.
- **Visible ratings:** `ratings.Derive(w, p)` (`internal/domain/ratings/derive.go:27`) with weights from `config/ratings.yaml` (`ratings.LoadWeights`, `weights.go:221`). `config/embed.go` embeds the events and season configs but not `ratings.yaml`.
- **Abilities per player today:** the generator gives 20% one and 3% two (`internal/domain/gen/config.go:55`), so nobody starts at the cap of 3.
- **Seeds:** `rng.New(root).Stream(name)`, `rng.Hash64(root, parts...)` (`internal/engine/rng/rng.go:42-60, 82-89`).
- **E18.3** creates `internal/offseason` with `Tags`, `SeasonStats`/`PlayerStats` and the player metric keys (`PlayerMetric`, `PlayerMetricKeys`) this story's "by stats" helpers use. If E18.3 isn't merged yet, create the package skeleton here and leave the categories to it; the shared files are `doc.go`, `tags.go`, `stats.go`, `metrics.go`.
- **E16.3** gives seasons a `number`; this story uses it for `acquired_season`.

## Scope

### 1. Item metadata and the interface (`internal/offseason/item.go`)

```go
// Kinds: what an item does (M5 plan §8.1-§8.7). Public, used for grouping.
type Kind string

const (
	KindUpgrade    Kind = "upgrade"    // §8.1 player upgrades
	KindAbility    Kind = "ability"    // §8.2
	KindRole       Kind = "role"       // §8.3 roles, lineup, pitches
	KindTeam       Kind = "team"       // §8.4 team-wide
	KindCrossTeam  Kind = "cross_team" // §8.5 ⚖
	KindSettlement Kind = "settlement" // §8.6 (E21.2)
	KindGear       Kind = "gear"       // §8.7 (E20.2)
)

// Pools: which draw may offer an item.
const (
	PoolCandidate  = "candidate"  // Saturday's candidates (E18.4); the default
	PoolSettlement = "settlement" // Grievance Settlements (E21.2)
)

// Meta describes an item, data or code.
type Meta struct {
	ID          string   // ^[a-z][a-z0-9_]*$; stored, stable forever
	Name        string   // public
	Description string   // public: one sentence, the effect ("The team's worst batter by OPS: Contact +5, Eye +3.")
	Kind        Kind
	Pool        string   // PoolCandidate (default) or PoolSettlement
	Tags        []string // 1-3 of offseason.Tags (E18.3)
	Faction     string   // internal only: one of ItemFactions
	Origin      string   // internal only: one in-world sentence
	Version     int      // bump on any change to what it does
}

// Item is one offseason item. Implementations must be deterministic and
// keep no state between calls: the Reveal and the Audit's preview call them
// with fresh streams.
type Item interface {
	Meta() Meta
	// Eligible reports whether the item can be offered to team now: it has
	// at least one possible target. No randomness, no changes.
	Eligible(c *Context, team domain.TeamID) bool
	// ChooseTargets picks what the item will change, drawing only from r.
	// It never changes c.League. ErrNoTarget when nothing can be changed.
	ChooseTargets(c *Context, team domain.TeamID, r *rand.Rand) (Targets, error)
	// Apply makes the change through the Context helpers (which enforce the
	// caps and record each change) and returns the changes in order.
	// ErrNoTarget when the targets no longer work (the Reveal falls back).
	Apply(c *Context, team domain.TeamID, t Targets) ([]Change, error)
}

// Targets is what an item chose. Stored as JSON in offseason_candidates
// (E18.4) and offseason_changes.targets.
type Targets struct {
	Players  []domain.PlayerID `json:"players,omitempty"`  // on the receiving team
	Team     domain.TeamID     `json:"team,omitempty"`     // another team (⚖, copies, the defendant)
	Others   []domain.PlayerID `json:"others,omitempty"`   // players on Team
	Attrs    []string          `json:"attrs,omitempty"`    // attribute keys the item picked (Gene Polish)
	Group    string            `json:"group,omitempty"`    // an attribute group the item picked (Patch Notes)
	Ability  string            `json:"ability,omitempty"`  // an ability ID the item picked
	Pitch    string            `json:"pitch,omitempty"`    // a PitchKind the item picked
	Gear     []string          `json:"gear,omitempty"`     // gear serials (E20.2)
	Params   map[string]any    `json:"params,omitempty"`   // anything else: JSON scalars only
}

var (
	ErrNoTarget     = errors.New("offseason: no target")
	ErrAbilityHeld  = errors.New("offseason: the player already has that ability")
	ErrPitchCap     = errors.New("offseason: the repertoire is full")
	ErrNotABoon     = errors.New("offseason: that would lower the receiving team")
)
```

- [x] `ItemFactions` (Decision above), and `Meta.validate()` with every rule from section 6 that applies to code items.

### 2. The league model and the Context (`internal/offseason/league.go`, `context.go`)

```go
// League is the current league, in memory, for one offseason. Items change
// it through the Context helpers, which mark what's dirty.
type League struct {
	Teams   []*Team                       // sorted by ID: iterate this
	Players map[domain.PlayerID]*Player   // lookup only: never iterate
}

type Team struct {
	domain.Team         // the current Roster and Lineup
	FinalRank   int     // in the season just audited: 1 = champion (E18.2); 0 = unknown
	Dirty       bool    // lineup or roster changed
}

type Player struct {
	domain.Player
	TeamID      domain.TeamID
	Generated   domain.Attributes // attributes version 1: the base of the +15 cap
	AbilityMeta []AbilityMeta     // one per Player.Abilities entry, same order
	Dirty       bool
}

type AbilityMeta struct {
	AcquiredSeason int    `json:"acquiredSeason"` // season number whose offseason gave it; 0 = generated
	Source         string `json:"source"`         // "generated" or the item ID
}

func (l *League) Team(id domain.TeamID) *Team
func (l *League) Player(id domain.PlayerID) *Player
func (l *League) Clone() *League       // deep copy (tests, the Audit's dry runs)
func (l *League) Validate() error      // every team valid (domain.Team.Validate), 9 players, caps held

// Caps (M5 plan §11.2).
type Caps struct{ AttrGrowth, Abilities, Pitches int }

var DefaultCaps = Caps{AttrGrowth: 15, Abilities: 3, Pitches: 5}

// Context is everything an item may read, and the only way to change the league.
type Context struct {
	Season       string              // the season just played and audited
	SeasonNumber int                 // its number (E16.3)
	Seed         uint64              // its seed (SeasonConfig.Seed)
	League       *League
	Stats        *SeasonStats        // E18.3, the audited season
	Abilities    *abilities.Registry
	Weights      ratings.Weights
	Caps         Caps
	Defendant    domain.TeamID       // set only while applying a Settlement (E21.2)
}

// Above lists the teams that finished above team, best first (FinalRank).
func (c *Context) Above(team domain.TeamID) []domain.TeamID
```

### 3. Target-selection helpers (`internal/offseason/targets.go`)

Every helper returns players in a **preference order**; items take the first usable ones. Ties are seeded with `rng.Hash64(c.Seed, "offseason.tiebreak", key, string(playerID))` (lower first), where `key` is the stat or attribute key.

```go
type Among string

const (
	AmongAll      Among = "all"      // the nine, in batting order (everyone bats)
	AmongPosition Among = "position" // the eight position players
	AmongPitcher  Among = "pitcher"
	AmongCatcher  Among = "catcher"
)

const (
	OrderHighest = "highest"
	OrderLowest  = "lowest"
)

func (c *Context) Members(team domain.TeamID, among Among) []domain.PlayerID // batting order
func (c *Context) ByStat(team domain.TeamID, among Among, stat, order string) []domain.PlayerID // PlayerMetric(stat) over Stats
func (c *Context) ByAttr(team domain.TeamID, among Among, attr domain.AttrID, order string) []domain.PlayerID
func (c *Context) StatAllZero(ids []domain.PlayerID, stat string) bool
func Shuffled(r *rand.Rand, ids []domain.PlayerID) []domain.PlayerID // copy, then r.Shuffle

// Headroom is how far attr can still rise: min(Generated+Caps.AttrGrowth, max) - current, at least 0.
func (c *Context) Headroom(p domain.PlayerID, attr domain.AttrID) int
// WithHeadroom keeps, in order, the players with headroom in at least one of attrs.
func (c *Context) WithHeadroom(ids []domain.PlayerID, attrs []domain.AttrID) []domain.PlayerID
```

The plan's common phrases map like this: "worst batter by OPS" = `ByStat(team, AmongAll, "ops", OrderLowest)`; "best batter by OPS" = `OrderHighest`; "the fielder with the most errors" = `ByStat(team, AmongPosition, "errors", OrderHighest)`; "the slowest player" = `ByAttr(team, AmongAll, domain.Speed, OrderLowest)`; "a random position player" = `Shuffled(r, Members(team, AmongPosition))`; "the pitcher" = `Members(team, AmongPitcher)`.

### 4. Mutation helpers and caps (`internal/offseason/apply.go`)

Each helper checks its cap, changes the league, marks the player or team `Dirty`, and returns one `Change` with `Before`/`After` filled. The Reveal (E19.6) fills `Source`, `ItemID`, `TeamID` and `Seq`.

```go
type AttrAdd struct {
	Attr   domain.AttrID
	Amount int // > 0
}

// Raise adds each amount, clamped to Headroom. ok is false (and nothing
// changes) when every attribute is already at its cap.
func (c *Context) Raise(p domain.PlayerID, adds []AttrAdd) (Change, bool)

type AttrValue struct {
	Attr  domain.AttrID
	Value int
}

// SetAttrs sets values (copies and swaps, E19.5 and E21.2). capped applies
// the growth cap (the receiver); the other side of a swap is uncapped. A
// receiving-team player whose value would drop returns ErrNotABoon.
func (c *Context) SetAttrs(p domain.PlayerID, vals []AttrValue, capped bool, receiver domain.TeamID) (Change, error)

// GiveAbility adds an ability from c.Abilities (never a negative one). At
// Caps.Abilities it first forgets the oldest: lowest AcquiredSeason, then
// lowest slot. The Change's After lists the abilities; Targets.Params
// carries {"forgot": "<id>"} when one went.
func (c *Context) GiveAbility(p domain.PlayerID, abilityID, source string) (Change, error)

// AddPitch adds a pitch kind the player lacks (ErrPitchCap at Caps.Pitches).
func (c *Context) AddPitch(p domain.PlayerID, pt domain.PitchType) (Change, error)
// SetPitchGrade raises one pitch's grade, clamped to 100 (never lowers it).
func (c *Context) SetPitchGrade(p domain.PlayerID, kind domain.PitchKind, grade int) (Change, error)
// SetBats changes a player's batting hand.
func (c *Context) SetBats(p domain.PlayerID, bats domain.Hand) (Change, error)
// SetPositions replaces a player's position ratings.
func (c *Context) SetPositions(p domain.PlayerID, pos []domain.PositionRating) (Change, error)
// SetLineup replaces a team's batting order (same nine players); the team must stay valid.
func (c *Context) SetLineup(team domain.TeamID, lineup [domain.LineupSize]domain.LineupSlot) (Change, error)
```

- [x] **Attribute growth cap:** `ceiling = min(Generated[a] + Caps.AttrGrowth, AttrDef.Max)`. A player already above the ceiling (a swap brought it in) has headroom 0, never negative. Raising never lowers.
- [x] **Ability cap:** `len(Abilities) <= Caps.Abilities` always holds after `GiveAbility`. A player who already holds the ability gets `ErrAbilityHeld` (the `player_abilities` primary key would refuse it anyway).
- [x] **Pitch cap:** `len(Pitches) <= Caps.Pitches`.
- [x] `Visible` before and after come from `ratings.Derive(c.Weights, player)`.

### 5. Changes (`internal/offseason/change.go`)

```go
type ChangeKind string

const (
	ChangeAttributes ChangeKind = "attributes" // one player's attributes (one or more)
	ChangeAbility    ChangeKind = "ability"    // gained one (and maybe forgot one)
	ChangePitch      ChangeKind = "pitch"      // learned or regraded a pitch
	ChangeBats       ChangeKind = "bats"
	ChangePositions  ChangeKind = "positions"
	ChangeLineup     ChangeKind = "lineup"     // a team's batting order
	ChangeNone       ChangeKind = "none"       // the drawn item couldn't change anything (E19.6)
)
// Later stories add kinds in Go (no DB constraint to migrate): gear moves
// (E20.2), team_ability (E21.3), hopper_out and hopper_in (E22.1).

type Source string

const (
	SourceItem        Source = "item"
	SourceSettlement  Source = "settlement"   // E21.2
	SourceTeamAbility Source = "team_ability" // E21.3
	SourceHopper      Source = "hopper"       // E22.1
)

type Change struct {
	Seq         int             // set by the Reveal: 1.. over the whole Reveal
	RevealOrder int             // set by the Reveal: the team's block
	Source      Source          // set by the Reveal
	ItemID      string          // set by the Reveal
	TeamID      domain.TeamID   // the receiving team (set by the Reveal)
	Kind        ChangeKind
	PlayerID    domain.PlayerID // "" for team-level changes
	OtherTeamID domain.TeamID   // the team taken or copied from
	Targets     Targets
	Before      Snapshot
	After       Snapshot
}

// Snapshot is the part of a player or team a change touched. Hidden values:
// stored in offseason_changes only, never served as they are.
type Snapshot struct {
	Attrs     map[string]int       `json:"attrs,omitempty"`     // attribute key -> value
	Visible   *ratings.Visible     `json:"visible,omitempty"`
	Abilities []string             `json:"abilities,omitempty"`
	Pitches   []domain.PitchType   `json:"pitches,omitempty"`
	Bats      string               `json:"bats,omitempty"`
	Positions []domain.PositionRating `json:"positions,omitempty"`
	Lineup    []domain.LineupSlot  `json:"lineup,omitempty"`
	Extra     map[string]any       `json:"extra,omitempty"`     // later kinds (gear serials, team ability IDs)
}

var ChangeKinds = []ChangeKind{...} // the known kinds; later stories append
func (k ChangeKind) Valid() bool
```

`encoding/json` sorts map keys, so a snapshot always encodes the same bytes.

### 6. Data items: `content/items/*.yaml`

```yaml
- id: remedial_batting_clinic
  name: "Remedial Batting Clinic"
  description: "The team's worst batter by OPS: Contact +5, Eye +3."
  kind: upgrade
  tags: [contact, underdog]
  faction: Order of the Horsehide
  origin: "Free cage time at the old Horsehide parish field, chalk lines redrawn by hand."
  version: 1
  target:
    pick: stat          # random | stat | attr | role | everyone
    among: all          # all | position | pitcher | catcher (default all)
    stat: ops           # pick stat: a PlayerMetricKeys() key (E18.3)
    order: lowest       # pick stat/attr: lowest | highest
    count: 1            # 1-9 (not for everyone)
    fallback: random    # pick stat only, optional: random when every candidate's stat is 0
  effects:
    - { attr: Contact, add: 5 }
    - { attr: Eye, add: 3 }
```

- [x] `pick` meanings, in preference order: `random` = `Shuffled(r, Members(among))`; `stat` = `ByStat`; `attr` (with `attr:` instead of `stat:`) = `ByAttr`; `role` = `Members(pitcher|catcher)`; `everyone` = `Members(all|position)`, every one of them with headroom (no `count`).
- [x] A data item's `Eligible` is "at least one candidate has headroom in at least one effect attribute"; `ChooseTargets` takes the first `count` candidates with headroom (`WithHeadroom`); `Apply` calls `Raise` on each target and returns one `ChangeAttributes` per player that moved.
- [x] **Validation** (`LoadItems(fsys fs.FS) (*ItemCatalog, error)`, every problem as `file:line id: message`; one table-driven test case per rule):
  - unknown keys (top level, `target`, effects);
  - `id` regex; unique across files (and across data and code in `NewRegistry`);
  - `name`, `description`, `origin` non-empty; `faction` in `ItemFactions`; `version >= 1`;
  - `kind` is `upgrade` or `team` (anything else needs code); `pool` is `candidate` (default) or `settlement`;
  - `tags`: 1-3 of `offseason.Tags`, no repeats;
  - `target.pick` valid; `among` valid for the pick (`role` takes `pitcher|catcher`, `everyone` takes `all|position`, the others any); `stat` in `PlayerMetricKeys()` for `pick: stat`; `attr` a known attribute key for `pick: attr`; `order` set for `stat`/`attr`; `count` 1-9 and absent for `everyone`; `fallback` only `random` and only with `pick: stat`;
  - `effects`: 1-4, each a known attribute key, not `VsLHP`/`VsRHP`, `add` 1-10 (boons only), no attribute twice.

### 7. Code items: `internal/offseason/items`

```go
// registry.go (internal/offseason)
// Register adds a code item. Call it from an init in internal/offseason/items.
// An invalid Meta or a duplicate ID panics (programmer errors).
func Register(it Item)
func CodeItemIDs() []string // sorted

// Registry is every item, data and code, under one set of IDs.
type Registry struct{ /* ... */ }

func NewRegistry(data *ItemCatalog) (*Registry, error) // an ID used by both is an error
func (r *Registry) Get(id string) (Item, bool)
func (r *Registry) IDs() []string                       // sorted
func (r *Registry) Pool(pool string) []string           // sorted IDs in that pool
func (r *Registry) WithAnyTag(pool string, tags []string) []string // sorted; an item matches if it has any of tags
func (r *Registry) Version() string                     // hex SHA-256 over (id, impl, version) in ID order
```

- [x] `internal/offseason/items/items.go`: package doc ("one file per code item, each registering from init; commands that run the offseason import it for that side effect") and `var Shipped = []string{"gene_polish"}`; a test checks `CodeItemIDs()` equals `Shipped` (as `internal/abilities/code`).
- [x] `internal/offseason/base.go`: `type Base struct{ M Meta }` with `func (b Base) Meta() Meta`, so code items embed it.

### 8. Storage (one new goose migration, `make migrate-new name=offseason_items`)

```sql
-- +goose Up
-- The item registry and the offseason ledger (E19.1). Item factions and
-- origins are content only: never stored.

-- How and when each ability was gained: "forgets the oldest" and history.
ALTER TABLE player_abilities ADD COLUMN acquired_season INTEGER NOT NULL DEFAULT 0 CHECK (acquired_season >= 0);
ALTER TABLE player_abilities ADD COLUMN source TEXT NOT NULL DEFAULT 'generated';

-- Every item, data and code, upserted from the registry before each Audit
-- and Reveal (like abilities), so old ledger rows keep a name.
CREATE TABLE offseason_items (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL,
    kind        TEXT NOT NULL,
    impl        TEXT NOT NULL CHECK (impl IN ('data', 'code')),
    version     INTEGER NOT NULL CHECK (version >= 1)
) STRICT;

-- The ledger: one row per applied change, in Reveal order. before/after
-- hold hidden attribute values: never SELECT * from a public read.
-- source and kind are checked in Go (offseason.ChangeKinds), so later
-- stories add kinds without rebuilding the table.
CREATE TABLE offseason_changes (
    season_id     TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE, -- the season whose offseason it is
    seq           INTEGER NOT NULL CHECK (seq >= 1),
    reveal_order  INTEGER NOT NULL CHECK (reveal_order >= 1),
    team_id       TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    source        TEXT NOT NULL,
    item_id       TEXT,                   -- an item or team-ability ID; NULL for the Hopper
    kind          TEXT NOT NULL,
    player_id     TEXT REFERENCES players (id) ON DELETE RESTRICT,
    other_team_id TEXT REFERENCES teams (id) ON DELETE RESTRICT,
    targets       TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(targets)),
    before        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(before)),
    after         TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(after)),
    revealed_at   TEXT NOT NULL,          -- RFC3339 UTC
    PRIMARY KEY (season_id, seq)
) STRICT;

CREATE INDEX offseason_changes_team ON offseason_changes (team_id, season_id);
CREATE INDEX offseason_changes_player ON offseason_changes (player_id) WHERE player_id IS NOT NULL;

-- +goose Down
DROP INDEX offseason_changes_player;
DROP INDEX offseason_changes_team;
DROP TABLE offseason_changes;
DROP TABLE offseason_items;
ALTER TABLE player_abilities DROP COLUMN source;
ALTER TABLE player_abilities DROP COLUMN acquired_season;
```

- [x] `queries/reference.sql`: `InsertPlayerAbility` takes `acquired_season` and `source`; `ListPlayerAbilities` returns them (ordered by slot); new `GetGeneratedAttributes` (`ORDER BY version LIMIT 1`). `savePlayer` (seeding) writes `0, 'generated'`.
- [x] `queries/offseason.sql`: `UpsertOffseasonItem`, `InsertOffseasonChange`, `ListOffseasonChangesBySeason` (explicit columns), `ListOffseasonChangesByPlayer`, `ListOffseasonChangesByTeam`.
- [x] `internal/store/offseason.go`, package-level functions so E19.6 can run them in one `WriteTx`:

```go
// LoadOffseasonLeague reads every team's current roster and lineup (from
// rosterSeason), and each player with current and generated attributes,
// pitches and abilities with their AbilityMeta. Teams sorted by ID.
func LoadOffseasonLeague(ctx context.Context, q *db.Queries, rosterSeason string) (*offseason.League, error)

// SaveOffseasonLeague writes what's Dirty: for each dirty player the player
// row (bats, positions), one new attributes version (with visible ratings
// from w) if attrs changed, pitches, and abilities with their meta; for each
// dirty team its lineup in rosterSeason. One attributes version per player
// per call, however many changes they had.
func SaveOffseasonLeague(ctx context.Context, q *db.Queries, l *offseason.League, rosterSeason string, w ratings.Weights) (SaveOffseasonResult, error)

type SaveOffseasonResult struct{ Players, AttributeVersions, Teams int }

// InsertOffseasonChanges writes the ledger rows; kinds and sources must be valid.
func InsertOffseasonChanges(ctx context.Context, q *db.Queries, season string, changes []offseason.Change, revealedAt time.Time) error

// UpsertOffseasonItems writes the registry's items (name, description, kind, impl, version).
func UpsertOffseasonItems(ctx context.Context, q *db.Queries, r *offseason.Registry) error
```

### 9. The two worked-example items

- [x] `content/items/upgrades.yaml` starts with **Remedial Batting Clinic** (YAML in section 6; E19.2 adds the rest of §8.1 to this file and §8.4 to `team.yaml`).
- [x] `internal/offseason/items/gene_polish.go`, **Gene Polish** (M5 plan §8.1: "A random player: +3 to their three lowest attributes", tags `underdog, oddity`, presenter Synthexa):

```go
package items

func init() { offseason.Register(genePolish{offseason.Base{M: offseason.Meta{
	ID: "gene_polish", Name: "Gene Polish",
	Description: "A random player: +3 to their three lowest attributes.",
	Kind: offseason.KindUpgrade, Tags: []string{"underdog", "oddity"},
	Faction: "Synthexa", Origin: "A complimentary wellness voucher. Side effects pending review.",
	Version: 1,
}}}) }

// Gene Polish is code because it picks attributes per player.
type genePolish struct{ offseason.Base }

func (genePolish) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return slices.ContainsFunc(c.Members(team, offseason.AmongAll), func(p domain.PlayerID) bool {
		return len(lowestThree(c, p)) > 0
	})
}

func (genePolish) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	for _, p := range offseason.Shuffled(r, c.Members(team, offseason.AmongAll)) {
		if attrs := lowestThree(c, p); len(attrs) > 0 {
			return offseason.Targets{Players: []domain.PlayerID{p}, Attrs: attrs}, nil
		}
	}
	return offseason.Targets{}, offseason.ErrNoTarget
}

func (genePolish) Apply(c *offseason.Context, _ domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	var adds []offseason.AttrAdd
	for _, key := range t.Attrs {
		d, _ := domain.AttrByKey(key)
		adds = append(adds, offseason.AttrAdd{Attr: d.ID, Amount: 3})
	}
	ch, ok := c.Raise(t.Players[0], adds)
	if !ok {
		return nil, offseason.ErrNoTarget
	}
	return []offseason.Change{ch}, nil
}

// lowestThree: the player's three lowest attributes that still have
// headroom, skipping VsLHP/VsRHP; ties by AttrID order.
func lowestThree(c *offseason.Context, p domain.PlayerID) []string
```

### 10. Worked example, end to end

Sanitron Scrubbers, season 3 (`SeasonNumber` 3), season seed `S`.

**Data item: Remedial Batting Clinic.**

1. `ChooseTargets`: `pick: stat, stat: ops, order: lowest, among: all`. `ByStat` over the nine, from `Stats.Player(id).OPS()`: Plunk (C) .455, Dot (P) .498, Vex (2B) .561, ... So the order starts Plunk, Dot, Vex. No tie, so no hash is needed. `StatAllZero` is false, so no fallback.
2. `WithHeadroom([Plunk, Dot, ...], [Contact, Eye])`: Plunk was generated with Contact 38 and Eye 41 and now has Contact 50 (an earlier item gave +12), Eye 41. Contact headroom = min(38+15, 100) - 50 = 3; Eye headroom = 56 - 41 = 15. Plunk has headroom, so `Targets{Players: [Plunk]}`.
3. `Apply` → `Raise(Plunk, [{Contact, 5}, {Eye, 3}])`: Contact +3 (clamped to the cap), Eye +3. Plunk's `Dirty` is set. One change:

```json
{"kind": "attributes", "playerId": "p_0412", "targets": {"players": ["p_0412"]},
 "before": {"attrs": {"Contact": 50, "Eye": 41}, "visible": {"batting": 44, "power": 39, "...": 0}},
 "after":  {"attrs": {"Contact": 53, "Eye": 44}, "visible": {"batting": 47, "power": 39, "...": 0}}}
```

4. E19.6 sets `seq`, `reveal_order` (say 3: the Scrubbers finished 18th of 20), `source = item`, `item_id = remedial_batting_clinic`, `team_id = sanitron-scrubbers`, and `InsertOffseasonChanges` writes the row. `SaveOffseasonLeague` writes player_attributes version 3 for Plunk (version 2 was the earlier item) with the new visible ratings.
5. Public view (E19.6/E23.3): "Remedial Batting Clinic: Plunk, Contact +3, Eye +3 (Batting 44 → 47)". The raw 50 → 53 never leaves the DB.

**Code item: Gene Polish.**

1. `r = rng.New(S).Stream("offseason.item:sanitron-scrubbers:gene_polish")` (the stream name is E19.6's; the Audit's preview uses the same one).
2. `ChooseTargets`: `Shuffled(r, nine)` gives Dot (P) first. `lowestThree(Dot)`: Speed 12, Stealing 14, Bunting 19 (the platoon attributes are skipped). All have headroom, so `Targets{Players: [Dot], Attrs: ["Speed", "Stealing", "Bunting"]}`.
3. `Apply` → `Raise(Dot, +3 each)` → one `ChangeAttributes` row with before `{Speed: 12, Stealing: 14, Bunting: 19}` and after `{15, 17, 22}`. If Dot's Speed had been capped, `lowestThree` would have picked the next-lowest attribute instead ("picks another attribute", M5 plan §11.2).

### 11. The test harness and a CLI

- [x] `config/embed.go`: embed `ratings.yaml` as `configfiles.RatingsYAML`, so tests and the harness build weights with `ratings.ParseWeights` without reading disk.
- [x] `internal/offseason/offseasontest` (pure, no `content/`, like `enginetest`):

```go
// League builds an n-team league from enginetest.Team with attributes drawn
// from a seeded stream (20-80), Generated = Attrs, FinalRank 1..n by team order.
func League(seed uint64, n int) *offseason.League
// Stats builds plausible SeasonStats for l (seeded): lines, games, standings
// matching FinalRank, the E18.1 counters.
func Stats(l *offseason.League, seed uint64) *offseason.SeasonStats
// Context is a Context over League and Stats with DefaultCaps, the embedded
// weights and an abilities registry built from the code abilities only.
func Context(t testing.TB, seed uint64, n int) *offseason.Context
// Apply runs one item on team as the Reveal will (ChooseTargets with the
// item's stream, then Apply) and checks the invariants below.
func Apply(t testing.TB, c *offseason.Context, it offseason.Item, team domain.TeamID) []offseason.Change
```

  `Apply`'s invariants, checked on every call: nothing on the receiving team went down (boons only); every attribute within `min(Generated+15, max)` unless it was already above before; at most 3 abilities and 5 pitches each; `League.Validate()` passes; every Change has a valid kind and a `Before` different from its `After`; `ChooseTargets` left the league byte-for-byte unchanged (compare JSON before and after).
- [x] A property test runs **every registered item** (data and code) on every team of a 6-team fixture league over 50 seeds through `offseasontest.Apply`. Item stories (E19.2–E19.5, E20.2, E21.2) get this coverage for free.
- [x] `go run ./cmd/simcli items [--item ID] [--seed 7] [--teams 6]`: builds the fixture league, applies each item (or one) to the last-place team and prints the targets and the deltas. Document it in `cmd/simcli/README.md`.
- [x] `Makefile`: `items-check: go test ./internal/offseason/... -run 'TestRepoItems|TestEveryItem' -count=1` (content plus the property test), in `.PHONY`.
- [x] `docs/offseason.md`: the item format, the interface, the helpers, the caps, the ledger and its kinds.

## Out of scope

- The other items: §8.1 and §8.4 (E19.2), §8.2 (E19.3), §8.3 (E19.4), §8.5 (E19.5), gear items (E20.2), Settlements (E21.2).
- Drawing and applying items for real, reveal order and ledger sequencing: E19.6. Candidates: E18.4.
- Ability tags or owner rules for ability items: E19.3.
- Showing the ledger: E19.6 (API), E23.3 (pages).
- Gear state in the League model: E20.1/E20.2 add a field to `League` and its load and save.

## Technical notes

- **Packages / files:** `internal/offseason/{item,base,league,context,targets,apply,change,itemdef,itemloader,registry}.go`, `internal/offseason/items/`, `internal/offseason/offseasontest/`, `content/items/upgrades.yaml`, a new migration, `queries/reference.sql`, `queries/offseason.sql`, `internal/store/{reference,offseason}.go`, `config/embed.go`, `cmd/simcli/items.go`, `Makefile`, `docs/offseason.md`.
- **Purity:** `internal/offseason` and `internal/offseason/items` follow E18.3's `offseason-purity` rule; `math/rand/v2` is allowed only as `*rand.Rand` values handed in. `offseasontest` may import `testing`.
- **Determinism:** never iterate `League.Players`; iterate `League.Teams` and each team's lineup. Every random draw comes from the `*rand.Rand` the caller passes. Ties use `rng.Hash64(c.Seed, "offseason.tiebreak", key, id)`.
- **Old games:** a new attributes version only affects games set up after it; replays read their `setup_snapshot`. Season N's `roster_entries`/`lineups` are never written.
- **Seeding:** `SaveLeague` still replaces abilities wholesale, now with `0, 'generated'`. It must not be run on a league that has had a Reveal (E16.2's boot check refuses structural reseeds; say so in `SaveLeague`'s doc comment).
- **Faction and origin** are in `Meta` and YAML only. `UpsertOffseasonItems` and every DTO leave them out; a test checks the `offseason_items` columns.

## Acceptance criteria

- [x] `LoadItems` rejects each invalid case in the validation table with a message naming file, line and id; `make items-check` passes on the repo content.
- [x] `NewRegistry` refuses an ID used by a data and a code item; `Register` panics on a duplicate or an invalid Meta; `CodeItemIDs()` equals `items.Shipped`.
- [x] `Raise` never exceeds `min(Generated+15, max)`, never lowers, returns `ok=false` with no change when fully capped; `GiveAbility` forgets the oldest at 3 (lowest `AcquiredSeason`, then slot) and refuses a held or negative ability; `AddPitch` refuses a 6th pitch; each has table-driven tests.
- [x] The Remedial Batting Clinic and Gene Polish worked examples are tests with the numbers above (a hand-built fixture), including the clamped Contact +3.
- [x] `ChooseTargets` never changes the league (checked by the harness for every item).
- [x] The every-item property test passes over 50 seeds × 6 teams.
- [x] Migration up and down work on a database with existing `player_abilities` rows (they get `0, 'generated'`).
- [x] `LoadOffseasonLeague` then `SaveOffseasonLeague` with nothing dirty writes nothing; with one raised player writes exactly one new `player_attributes` version with recomputed visible ratings, keeps ability meta, and leaves season N's rosters and lineups untouched.
- [x] `InsertOffseasonChanges` rejects an unknown kind or source; rows round-trip with identical JSON.
- [x] No faction or origin appears in any table (a test greps the schema and an upserted `offseason_items` row).

## Test plan

- `go test ./internal/offseason/... -count=1`, `go test ./internal/store -run 'Offseason|SaveLeague|LoadTeam' -count=1`.
- `make items-check`; `go run ./cmd/simcli items --seed 7`.
- `make sqlc` then `make sqlc-check` (migration and queries).
- `go test ./internal/domain/gen -count=1` and `go run ./cmd/seed --dry-run --teams 20 --leagues 2 --divisions 2` (seeding still writes abilities).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint` (stops early on the pre-existing SA4000 in `internal/engine/override_test.go:644`; report it).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
