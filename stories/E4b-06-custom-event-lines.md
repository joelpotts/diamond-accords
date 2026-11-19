# E4b.6 — Custom event lines (wind, flavor events, abilities)

| Field | Value |
|---|---|
| **Epic** | E4b — Narration Content |
| **Milestone** | M3 |
| **Points** | 2 |
| **Depends on** | E4.1, E4.2, E4.3, E4.4, E4b.1 (style guide), E8.3, E9.3, E9.4, E10.1, E10.4, E10.6 |
| **Blocks** | — |
| **Plan refs** | §7.2 (custom), §8.4, §8.5, §9.2, §9.5; [lore.md](../lore.md) §7.6, §11 |
| **Area** | content |
| **Status** | Done |

## User story

As a viewer, I want the pregame wind report, flavor events (brownouts, cheese floods, chant wars, escaped specimens) and ability triggers narrated with personality, so that the Sprawl's surprises and players' abilities feel like part of the broadcast.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- `flavor_kind` (and `flavor_phase`) were already tags (E10.4), so `tagger.go` didn't change. The per-kind generics are filtered on both (`flavor_phase: [start]`), so they don't compete with the existing "back to baseball" line after a pause.
- The wind report's lines use `{{.Weather.WindMph}}` and `{{.Weather.WindDir}}` (the report's own fields); the colour lines use `{{.Wind.Mph}}`. The fly-ball filter is `hit_type: [fly]` (the tag's value).
- `custom.delay` got its 2 extra lines in `flavor.yaml` (a "generic" section), `custom.crowd_frenzy` its extras in `abilities.yaml` next to the originals. "Low-key variants" for Strikeout Artist: it already announces only on a strikeout with runners on, so it got 5 ordinary lines.
- The "scripted game forcing each flavor event" criterion is E10.6's existing `TestStarterScenarios` (it narrates every starter, `.end` lines included, against the repo library), which now runs with the new lines. The 1,000-game check is `TestNarrationWithAllHooks` in `internal/eventscfg` (the one package that can build every hook: it needs the events config).
- Catalog batch lines (E9.6) are checked at 3 each in the coverage table; this story did not raise them to 5.
- No golden changed: the narration golden game has no custom events.

**Revised 2026-11-11:** weather events became **flavor events** (E10.4, E10.6), and the weather is the wind alone (E10.1). Changes:
- the old subtypes (`crowd_roar`, `animal_on_field`, `fan_interference`, `power_outage`, `power_restored`) are replaced by one subtype, `flavor_event`, with `payload.eventId`, narrated through `flavor.<id>` keys;
- the `weather` tag values `hot` and `cold` are gone;
- the starter ability *Rattled* became *Bases-Loaded Calm* (E9.3), so there are no negative abilities to narrate in v1;
- lines follow the E4b.1 style guide: one neutral voice (no named broadcast characters), light lore, no gendered pronouns.

The story was "Custom event lines (weather, abilities)".

**Revised 2026-11-06:** no rain, so the rain subtypes, `game_suspended`, `game_resumed` and the `called` end reason are gone.

Custom events are `type: custom` with a `subtype` and `source: hook:<id>` or `ability:<id>` ([E8.3](E8-03-custom-event-injection-interruptions.md)). The key resolver ([E4.2](E4-02-template-loader-validator.md)) tries:
1. the payload `narrationKey`;
2. `custom.<subtype>`;
3. `custom`;
4. `fallback.custom`.

Fallback lines exist from [E4.4](E4-04-fallback-templates.md). This story writes the rich variants. The keys below are fixed by other stories; **don't rename them here.**

| Source story | Event | Key | Payload fields |
|---|---|---|---|
| [E10.1](E10-01-weather-generation.md) | `weather_report` (game-flow type) | `weather_report` | `windMph`, `windDir`, `dome` |
| [E10.4](E10-04-flavor-random-events.md), [E10.6](E10-06-starter-flavor-events.md) | `flavor_event` | `flavor.<id>`, and `flavor.<id>.end` for delays | `eventId`, `name`, `kind`, `phase`, `effects`, and `specimen`, `wind`, `cleared` per event |
| [E9.3](E9-03-starter-abilities.md) (Moonshot emit) | `crowd_frenzy` | `custom.crowd_frenzy` | — |
| [E9.4](E9-04-ability-triggered-events.md) | `ability_triggered` | `ability.<id>.trigger` (payload `narrationKey`) | `abilityId`, `abilityName`, `playerId`, `effects` |

**Ownership:**
- E10.6 ships at least 3 lines per flavor key, E9.3 at least 3 per starter ability key and for `custom.crowd_frenzy`, and E9.6 at least 3 per catalog-batch key.
- This story raises the flavor and starter-ability keys to at least 5, without duplicate entries.
- It owns `weather.yaml`.

**Tags and fields:**
- the `wind` tag (E10.1, E10.3): `dome`, `calm`, `blowing_out`, `blowing_in`, `crosswind`, `strong`; plus `subtype`, `end_reason` and all E4.1 tags;
- a new tag, `flavor_kind` (`hindrance`, `boon`, `action`), from the payload, so a generic line per kind can back up the per-event lines;
- template fields (E4.2): `.Wind.Mph`, `.Wind.Dir`, `.Payload.<field>` (for example `{{.Payload.specimen}}`), `.Ability.Name`, `.Ability.Effect` ("+12 Contact"), `.Player` (the ability's owner), `.Home`, `.Away`, `.Park`, `.Score`, `.Inning`, `.Half`.

## Scope

- [x] `content/narration/weather.yaml`:
  - `weather_report` with at least 10 lines: `dome` 2, `calm` 2, `blowing_out` 2, `blowing_in` 2, `crosswind` 1, `strong` 1.
  - Every line works with "72 degrees" being always true: it may say it, and never suggests any other temperature or rain.
  - `color` entries for `wind: [blowing_out]` and `[blowing_in]` on fly balls, at least 2 each ("the wind knocks it down at the track", E10.3).
- [x] `content/narration/flavor.yaml` (extending E10.6's file):
  - at least 5 lines per `flavor.<id>` key and 3 per `flavor.<id>.end` key;
  - at least 2 generic lines per `flavor_kind`, used if a new event ships without its own lines;
  - lines say what happens and that it affects everyone ("for both sides"). They may hint at who's behind it, never explain the lore outright.
- [x] `content/narration/abilities.yaml` (extending E9.3's file): at least 5 lines per starter ability key. For `ability.strikeout_artist.trigger`, include low-key variants or keep a low weight, per E9.3's anti-spam note.
- [x] `custom.crowd_frenzy` at least 5 lines, and `custom.delay` (a generic `Delay`) at least 3.
- [x] Coverage-test rows for all minimums. Also a test that every reserved subtype (E8.3), every flavor event ID in `content/flavor/*.yaml`, and every ability `narration_key` in `content/abilities/*.yaml` resolves to a non-fallback line.

## Out of scope

- Generating the wind and flavor events (E10.1–E10.6), and emitting ability events (E9.1–E9.4).
- Live Board ability chips: E9.4, E7.1c.
- Abilities after E9.6's batch: their own stories add their lines.

## Technical notes

- **Packages / files:** `content/narration/weather.yaml`, `content/narration/flavor.yaml`, `content/narration/abilities.yaml`, `internal/narration/coverage_test.go`, plus the `flavor_kind` tag in `internal/narration/tagger.go`.
- **Example lines:**
  ```yaml
  - key: weather_report
    when: { wind: [blowing_out] }
    text:
      - "72 degrees and clear, as always, but the wind is blowing out at {{.Wind.Mph}} mph. Hitters, take note."
  - key: flavor.cheese_flood
    text:
      - "Hold on: nacho cheese is bubbling up through the basepaths. Footing gets tricky for both sides this inning."
  - key: flavor.escaped_specimen
    text:
      - "Play stops: {{.Payload.specimen}} has wandered onto the field. Someone from the lab is on the way."
  - key: ability.clutch_gene.trigger
    text:
      - "Big spot, and {{.Player.Last}} lives for these. {{.Ability.Name}}: {{.Ability.Effect}} this at-bat."
  ```
- **Gotchas:**
  - `.Payload` is a `map[string]any`, so the E4.2 validator can only check fields present in a fixture. Add a fixture per flavor event with its payload fields, so a typo like `.Payload.specimne` fails validation.
  - Delay events (escaped specimen, power outage) stay on screen for a long time (up to 30 s, E8.3), so their lines should read well while they sit there.
  - Hindrance lines must make clear it's both teams, or viewers will read it as a penalty on one side.

## Acceptance criteria

- [x] Content validates, and the coverage test passes with the minimums above.
- [x] Every reserved custom subtype (E8.3), every starter flavor event and every starter ability key resolves to a non-fallback line.
- [x] A scripted game that forces each starter flavor event (E10.6 test config) narrates all of them with non-fallback lines, including the `.end` lines.
- [x] 1,000 headless games with the abilities, wind and flavor hooks on produce no last-resort narration and no `<no value>` in any line.
- [x] The style-guide test (E4b.1: pronouns, deny-list) passes for all three files.

## Test plan

- `go test ./internal/narration -run 'Content|Coverage'`.
- Scripted hook scenarios (each flavor event, each ability), narrated and attached to the PR for review.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
