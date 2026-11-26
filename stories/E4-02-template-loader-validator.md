# E4.2 — Template loader & validator

| Field | Value |
|---|---|
| **Epic** | E4 — Narration Engine |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E0.1, E2.5 |
| **Blocks** | E4.3, E4.4, E2.8, E4b.1, E4b.2, E4b.3, E4b.4, E4b.5, E4b.6, E9.3 |
| **Plan refs** | §9.1, §9.3, §9.4 (step 4), §9.5, §16 (`content/narration/*.yaml`), §17 (Narration tests), D4 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: new narration namespaces `team_ability.<id>.active` (E21.3) and `gear.<slot>[.stolen]` (E20.3), new fields `.Team` and `.Opponent`, and optional `domain.Team.Legacy` for crown and Hopper lines (E23.4).

## User story

As a narration author, I want my YAML templates loaded, parsed and checked at startup (unknown keys, unknown tags, bad placeholders all fail loudly), so that a typo never reaches a live broadcast and I can iterate quickly with hot reload in dev.

## Context

**M1 critical path:** `simcli` (E2.8) prints narrated play-by-play. The minimum it needs from narration is this loader plus the fallback templates (E4.4); the tagger (E4.1) and full selector (E4.3) refine the choice. Land this early.

Templates live in `content/narration/*.yaml` (§16). Format (§9.3):

```yaml
# content/narration/hits.yaml
- key: hit.double
  when: { quality: [solid, barrel], zone: [left_center_gap, right_center_gap] }
  weight: 3
  text:
    - "{{.Batter}} drives one into the {{.ZoneText}}! It rolls to the wall — {{.Batter.Last}} cruises into second."
    - "Smoked! {{.Batter.Last}} splits the outfielders and that's a stand-up double."
- key: out.flyout
  when: { quality: [weak, under], zone: [center] }
  text:
    - "{{.Batter.Last}} gets under it — a lazy fly to center. {{.Fielder.Last}} camps under it. One away."
- key: pitch.called_strike
  when: { count_after: ["0-2", "1-2", "2-2", "3-2"] }
  text:
    - "{{.Pitch.Kind}} on the black, {{.Batter.Last}} freezes — {{.Count}}."
```

§9.5: "Templates in YAML under `content/narration/`, validated on startup (template parse + placeholder check), hot-reload in dev mode." §9.4 step 4: "Render with `text/template` and helper functions (`ordinal`, `mph`, `pitchName`, `possessive`)." §17: "every template parses and only uses known fields."

### Event keys

A key names what is being narrated. The resolver (E4.3) derives candidate keys from an event, most specific first:

| Event | Keys (most specific first) |
|---|---|
| `pitch` | `pitch.<result>` (`ball`, `called_strike`, `swinging_strike`, `foul`, `in_play`, `hbp`) → `pitch` |
| `hit` | `hit.<kind>` (`single`, `double`, `triple`) → `hit` |
| `out` | `out.<kind>` with names `groundout`, `flyout`, `lineout`, `popout`, `force`, `tag`, `double_play` (from payload `ground|fly|line|pop|force|tag|dp`) → `out` |
| `strikeout` | `strikeout.swinging` / `strikeout.looking` → `strikeout` |
| `sacrifice` | `sacrifice.fly` / `sacrifice.bunt` → `sacrifice` |
| `custom` | payload `narrationKey` if set (for example `ability.clutch_gene.trigger`, `custom.crowd_frenzy`) → `custom.<subtype>` → `custom` |
| every other type | `<type>` (for example `home_run`, `walk`, `inning_end`, `stolen_base`) |
| colour lines | `color` (E4.3/E4b.5) |
| fallbacks | `fallback.<type>` (E4.4) |

Valid key namespaces: catalog-derived keys (from `events.Catalog`, E2.5), `color`, `fallback.<type>`, `custom.<subtype>`, `ability.<id>.trigger`. Unknown keys outside these namespaces are errors. A key in `custom.`/`ability.` that no current subtype or ability uses is a warning (content can land before the feature).

**Implemented 2026-11-06.** Differences from the scope below:
- **`TagSchema()` is an M1 subset** (`internal/narration/schema.go`): `result`, `quality`, `hit_type`, `zone` (from `bip.ZoneNames()`), `count_after`, `half` and `end_reason`. E4.1 adds the situational tags.
- **Config:** there is no `NARRATION_DIR`; the directory is `CONTENT_DIR/narration`. `NARRATION_HOT_RELOAD` (default false) is refused in prod by config validation. Reload polls every 2 s, fingerprinting file names, sizes and modification times.
- **Diagnostics have a severity.** `custom.*` and `ability.*` keys that nothing uses yet are warnings. A `fallback.<type>` with a `when` filter is an error, because fallbacks must always apply. Output containing `<nil>` is an error, like `<no value>`.
- **Fixtures** come from the event catalog's examples (`events.ExampleEvent`). Reserved types get their people from `reservedPeople` (runner and catcher for steals, and so on).
- **Additions to `TemplateData`:**
  - `FromBase`/`ToBase` for `runner_advance`.
  - Helpers `words` ("ground_ball" → "ground ball") and `qualityText` ("barrel" → "crushed").
  - Sub-keys `runner_advance.out` and `runner_advance.batter_out`.
  - `zoneText` includes the article where English needs one ("the left-center gap"), so lines read "doubles to {{.ZoneText}}".
- **`narration.Narrator` and `Basic(lib, dir)` take the game's `Directory`** (names come from the team snapshots, `NewDirectory(away, home)`).
- Rain removed 2026-11-06 (no rain in the game for now): `WeatherInfo` has no `Raining` field.

## Scope

- [x] `internal/narration/library.go`: `Load(fsys fs.FS) (*Library, []Diagnostic, error)` reading every `*.yaml` in the directory with `go.yaml.in/yaml/v3`, strict decoding (`KnownFields(true)`). An entry has `key` (required), `when` (optional map tag → list of values; a scalar is accepted as a one-element list), `weight` (optional, default 1, must be > 0), `text` (required, ≥ 1 non-empty string).
- [x] Parse each text line with `text/template` plus `Funcs(Helpers)` and `Option("missingkey=error")`; keep the parsed `*template.Template`.
- [x] **Placeholder check:** execute every line against a fully populated fixture `TemplateData` for its key's event type. Unknown fields fail because `TemplateData` is a struct, not a map. Fields that are not available for that event type (for example `.Fielder` on `pitch.ball`) fail too, because the fixture leaves them nil and the check reports a nil dereference with the field name. Output containing `<no value>` is an error.
- [x] **Filter check:** every `when` key and value must exist in `narration.TagSchema()` (E4.1). Unknown → error with the allowed values in the message.
- [x] Diagnostics include `file:line` (from `yaml.Node`), key and line index; all errors are collected (not first-error-only).
- [x] Startup: `cmd/server` and `simcli` fail fast with all diagnostics if the library has errors.
- [x] `Library` is immutable, indexed by key, and carries a `Version()` (SHA-256 over sorted file names + contents). Each line gets a stable ID `<key>#<entryIdx>.<lineIdx>@<file>` for anti-repetition (E4.3).
- [x] **Hot reload (dev only):** with `NARRATION_HOT_RELOAD=true`, poll the directory every 2 s (no extra dependency) or use fsnotify. A valid change swaps an `atomic.Pointer[Library]`; an invalid one logs diagnostics and keeps the old library.
- [x] `TemplateData` and helpers, defined here and shared with the renderer (E4.3):
  ```go
  type Person struct { ID, First, Last, Full, Nick, Pos, Bats, Throws string }
  func (p *Person) String() string { return p.Full }              // so {{.Batter}} prints the full name
  type Team struct { City, Name, Abbrev string }
  type PitchInfo struct { Kind string /* display name, e.g. "slider" */; Mph float64; Result string }
  type ScoreInfo struct { Away, Home, Batting, Fielding int; Leader string }
  type WeatherInfo struct { TempF, WindMph float64; WindDir, Sky string; Raining bool }
  type AbilityInfo struct { ID, Name, Effect string }               // E9.4
  type TemplateData struct {
      Batter, Pitcher, Fielder, Runner, Catcher, Player *Person    // nil when not part of the event
      BattingTeam, FieldingTeam, Away, Home Team
      Pitch PitchInfo
      Count, CountBefore string        // Count = count after the event
      Inning int; Half string; Outs int
      Score ScoreInfo
      Zone, ZoneText, HitType, Quality, Direction string
      ExitVelo, LaunchAngle, Distance float64
      Runs, RBI int                    // on this event where applicable
      Weather WeatherInfo
      Ability *AbilityInfo
      Payload map[string]any           // custom event payload fields, e.g. {{.Payload.animal}} (E10.4)
      Tags Tags
  }
  ```
- [x] Data builder `BuildData(env events.Envelope, prev events.StateSnapshot, dir Directory, tags Tags) TemplateData`, where `Directory` (`Person(id) *Person`, `Team(side) Team`) is built from the setup's team snapshots. Shared by the M1 `Basic` picker (E4.4) and the full narrator (E4.3); unit-tested per event type.
- [x] Helpers: `ordinal` (3 → "3rd"), `mph` (97.4 → "97 mph"), `pitchName` ("four_seam" → "four-seamer"), `possessive` ("Rivera" → "Rivera's", "Jones" → "Jones'"), plus `inningText` ("top of the 6th"), `outsText` (1 → "one away"), `posName` ("SS" → "shortstop"), `zoneText` (zone → "left-center gap"), `plural` (n, "run", "runs").
- [x] A content test that loads the repo's real `content/narration/` and fails on any error, run by `go test ./...` and therefore CI.

## Out of scope

- Choosing among templates: [E4.3](E4-03-selector.md).
- Writing fallback lines: [E4.4](E4-04-fallback-templates.md); content: E4b.1–E4b.6.
- Embedding content into the single binary: [E14.3](E14-03-embedded-spa-binary.md) (the loader already takes an `fs.FS`, so `embed.FS` works).

## Technical notes

- **Packages / files:** `internal/narration/library.go`, `internal/narration/validate.go`, `internal/narration/data.go` (TemplateData, fixtures per event type), `internal/narration/helpers.go`, `internal/narration/reload.go`, `content/narration/`.
- **Config:** `NARRATION_DIR` (default `content/narration`), `NARRATION_HOT_RELOAD` (default false; must be false in prod).
- **Gotchas:**
  - Hot reload changes text mid-game, which breaks "same template version ⇒ same text" (§9.1). That is acceptable in dev only. Record `Library.Version()` with each game (proposal: in `setup_snapshot.narrationVersion`; §12.1 has no column for it) so re-narration can tell whether it matches.
  - Fixture data must include realistic values for every field so helpers (for example `ordinal`) don't fail on zero values.
  - Helpers must be pure and locale-independent (no `time.Now`, no locale formatting).

## Acceptance criteria

- [x] Loading the §9.3 example file succeeds and yields three keys with 2, 1 and 1 lines.
- [x] A line using `{{.Batter.Middle}}` fails with a diagnostic naming the file, line, key and field.
- [x] `pitch.ball` using `{{.Fielder.Last}}` fails (field not available for that event type).
- [x] `when: { zone: [left_centre_gap] }` fails and the message lists valid zones.
- [x] Unknown top-level entry fields (for example `wieght: 3`) fail (strict decoding).
- [x] An unparsable template (`{{.Batter`) fails with the parse error and location.
- [x] Multiple errors across files are all reported in one run.
- [x] Hot reload: changing a file with a valid edit is visible within 3 s; an invalid edit keeps the previous library and logs the diagnostics.
- [x] `Version()` changes when any file content changes and is stable otherwise.
- [x] Helper unit tests: `ordinal` 1/2/3/4/11/12/13/21/22/23/101, `possessive` for names ending in s, `mph` rounding.

## Test plan

- Unit tests with `fstest.MapFS` for every validation rule.
- Content test over the real `content/narration/` directory.
- Hot-reload test using a temp dir and a short poll interval.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
