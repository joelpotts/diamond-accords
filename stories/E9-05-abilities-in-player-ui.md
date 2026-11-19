# E9.5 — Abilities in player UI

| Field | Value |
|---|---|
| **Epic** | E9 — Abilities |
| **Milestone** | M3 (components) / M4 (player page integration) |
| **Points** | 2 |
| **Depends on** | E9.3, E9.4, E7.10, E12.6 (API field), E9.1 |
| **Blocks** | E12.4 (consumes the components) |
| **Plan refs** | §5.2, §5.3 (visible vs hidden), §14, §15.1, §15.2, §15.3 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a fan browsing players or watching a game, I want to see each player's abilities as badges with names and plain-language descriptions, and to notice when an ability fires, so that I understand why certain players stand out.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **E12.6 is done**, so the Go DTO already exists (`dto.AbilityDTO`: id, name, description, polarity, owner; no faction or origin). `AbilitySummary.owner` is optional in TypeScript because the DTO omits it when a definition has none.
- **Where the cards get abilities:** from the same `GET /players/{id}` the cards already call for the season line (`usePlayerDetail` in `useGamePlayers.ts`, one request for both; `usePlayerSeason` is now a wrapper). The lineup DTO in `GET /games/{id}` doesn't carry abilities, so no new field there.
- **Feed:** `FeedModel` reads `abilityOf(ev)` (from `payload.abilityId`, `abilityName`, `polarity`) and the feed shows `AbilityBadge` (plain text: the payload has no description) instead of the violet "Ability: ..." label; importance styling is unchanged (an imp 2 event keeps the sky border).
- **Ticker:** the Live Board ticker already had its ability chip from `ab` (E9.4, E7.1c). I left it as it is: the whole item is a link, and an interactive badge inside it would nest a button in an anchor.
- **Badge:** `AbilityBadge` is a native `<button>` (in the tab order) with a `role="tooltip"` that opens on hover, focus and tap, closes on Escape, blur, leave and a second tap, and is linked by `aria-describedby` while open. A negative badge is rose and has screen-reader text "(drawback)". Without a `description` it renders as a plain span. `AbilityList` shows the badge (no tooltip) with the description beneath. No animation or transition.
- **Fixtures:** `src/test/abilityFixtures.ts` has all 21 shipped abilities (the nine starters and E9.6's batch) generated from `content/abilities` and the code abilities' metadata; update it when a name or description changes. The negative fixture is `jinxed`.
- **Hand-off for E12.4:** put `<AbilityList :abilities="player.abilities" />` under the ratings on `/players/:id` (the `GET /players/{id}` response has `abilities` in this shape), and `<AbilityBadge size="sm" :ability="a" />` per ability in the team roster table (`GET /teams/{id}`'s lineup players have no abilities yet: add them there, or fetch per player, when the table is built). The Playwright check waits for E12.4.
- Frontend: type-check, oxlint and eslint are clean; vitest passes (the one existing `AppLayout.spec.ts` error, a missing query client in that test, was there before).

**Revised 2026-11-11:**
- Abilities now have a lore `faction` and an in-world `origin` (E9.1), but they are **not shown**: they are behind-the-scenes design data, and the lore is only ever hinted at. The DTO doesn't carry them.
- Abilities are boons only for now. The `negative` styling stays, tested with a fixture, but no shipped ability uses it.
- The UI stays simple, like the Live Board: static text and small pills, no animations (README assumption 9, E7.3 cancelled). A badge never flashes or animates when an ability fires; the feed line and importance styling are the signal.

§15.1 says the Player page (`/players/:id`) shows "Bio, visible ratings (bars/radar), **abilities with descriptions**, season stats, game log." The data comes from `GET /api/v1/players/{id}` ("Player detail: visible ratings, abilities, season stats, game log", §14), served by E12.6. Ability names and descriptions come from the `abilities` table (§12.1), filled by E9.1 and E9.2.

**Sequencing:** the player page itself is E12.4 (M4). This story ships the **reusable components first** (`AbilityBadge`, `AbilityList`) against fixture data, along with their use in the M2/M3 live views (batter/pitcher cards from E7.5, and feed lines for `ability_triggered`). E12.4 then drops `AbilityList` into the player page.

**Visibility rule (§5.2, working assumption 2):** users see only visible information. Show the ability `name`, `description` and `polarity` (positive/negative). Never the lore `faction` or `origin`. **Never** show proc chances, raw modifier amounts beyond what the description says, or hidden attributes.

### Proposed DTO (part of the E12.6 player response; also in team roster rows and live batter/pitcher card data)

```ts
// web/src/types/abilities.ts
export interface AbilitySummary {
  id: string;            // "clutch_gene"
  name: string;          // "Clutch Gene"
  description: string;   // "+12 Contact with runners in scoring position after the 6th inning."
  polarity: 'positive' | 'negative';
  owner: 'batter' | 'pitcher' | 'fielder' | 'runner' | 'any';
}
```

## Scope

- [x] `web/src/types/abilities.ts` with `AbilitySummary`. Mirror the Go DTO in `internal/api` (E12.6 adds the field; if E12.6 isn't done, add the field to the DTO here and coordinate).
- [x] `AbilityBadge.vue`: a compact pill showing the name, an icon or colour by polarity (positive = accent, negative = muted red), and the description in a tooltip/popover (keyboard-accessible, `aria-describedby`). Sizes `sm` (cards, tiles) and `md` (player page).
- [x] `AbilityList.vue`: a vertical list of badges with full descriptions. Empty state: "No special abilities".
- [x] Integrate into `PlayerCard` (batter/pitcher cards, E7.5) as `sm` badges.
- [x] Feed (E7.4): style `ability_triggered` events with the ability badge inline. Importance styling already exists. Use `payload.abilityId` and `abilityName` from E9.4.
- [x] Live Board ticker (E7.1c): show the ability chip for `ability_triggered` items when the summary has `ab` (E9.4 proposal).
- [x] Vitest component tests with fixture data for the nine starter abilities and the E9.6 batch.
- [x] Hand-off note for E12.4: place `<AbilityList :abilities="player.abilities" />` under the ratings on `/players/:id` and badges in the team roster table.

## Out of scope

- The player page layout and data fetching: E12.4.
- The player and team REST endpoints: E12.6.
- Ability balance or analytics views: E13.4 (report, not UI).

## Technical notes

- **Packages / files:** `web/src/components/abilities/{AbilityBadge.vue,AbilityList.vue}`, `web/src/types/abilities.ts`, small edits in `PlayerCard.vue`, `PlayByPlayFeed.vue` and `BigPlaysTicker.vue`.
- **Gotchas:**
  - Tailwind classes only; no new UI library.
  - Tooltips must work on touch (tap toggles) and keyboard (focus shows).
  - Don't fetch per-badge. Abilities arrive with the player or card payload.

## Acceptance criteria

- [x] `AbilityBadge` renders the name, shows the description on hover, focus and tap, and uses distinct styling for `negative` polarity (a fixture ability).
- [x] `AbilityList` renders all abilities for a player, and the empty state when there are none.
- [x] Batter and pitcher cards show badges for the current batter and pitcher when they have abilities.
- [x] An `ability_triggered` event in the feed shows the badge and the narration line. An `imp: 2` ability event highlights as a big play.
- [x] No component renders proc chances or hidden attribute values. A test asserts that the DTO fixture has no such fields and that the rendered text contains only the name and description. The DTO has no `faction` or `origin` field.
- [x] Accessibility: the badges have accessible names, and the tooltip is reachable by keyboard (Vitest + Testing Library checks).
- [x] Frontend lint, type-check and tests pass.

## Test plan

- Vitest + Vue Test Utils component tests for both components, the polarity styling and the tooltip behaviour.
- Feed and ticker tests with fixture events that include `ability_triggered` (regenerate the recorded game in `web/src/test/fixtures/` once abilities exist; E7.0 was cancelled).
- A Playwright check (when E12.4 lands): the player page shows the ability list.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
