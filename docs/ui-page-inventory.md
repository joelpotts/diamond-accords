# UI page inventory

A list of every page in the current frontend and the features on each one, as a starting point for the UI redesign.

---

## Every page (app shell)

The frame around every page.

- **Site title** "Baseball Sim" with the diamond mark, which links to the Live page.
- **Main navigation:** Live, Schedule, Standings, Leaders, Offseason, History, Admin (one row at 1280 px, even with the live status showing). On phones it scrolls sideways under the title row.
- **Theme picker:** one colour theme per corpo (Accord Arcade, OmniDyne, Synthexa, NovaCast, Aurelian, Gulp, Helios), remembered in the browser.
- **Footer:** the chosen theme's corpo name and slogan, then the current season's sky ("Sky: Warning-Light Red" with a small swatch) when the season has one (E23.3).
- **Connection status:** shows Live, Connecting… or Reconnecting… for the live feed.
- **Skip to content link** for keyboard users.
- **Browser tab title** in the form "Page · Baseball Sim".
- Pages not yet redesigned keep their earlier look inside the themed header and footer.

---

## Live (`/`) — redesigned

The home page. It shows every game in the current round at a glance.

- **Title and summary:** "Live" with a line such as "6 games · 5 in progress · 1 final".
- **Sort games:** schedule order, closest games first, or latest inning first. Only shown while games are live; remembered.
- **"Around the League" ticker:** recent big plays from every game, in a sideways scroller.
  - Each card shows the score and inning (or FINAL) and the play's text. Plays triggered by an ability get an ability label.
  - The biggest plays get a stronger frame.
  - Clicking a card opens that game.
  - "More highlights (n)" / "Fewer highlights" shows or hides older plays.
  - Mute/unmute screen-reader announcements.
- **Game cards:** a grid (three across on desktop, one on phones).
  - Status (LIVE, FINAL or UP NEXT) and inning; both teams with full names, the leader in full colour.
  - Count, outs and bases; the current batter and pitcher, with the pitcher's pitch count.
  - The latest two lines of play-by-play.
  - A card's frame changes colour for a few seconds when a big play happens (no animation).
  - Final games show a "Box score / Replay" button.
  - Clicking a card opens the game.
- **Between game-days:**
  - The next-up banner: a countdown to the next game-day, with its matchups (team badges) and start times.
  - The ticker.
  - The final scores from the round just played.
- **Empty state:** "No games right now", with a View schedule button and a link to Admin.
- **Weekend banner** (E23.1, from `GET /cycle`), above everything else: after the close "The season is over." with "The Audit: Saturday at 00:00 UTC."; once the Audit or the Reveal is out, "The Audit is in." / "The Reveal is out." with a "Go to the Offseason" button. Nothing while a season runs.

---

## Game (`/games/:id`) — redesigned

One game, live or final.

- **Back link:** "← Back" to where they came from, or "← Schedule" on a direct visit. While the game is on, the connection status.
- **Header panel:** the status tag ("Final · 10 innings", "Live · Bot 6th", "Scheduled", "Stopped"), the game-day, "Watch replay" once it's over; both teams (badge, name linking to the team page, away or home, score; the winner or leader in full colour). Final: the winning and losing pitchers' lines and the home runs. Live: the inning, count, outs and bases. Then the line score (runs per inning, R H E; innings a team scored in are highlighted; the half being played is outlined).
- **Play-by-play:** half-innings newest first, each with the runs scored and the score; big moments (home runs, the final out) framed, "Run scores" and custom events tagged. Key plays (each at-bat's result) or All pitches (`?plays=all`). Every inning of the game, one at a time: an inning strip (‹, the innings, ›) picks it (`?inning=`); unset, it follows the latest inning. A screen-reader button (shown on keyboard focus) mutes the announcements.
- **Box score** (`?tab=box`): one team at a time (`?box=home`): batters with AB R H RBI BB SO and the totals ("So far" while live), notes (doubles, triples, home runs, steals, errors), and the pitcher's line with W or L.
- **Spray chart** (`?tab=spray`): every ball in play, colour by result and shape by contact, faded when the distance is estimated; team and batter filters; a table of balls in play.
- **While live:** the batter and the pitcher (name, position, hand, batting order or pitch count, abilities, today's and the season's line, rating bars).
- **Before the first pitch:** the lineups.
- **Layout:** on wide screens the play-by-play sits beside the box score or spray chart; on phones and tablets, tabs show one section at a time.
- **"Reading this page":** a glossary, folded away behind "Show all" until opened.
- **States:** loading, a failed or stopped-early notice, and "Game not found".

---

## Replay (`/games/:id/replay`) — redesigned

Plays a game back from the start.

- **Header:** a Replay tag and the matchup ("SNK at NCK" on phones), with "Game page →".
- **Controls:** Play/Pause; speed (1×, 2×, 5×, 10×); "Jump to" the start, any half-inning or the end; "Shortcuts" (Space to play or pause, arrows for the previous or next play, Shift+arrows for the previous or next half-inning). A block per half-inning (played, being played, still to come; a diamond where a run scored so far) that jumps there on click, the position slider and "Play n of N · Bottom 9th". For games still in progress: "Back to live", or "Caught up, Go live →". The position and speed are kept in the URL (`?seq=&speed=`).
- **Scoreboard at the replay position:** both teams and the score, the inning, count, outs and bases, and the line score.
- **Matchup:** the batter and the pitcher (as on the Game page), with today's lines tallied from the plays so far.
- **Play-by-play:** led by the current play ("Now · Play n"), then as on the Game page (Key plays or All pitches, one inning at a time). Announcements stop at 5× and above.
- **Box score so far:** tallied from the plays up to the replay position ("So far" totals), the whole game at the end. **Spray chart:** the balls in play so far.
- **Layout:** three columns on wide screens (matchup, play-by-play, box score or spray chart); below that, tabs (`?tab=plays|matchup|box|spray`).
- **"Reading this page":** a glossary, folded away behind "Show all" until opened.

---

## Schedule (`/schedule`) — redesigned

Every game in a season, browsed by game-day or by team.

- **Title and summary:** "Schedule" with a line such as "114 game-days · 10 games each · 5 played".
- **Season picker** (when there is more than one season).
- **View toggle:** "By game-day" or "By team"; the choice is in the URL (`?view=`).
- **By game-day** (`?gameDay=`, opening on the current game-day):
  - A row of game-day buttons, as many as fit, kept around the chosen day, with Previous and Next. Each shows whether the day is played, current or upcoming (with a key), and a "Go to" select reaches any day.
  - "Game-day X of N" with a line such as "Fri 6:10 PM · 10 games, all final · 1 went extra" or "· 2 live".
  - **A card per game:** a tag (Final, Final · 10 for extras, Live, Scheduled, Not played), both teams with badge, full name and score (the winner in bold). Final games link to the box score and the replay; live games to the game ("Watch live"); upcoming games show the first pitch and link to the matchup. Live days refresh every 30 seconds.
- **By team** (`?team=`):
  - Every team's badge to pick from.
  - A header with the team's badge, name, home park, and its record, home record, away record and streak.
  - **The whole season** as a grid of cells: game-day, home (vs) or away (@) and the opponent, then the result ("W 6-3") or the first pitch. The next game is framed and marked NEXT; extras are marked F/10. Each cell links to the game, with "Next: game-day 6, at RRN · 6:20 PM" above.

---

## Standings (`/standings`) — redesigned

The full league table, one league at a time.

- **Title and summary:** "Standings" with a line such as "2 leagues · 4 divisions · 20 teams · 24 games played".
- **Season picker** (when there is more than one season).
- **League tabs:** one league shows at a time; the choice is in the URL (`?league=`).
- **A panel per division:** the league and division name, and who leads by how many games (or "Tied at the top").
- **Large screens:** a table with Rank, Team (badge and full name), Wins, Losses, Win % (with a bar), Games back, Runs scored, Runs allowed, Run differential (with a bar either side of zero), Streak (tag) and Last 10 (squares, oldest on the left, and the record). The leader's row is highlighted. Click any column header to sort; the rank stays the standing. The whole row links to the team page. After the team name: the crowns (one small crown each, none for 0) and the team ability tag (its description on hover, focus or tap); the row's accessible name includes them (E23.3).
- **Phones and tablets:** one row per team (rank, badge, name, games back, W-L); the crowns and team ability sit in the name line (wrapping under a long name); tapping opens Win %, Games back, Streak, Runs scored, Runs allowed, Run diff., the last 10, the team ability's description and a Team page link. One row opens at a time.
- **"Reading the standings":** what every column means, folded away behind "Show all" until opened.

---

## Leaders (`/leaders`) — redesigned

The season's top players in each stat.

- **Title and summary:** "Leaders" with "The top 10 in every category · 24 games played".
- **Season picker** (when there is more than one season).
- **Batting and Pitching:** the choice is in the URL (`?tab=`).
- **A featured category** (`?stat=`; Home runs or ERA by default): its name, code, "Qualified players only" and "Lower is better" tags where they apply, and what it measures. The leader sits in a spotlight (team badge, name, team, value, and "Ahead of …" or "Tied for first with …"); ranks 2 to 10 follow with a bar against the leader. Shared ranks show a T (T2). "Full leaderboard" (`?full=1`) lists the top 50, and "Top 10 only" goes back.
- **Large screens:** a card per category of the tab (leader and the next two, "Top 10 →" to feature it, "Showing above" on the featured one).
- **Phones:** the categories as chips with their codes (AVG, OBP, …) to pick the featured one.
- **"Reading the leaderboard":** what each category means, plus Qualified players and Ties; the featured one is highlighted. Folded away behind "Show all" until opened.
- **Player names** in the featured category link to the player page.

---

## Offseason (`/offseason`) — redesigned (E23.1)

Saturday's Audit and Sunday's Reveal for the whole league, built from the design-system components (no design of its own yet).

- **Title and summary:** "Offseason" with "Season 2 · The Reveal: Sunday at 12:00 UTC" before the Reveal, "Season 2 · THE ACCORDS ARE OBSERVED." after. **Season picker** of the completed seasons (`?season=`); by default the latest season with an Audit.
- **Audit / Reveal** toggle (`?view=`), only once the Reveal is out; the Reveal is the default then.
- **Audit:** Results (champion, runner-up and last place: badge, W-L, crowns as crown icons and text; the champion's crown line, with "Third crown. The Hopper calls." on a third), Categories (the eight awards: award, category, a Goofy tag, the winner, the value), Verdicts (plaintiff vs defendant, stakes, series, Upheld or Dismissed), Candidates (a card per team in standings order: rank, "Known for: …", the three candidates; a team the Hopper calls shows "Third crown. The Hopper calls.").
- **Reveal:** next season's sky (a swatch and "Next season's sky: …"), then a card per team from last place to the champion: Custom and Prototype gear first (rarity tag and "A CUSTOM PIECE: …"), the item ("Drawn from: …" and a line per change), the Settlement, Standard gear lines, the team ability for next season; a team the Hopper takes reads "No item this week. The Hopper calls.". **The Hopper** last: the nine who left and the nine who arrived, "From the Hopper" tags and "FROM THE HOPPER: … last seen with the … in Season N." lines.
- **Empty state:** "No offseason yet", with the Audit's time when the cycle knows it.
- No glossary and no tooltips on lore terms; names link to player, team and gear pages.

---

## History (`/history`) — redesigned (E23.2)

The league's past in one place, built from the design-system components (no design of its own yet).

- **Title and summary:** "History" with "6 seasons · 1 Hopper reset". Only seasons whose Audit is out.
- **Champions:** a row per season, newest first: Season N, the champion (badge, name linking to the team in that season, W-L, its crowns after the close), the runner-up, last place, and the sky the champion chose (a swatch and its name, once the Reveal announced it; "–" before). A season whose Reveal sent a team to the Hopper has a "Hopper: <team>" tag. Phones: a card per season.
- **Teams:** every team's titles, crowns, all-time W-L (and %), seasons, last places and its Hopper seasons ("Season 3" tags). The headers sort it (titles, most first, by default). Phones: a row per team (crowns, titles) that opens to the rest and a Team page link.
- **Records:** seven tiles (best and worst record, most titles, most last-place finishes, most runs and fewest runs allowed in a season, biggest title margin), each with its team and, for one season's record, the season.
- **The Hopper:** one line per reset, newest first ("Season 3: Barcelona Comets · 2 returns", linking to the team's History tab), then "In the Hopper: 17".
- **Empty league:** "No seasons completed yet", with a link to the standings.
- No glossary and no tooltips on lore terms.

---

## Team (`/teams/:id`)

One team's identity, lineup and season stats. Redesigned to the Diamond Accords design (themed).

- **Header panel:** the team code on the team's colour, the name with its crowns beside it, the team ability tags, league and division (links to that league's standings) and home park; tiles for the win-loss record, division place, current streak (from the standings), run differential, Titles and All-time record (the last two full width on phones).
- **Lineup, Stats and History views** (`?tab=`), and the **season picker** (`?season=`, shown when there is more than one season).
- **Lineup view:**
  - **On the mound:** the team's pitcher: batting-order slot and position, name (links to the player page), hands and place in the order, Overall, Pitching and Batting rating bars against the league average, ability tags, the repertoire with each pitch's grade, and season tiles (W-L, ERA, SO, IP, WHIP, BB).
  - **Batting order:** the nine as cards (order, position, name, hands, Overall, Batting/Power/Running/Fielding bars, ability tags whose descriptions open on hover, focus or tap). On phones, a row per player that opens to the ratings, each ability's description and a Player page link.
  - **Sort** (`?sort=`): batting order, or best first by Overall, Batting, Power, Running or Fielding.
- **Stats view:**
  - **Batting:** a table in batting order (H, HR, RBI, R, SB, BB, AVG, OBP, OPS) with the team's totals; on phones, rows with AVG and OPS that open to the rest.
  - **Pitching:** the pitcher's season as tiles (W-L, ERA, WHIP, IP, SO, BB, H, ER, HR).
- **History view** (E23.3): every Reveal the team was in, newest first: a card per season ("Season 3 · 1st · 68-46", a Champion tag), then what it got in the Offseason page's wording (rare gear, the item and its changes, the Settlement, Standard gear, the team ability); a Hopper reset reads "Third crown. The Hopper calls." and "Nine new faces for the …". Read only when the tab opens; grey blocks while loading; "No offseason changes yet." when empty. No glossary on this view.
- **Reading this page:** a glossary for the Lineup and Stats views, folded away behind "Show all" until opened.
- **Loading, errors and not found:** a loading line, an error with Retry, and a themed "Team not found" panel.

---

## Player (`/players/:id`)

One player's profile and season (redesigned).

- **Back link:** "← Back" to where they came from, or "← Leaders" on a direct visit. **Season picker** when there is more than one season.
- **Header:** the position name and code with Overall on the team's colour; name with nickname; team badge and link ("In the Hopper" instead for a player in the Hopper's pool), positions, bats/throws; four season tiles (AVG, OPS, H, SB for batters; ERA, SO, W-L, WHIP for pitchers).
- **Ratings:** one row per visible rating (a pitcher's Pitching second): what it covers, a bar against the league average of 50, a verdict (Great … Poor) and the number. No radar chart any more.
- **Repertoire** (pitchers only): each pitch with what it is, a bar, verdict and grade.
- **Abilities:** count, then each ability's name, when it applies (At bat, Pitching, Fielding, Baserunning) and description; beside the ratings, or in their own row of boxes on wider screens when there are more than 4 (7 for a pitcher). "No special abilities" when none.
- **History** (E23.3): one line per offseason change, gear move and Hopper event, oldest first ("Season 2: Remedial Batting Clinic, Contact +5", "Season 2: Capsule Gift, forgets Night Owl", "Season 1: entered the Hopper from the …", "Season 2: back from the Hopper with the …"); gear lines link to the piece. Not shown when there is nothing to list.
- **Season stats:** rate tiles (AVG/OBP/SLG/OPS or ERA/WHIP/K9/W-L) and count tiles, with games and plate appearances (or starts and innings). Pitchers show pitching first.
- **Game log:** cards (game day, result, home/away and opponent badge, the line and chips for extra events); good games are highlighted and poor ones dimmed. A form line ("Last 10: 15 for 35 (.429) · 3-game hit streak"). Pitchers switch between Pitching and Batting (`?log=`). "Load more" for older games.
- **"Reading this page":** a glossary of the terms, folded away behind "Show all" until opened.
- **Loading and errors:** a loading line, an error message with Retry, and "Player not found".

---

## Admin (`/admin`)

Tools for running the league. Most of the page needs an admin token.

- **Admin token:**
  - Enter the token once; it's checked with the server and kept only for this browser tab.
  - "Forget token" removes it.
- **Exhibition:**
  - Start a one-off game: pick the away and home teams, an optional seed, and a mode: Live (paced) or Fast.
  - Once it starts, there are links to watch it or go to the Live Board.
- **Live games:** every game currently running, with its score, inning, id and status, and a "Watch" link. You can see this without the token.
- **Season status:**
  - Choose a season.
  - See its status, current game-day, next start time, games final, games running (live vs. fast), games waiting or behind, failed games, and pace.
- **Season controls:**
  - Start, Pause and Resume.
  - Set the pace multiplier.
  - Fast-forward through a given game-day, or through the whole season.
- **Failed games:** a list of games that broke, with the reason and a button to re-run each one.
- **New season:**
  - Create a season by setting the number of teams, leagues, divisions per league, games per team, slot length in minutes, start time (UTC), and an optional name and seed.
  - Choose rest days with no games.

---

## Not found (any unknown URL)

- A "not found" message with a link back to the Live Board.
- Missing teams, players and games show their own version of the message.
