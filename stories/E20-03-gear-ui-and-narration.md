# E20.3 — Gear in the UI and narration

| Field | Value |
|---|---|
| **Epic** | E20 — Gear |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E20.1 |
| **Blocks** | E23.1 |
| **Plan refs** | M5 plan §8.7 (Making Custom and Prototype pieces feel special; In the game), §13 (Player page, Gear page), §14 (Narration) |
| **Area** | backend / frontend / content |
| **Status** | Done |

> **Revised 2026-12-04 (planned):** From E20.1 (implemented): a piece's history is `store.GearEvents(ctx, serial)` (`[]gear.Event`, oldest first); `setup_snapshot.gear` is left out when nobody carries gear, and each `gear.InPlay` has `ability` (attached, plans `ability:<id>:<player>`) or `dormantAbility`. `gear_types.definition` is the canonical JSON without faction or origin; the catalog's public text is `name`, `noun` and `description`. Starting pieces have `source = 'starting'` and an `issued` event with `to_team_id`.

> **Revised 2026-12-04 (planned):** From E20.2 (implemented): the gear events E20.2 writes are `made` (Equipment Grant, Sponsor Prototype: `source` says which), `crafted` and `melted` (the Workshop; the melted piece's `retired_into` is the kept serial), `upgraded`, `claimed`, `stolen`, `repossessed`, `handed_down` and `lost` (pushed out by a stronger piece). Each event's `change_id` is its `offseason_changes.seq` in that season (`season_number` gives the season).

## User story

As a fan, I want to see each player's gear on their page, follow a piece's history on its own page, browse the Lost & Found, and hear the broadcast notice when a special piece makes a difference, so that gear feels like real, traceable treasure.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **API:** a separate `api.GearReader` on `api.Deps` (`Gear`, set to the store in `cmd/server`), backed by new store views (`store.PlayerGearViews`, `GearView`, `LostAndFoundViews`, in `internal/store/gear_public.go`) that resolve the type's text, the ability's catalog entry, player names and team refs in a few queries. Provenance and history wording live in `dto.Provenance` and `dto.EventText`. `PlayerDetail.gear` is always present (`[]` without a gear reader). The holder's team is the team of the last event that brought the piece to them (players never change teams).
- **Wording:** an issued piece says "Issued before Season 1" (season 0 reads "before Season 1"). History entries add "Sent to the Lost & Found, Season N" and "Melted into <name>, Season N". `GET /gear/lost-and-found` clamps a `limit` over 200 to 200 (the shared `ParseLimitOffset`), rather than rejecting it.
- **No privacy reflection test** on `GearDTO`: it has no attribute field at all; `TestGearHidesDesignData` greps every gear response for faction, origin, the test's secret origin text and `attrs`.
- **The moment hook** (`internal/gear/moments.go`) has a `side` param per piece (`away`/`home`, needed for the payload and the catching moment) beyond the listed ones. **Clutch and Consistency** primaries count as the batting moment (the story's table didn't map them; the Rally Cap's primary is Clutch). **Framing/Blocking** on a non-catcher count as fielding. The catching moment is a strikeout while the holder's team is in the field (lineups are fixed, so the catcher is the lineup's C).
- **`ref`** puts "the" before a Prototype's (or Standard's) name and leaves a Custom's possessive name alone (`gear.Ref`).
- **No warn rule change:** `gear.<slot>[.stolen]` keys are validated by shape (`validKeyShape`, `narration.GearSlots`) and never warn, since the hook always names them.
- **The unknown-serial page** uses the themed `EmptyState` ("No such piece of gear", a Lost & Found button) like the player page, not `NotFoundView`, whose unthemed grey text was barely readable on the themed background (seen in the 1280 px screenshot).
- **Lost & Found pages** with `?page=` (50 a page). The "since" column is the provenance without its prefix.
- **E20.1's `TestGameWithGear`** now plans `GearMoments` too, so a crashed and recovered game with the gear hook replays to the same log.
- **Measured** (200 games, `TestGearMomentsInGames`): every moment kind fires (bat_hit 179, eye 179, fielding 199, pitching 115, running 108, catching 70), none from a fallback or a reused line. Narration golden, engine goldens and `web/src/test/fixtures/game.ndjson` are unchanged.

E20.1 made gear real in the data and in games; nothing shows it yet. This story adds the read API, three page pieces and one narration moment. It works with starting gear alone (E20.1); once E20.2 lands, histories fill up with grants, crafts and thefts.

### Product decisions (already made)

- **Player page:** gear in three slots, each piece's name, rarity, effect and where it came from (*"stolen from the Helios Blackout, Season 4"*) (M5 plan §13).
- **Gear page** (`/gear/{serial}`): a piece's history, and the Lost & Found list.
- **Custom and Prototype pieces feel special:** a rarity badge, and **the first time they matter in a game, narration mentions them** (§8.7). Lines like *"…swinging the Piston Bat"*, *"the stolen Hover-Cleats are paying off"*, and the Article VI joke *"Bats are not weapons. Even this one."* (§8.7, §14).
- A simple, static UI: text and images, no animations or transitions, a pointer cursor on every clickable element, side panels never stretch to long lists. Neutral voice, they/them pronouns. Factions and origins never reach the API.
- Bonuses name hidden attribute keys with their amounts ("Power +4"), as ability descriptions and `ability_triggered` effects already do publicly. Base attribute values stay hidden.

### How it works today

- **Data (E20.1):** tables `gear_types`, `gear` (`serial`, `name`, `type_id`, `slot`, `rarity`, `bonuses`, `ability_id`, `holder_player_id`, `made_for_player_id`, `acquired_season`, `source`, `retired_into`) and `gear_events` (`kind`, from/to player and team, `season_number`, `source`); store `PlayerGear`, `GearBySerial`, `LostAndFound`. In games, `games.Snapshot.Gear map[PlayerID][]gear.InPlay` lists each piece in play with its `source` (how the holder got it).
- **Player API:** `GET /api/v1/players/{id}` (`internal/api/league.go:217-270`) builds `dto.PlayerDetail` (`internal/api/dto/league.go:239-245`: `PlayerSummary`, `pitches`, `abilities`, `season`, `gameLog`). `dto.AbilityDTO` (`:112-118`) is the pattern for a public item (no faction or origin). Responses are tested key by key in `internal/api` (e.g. `TestLeagueResponseKeys`).
- **Player page:** `web/src/views/PlayerView.vue`: hero, ratings (`:165`), repertoire (`:190`), abilities beside the ratings (`:222-248`, `AbilityItem` from `web/src/components/ds/AbilityItem.vue`) with a wide-screen row variant (`:251-270`), season lines (`:272`), game log (`:314`). Types in `web/src/types/api.ts`; fetch functions and `STALE` in `web/src/api/league.ts`, query keys in `qk` (`web/src/api/queryClient.ts`).
- **Routes:** `web/src/router/index.ts:18-90`, every view lazy-loaded with `meta.title` and `redesigned: true` for the themed pages. `web/e2e/smoke.spec.ts` checks every route's h1.
- **Narration:** custom events are narrated by their `narrationKey`, then `custom.<subtype>` (`internal/narration/keys.go:47`). Key namespaces are fixed in `keyType` (`internal/narration/data.go:439-460`) and `validKeyShape` (`internal/narration/library.go:271-285`); the loader warns for keys no subtype uses (`library.go:208-210`). `TemplateData.Player` is set from a custom payload's `playerId` (`data.go:191-194`). `TestCustomKeysResolve` checks every reserved subtype has lines.
- **Custom subtypes:** `events.CustomSubtypes` (`internal/engine/events/custom.go:18-23`) and `events.SubtypePayloads` (`:265-276`) feed `docs/events.md` and `web/src/types/events*.ts` through `make generate`.
- **Hook kinds:** `hooks.KindGlobal`, `KindAbility`, `KindDebug` (`internal/hooks/spec.go:16-20`); `NewManifest` rejects any other (`:64-66`). Planners: `games.Planners` (`internal/games/abilities.go:25-44`), wired at `cmd/server/main.go:92`.

### Decisions

- **Decision: the "matters" moment is a hook.** Narration only sees events, so a game-scoped hook (factory `gear.moments`, a new hook kind `gear`) watches for each Custom or Prototype piece's first useful moment and emits a `gear_moment` custom event once per piece per game. It draws no randomness. Games with no Custom or Prototype gear don't get the hook, so they're unchanged. Games that do get one extra custom event per piece at most; `NEvents` modifiers count custom events, so in those games a flavor event's `NEvents` duration can end one event earlier. That's accepted.
- **Decision: which moment counts**, by the piece's primary bonus (its largest; ties by key) — the attribute it actually helps with:
  - Contact, Power, Gap, Bunting → the holder's first `hit` or `home_run` as batter.
  - Eye, AvoidK → the holder's first `walk`, `hit` or `home_run` as batter.
  - Speed, BaseRunning, Stealing → the holder's first `stolen_base`, or the first `run_scored` with the holder as runner.
  - Hands, Range, Reaction, ArmStrength, ArmAccuracy → the first `out` whose fielders include the holder.
  - Framing, Blocking → the first `strikeout` thrown by the holder's team's pitcher while the holder is the catcher.
  - Velocity, Movement, Control, Composure, Holding → the holder's first `strikeout` as pitcher.
- **Decision: "stolen".** A piece reads as stolen when the holder got it by `the_heist`, `repossession` or `seized_property` (its `source`, E20.2 and E21.2).
- **Decision: the Lost & Found list** lives on its own page at `/gear` (title "Lost & Found"), and `/gear/:serial` is the piece page. Both are public.

## Scope

### 1. API

- [x] `dto.GearDTO` (public; never faction, origin or base attributes):

```go
type GearDTO struct {
    Serial      string       `json:"serial"`      // "piston-bat-0042"
    Name        string       `json:"name"`        // display name
    SerialName  string       `json:"serialName"`  // "Piston Bat #0042"
    TypeName    string       `json:"typeName"`    // "Piston Bat"
    Description string       `json:"description"`
    Slot        string       `json:"slot"`        // bat, glove, kit
    Rarity      string       `json:"rarity"`      // standard, custom, prototype
    Bonuses     []GearBonus  `json:"bonuses"`     // [{attr: "Power", amount: 4}], largest first
    Ability     *AbilityDTO  `json:"ability,omitempty"`
    MadeFor     *PlayerRef   `json:"madeFor,omitempty"`
    Holder      *PlayerRef   `json:"holder,omitempty"` // nil: the Lost & Found
    HolderTeam  *TeamRef     `json:"holderTeam,omitempty"`
    Provenance  string       `json:"provenance"` // "Issued before Season 1", "Stolen from the Helios Blackout, Season 4"
}
```

- [x] `provenance` comes from the piece's last `gear_events` row into its current holder: `issued` → "Issued before Season 1"; `made` → "Made in Season N" (or "A Sponsor Prototype, Season N" when `source = sponsor_prototype`); `claimed` → "Claimed from the Lost & Found, Season N"; `stolen` → "Stolen from the <team>, Season N"; `seized` → "Seized from the <team>, Season N"; `repossessed` → "Repossessed from the <team>, Season N"; `handed_down` → "Handed down by <player>, Season N"; `crafted` → "Crafted in Season N"; `upgraded` → "Refitted in Season N". In the Lost & Found: "In the Lost & Found since Season N".
- [x] `GET /api/v1/players/{id}`: `PlayerDetail.gear` (always an array, slot order bat, glove, kit; empty slots absent).
- [x] `GET /api/v1/gear/{serial}`: `{piece: GearDTO, history: [{seq, season, kind, text, fromPlayer?, toPlayer?, fromTeam?, toTeam?}]}`, oldest first; `text` is the same wording as `provenance`. A melted piece shows its last state and "Melted into <name>" with the kept serial. Unknown serial: 404 `not_found`.
- [x] `GET /api/v1/gear/lost-and-found?limit=&offset=`: `Page[GearDTO]` ordered by serial (`httpx.ParseLimitOffset`, default 50, max 200).
- [x] Cache headers like the league reads (`cached(w, 60)`: gear only changes during the Reveal). `docs/api.md`, the exact-key tests, and `web/src/types/api.ts` updated.

### 2. Pages (`web/`)

- [x] `web/src/components/gear/GearRarityBadge.vue`: a static text badge, "Standard" (plain `Tag`), "Custom" (accent) or "Prototype" (accent-2), from the design system's `Tag`/`Pill`. No glow, no animation.
- [x] `web/src/components/gear/GearItem.vue`: one piece in a slot: name (a `RouterLink` to `/gear/:serial`, pointer cursor), the rarity badge, the serial name under a Custom or Prototype name, the effect ("Power +4 · Gap +2", plus the ability name for a Prototype), the provenance line. Pure formatting (effect text, provenance) in `gearFormat.ts` with unit tests.
- [x] **Player page:** a "Gear" section after Abilities in `PlayerView.vue`: three rows, Bat, Glove, Kit, each a `GearItem` or "Empty". It sits in the same column as Abilities (three rows can't grow, so the side-panel rule holds).
- [x] **Gear page** `/gear/:serial` (`web/src/views/GearView.vue`, `meta.title: 'Gear'`, `redesigned: true`): h1 is the piece's name; the badge, serial name, type name, description, effect, holder (player and team links) or "In the Lost & Found", then the history as a plain ordered list. 404 → `NotFoundView` with "No such piece of gear".
- [x] **Lost & Found page** `/gear` (`web/src/views/LostAndFoundView.vue`, `meta.title: 'Lost & Found'`): h1 "Lost & Found", a table (slot, name with badge, effect, since) inside `overflow-x-auto`, paginated with Previous/Next buttons; an empty state "Nothing here. Everything has been claimed."
- [x] A link to the Lost & Found from the gear page and from each player page's Gear section.
- [x] Vitest specs for the three views and the formatters (exact request URLs, none with `/admin/`), Playwright `smoke.spec.ts` entries for both routes, screenshots at 375 and 1280 px with no horizontal scroll.

### 3. The gear moment (hook, event, narration)

- [x] `hooks.KindGear = "gear"`; `NewManifest` accepts it; `docs/hooks.md` lists it.
- [x] A planner `games.GearMoments{}` (added to `games.Planners` in `cmd/server/main.go:92`) plans one spec when `snap.Gear` has any Custom or Prototype piece: ID `gear`, kind `gear`, factory `gear.moments` version `1`, priority 200, params `{"pieces": [{"playerId", "serial", "name", "ref", "rarity", "slot", "moment", "stolen"}]}` in player-ID then slot order. `moment` is one of `bat_hit`, `eye`, `running`, `fielding`, `catching`, `pitching` (the rules in the Decisions), `ref` is the name with an article when it needs one ("the Hover-Cleats MK-II"; a Custom name, being possessive, has none: "Hot Sauce's Thunderclap Bat").
- [x] The hook (`internal/gear/moments.go`, registered with `hooks.Register("gear.moments", "1", ...)`): `PhaseOnEvent` for `hit`, `home_run`, `walk`, `stolen_base`, `run_scored`, `out`, `strikeout`; for each piece not yet announced this game whose moment matches the event, emit one custom event and mark it announced. At most one emit per piece per game; no randomness.
- [x] Subtype `gear_moment` added to `events.CustomSubtypes`, with payload `events.GearMoment{Serial, Name, Ref, Rarity, Slot, PlayerID, Side, Stolen}` in `SubtypePayloads` (story E20.3), then `make generate`. `narrationKey` is `gear.<slot>` or `gear.<slot>.stolen`; importance 1 (2 for a Prototype, so it reaches the Live Board ticker); tags `gear` and `gear:<rarity>`.
- [x] Narration namespace `gear.<slot>[.stolen]` (`bat`, `glove`, `kit`) in `keyType` and `validKeyShape`, the warn rule and `TestCustomKeysResolve`. New file `content/narration/gear.yaml` (at least 5 lines per slot key, 3 per `.stolen` key, 3 for `custom.gear_moment`):

```yaml
- key: gear.bat
  text:
    - "That's {{.Payload.ref}} doing the talking."
    - "{{.Player.Last}} has been waiting all day to show off {{.Payload.ref}}."
    - "Swinging {{.Payload.ref}}, {{.Player.Last}} makes it look easy."
    - "Bats are not weapons. Even {{.Payload.ref}}."
    - "First swing that counts today for {{.Payload.ref}}."
- key: gear.glove
  text:
    - "{{.Player.Last}} makes that look routine with {{.Payload.ref}}."
    - "Nothing gets out of {{.Payload.ref}} once it's in there."
    - "That's why {{.Player.Last}} never leaves the clubhouse without {{.Payload.ref}}."
    - "Snagged, and {{.Payload.ref}} holds on tight."
    - "{{.Player.Last}} and {{.Payload.ref}}: a partnership that works."
- key: gear.kit
  text:
    - "{{.Player.Last}} is getting full value out of {{.Payload.ref}} today."
    - "Credit {{.Payload.ref}} with an assist on that one."
    - "There's {{.Payload.ref}}, doing exactly what it says on the box."
    - "{{.Player.Last}} came dressed for this, {{.Payload.ref}} and all."
    - "All that gear, and {{.Player.Last}} knows how to use it."
- key: gear.bat.stolen
  text:
    - "The stolen {{.Payload.name}} is paying off for {{.Player.Last}}."
    - "{{.Player.Last}} swings {{.Payload.ref}} like it was always theirs."
    - "Finders, keepers: the stolen {{.Payload.name}} comes through."
- key: gear.glove.stolen
  text:
    - "The stolen {{.Payload.name}} makes the play."
    - "{{.Player.Last}} turns that one with {{.Payload.ref}}, recently acquired."
    - "The stolen {{.Payload.name}} fits {{.Player.Last}} just fine."
- key: gear.kit.stolen
  text:
    - "Taken from somebody else, and paying off now: {{.Payload.ref}}."
    - "{{.Player.Last}} looks very comfortable in {{.Payload.ref}}, for something taken."
    - "Finders, keepers. {{.Player.Last}} is getting good use out of {{.Payload.ref}}."
- key: custom.gear_moment
  text:
    - "{{.Player.Last}} gets some help from {{.Payload.ref}}."
    - "Chalk one up for {{.Payload.ref}}."
    - "Good gear, used well: {{.Payload.ref}}."
```

  No line puts a verb right after a piece's name, so singular and plural names (*Glow-Cleats*, *Eternal Rosin Bag*) both read correctly; the bat and glove nouns in the catalog are all singular.
- [x] Narration golden (`go test ./internal/narration -run Golden`), engine goldens and `web/src/test/fixtures/game.ndjson` are unchanged, because the fixtures have no gear. A new test plays 200 games with fixture gear and checks: at most one `gear_moment` per piece per game, each after an event that matches its moment, every line resolves without a fallback, and no line repeats inside the window.

## Out of scope

- The Reveal's Custom/Prototype callouts and their ordering on the Offseason page: E23.1 (it can reuse `GearRarityBadge` and `GearItem`).
- Gear on team pages and in lineup tables, and on live-game batter cards: not in M5.
- Crowns, Hopper and other offseason narration: E23.4.

## Technical notes

- **Packages / files:** `internal/api/gear.go`, `internal/api/dto/gear.go`, `internal/store/gear.go` (history query), `queries/gear.sql`, `internal/gear/moments.go`, `internal/games/abilities.go` (planner), `internal/hooks/spec.go`, `internal/engine/events/custom.go`, `internal/narration/{data,library,keys}.go`, `content/narration/gear.yaml`, `web/src/components/gear/`, `web/src/views/GearView.vue`, `web/src/views/LostAndFoundView.vue`, `web/src/router/index.ts`, `web/src/api/league.ts`, `web/src/types/api.ts`.
- **Determinism:** the hook draws nothing and reads only events and its params. Games without Custom or Prototype gear have no `gear` hook and are byte-identical.
- **Privacy:** `GearDTO` has no attribute values, faction or origin; a reflection test like the one in `internal/api/dto` fails if a `domain.Attributes` field is added.

## Acceptance criteria

- [x] `GET /players/{id}` lists the player's gear with name, rarity, effect and provenance; `GET /gear/{serial}` returns the piece and its history; `GET /gear/lost-and-found` pages the Lost & Found; unknown serial is 404 in the §14 error format; exact-key tests pass.
- [x] The player page shows Bat, Glove and Kit with each piece (or "Empty"), with rarity badges; the gear and Lost & Found pages render at 375 and 1280 px without horizontal scroll, with pointer cursors on links and no animation classes.
- [x] In a game where a player carries a Custom bat, the first hit by that player is followed by one `gear_moment` event narrated from `gear.bat`; a second hit isn't. A stolen piece uses the `.stolen` lines.
- [x] Games without Custom or Prototype gear are byte-identical to before (events and hooks).
- [x] `make generate` regenerates `docs/events.md` with the `gear_moment` fields; `web/src/types/events*.ts` is regenerated, not hand-edited.

## Test plan

- `go test ./internal/api ./internal/gear ./internal/games ./internal/narration -count=1`; `go test ./internal/narration -run Golden` (no diff expected).
- `make generate`; `make sqlc` then `make sqlc-check`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `build-only`, `test:e2e`; look at the pages with a temp DB on ports 18123/5181 (never 8080).
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
