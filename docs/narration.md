# Narration

The engine emits structured events; `internal/narration` turns them into play-by-play text (plan decision D4). This page is the reference for writing narration templates: how templates are chosen, the fields they can use, and every context tag they can filter on.

The event format itself is in [events.md](events.md).

## Templates

Templates live in `content/narration/*.yaml`. Every file is loaded and checked at startup, and the server and simcli refuse to start on any error.

```yaml
- key: hit.double
  when: { quality: [solid, barrel], zone: [left_center_gap, right_center_gap] }
  weight: 3
  text:
    - "{{.Batter}} drives one into {{.ZoneText}}! {{.Batter.Last}} cruises into second."
    - "Smoked! {{.Batter.Last}} splits the outfielders for a stand-up double."
```

| Field | Meaning |
|---|---|
| `key` | What the entry narrates (see [Keys](#keys)). Required. |
| `when` | Optional filter: tag → allowed values (a single value or a list). The entry applies only if, for **every** tag listed, the event has at least one allowed value. |
| `weight` | Optional, default 1. How likely each of the entry's lines is to be picked among its tier (see [Selection](#selection)). |
| `text` | One or more Go `text/template` lines. |

When a template is loaded, it's checked against the [tag schema](#tags) and rendered against sample data for its event type. So unknown fields, people who aren't part of the event (e.g. `.Fielder` on a pitch), misspelled tag values and unparsable templates all fail with `file:line`, key and reason.

### Keys

For each event the narrator tries the most specific key first:

| Event | Keys, most specific first |
|---|---|
| `pitch` | `pitch.<result>` (`ball`, `called_strike`, `swinging_strike`, `foul`, `in_play`, `hbp`) → `pitch` |
| `hit` | `hit.single`, `hit.double`, `hit.triple` → `hit` |
| `out` | `out.groundout`, `out.flyout`, `out.lineout`, `out.popout`, `out.force`, `out.tag`, `out.double_play` → `out` |
| `strikeout` | `strikeout.swinging` / `strikeout.looking` → `strikeout` |
| `sacrifice` | `sacrifice.fly` / `sacrifice.bunt` → `sacrifice` |
| `runner_advance` | `runner_advance.batter_out` (the batter's own out) / `runner_advance.out` (a runner put out) → `runner_advance` |
| `pickoff_attempt` | `pickoff_attempt.safe`, `pickoff_attempt.out`, `pickoff_attempt.error` (E2b.5) → `pickoff_attempt` |
| any other type | `<type>`, e.g. `home_run`, `walk`, `inning_end` |
| every type | then `fallback.<type>`, which must exist for every event type and has no `when` |

Other namespaces: `color` (color lines, E4b.5), `custom.<subtype>`, `ability.<id>.trigger`, `flavor.<id>[.end]`, `gear.<slot>[.stolen]` (E20.3: `bat`, `glove`, `kit`; the gear moments hook names them, so they never warn), and `team_ability.<id>.active` (E21.3: a team ability's announcement; anything else under `team_ability.` is rejected). A custom event whose payload has `teamId` and `side` (`team_ability_active`) sets `.Team` and `.Opponent` (`narration.Team`: `.City`, `.Name`, `.Abbrev`, `.Park`); they're nil on other events. `team_abilities.yaml` has the generic `custom.team_ability_active` lines.

**Outcome content (E4b.2-E4b.4).** `outs.yaml` (outs by type, zone, quality and margin; inning-ending lines on `outs_after: ["3"]`), `hits.yaml` (hits, errors by `error_kind`, dives), `running.yaml` (runs, runner moves and the connective events of a play), `homeruns.yaml` and `strikeouts.yaml`.
- **Pools:** the most specific tier of matching entries is the pool, so each key's plain lines carry a one-key filter every event of the key matches (`outs: ["0","1","2"]`), and the zone, quality and margin lines share a pool with them instead of repeating. Dramatic variants either have a second filter (a walk-off is `situation: walk_off` and `half: bottom`; a grand slam adds `outs`) or a higher `weight`.
- **Not claimed:** an out line never quotes the out count (the `out` event's state is before the play) and a hit line never counts runs (`run_scored` lines do).
- `TestOutcomeNarrationInGames` narrates 100 games and checks each out, hit, home run and strikeout comes from these files, filters hold, inning-ending lines only close an inning, and nothing repeats in the window. `TestHomeRunTagsOver2000Games` checks the home run tags.

**Game flow, running and colour (E4b.5).** `gameflow.yaml` (`game_start`, `lineups_announced`, `inning_start`, `inning_end`, `game_end`, with `inning_phase`, `half_runs`, `end_reason` and `shutout` variants; `.Winner` and `.Loser` are the teams on `game_end`), `running.yaml` (`stolen_base`, `wild_pitch`, `passed_ball`) and `color.yaml` (milestones and tense spots, second lines at `colorChance` 0.3). Colour attaches to the event its tag fires on (`milestone` tags fire on exactly one event, from events already seen); the tense-spot lines add an `event` filter (`plate_appearance_start`, `inning_start`) so they aren't spread over every pitch. Colour lands on about 7% of plate appearances (`TestColourAndGameFlowInGames`).

**The persistent league (E23.4).** `league.yaml` has the champions, crowns and the Hopper, from the teams' history frozen into the game's setup (`domain.Team.Legacy`, filled for season games by `league.BuilderSetups` from `store.TeamLegacy`; nil for exhibitions and in every older setup, so those games narrate as before). `game_start` lines for the defending champion and a two-time champion (`legacy` `home_defending`, `away_defending`, `home_crowned`, `away_crowned`) share the plain openers' tier at weight 1, so a champion's opener is a legacy line about half the time (3 of 8 lines for one tag, 6 of 11 for a two-time defending champion). `lineups_announced` lines for nine new faces (`home_new_faces` / `away_new_faces` with `inning_phase: [early]`) are a higher tier, so they always open the lineups on the first three game-days after a Hopper reset (`store.NewFacesDays`). A `color` line on `plate_appearance_start` (`batter_returned`) marks a player back from the Hopper, on their first plate appearance of each game of their first season back. Lines state, never explain. `TestLegacyNarration` narrates 400 games with a legacy (40 with `-short`).

**Rattled (E24.2). `composure.yaml` has `pitcher_rattled` (6 lines) and `pitcher_settled` (5), with `fallback.pitcher_rattled` and `fallback.pitcher_settled` in `fallback.yaml`. Their only field is `.Pitcher`; the lines say that it happened, never why or by how much (no value is in the event).

**Custom-event content (E4b.6).** Where the lines are and what is guaranteed:
- `weather.yaml`: the `weather_report` (one filtered entry per `wind` tag, at least 10 lines) and wind colour after a fly ball (`color` with `wind: [blowing_out]` or `[blowing_in]` and `hit_type: [fly]`). It is always 72 degrees, and a test fails on any other temperature.
- `flavor.yaml`: at least 5 lines per `flavor.<id>` key, 3 per `flavor.<id>.end`, and two generic `custom.flavor_event` lines per `flavor_kind` for an event that ships without its own.
- `abilities.yaml`: at least 5 lines per starter ability key, 3 per catalog-batch key; `custom.crowd_frenzy` has 5 and `custom.delay` 3.
- `gear.yaml` (E20.3): 5 lines per `gear.<slot>`, 3 per `gear.<slot>.stolen` and 3 for `custom.gear_moment`. `{{.Payload.ref}}` is the piece as said aloud ("the Hover-Cleats MK-II"; a Custom's possessive name has no article), `{{.Payload.name}}` the bare name; no line puts a verb right after a name, so plural names (Glow-Cleats) read as well as singular ones. `TestGearMomentsInGames` (`internal/games`) narrates 200 games with gear: every moment from its own lines, never a fallback.
- `TestCustomKeysResolve` checks that every reserved subtype, every gear key, every flavor event (and its pause end) and every announcing ability has lines, so none is narrated by a fallback. `internal/eventscfg` plays 1,000 games with every hook on and narrates them with no last-resort text.

### Selection

For each event, in order (`narration.Narrator`, one per game):

1. **Key.** Take the first key in the table above that has at least one matching entry (an entry whose `when` matches the event's tags), then `fallback.<type>`. If even that is missing, the text is `<type>.` and an error is logged.
2. **Tier.** Specificity is the number of tags in `when`. Only the matching entries with the highest specificity for that key are kept. So a 2-tag entry always beats a 1-tag entry, which always beats an unfiltered one.
3. **Lines.** Every line of every entry in the tier is a candidate, weighted by its entry's `weight`.
4. **Anti-repetition.** A line used in the last `NARRATION_REPEAT_WINDOW` (20) events has its weight multiplied by `NARRATION_REPEAT_PENALTY` (0, which excludes it). If that leaves nothing, the least recently used line is chosen.
5. **Choice.** A weighted random pick from the game's `narration` RNG stream (one draw when there are two or more candidates, none otherwise).
6. **Colour.** If any `color` entry *with a `when` filter* matches, roll `NARRATION_COLOR_CHANCE` (0.3). On a hit, a colour line is picked the same way and appended after a newline. Unfiltered `color` entries are never used.

The `narration` stream is derived from the game seed but used by nothing else, so narration never changes the game, and the same seed, template version and events always give the same text. That only holds if every event is narrated in order: the RNG and the repeat memory carry over from one event to the next. A line that fails to render at runtime is logged and replaced by the fallback.

To see how a template change affects a whole game, run `go test ./internal/narration -run Golden` (refresh with `-update`).

### Fields

`{{.Batter}}` prints a full name; `{{.Batter.Last}}`, `.First`, `.Nick`, `.Pos`, `.Bats`, `.Throws` the parts. The people are `.Batter`, `.Pitcher`, `.Fielder`, `.Runner`, `.Catcher` and `.Player`; each is set only when the event involves them.

The other fields:

- **Teams:** `.Away`, `.Home`, `.BattingTeam`, `.FieldingTeam` (each with `.City`, `.Name`, `.Abbrev`, `.Park`, and from E23.4 `.Color`, `.Crowns`, `.Defending`, `.NewFaces`). `.City` is the first part of the team's name (a sponsor, subsidiary or district: *Forge-Tek* of the *Forge-Tek Smelters*), not a place, so a line that needs a place uses `.Park` ("Welcome to {{.Home.Park}}"). `.Park` is the team's home park (*The Foundry*). `.Color` is a plain word for the team's first colour (*grey*, *sky blue*; the nearest of 24 words in `internal/narration/colours.go`, "" when the colour can't be read), for "nine new faces in Snoozers lavender". `.Crowns` (0-2), `.Defending` (last season's champion) and `.NewFaces` (Hoppered at the last Reveal; game-days 1-3 only) are the team's legacy (E23.4); a person's `.Returned` is true for a player back from the Hopper (`{{.Batter}}` on their `batter_returned` line).
- **The game:** `.Score` (`.Away`, `.Home`, `.Batting`, `.Fielding`, `.Leader`), `.Inning`, `.Half`, `.Outs`. `.Score` is the score after the event; for a home run, after its runs (the engine emits that event before they score).
- **The count:** `.Count` (after the event) and `.CountBefore`.
- **The pitch:** `.Pitch` (`.Kind`, `.Mph`, `.Result`).
- **The batted ball:** `.Zone`, `.ZoneText`, `.HitType`, `.Quality`, `.ExitVelo`, `.LaunchAngle`, `.Distance`.
- **Runs:** `.Runs`, `.RBI`, `.FromBase`, `.ToBase`.
- **Other:** `.Weather` (the weather report), `.Wind` (the wind now, every event: `.Wind.Mph`, `.Wind.Dir` in words, e.g. "out to center"; E10.3), `.Ability`, `.Payload` (custom events), `.Tags`.

**Helpers:**

| Helper | Example |
|---|---|
| `ordinal` | `3` → `3rd` |
| `mph` | `97.4` → `97 mph` |
| `pitchName` | `FourSeam` → `four-seamer` |
| `possessive` | `Jones` → `Jones'` |
| `inningText` | `top 6` → `top of the 6th` |
| `outsText` | `1` → `one away` |
| `posName` | `SS` → `shortstop` |
| `zoneText` | `left_center_gap` → `the left-center gap` |
| `words` | `ground_ball` → `ground ball` |
| `qualityText` | `barrel` → `crushed` |
| `plural` | `2 "run" "runs"` → `2 runs` |

## Tags

The tagger (`narration.NewTagger`, E4.1) computes context tags for every event. It's pure: no randomness, the same game always gives the same tags. A per-game `GameContext` remembers what one event can't show: hits and strikeouts so far, the current plate appearance's batted ball and deciding count, and the score when the plate appearance began.

`situation`, `milestone` and `margin` values are also written into the event's `tags` field (`Tags.ApplyTo`), merged with any tags the engine set.

| Tag | Values | Meaning |
|---|---|---|
| `hit_type` | `grounder`, `liner`, `fly`, `popup` | The batted ball's type. On `ball_in_play` and the rest of that play (`fielded`, `hit`, `out`, `home_run`, `error`, `sacrifice`, runner moves, runs). |
| `quality` | `weak`, `topped`, `under`, `flare`, `solid`, `barrel` | How well it was hit (same events). |
| `direction` | `pull`, `center`, `oppo` | Within 15° of straightaway is center. A right-handed batter pulls to left; switch hitters bat opposite the pitcher's hand. |
| `zone` | the batted-ball zones (`left_center_gap`, `shortstop_hole`, …) | Where it went. |
| `distance_band` | `short` (< 200 ft), `medium` (200–329), `deep` (330–399), `very_deep` (400–439), `moonshot` (≥ 440) | On home runs (until E2b gives every batted ball a distance). |
| `count` | `0-0` … `3-2` | The count before the event. Once a pitch has ended the plate appearance, the rest of it keeps that pitch's count: a strikeout on 1-2 is `1-2`. |
| `count_after` | `0-0` … `3-2` | The count after. Never a walk or strikeout count (absent then). |
| `pa_end` | `walk`, `strikeout` | On a pitch that ends the plate appearance by ball four or strike three, where `count_after` is absent. Lets the pitch line say "Ball four." instead of quoting a 4-0 count. |
| `pitch_kind` | `four_seam`, `sinker`, `cutter`, `slider`, `curve`, `changeup`, `splitter`, `knuckle` | On pitches, and on the strikeout, hit or home run a pitch ended (the pitch before it; E4b.4). Those events also see it as `.Pitch.Kind` and `.Pitch.Mph`. |
| `error_kind` | `fielding`, `throwing` | On an `error` and the events of its play (E4b.3). |
| `outs` / `outs_after` | `0`–`3` | Outs before and after. `outs_after` is right on every event, including an `out`, `sacrifice` or `caught_stealing` whose state still shows the outs before the play (the tagger adds the outs the play made; E4b.2), so `outs_after: ["3"]` marks an inning-ending out. `situation: inning_over` agrees. On a home run, `go_ahead`, `game_tying`, `lead_change` and `walk_off` count the home run's own runs (E4b.4). |
| `runners_on` | `0`–`3` | Runners on base before the event. |
| `half` | `top`, `bottom` | |
| `inning_phase` | `early` (1–3), `middle` (4–6), `late` (7–9), `extras` | |
| `situation` | `bases_empty`, `runners_on`, `risp`, `bases_loaded`, `two_outs`, `two_strikes`, `full_count`, `late_close`, `walkoff_chance`, `rbi_opportunity`, `blowout` | The situation when the event happened. `late_close`: 7th inning or later, within one run. `walkoff_chance`: bottom of the 9th or later, home team not ahead, winning run on base or at the plate. `rbi_opportunity`: a runner in scoring position. `blowout`: a 7+ run margin. |
| `situation` (results) | `inning_over`, `game_tying`, `go_ahead`, `lead_change`, `walk_off` | What the event did. Runs score one at a time, so these land on the `run_scored` that changes who leads. `lead_change` means the other team led when the plate appearance began; `walk_off` is a go-ahead run in the bottom of the 9th or later. |
| `milestone` | `first_hit_of_game`, `team_first_hit`, `player_first_hit`, `third_k_of_inning`, `k_count_5`, `k_count_10`, `k_count_15` | On the `hit`/`home_run` or `strikeout` that reaches it. `k_count_<n>` is the pitcher's n-th strikeout of the game. The story milestones (E4b.5, `milestones.go`), each on exactly one event: `no_hitter_through_6`..`9` and `perfect_game_through_6`..`9` on the `inning_end` of that half when the batting side has no hit (no baserunner); `no_hitter_broken_up` on that side's first hit after; `immaculate_inning` (and `struck_out_the_side`) on the third strikeout of a half-inning, the first only when it took exactly nine pitches; `cycle_watch` on the `plate_appearance_start` of a batter with three distinct hit kinds (single, double, triple, home run), `hit_for_cycle` on the fourth; `multi_hr_game` on a batter's 2nd or later home run; `pitch_count_100` and `pitch_count_125` on the `pitch` that is the pitcher's 100th or 125th; `shutout` on the `game_end` when a team has no runs. |
| `event` | every event type | The event's own type, so colour can be tied to one kind of event: a line for a tense spot belongs on `plate_appearance_start`, not on every pitch (E4b.5). Not copied into the envelope's tags. |
| `half_runs` | `none`, `some`, `big` | On an `inning_end`: no runs in the half, one or two, or three or more. |
| `margin` | `diving`, `close_play`, `close_play_at_plate`, `off_wall`, `infield_fly` | Close plays, from the fielder race (E2b.3): `diving` on a `diving_play` and the `catch` or `fielded` after a dive, `close_play` when the throw to first and the batter arrive together, `off_wall` on a ball played off the wall; from the runner race (E2b.4) `close_play` or `close_play_at_plate` on a close `throw`. The play's hit, out or error carries them too. `infield_fly` waits for E2b.7. |
| `wind` | `dome`, `calm`, `blowing_out`, `blowing_in`, `crosswind`, `strong` | The wind now (E10.1), on every event of a game with the weather hook: `dome` alone under a dome, else its direction (`crosswind` is left to right or right to left), plus `strong` at 15 mph or more. On a `ball_in_play` and the hit or out it ends, the direction is the wind on that ball (E10.3): `blowing_out` or `blowing_in` only with 8 mph or more along its path, and none for grounders or a wind across it. The wind is the only weather: it's always 72 degrees. |
| `flavor_kind` | `hindrance`, `boon`, `action` | On a `flavor_event` (E10.4): what kind of flavor event it is. |
| `flavor_phase` | `start`, `end` | On a `flavor_event`: `end` is the line after a pause. |
| `end_reason` | `regulation`, `walk_off`, `extra_innings` | On `game_end`. |
| `legacy` | `home_defending`, `away_defending`, `home_crowned`, `away_crowned`, `home_new_faces`, `away_new_faces`, `batter_returned` | The teams' history from the setup (E23.4, `domain.Team.Legacy`): on `game_start`, the previous season's champion (`*_defending`) and a team with two crowns (`*_crowned`); on `lineups_announced`, a team Hoppered at the last Reveal, on game-days 1-3 (`*_new_faces`, only when its colour has a word); on `plate_appearance_start`, a batter back from the Hopper on their first plate appearance of the game (`batter_returned`, only when the batting team's colour has a word). Not copied into the envelope's tags. |
| `subtype` | `crowd_roar`, `crowd_frenzy`, `animal_on_field`, `fan_interference`, `power_outage`, `power_restored`, `ability_triggered`, `delay` | Custom events (E8.3). Reserved until custom events exist. |

`narration.TagSchema()` is the source of truth for the values above. The template validator uses it, and a test checks that 1,000 simulated games never produce a tag outside it.

### Adding a tag

Write a `TagFunc` (`func(ev events.Event, prev events.StateSnapshot, gc *GameContext, t Tags)`) and pass it to `NewTagger` (later stories do this for milestones and abilities). Add its key and values to `TagSchema()` and to the table above; a test fails if a schema key is missing here. Tag functions must be pure, and must not depend on map iteration order.
