# Narration style guide

Every line in `content/narration/*.yaml` follows this guide (story E4b.1). The format, filters and template fields are in the plan (§9.3) and the [tagger](../../internal/narration/tagschema.go); this page is about the words.

## The voice

**One neutral broadcaster** (README working assumption 6). There are no named announcers, no catchphrases and no sponsor reads. The lore's broadcast characters and its league AI are never quoted or named.

- Present tense: "Ochoa swings and misses."
- At most 120 characters a line. Short is better: a pitch line is on screen for about a second.
- Say only what the event and its tags say. Don't call a pitch "on the outside corner" unless a tag says so, and don't count runs on a hit line: `run_scored` lines do that.
- Colour lines are second lines, so they must follow any main line for their event without repeating it.

## The world, lightly

The game is set in a world with its own history ([lore.md](../../lore.md)), but the broadcast mostly just calls baseball. The lore is drip-fed, never explained.

- **Welcome, now and then** (about one line in five at most):
  - the Sprawl (the city) and the Accord League;
  - teams' and parks' own names;
  - the Hopper, where new players come from;
  - the weather: it's always 72 degrees, and the wind is the only thing that changes;
  - the strike-zone grid the umpires project over the plate.
- **Hints, not explanations:** a flavor event or ability line may hint at who's behind it ("for a priority customer"), never spell out the world's factions or history.
- **Never:** named broadcast characters, real-world brands, people or teams, and in-jokes only the lore bible explains.

## The persistent league

The same teams play season after season (E23.4, `league.yaml`). Lines may say a team is the defending champion or a two-time champion, that a team has nine new faces, or that a player is back from the Hopper ("now in Snoozers lavender"). State it, never the reason: no "because they won three titles", no word on what the Hopper is or why it called. "The Hopper" and "capsules" are fine as colour.

## Article IX: how the league works

- Nine players a side: no bench, no bullpen, no managers. The pitcher pitches the whole game, and bats.
- So never mention a reliever, a pinch hitter, a mound visit, warming up in the pen, or a manager's decision. A climbing pitch count is fair game: nobody is coming to take the ball.
- Players decide for themselves ("takes off for second"), never because someone sent them.

## Things that don't happen

- **No injuries** (assumption 7). A hit-by-pitch is shaken off and never hurts.
- **No rain, no heat, no cold** (assumptions 11 and 12). It's always 72 degrees; only the wind changes.
- **Nobody gets hurt** in a flavor event either: it's PG, and the world's slapstick never leaves a mark.

## Players

**No gendered pronouns.** Generated players have no recorded gender, so use their names (`{{.Batter.Last}}`) or "they". Never "he", "she", "him", "his" or "her".

## Checked by tests

`internal/narration/coverage_test.go` fails on:
- a gendered pronoun in any line;
- the deny-list: `bullpen`, `reliever`, `pinch hit`, `rain` (the word), `injur`;
- a key below its minimum number of lines.

The validator (E4.2) checks every template renders against its event.
