# E23.1 — The Offseason page

| Field | Value |
|---|---|
| **Epic** | E23 — Persistent League UI and Lore |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E18.4, E19.6, E23.4 (the offseason copy module); renders E22.1's Hopper section and E20.2/E21.2/E21.3's parts of the Reveal when they are present |
| **Blocks** | — |
| **Plan refs** | M5 plan §2, §6, §8.7 (making Custom and Prototype pieces feel special), §9, §11.1, §13, §14 |
| **Area** | frontend / backend (one small public endpoint) |
| **Status** | Done |

> **Revised 2026-12-07 (implemented):**
> - **`GET /cycle`** (`internal/api/admin_cycle.go`'s `publicCycle`, `dto.PublicCycle`, `TestPublicCycle`): `{enabled, state?, seasonId?, seasonNumber?, auditAt?, revealAt?, nextSeasonAt?}`. The states are the cycle's own, `running`, `closed`, `audited` and `revealed` (as `GET /admin/cycle`): there is no `season_running`, `season_closed` or `revealing` (the Reveal is one transaction). `enabled` was added so a random league answers `{"enabled": false}` and a persistent league before season 1 `{"enabled": true}`; no step start (`startsAt`, `closeAt`) is served. `max-age=15` (no-cache in dev, as every league read).
> - **Client:** `getCycle`, `getOffseason`, `STALE.cycle`/`STALE.offseason`, `qk.publicCycle()` (`qk.cycle()` was already the admin key) and `qk.offseason(id)`. Types: `PublicCycleDTO`, `RevealDTO`, `RevealTeamDTO`, `RevealChangeDTO`, `SettlementDTO`, `RevealHopperDTO`, `HopperDepartureDTO`, typing `OffseasonDTO.reveal`; verdicts, team abilities and gear use the served shapes (the Revised notes above), not this story's table.
> - **Times** read "The Reveal: Sunday at 12:00 UTC" and "The Audit: Saturday at 00:00 UTC", with E17.3's `auditTime`, not "Sun 12:00 UTC".
> - **Which offseason:** `pickOffseasonSeason` in `reveal.ts`: the cycle's season when it is `audited` or `revealed`, else the newest completed season other than the one waiting for its Audit (`closed`); without a cycle, the newest completed season. The picker is a `SelectField` of completed seasons ("Season N"), not `SeasonPicker` (which lists every season and defaults to the running one). A season without an Audit, or none at all, shows "No offseason yet" (with "View standings"); an unknown `?season=` "Season not found".
> - **Refreshing:** `GET /cycle` refetches every 15 s only while the cycle is `closed` or `audited`; the shown offseason is read again when the cycle's state changes on its season.
> - **Audit:** no `CrownBadge` exists yet (E23.3), so the result cards say "3 crowns". The champion's card carries `crownLine`, which already ends with `THIRD_CROWN` on a third crown. "Known for" is left out for a team with no known-for categories. A verdict shows `verdictWord` ("Upheld."), the series from `grievanceText.seriesOf`.
> - **Reveal:** gear names link to `/gear/:serial` (E20.3 landed). A Settlement reads "<stakes> against the <defendant>", then its item and changes, or `HOPPER_SKIPS_ITEM` when `skipped`; an Injunction shows its ability there. An item applied in place of the drawn one adds "In place of <drawn>.". The team ability is a `Tag` with its family and an `AbilityTag` (its description on hover/tap: the ability's effect, not a lore term). The Hopper section adds `newFacesLine` under `THIRD_CROWN`.
> - **Components:** `OffseasonView.vue`, `components/offseason/{OffseasonAudit,OffseasonReveal,OffseasonHopper,RevealTeamCard,AwardCard,TeamLine,PlayerLink}.vue`, `reveal.ts` (`pickOffseasonSeason`, `offseasonSeasons`, `pickView`, `splitGear`, `isRare`, `cycleMayChange`); the banner is `components/live/OffseasonBanner.vue`, above everything on the Live page.
> - **Nav:** with six links the desktop nav wrapped at 1280 px next to the live status, so links use `md:px-3` (was `md:px-4`).
> - **Tests:** `reveal.spec.ts`, `OffseasonView.spec.ts`, `OffseasonBanner.spec.ts`, `e2e/offseason.spec.ts` (375 and 1280 px), the smoke test, and the nav and router specs. Fixtures: `src/test/offseasonFixtures.ts` (20 made-up teams and players).

> **Revised 2026-11-26 (planned):** From E19.6: add `RevealChangeDTO.fallbackFrom?` (present only when the Reveal applied a different candidate than the one drawn) and the change kinds `bats`, `position`, `lineup` and `none`. `audit.teams[].candidates` is `[]` for a team being Hoppered.

> **Revised 2026-12-03 (planned):** From E18.4 (implemented): the audit part of `GET /seasons/{id}/offseason` is live, and its TypeScript types (`OffseasonDTO`, `AuditDTO`, `AuditResultDTO`) are already in `web/src/types/api.ts`: extend them rather than redeclare. A team may have 1 or 2 candidates while the item pool is small (before E19.2); `season.number` is `null` for a season without a number.

> **Revised 2026-12-03 (planned):** From E19.6 (implemented): the reveal part is live with this table's field names (`internal/api/dto/reveal.go`, documented in `docs/api.md`), including `fallbackFrom` and the change kinds `attribute`, `ability`, `forget`, `pitch`, `bats`, `position`, `lineup`, `none`. `sky` is omitted when the close set none. `OffseasonDTO.reveal` is still `unknown` in `web/src/types/api.ts`: type it here.

> **Revised 2026-12-04 (planned):** From E20.2 and E20.3 (implemented): `reveal.teams[].gear` is already filled (`GearChangeDTO`, see `docs/api.md`); add its type to `web/src/types/api.ts`. Reuse `web/src/components/gear/GearRarityBadge.vue` (prop `rarity`) and `gearFormat.ts` (`RARITY_LABEL`, `SLOT_LABEL`); a gear name can link to `/gear/:serial` (route name `gear`). `GearItem` takes a full `GearDTO` (with provenance), which a `GearChangeDTO` isn't.

> **Revised 2026-12-04 (planned):** From E21.3 (implemented): `TeamAbilityDTO` is `{id, family, name, description}` (`family`: `Grudge`, `Underdog`, `Injunction`), not `kind`; `reveal.teams[].teamAbility` is filled (a Settlement's grant isn't shown there). Add the type to `web/src/types/api.ts` from `TeamAbilityDTO`, which is already there.

> **Revised 2026-12-07 (planned):** From E21.2 (implemented): `AuditDTO.verdicts` is `GrievanceDTO[]` (already typed in `web/src/types/api.ts`): `{plaintiff, defendant, stakes, series: {plaintiffWins, defendantWins, remaining}, verdict: 'upheld' | 'dismissed'}`, not `w`/`l`/`outcome`; reuse `grievanceText.ts` (E21.1) for the series and verdict words. `RevealTeamDTO.settlement` is a `SettlementDTO`, not `RevealChangeDTO`: `{stakes, defendant: TeamRef, itemId?, name?, description?, skipped?: 'hopper', changes: ChangeDTO[], teamAbility?: TeamAbilityDTO}`; a Hoppered plaintiff has `skipped: 'hopper'` and no item. The Injunction shows as the Settlement's `teamAbility`, never as the team's `teamAbility`. Seized gear (`kind: 'seized'`) is in the team's `gear` list. See `docs/api.md`.

> **Revised 2026-12-07 (planned):** From E23.4 (implemented): `web/src/offseason/copy.ts` exists; import its phrases rather than write new ones (`crownLine`, `fromHopperLine`, `newFacesLine`, `gearLine`, `rarePieceLine`, `changeLine`, `forgetsLine`, `skyLine`, `verdictWord`, `teamName`, `teamPossessive`, `LEDGER_SEALED`, `SEALED_UNTIL_AUDIT`, `sealedLine`, `ACCORDS_OBSERVED`, `THIRD_CROWN`, `HOPPER_SKIPS_ITEM`). `ChangeDTO`, `GearChangeDTO` and `ChangeSrcDTO` are already in `web/src/types/api.ts` with the served shapes (`ChangeDTO.kind` is a union of the API's kinds; `GearChangeDTO.ability` is `{id, name}`): reuse them. Gear lines name a player without their nickname and the other team by its name alone ("steals Hot Sauce's Thunderclap Bat from the Blackout"); a Settlement's gear reads "seizes … from the …". `sealedCopy.ts` is gone (its strings are in `copy.ts`).

## User story

As a fan, I want an Offseason page that shows Saturday's Audit and Sunday's Reveal for the whole league at once, so that I can see who won what, what each team was up for, and what every team got, with the champion's crowning (and the Hopper) last.

## Context

**Product decisions (already made):**
- `/offseason` is **the home page's focus over the weekend** (M5 plan §13). Saturday 00:00 UTC: **the Audit** (stats unseal; the 8 drawn categories and their awards; Grievance verdicts; the champion's crown count; every team's 3 candidates with why: *"Known for: Most Foul Balls, Most Triples, Fewest Errors."*). Sunday 12:00 UTC: **the Reveal**, published **all at once**, every team listed **from last place to the champion**, the Hopper last (§2, §6.1, §16).
- In the Reveal, **Custom and Prototype gear comes first** in a team's entry, **with a rarity badge** and its own line: *"A CUSTOM PIECE: the Gulp City Snackhawks' Rex 'The Piston' Calloway receives Hot Sauce's Thunderclap Bat"* (§8.7).
- Crowns: *"Third crown. The Hopper calls."* when it applies; the UI never explains why (§6.1). A Hopper return: *"FROM THE HOPPER: Rex 'The Piston' Calloway, last seen with the OmniDyne Ironclads in Season 3."* (§11.1). Ability cap: *"…forgets Night Owl"* (§11.2). The sky: *"Next season's sky: Warning-Light Red"* (§14).
- Offseason copy: *"THE LEDGER IS SEALED."* / *"THE ACCORDS ARE OBSERVED."* (§14). The wording lives in E23.4's copy module; this page uses it.
- Simple, static UI: no animations or transitions, no countdown ticking animation (a time as text is fine), pointer cursor on everything clickable, side panels never stretch to long lists. Reference the lore, never explain it: **no "Reading this page" glossary** on this page (it would have to define the Audit, crowns, the Hopper or Grievances), no tooltips that define a lore term. Factions and origins never appear (the API doesn't have them). They/them for players.

**How it works today:**
- **Routes** (`web/src/router/index.ts` lines 19-89): every view is lazy-loaded; `meta.title` sets the tab title (lines 91-96); `meta.redesigned: true` puts the page on the themed ground (`web/src/layouts/AppLayout.vue` lines 19-23, 96-111).
- **Nav** (`AppLayout.vue` lines 8-14): Live, Schedule, Standings, Leaders, Admin. `web/e2e/smoke.spec.ts` (lines 3-24) clicks every nav link and checks the h1.
- **Design system** (`web/src/components/ds/`, table in `ds/README.md`): `PageTitle`, `SectionTitle`, `Frame`, `TeamBadge`, `Tag`, `Pill`, `MonoTag`, `NumberChip`, `StatTile`, `AbilityTag`, `EmptyState`, `Button`, `ToggleGroup`, `SelectField`. Colours are theme tokens; team colours come from `TeamRef.colors`. `GlossarySection` exists but is not used here (see above).
- **The home page** (`web/src/views/LiveBoardView.vue`): three states: games live (lines 66-77), between game-days with `NextSlotCountdown` (lines 79-95), and the `EmptyState` "No games right now" (lines 97-111). Over a weekend there are no games, so it shows the empty state.
- **REST:** `web/src/api/league.ts` (plain `apiGet` functions and `STALE`, lines 1-90), query keys in `web/src/api/queryClient.ts` (`qk`, lines 30-46), the season choice in `web/src/composables/useSeason.ts` (`useCurrentSeason`, `pickCurrentSeason`; `?season=`). Types in `web/src/types/api.ts`. Fetch stubs for tests in `web/src/test/` (relative imports).
- **No design exists for this page.** `docs/design/` has HTML redesigns and the FigCraft file for the existing pages only (`docs/ui-page-inventory.md`). **Decision: build it from the existing design-system components, no design import.** It is a list of cards in the same language as Standings and Leaders. If the product owner wants a dedicated design later, that is a Claude design export → `figcraft-design-import` → `figcraft-to-vue` pass on its own branch.

### API this page needs

| Response (TypeScript, `web/src/types/api.ts`) | Provided by |
|---|---|
| `GET /cycle` → `CycleDTO` `{state: 'season_running' \| 'season_closed' \| 'audited' \| 'revealing' \| 'revealed', seasonId: string, seasonNumber: number, auditAt?: string, revealAt?: string, nextSeasonAt?: string}` (RFC 3339 UTC; the season the cycle is on) | **This story** (a public read of E16.4's `league_meta` cycle state; nothing else from it) |
| `GET /seasons/{id}/offseason` → `OffseasonDTO` `{season: {id: string, number: number}, audit: AuditDTO \| null, reveal: RevealDTO \| null}`; `null` until that step has run | E18.4 (audit part), E19.6 (reveal part) |
| `AuditDTO.publishedAt: string` | E18.4 |
| `AuditDTO.results: {champion, runnerUp, last}`, each `{team: TeamRef, w: number, l: number, crowns: number}` (crowns after the close) | E18.2 (data), E18.4 (in the response) |
| `AuditDTO.categories: {id: string, label: string, awardName: string, kind: 'serious' \| 'goofy', scope: 'team' \| 'player', winner: {team: TeamRef, player?: PlayerRef}, value: string}[]` (the 8 drawn, in draw order) | E18.3 (pool), E18.4 |
| `AuditDTO.verdicts: {plaintiff: TeamRef, defendant: TeamRef, stakes: string, w: number, l: number, outcome: 'upheld' \| 'dismissed'}[]` (`w`/`l` the plaintiff's head-to-head) | E21.2 (E21.1's stakes) |
| `AuditDTO.teams: {team: TeamRef, rank: number, crowns: number, knownFor: {categoryId: string, label: string, rank: number}[], candidates: {slot: 1 \| 2 \| 3, itemId: string, name: string, description: string, categoryId: string}[]}[]` (standings order, best first) | E18.4 |
| `RevealDTO.publishedAt: string`, `RevealDTO.sky?: {name: string, color: string}` | E19.6, E18.2 (the sky) |
| `RevealDTO.teams: RevealTeamDTO[]`, in reveal order (last place to the champion) | E19.6 |
| `RevealTeamDTO` `{team: TeamRef, rank: number, item: RevealChangeDTO \| null, settlement: RevealChangeDTO \| null, gear: GearChangeDTO[], teamAbility: TeamAbilityDTO \| null}` (`item` is `null` for a Hoppered team) | E19.6; `settlement` E21.2; `gear` E20.2; `teamAbility` E21.3-E21.5 |
| `RevealChangeDTO` `{itemId: string, name: string, description: string, drawnFrom: string[], changes: ChangeDTO[]}` (`drawnFrom`: the three candidates' names) | E19.6 (public form of E19.1's ledger) |
| `ChangeDTO` `{kind: string, player?: PlayerRef, from?: {team: TeamRef, player?: PlayerRef}, label: string, delta?: number, detail?: string}`: e.g. `{kind: 'attribute', player, label: 'Contact', delta: 5}`, `{kind: 'ability', player, label: 'Moonshot'}`, `{kind: 'forget', player, label: 'Night Owl'}`, `{kind: 'pitch', label: 'Slider', detail: 'grade 52'}` | E19.1/E19.6 (item kinds from E19.2-E19.5) |
| `GearChangeDTO` `{kind: 'granted' \| 'crafted' \| 'upgraded' \| 'claimed' \| 'stolen' \| 'seized' \| 'repossessed' \| 'handed_down' \| 'lost', serial: string, name: string, rarity: 'standard' \| 'custom' \| 'prototype', slot: 'bat' \| 'glove' \| 'kit', to?: {team: TeamRef, player: PlayerRef}, from?: {team: TeamRef, player?: PlayerRef}, bonuses: {label: string, delta: number}[], ability?: AbilitySummary}` | E20.2 (E21.2 for Seized Property) |
| `TeamAbilityDTO` `{id: string, name: string, description: string, kind: 'grudge' \| 'underdog'}` | E21.3 (E21.4, E21.5) |
| `RevealDTO.hopper: {team: TeamRef, crownsBefore: number, departed: {player: PlayerRef, order: number, position: string}[], arrived: {player: PlayerRef, order: number, position: string, fromHopper: boolean, lastTeam?: TeamRef, lastSeasonNumber?: number}[]} \| null` | E22.1 |

Field names are the contract this page is built against. If a providing story named one differently when it was built, use its name and correct this table in the Revised note; the meaning must not change. `ChangeDTO.label` is a public name (an attribute's display name such as "Contact", an ability's name): the API must never send attribute values, only the change.

## Scope

- [x] **`GET /cycle`** (`internal/api`, `dto.Cycle`, `docs/api.md`, exact-key test, `Cache-Control: public, max-age=15`): the cycle state from E16.4's `league_meta`, the season it is on (id and number) and the next step times. No failed-step details (those are admin, E16.5).
- [x] **Client:** `getCycle()` and `getOffseason(seasonId)` in `web/src/api/league.ts`, `STALE.cycle = 15_000`, `STALE.offseason = 60_000`; `qk.cycle()`, `qk.offseason(seasonId)`; the types above in `web/src/types/api.ts`; fixtures in `web/src/test/offseasonFixtures.ts` (a full Audit, a full Reveal with a Hopper and a return, a Reveal with no Hopper, an Audit-only weekend).
- [x] **Route** `/offseason` (`name: 'offseason'`, `meta: {title: 'Offseason', redesigned: true}`), lazy-loaded `web/src/views/OffseasonView.vue`. **Nav link "Offseason"** after Leaders, always shown.
- [x] **Which offseason:** `?season=<id>` picks one; otherwise the latest season with an Audit (the cycle's season when its state is `audited`, `revealing` or `revealed`, else the newest completed season with an Audit). A `SeasonPicker` lists completed seasons. No Audit yet anywhere: an `EmptyState` "No offseason yet", with the Audit's time from `GET /cycle` when known ("The Audit: Sat 00:00 UTC").
- [x] **Page layout** (`OffseasonView.vue` plus components in `web/src/components/offseason/`):
  - `PageTitle` "Offseason" with the subtitle "Season N" and the state: before the Reveal, "The Reveal: Sun 12:00 UTC" (from `revealAt`, formatted as text once, no ticking); after, `ACCORDS_OBSERVED` from E23.4's copy module.
  - A `ToggleGroup` **Audit / Reveal** (`?view=audit|reveal`), defaulting to the Reveal once it exists, else the Audit. Phones show one at a time; wide screens show the same toggle (the page is long either way).
  - **Audit** (`OffseasonAudit.vue`):
    1. **The season's results:** champion, runner-up, last place as three cards (badge, name, W-L, crowns with E23.3's `CrownBadge` if it exists, else the number). The champion's card shows E23.4's crown line, and `THIRD_CROWN` ("Third crown. The Hopper calls.") when `crowns` is 3.
    2. **This week's categories:** the 8 awards as a card grid (2 columns wide, 1 on phones): award name, the category label, `Tag` "goofy" on goofy ones, the winner (team badge, and the player's name linking to `/players/:id`), the value.
    3. **Grievance verdicts:** one row per plaintiff: plaintiff vs defendant (badges), the stakes text, the series W-L, and "Upheld" or "Dismissed".
    4. **Candidates:** one compact card per team in standings order (best first): rank, badge and name, "Known for: A, B, C", the three candidates (name and description). Cards in a grid; nothing in a side panel.
  - **Reveal** (`OffseasonReveal.vue`):
    1. The sky line if present: `skyLine(name)` from the copy module, with a small static colour swatch (`aria-hidden`) next to the text.
    2. One card per team **in the API's order** (last place first, the champion last): rank and team; then, inside the card, in this order: **Custom and Prototype gear** (each with a rarity `Tag` "Custom"/"Prototype" and the copy module's special line), the drawn item (name, "drawn from" the three candidates' names, each change as a line: "Rex Calloway: Contact +5", "…forgets Night Owl"), the Settlement if any (labelled "Settlement"), Standard gear lines, then the team ability (`AbilityTag` with its description). A Hoppered team's card says `HOPPER_SKIPS_ITEM` instead of an item.
    3. **The Hopper, last** (`OffseasonHopper.vue`), only when `hopper` is not null: `THIRD_CROWN` for the team, the nine who left (name, position) and the nine who arrived; a return gets the copy module's `fromHopperLine(...)` ("FROM THE HOPPER: … last seen with the … in Season 3.") and a `Tag` "From the Hopper".
  - Player names link to `/players/:id` and teams to `/teams/:id` (pointer cursor; the whole card is not a link).
- [x] **The home page over the weekend:** `LiveBoardView.vue` reads `GET /cycle`. When the state is `audited`, `revealing` or `revealed`, it shows a banner above the empty state (and above the next-up banner on Sunday night): "The Audit is in" / "The Reveal is out" with a `Button` "Go to the Offseason" (`to: '/offseason'`). `season_closed` (Friday night): "The season is over. The Audit: Sat 00:00 UTC." No banner while a season is running.
- [x] **Smoke test:** add `{ link: 'Offseason', path: '/offseason', heading: 'Offseason' }` to `web/e2e/smoke.spec.ts` (with no server, the h1 is still "Offseason": the heading renders before the data).
- [x] **E2E** `web/e2e/offseason.spec.ts` with `page.route()` mocks from the fixtures: Audit view, Reveal view (order, gear first, the Hopper last, a return line), the home banner on a weekend, at 375 and 1280 px with no sideways page scroll.

## Out of scope

- The data and its endpoints: E18.4 (Audit), E19.6 (Reveal), E22.1 (Hopper), E21.2 (verdicts), E20.2 (gear), E21.3 (team abilities). This story adds only `GET /cycle`.
- The wording of the offseason copy: E23.4 (this page imports it).
- Gear detail pages (`/gear/{serial}`) and the Lost & Found list: E20.3 (a gear name may link to `/gear/{serial}` once E20.3 has landed; until then it is plain text).
- Crowns badges, ledgers and history on Standings, Team and Player pages: E23.3. The History page: E23.2.
- Admin cycle controls: E16.5.

## Technical notes

- **Files:** `web/src/views/OffseasonView.vue`, `web/src/components/offseason/{OffseasonAudit,OffseasonReveal,OffseasonHopper,RevealTeamCard,AwardCard}.vue`, pure helpers in `web/src/components/offseason/reveal.ts` (gear ordering: Custom/Prototype first; which view by default; the "latest offseason" choice), `web/src/views/LiveBoardView.vue`, `web/src/layouts/AppLayout.vue` (nav), `web/src/router/index.ts`, `web/src/api/league.ts`, `web/src/api/queryClient.ts`, `web/src/types/api.ts`, `web/src/test/offseasonFixtures.ts`, `web/e2e/smoke.spec.ts`, `web/e2e/offseason.spec.ts`; Go: `internal/api/league.go` (or a new `cycle.go`), `internal/api/dto`, `docs/api.md`.
- **Static:** no transitions, no `animate-pulse` (plain grey blocks while loading), no auto-scrolling to the Hopper. The reveal is published all at once, so the page shows it all at once.
- **Long lists:** 20 team cards in a grid in the main column, never in a side panel. Tables (if any) scroll inside `overflow-x-auto`.
- **Accessibility:** one h1; `SectionTitle` h2s for Results, Categories, Verdicts, Candidates, the Reveal, the Hopper; the rarity and "From the Hopper" tags are text, not colour alone; the sky swatch is `aria-hidden` next to the colour's name.
- **Lore rules:** no glossary, no tooltip on "the Hopper", "crown" or "Grievance". The page states, it never explains. The copy module's test (E23.4) covers the wording; this story's spec checks the page renders no `faction`/`origin` keys and makes no `/admin/` request.
- **Caching:** the Reveal is immutable once published; refetch the cycle every 15 s only while the state is `season_closed`, `audited` or `revealing` (so the page switches when the next step publishes), not otherwise.

## Acceptance criteria

- [x] `/offseason` is in the nav and the smoke test; its h1 is "Offseason"; the tab title is "Offseason · Baseball Sim".
- [x] With an Audit and no Reveal, the page shows the Audit: results, the 8 awards, the verdicts and every team's three candidates with "Known for"; the Reveal toggle is absent and the Reveal's time shows as text.
- [x] With a Reveal, the default view is the Reveal: team cards in the API's order (last place first), each card's Custom/Prototype gear before its item with a rarity tag and the special line, the team ability, and the Hopper section last with the departed and arrived nine and a "FROM THE HOPPER" line per return.
- [x] A Hoppered team's card shows no item; a Reveal with `hopper: null` shows no Hopper section.
- [x] `?season=` shows a past offseason; with no Audit anywhere the page shows "No offseason yet".
- [x] On a weekend (`GET /cycle` state `audited`/`revealing`/`revealed`) the Live page shows the banner and its button goes to `/offseason`; while a season runs it doesn't.
- [x] No glossary or tooltip defines a lore term; no animation or transition classes; every link and button has a pointer cursor.
- [x] At 375 px nothing scrolls sideways; the 20 candidate and reveal cards are in the main column.
- [x] `GET /cycle` returns the state, season and step times, `max-age=15`, exact keys tested, documented.
- [x] No request goes to `/admin/`.

## Test plan

- Vitest: `reveal.ts` helpers (gear order, default view, latest-offseason choice), `OffseasonView` with each fixture (Audit only, Reveal with Hopper and return, Reveal without Hopper, empty), the Live page banner per cycle state, the no-admin-request spy, a check that no rendered text contains "faction" or "origin".
- `go test ./internal/api -run Cycle -count=1` (exact keys, cache header).
- Playwright: `web/e2e/offseason.spec.ts` and the updated `smoke.spec.ts`.
- Web checks: `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `npx prettier --check e2e`, `build-only` (the view is its own chunk), `test:e2e`.
- Look at the page (the skill's "Running the app safely": a temp database through the dev cycle, E16.5's advance, Vite on 5181), screenshots at 375 and 1280 px.
- Always (Go side): `gofmt -l cmd internal`, `go vet ./...`, `go test ./... -count=1`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
