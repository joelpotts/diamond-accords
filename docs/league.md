# League and season config

A season's shape lives in one validated config (`internal/league`, E11.1). The schedule generator (E11.2), slot assignment (E11.3) and the scheduler (E11.4) read it, and the stored copy is the truth for that season, so editing a file never changes a season that exists.

## The config

`config/season.default.yaml` is the full season: 20 teams, 2 leagues of 2 divisions, 114 games each, 1,140 games over 114 game-days, 10 games a game-day. A game-day is one hour, round the clock, **Monday to Friday**: Saturday and Sunday (UTC) are rest days with no games. Monday 00:00 to the next Monday 00:00 has 120 playing slots, so 6 are spare at the end of Friday, and the season never spills into a weekend or the next week. All games of a game-day start together, on the hour. `config/season.dev.yaml` is a small one for local work: 6 teams, 2 leagues of 1 division, 20 games each, a two-minute slot. Both are embedded; `league.Default()` and `league.Dev()` load them. A season gives only what it changes (`cfg.Merge(yaml-or-json)`); unknown keys are errors.

| Key | Default | |
|---|---|---|
| `name`, `seed`, `startsAt` | | the season's name, its seed (a number or a string: seeds go up to 2^64−1) and when it starts (RFC 3339, stored in UTC) |
| `teams`, `leagues`, `divisionsPerLeague` | 20, 2, 2 | `teams` must divide evenly among the divisions |
| `gamesPerTeam` | 114 | `teams × gamesPerTeam` must be even |
| `seasonDuration`, `slotLength` | 168h, 1h | a slot is one game-day; every game of it starts at the slot start. `startsAt` must be on a slot boundary (multiples of `slotLength` after midnight UTC) of a playing day |
| `restDays` | saturday, sunday | UTC weekdays with no game-days (a list of names; empty for dev). A slot that starts on a rest day is skipped; not all seven; no repeats |
| `paceMultiplier` | 1 | 1 is live pace, 0 is fast mode |
| `seriesLength` | [2, 4] | fewest and most games in a series |
| `opponentWeights` | 4, 2, 1 | division, league, interleague; none negative, not all zero |
| `maxConcurrentGames` | 10 | passed to the runner manager |
| `qualifyPAPerGame`, `qualifyOutsPerGame` | 3.1, 3 | leaders: plate appearances and outs per team game a player needs to rank in rate stats (E12.1) |
| `ruleset` | 9 innings, infield fly | no designated hitter (the pitcher bats); the automatic runner is off |
| `events` | `config/events.yaml` | the wind and flavor events ([flavor.md](flavor.md#global-events-config-e105)); a season changes single values |

Durations are strings (`"1h"`, `"5m30s"`). `Validate()` reports every problem, naming the key (`teams (31) not divisible by leagues×divisions (4)`); it also refuses a season whose game-days do not fit in the playing slots (`114 game-days, but only 100 playing slots ...`). `Warnings()` lists what doesn't stop a season, such as a paced game (about 15 minutes at pace 1) being longer than the slot.

## Derived values

- `TotalGames()` = teams × gamesPerTeam / 2.
- `GameDays()` = gamesPerTeam with an even number of teams; with an odd number one team sits out each day, so `ceil(total / floor(teams/2))`.
- `SlotStarts()` is the start of every playing slot: one every `slotLength` from `startsAt` until the duration is up, leaving out slots that start on a rest day. `Slots()` is how many there are (120 by default), `BufferSlots()` = `Slots() − GameDays()`: spare slots after the last game-day, never scheduled (there is no rain, so no make-ups).
- `SlotTime(n)` is when game-day `n` (1-based) starts: `SlotStarts()[n-1]`. It is the same for every game of the game-day (E11.3 uses it).
- `EndsAt()` = startsAt + seasonDuration.

## The persistent league (E16.2)

The persistent league (M5) is the same 20 teams, season after season, written down in `config/league.yaml` (`LEAGUE_CONFIG_PATH`; [generation.md](generation.md#the-persistent-league-file) has the format and rules). The server loads and validates the file at start, then, right after opening the database, runs `league.Boot`:

- **An empty database** (no `league_meta` row and no teams): the league is seeded from the file in one transaction, `league_meta.source = 'file'`, and `config_hash` is the SHA-256 of the file's bytes. The file itself isn't stored: it names sponsors, which stay out of the database. Log: `league ready mode=seeded`.
- **A database seeded from a file:** the file is compared with the stored league. **Cosmetic edits** are applied and logged one per line (`league file change applied change="team glamwave-sequins: name \"Sequins\" → \"Supermodels\""`): league and division names, a team's prefix, mascot, abbreviation, colours and park name. **Structural edits** stop the server with every difference listed: the seed, adding or removing a team, moving a team to another division or league, a different number of leagues or divisions, or a park name whose `fits` don't include the stored park's wind profile (physics never change after seeding). When the file's hash matches `config_hash`, nothing is written, but the structure is still checked. Log: `league ready mode=file changes=N`.
- **A random league** (`cmd/seed --teams`: `make demo`, `make season`, an older `data/baseball.db`): left alone. Log: `league ready mode=random persistent=false`; the weekly cycle (E16.4) won't run.

`make seed-league` (`cmd/seed --league config/league.yaml`) does the same by hand, and refuses a random league unless `--reset` replaces it. `cmd/seed --teams` refuses a file league unless `--reset`.

Because the server now seeds an empty database itself, start a fresh demo or season database with `cmd/seed --teams` **before** the server (the Make targets already do), or use `--reset`.

## The weekly cycle (E16.4)

On the persistent league the server runs the week by itself (`league.Cycle`, next to the E11.4 scheduler). Default times, UTC (`config/cycle.default.yaml`, `CYCLE_CONFIG_PATH`):

```
Mon 00:00 ─────────────── Fri ~18:00 │ Fri → Sat 00:00 │ Sat 00:00 │ Sun 12:00  │ Mon 00:00
Season N: 114 game-days, hourly      │ quiet           │ the Audit │ the Reveal │ Season N+1
```

**States and steps.** `league_meta.cycle_state` and `cycle_season_id` say where the league is; each step moves it on in **one write transaction**: the claim (a compare-and-set on the state and season, so a step that lost a race is a no-op), the step's work and hooks, and a `done` row in `cycle_steps`.

| From | Step | To | Due | What runs |
|---|---|---|---|---|
| (none) | `first_season` | `running` (S1) | at once, on a file league with no season | `CreateNextSeasonTx` (N = 1), status `running`, `Steps.NewSeason` |
| `running` | `close` | `closed` | the season is `completed` | `Steps.Close` ([closing a season](#closing-a-season-e182); `ErrSeasonNotOver` = not yet), `seasons.closed_at` = its CloseAt |
| `closed` | `audit` | `audited` | AuditAt | `Steps.Audit` (E18.4) |
| `audited` | `reveal` | `revealed` | RevealAt | `Steps.Reveal` (E19.6) |
| `revealed` | `next_season` | `running` (N+1) | NextSeasonAt | `CreateNextSeasonTx` (N+1, starting at season N's start + period), status `running`, `Steps.NewSeason` (E21.1, E21.3) |

A nil step does nothing and the cycle moves on, so until E18.2, E18.4, E19.6, E21.1 and E21.3 land a league already runs week after week with new seasons. Steps get a `StepContext`: the transaction, the season, the league seed and `At` (the due time, never the wall clock), and must be deterministic (named streams of the season seed only).

**The config.** `anchor` (a Monday 00:00, or `now`: the current slot at first boot), `period` (168h), `auditAfter` (120h: Saturday 00:00), `revealAfter` (156h: Sunday 12:00), and `season` (overrides on `config/season.default.yaml` for every season). The server validates it at start against the league's shape: `0 < auditAfter < revealAfter < period`, the season valid at the anchor (a playing slot boundary), its last game-day over by the Audit, and `seasonDuration ≤ period`; every problem is named. For a season starting Monday 2026-12-14: close at Friday 18:00, Audit Saturday 2026-12-19 00:00, Reveal Sunday 12:00, next season Monday 2026-12-21.

**Season 1** starts at the latest `anchor + k × period` whose Audit is still ahead: booting on a Wednesday starts this week's season (its past game-days catch up in fast mode), on a Saturday next Monday's.

**Close waits for the games, not the clock:** it runs once the scheduler has completed the season (failed games don't block it). The Audit, Reveal and next season wait for their times. A paused season delays the whole weekend.

**Crashes and outages.** Nothing that matters is in memory: a crash mid-step rolls its transaction back and the next tick runs it again. Each season starts at the previous start + period, never "the next Monday after now", so an outage never skips a season: the scheduler catches up the games and the cycle catches up step by step (at most 5 steps per tick).

**Failures.** A step that returns an error (or panics) is rolled back; a `failed` row records the attempt and the error, the failure is logged, and the step is retried after 1, 2, 4, 8, 16, 32 minutes, then hourly. Nothing else moves while a step is failing. E16.5 shows this in the admin panel.

**On the persistent league the cycle owns seasons:** `POST /admin/seasons` is 409 `cycle_managed` and `cmd/season` refuses. Pause, resume, pace, fast-forward and force-run still work on cycle seasons. Once a season is closed its standings are final: replaying one of its failed games is 409 `season_closed`. On a random league there is no cycle and everything works as before.

**The dev cycle** (E16.5, `config/cycle.dev.yaml`): a week in half an hour on the 6-team dev league. 10 game-days of 2 minutes at pace 0.1 (about 1.5 minutes a game), the Audit 4 minutes after the last game-day ends (24 minutes in), the Reveal at 27 and the next season at 30. `make cycle` (`PORT`, `CYCLE_DB` default `data/cycle.db`, `NEW=0` keeps it) runs it with the server and the UI, `APP_ENV=dev`; the server seeds the database itself.

**Admin controls** (`/admin`, "League cycle"; [api.md](api.md#the-weekly-cycle-e165)): the season, state, the week's times in UTC and local time, the next step and what it waits for, a failing step with its error and a **Retry now** button (any environment; only when the step is due, so it never skips time), the last 20 steps, and in dev an **Advance** button: it fast-forwards a running season's games, or runs the next step now. Advancing moves only times, never results: seeds come from season numbers.

`/readyz` has a `cycle` check (the loop ticked within three polls) on the persistent league. `Cycle.Status` and `Cycle.SealedUntil` are for E16.5's admin panel and E17.1's sealed stats; `GET /cycle` (E23.1) serves the state, season and step times publicly for the Offseason page and the Live page's weekend banner.

## Closing a season (E18.2)

The cycle's close step (`league.CloseDeps{Sky}.Step()`, wired in `cmd/server`) locks a completed season's final standings in the cycle's transaction. `league.CloseSeasonTx` does the work on the caller's queries; `league.CloseSeason` wraps it in its own write transaction for tools and tests (never call it inside another transaction: SQLite's single writer would wait forever).

- **The champion is the best record at the close.** No postseason. Every team on the season's rosters is ranked league-wide (`league.FinalOrder`, pure): win percentage (a team that finished no game is 0-0, .000), then head-to-head among the tied teams (again on every smaller tied group), then the **COMMISSIONER coin flip**: `standings.CoinFlip(seasonSeed)` orders the teams head-to-head can't separate by `rng.Hash64(seasonSeed, "commissioner-coin", teamID)`, lowest first. Run differential is never a tiebreaker (it's sealed). Rank 1 is the champion, 2 the runner-up, the last rank last place; a season needs at least 3 teams (`ErrTooFewTeams`).
- **`season_results`** gets one row per team, written once: rank, W, L, the champion / runner-up / last-place flags, `tiebreak` (`head_to_head`, `coin_flip`, or NULL for a record of its own) and the team's crowns after the season.
- **Crowns and titles:** the champion's `teams.crowns` goes up by one (the Hopper, E22.1, resets it after a third). All-time titles aren't stored: they're the team's champion rows in `season_results` (`store.TeamHonours`).
- **Next season's sky:** `league.PickSky` takes one of the champion's own colours (`rng.Hash64(seasonSeed, "sky", championID) % len(colours)`) and the nearest named colour in `content/sky/colors.yaml` (squared RGB distance, first in file order on a tie). It's stored on the closed season (`sky_name`, `sky_hex`); the Reveal (E19.6) announces it. Public copy never says why the champion picks the sky.
- **Only a completed season closes:** with a game still `scheduled` or `in_progress` the close returns `ErrSeasonNotOver` and writes nothing; the cycle retries on its next tick. Failed and aborted games don't count (as all season); the close logs how many there were, with the champion, runner-up, last place and the tiebreaks used.
- **Once and for all:** a season that already has results returns nil and changes nothing, so a rerun can't count a crown twice. After the close `closed_at` is set and a failed game of the season can't be replayed (409 `season_closed`), so the results never change.
- **Readers** for later stories (`internal/store/results.go`): `SeasonResults` (by rank; `ErrNotFound` before the close), `SeasonClose` (closed at, sky), `TeamHonours` (crowns and titles) and `PreviousSeasonPlaces` (last season's champion, runner-up and last place, for E21.4 and E21.5). Nothing is public yet: the Audit (E18.4) publishes the results.

**Worked example** (season seed 42): Helios, OmniDyne and Gulp finish 72-42. Head-to-head, Helios–OmniDyne 7-5, Helios–Gulp 6-6, OmniDyne–Gulp 8-4: Helios and OmniDyne are 13-11 among the three, Gulp 10-14, so Gulp is 3rd; then Helios beats OmniDyne 7-5 on their own games: **Helios champion, OmniDyne runner-up**, all three `head_to_head`. At the bottom Sanitron and Petronix finish 41-73 and split 6-6: the coin. Sanitron's hash (`0x51a3074d5660e2fb`) is lower than Petronix's (`0xc3f5d1fa0b1c86bc`), so **Petronix is last**, both `coin_flip`. Helios's colours `#FFC400`, `#1A1A1A` give index 0, and the nearest named colour to `#FFC400` is **Hazard Tape Yellow** (`#F7D117`).

**Sky colours** (`content/sky/colors.yaml`, loaded by `league.LoadSkyColors` at server start; a broken file stops it): `colors:`, a list of `{ name, hex }`. Names are 3-30 characters and unique (ignoring case), `hex` is `#RRGGBB` in upper case and unique, and there are at least 12. Every problem is reported with the entry's number and name.

## Sealed stats (E17.1)

A persistent-league season's **cumulative** numbers are sealed until its Audit: the cycle creates every season with `seasons.stats_sealed = 1` and `unseals_at` = its Audit time, and the Audit step lifts the seal (`store.UnsealSeasonStats`, in the Audit's transaction). Only the clockless Audit unseals, so a late Audit never reveals early. Admin, tool and random-league seasons are never sealed.

- **Sealed** in the public API: leaders (`rows: []`), team and player season lines, a team's `stats`, RS/RA and the run differential in the standings, and a player's game log for the season.
- **Visible** all season: standings W, L, PCT, GB, streak and last 10, head-to-head records (E17.2), results and the schedule, and every game's box score, line score, play-by-play and replay.
- **Dev toggle:** in `APP_ENV=dev` the admin panel's Season section can seal or unseal any season's stats (`PUT /admin/seasons/{id}/seal`, [api.md](api.md)) to check the sealed pages mid-season. It changes only `stats_sealed`; the Audit still unseals as usual.

**Tiebreaks** (E17.2): the standings order is win percentage, then head-to-head among the tied teams, then team id (a seeded coin flip at the close, E18.2); the run differential never decides anything, so the order can't leak it. The rule and a worked example are in [stats.md](stats.md#standings-order-e172).
- **What the pages show** (E17.3): a sealed notice, "THE LEDGER IS SEALED." and "… sealed until the Audit. It opens Saturday at 00:00 UTC." (the planned Audit, only while it is ahead), where the numbers would be: the Team page's Stats tab, the pitcher card ("Sealed until the Audit.") and a run differential tile reading "Sealed"; the Player page's season lines and game log; the whole Leaders page, which then makes no `/leaders` request; and under the Standings title, which then shows **wins and losses only** (decided 2026-12-02): rank, team, W and L, no PCT, GB, streak, last 10, runs, division summary or leader highlight, phone rows that link to the team instead of opening, and only the W · L and H2H glossary entries. The head-to-head matrix stays. The API still returns PCT, GB, streak and last 10 (they follow from public results); the page just doesn't show them. Pages read the seal from the API (`sealed`, `statsSealed`), never from dates. The Player page's **Career** tables (by season and team, from `GET /players/{id}`'s `career`, unsealed seasons only) and the Live Game and Replay cards' **Last season** box (the season before the game's) stay useful all week.
- **Nothing is computed differently:** end-of-game lines and the summary tables are written as usual, and the store returns them (the Audit reads them). Only four handlers branch on the seal. Past seasons are public for good once their Audit has run.

## Structure

`league.LoadStructure` reads the stored leagues, divisions and teams (the teams table is what the standings pages show), and `Structure.Check(cfg)` says whether it has the shape the config asks for. `league.Assign(teamIDs, cfg)` lays out teams the config's way, deterministically: sorted by ID, the first `teams / divisions` in the first division, and so on. It fails with a clear error when there are too few teams.

## Creating a season

`league.CreateSeason(ctx, store, cfg, opts)` validates the config, checks the stored structure against it, and then in one write transaction:

1. inserts the `seasons` row, status `draft`, with the fully resolved config as JSON (`GetSeason` and `LoadConfig` read it back), and an id like `2026-S1`;
2. copies each team's nine roster entries and its fixed lineup from `opts.RosterFrom` (default `exhibition`, the season `cmd/seed` fills);
3. runs `opts.Scheduler`, if there is one, in the same transaction. `league.ScheduleWith(schedule.Games, logger)` is the real one: it generates the games (E11.2), gives them IDs, start times and seeds and stores them (E11.3), moves the season to `scheduled` and logs the schedule report.
4. files the season's Grievances when `opts.Stakes` is set ([Grievances](#grievances-e211)).

A failure anywhere leaves nothing behind. Statuses are `draft`, `scheduled`, `running`, `paused`, `completed` (`league.SetStatus`; the lifecycle is E11.7's). The public part of a season's config (`teams`, `gamesPerTeam`, `slotLength`, `ruleset`) is what `GET /seasons/{id}` shows ([api.md](api.md#league-pages-e126)).

## Numbered seasons (E16.3)

The persistent league's seasons are numbered: season *N* has ID `S<N>` (`S1`, `S12`), name `Season N`, `seasons.number = N` and `previous_season_id` pointing at season *N−1*. Game IDs follow as before (`S3-G0001`). Random-league seasons (`cmd/seed --teams`, `cmd/season`, `POST /admin/seasons`) keep `<year>-S<n>` and have no number. `GET /seasons` shows `number` on numbered seasons only; the link stays internal.

**Seeds.** Season *N*'s seed is `league.SeasonSeed(leagueSeed, N)` = `rng.Hash64(leagueSeed, "season", N)`. It is the season config's `seed`, so the schedule and every game's seed (`GameSeed(seasonSeed, gameID)`) come from it. For the league seed 20261130 (`config/league.yaml`):

| N | ID | Seed |
|---|---|---|
| 1 | S1 | 9753653949138151012 |
| 2 | S2 | 1675839773551203092 |
| 3 | S3 | 18108314484926185135 |

Season 3's seed is above 2^63: it is a negative `INTEGER` in `games.seed` and the string `"18108314484926185135"` in the config JSON.

**Streams.** Every other part of a season draws from its own named stream of the season seed, `rng.New(seasonSeed).Stream(name)`, so adding one never moves another. A story adding randomness adds its row here:

| Stream | Used by |
|---|---|
| (the config's `seed`) | the schedule (E11.2) and game seeds (E11.3) |
| `tiebreak`, `sky` | closing the season (E18.2) |
| `categories` | the Audit's category draw (E18.3) |
| `candidates` | the Audit's candidates (E18.4) |
| `reveal`, `items` | the Reveal and offseason items (E19.x) |
| `gear` | gear (E20.x) |
| `grievances`, `grievances:stakes` | Grievance pairings and their stakes (E21.1) |
| `underdog` | the Underdog (E21.5) |
| `hopper` | the Hopper (E22.1) |

**Creating season N.** `league.CreateNextSeasonTx(ctx, q, layout, spec)` runs in the caller's write transaction (E16.4's cycle; `CreateNextSeason` wraps it in its own). It refuses anything but the persistent league (`league_meta.source = 'file'`), a number other than the newest plus one, and, for *N* > 1, a season *N−1* that isn't `completed` (`ErrSeasonNumber`). The config is `spec.Base` (normally `config/season.default.yaml`) with the name, `SeasonSeed`, `StartsAt` and the league's shape filled in. The season is inserted, rosters and lineups are copied, and the schedule is generated; it is left `scheduled`. A failure anywhere leaves nothing behind. `CreateSeasonTx` is `CreateSeason`'s work for a caller's transaction; `CreateSeason` itself is unchanged.

**Current rosters.** The league's current rosters and lineups are the `exhibition` season's rows (`league.CurrentRosterSeason`). Offseason changes to who plays where are written there and only there; each new numbered season copies them. A numbered season's own `roster_entries` and `lineups` are never edited after it is created.

**The roster snapshot.** A numbered season's roster entries pin each player's `attributes_version` (the newest when the season was created) and a JSON `snapshot` of what isn't versioned: bats, throws, positions, traits, pitches and abilities (the domain types' JSON forms). `store.LoadTeam` for that season uses them instead of the live rows, so a season's games always play the players as they were when it began, whatever changes later. Entries without a snapshot (the exhibition season, random-league seasons) use the live rows, as before.

## The schedule (E11.2)

`schedule.Generate(cfg, structure)` (`internal/league/schedule`) builds every game of a season: 1,140 games over 114 game-days for the default league (the generator knows only game-days 1 to N; E11.3 puts them in slots). It is a pure function of the season config, the stored structure and the season's seed: no database, clock or global randomness, so the same input gives the same schedule (`Schedule.Hash()` compares two). E11.3 turns game-days into times and gives each game its seed; E11.4 plays them.

**How it works.** The season is a row of *blocks*: 3 game-days in which every team is in exactly one series (a perfect matching of the teams). The default season is 38 blocks of 3; a season whose game-days are not a multiple of 3 also has some blocks of 2 or 4. `opponentWeights` decide how many blocks each pair of teams meets (division rivals most), the blocks are chosen so every pair gets exactly that many, they are ordered so no pair meets in two blocks in a row, and then a host is chosen for each series. With the default weights a division rival is met 12 to 15 games, another team in the league 6 to 9, a team in the other league 3.

**Hard constraints** (`schedule.Validate` returns each violation by kind): every team plays exactly `gamesPerTeam` games, home games are within one of half (57 and 57 by default), nobody plays twice in a game-day, every game-day has `teams / 2` games, and each series is one pair, one host and consecutive days, with a length within `seriesLength`.

**Soft constraints** (`Report`): longest road trip and home stand (at most 10 game-days, `Options.MaxRoadTrip` and `MaxHomeStand`), the same opponent in back-to-back series (none), and how far a pair's home games differ (best effort, usually 9 games). If no attempt keeps the streaks within the limits, the best attempt is returned and the report shows the excess.

**Attempts.** The random steps can reach a dead end, so `Generate` tries up to `Options.MaxAttempts` (25) times, each with the next seed derived from `hash(seed, "schedule", attempt)`. About 9 in 10 seeds pass on the first attempt for the default league. It fails with an error after the last.

**Odd numbers of teams.** A dummy "bye" team is added, and a team's off days are its blocks against the bye. One team sits out each game-day, which needs `gamesPerTeam` to be a multiple of `teams - 1` (5 teams need 4, 8, 12, 16, 20, ...). Off stretches are 2 days when the game-days can be split into 2-day blocks (5 × 16, 7 × 12) and otherwise as long as a series (5 × 20 has one 3-day off stretch per team; `Report.LongestOffRun` says so).

**Small and awkward leagues.** The series lengths are chosen so every team's series can split into home and away within one game (each length of 3 or more used an even number of times: 9 games is 3+2+2+2, not 3+3+3). When the weighted allocation of one series length can't be split into rounds (few rounds of it: with divisions of 3 and two rounds, the weights put them all inside the division, a triangle), the rounds are built directly as perfect matchings that favour the pairs furthest below their share. When no order avoids the same pair in consecutive rounds (a team whose one division rival takes more than half its games), the fewest are allowed and counted as back-to-back series. `TestManyLeagueShapes` schedules every league of 2 to 16 teams and 4 to 40 games.

**Known limits.** An even number of teams with an odd number of games per team (15, 21, …: an odd number of 3-game series) can't always split into home and away for every team; 14 of the 1,259 leagues in that test fail, with an error suggesting an even number of games. An odd number of teams needs `gamesPerTeam` to be a multiple of `teams − 1`, and very short seasons may have no valid series lengths (5 teams × 4 games is 5 game-days: one each).

**Running one locally:** `make season` (see the README) seeds a random league, creates and starts a season with `cmd/season`, and runs the server and the UI. `make league-season` runs the persistent league (`config/league.yaml`, in `data/league.db`) on the weekly cycle instead: the server creates its seasons.

Try it with `simcli schedule` (see [cmd/simcli/README.md](../cmd/simcli/README.md)).

## Slots, IDs and seeds (E11.3)

`league.AssignSlots(seasonID, cfg, games)` turns the generator's games into `GameRow`s; it is pure (no clock, no database).

- **IDs** are `<season>-G<n>`, numbered from 1 in (game-day, home team) order: `2026-S1-G0001` to `2026-S1-G1140` for the default season.
- **Start times.** Every game of game-day `n` starts at `cfg.SlotTime(n)`, the same instant for all of them, on the slot boundary: no stagger, and a game-day never starts early because the previous one ended. Slots on rest days are skipped, so the default season's game-day 1 is Monday 00:00 UTC and game-day 114 is Friday 17:00 UTC; nothing starts on a Saturday or Sunday. `scheduled_at` is stored as `2006-01-02T15:04:05Z` (UTC, whole seconds), so string order is time order.
- **Seeds.** `league.GameSeed(seasonSeed, gameID)` = the first 8 bytes, big-endian, of SHA-256 over the season seed as 8 little-endian bytes followed by the game ID. It depends only on those two, so a game replays the same however the season around it ran. `GameSeed(42, "2026-S1-G0001")` is `11489429207777033502`; a test pins it. The seed is stored in `games.seed` bit-cast to a signed `INTEGER` (`int64(seed)`, read back with `uint64(v)`): seeds of 2^63 and more look negative in a SQL shell.

`league.PersistSchedule(ctx, q, seasonID, rows)` inserts the games (`status = 'scheduled'`, `kind = 'season'`) on the season's write transaction and moves the season to `scheduled`. Until a game starts (E11.4), its `engine_version` is empty, `hooks` is `[]` and `setup_snapshot` is `{}`; `SetGameSetup` fills them in. Creating and scheduling the default season takes about 30 ms.

## Running a season (E11.4)

`league.SeasonScheduler` (`internal/league/scheduler.go`) starts season games when their slots arrive. `cmd/server` runs it; the admin endpoints (E11.7) call its methods.

- **Lifecycle.** `Start(season)` moves a `scheduled` season to `running`; only running seasons' games start. `Pause` (running → paused) stops new starts and pauses the season's live games; `Resume` undoes both. `SetPace(season, m)` stores a new `paceMultiplier` in the season's config and applies it to its live games. `ForceRun(gameID, mode)` starts one scheduled game now (its teams must be free). `FastForwardRemaining(season)` runs every remaining game in fast mode as soon as its teams are free (held in memory until the season completes or the process restarts). When no game is left scheduled or in progress the season becomes `completed`; failed games don't block it.
- **The loop.** It ticks at once, then whenever the next game is due, a game finishes, a season changes, or `SCHEDULER_POLL_INTERVAL` (10 s) passes. A tick starts each running season's due games (`scheduled_at <= now`) in game-day order, skipping any whose teams still have an earlier game scheduled or in progress: a team never plays two games at once, and plays them in schedule order. All 10 games of a default game-day start together on the hour. Nothing is due on Saturday or Sunday, so the loop idles.
- **Live or fast.** A game less than `SCHEDULER_CATCHUP_THRESHOLD` late (default: the season's `slotLength`, one hour) runs live at the season's pace; a later one runs in fast mode. After downtime the missed game-days catch up in fast mode, in order, and the current slot plays live once its teams are clear. A season at pace 0 runs fast. A live game that starts more than 30 seconds late is started **partway through**: `Manager.StartLate` has the runner skip the first `late` of real time (at the season's pace; `Runner.CatchUp`), storing and publishing those events at once, so a viewer sees the game where it would be by now, and a game whose whole length has passed finishes at once. `make season CATCH_UP=1` (`cmd/season --catch-up`) uses this: it starts the season at Monday 00:00 UTC of this week, so the game-days already due play in fast mode and the one under way is live, partway through.
- **Starting a game.** Its setup (`league.BuilderSetups`: the season's rosters and fixed lineups, the home park, the season's rules and events, the players' ability hooks, and each team's legacy for narration (E23.4: `store.TeamLegacy`, crowns, the defending champion, a Hopper reset on game-days 1-3 and Hopper returns, frozen into `domain.Team.Legacy`; the engine never reads it); no randomness, so the same database gives the same `setup_snapshot` bytes) is written in one short transaction while the game is still `scheduled`, then the runner manager starts it. The runner's move from `scheduled` to `in_progress` is the claim: a second start of the same game (another pass, a second instance) gets `runner.ErrClaimLost`, writes nothing, and isn't marked failed. When the manager is full the game stays scheduled for the next tick.
- **After a game.** Standings are written by the end-of-game transaction (E6.4). When every game of a game-day is final (or failed or aborted), the next game-day's slot is published to the Live stream once (`slot`: its number, start time and matchups). `GamesBehind()` is the number of due games not started; `Healthy` fails `/readyz` when the loop hasn't ticked for three poll intervals.
- **Restarts.** At startup the server recovers season games left in progress through the scheduler first (E3.4: live within their slot, fast after it; a paused season's games are paused again), then exhibitions as before. A game that can't be recovered is marked failed and logged with its `game_id`.

A whole dev season (60 games, fast mode, a restart halfway) runs in about 1.5 s in `TestSchedulerSeasonEndToEndWithRestart`.

## Team ability grants (E21.3)

The next-season step (`CreateNextSeasonTx`) awards team abilities for the closed season (`AwardTeamAbilities`, idempotent: the Reveal already ran it) and copies every `team_ability_grants` row for the new season number into its config's `teamAbilities`, validated against the league's teams. From then on the config is the truth, and each game stores its own copy ([abilities.md](abilities.md#team-abilities-e213)).

## Grievances (E21.1)

When a season is created with `CreateOptions.Stakes` (the server's cycle and admin create, and `cmd/season`, pass `content/grievances/stakes.txt`; tests that leave it nil file none), every team files a **Grievance** against a team in its own division, in the creation transaction after the schedule (`league.FileGrievances`, pure):

- **Pairing:** for each division in structure order, its teams sorted by ID are shuffled (Fisher-Yates) with the season seed's `grievances` stream, and team *k* of the shuffled order sues team *k*+1, the last the first. Every team is a plaintiff once and a defendant once; two teams sue each other; a division of one files none.
- **Stakes:** one per Grievance, in the same order, a partial Fisher-Yates over the line indexes with the `grievances:stakes` stream, so none repeats in a season (more Grievances than stakes is an error). The text is copied into the row (`grievances.stakes`, with `stakes_index`), so editing the file never changes an old season. Neither stream is the schedule's: the games are identical with and without Grievances.
- **The file:** one stake per line, `#` comments, order matters. `league.LoadStakes` checks 40-200 lines, unique, lower-case start, at most 80 characters, no final full stop, no double quotes and no lore character name (`gen.BannedWord`); a test checks no sponsor key, prefix or mascot (`content/names/teams.yaml`, `config/league.yaml`) appears as whole words. The server and `cmd/season` load it at start; a broken file stops them.
- **The series:** `store.SeasonGrievances` gives each Grievance's head-to-head wins (`HeadToHead`: final games only) and `remaining` (the pair's scheduled or in-progress games). `GET /seasons/{id}/grievances`, standings rows and team detail carry it ([api.md](api.md)); it stays open while the season's stats are sealed. The verdict (`upheld` / `dismissed`) is the Audit's, and an upheld plaintiff gets a Settlement in the Reveal (E21.2, [offseason.md](offseason.md#settlements-e212)).

## The Hopper (E22.1)

A team that wins its **third crown** (three titles in total, not in a row: `teams.crowns`, +1 at each close, E18.2) goes back into the Great Hopper at the **end of Sunday's Reveal**, its last step.

**What happens** (`hopper.Step`, `internal/league/hopper`, pure; plugged into the Reveal as `offseason.Steps.Hopper` by `weekend.HopperSteps`):
- The Audit gives the team no candidates (`weekend.ThirdCrown` as `Auditor.HopperCalls`), and the Reveal skips its item and Settlement; its team-ability step still runs. Other teams' changes that take from it earlier in the Reveal (a Heist, a Talent Subpoena) still apply, against the players it had then.
- Its nine players go into the **pool** (`hopper_pool`), keeping their attributes, abilities, pitches and history. Every gear piece they hold goes to the **Lost & Found** (a `lost` gear event, source `hopper`).
- The **Hopper Draw** fills the nine slots: each arrival takes the departing player's batting-order slot and position, so the lineup's shape is unchanged.
- Its **crowns go back to 0**; its name, park, colours and all-time titles stay.
- Only the current roster season (`league.CurrentRosterSeason`) is rewritten (roster and lineup); season N's own `roster_entries` and `lineups` are never touched.

**The Hopper Draw** (`hopper.Draw`), the one function that supplies every new player the league needs. For each slot, in batting order:
1. Its own stream, `hopper:<teamID>:<order>` of the season seed.
2. Eligible pool players: entered **before** this season, not drawn earlier in this draw, a former pitcher (`hopper_pool.position = 'P'`) for the pitcher slot and a former position player for a field slot; sorted by player ID.
3. `u = r.Float64()`, always drawn. Below `hopper.returnChance` with someone eligible: `r.IntN(len(eligible))` picks who returns, as they left, playing the slot's position with their old proficiency (a new attributes version when their visible ratings change). Otherwise a **new player**: E16.2's league player generator (normal mode, the seeding ability pool, abilities `source = generated`, `acquired_season = N`) seeded with `rng.Hash64(seasonSeed, "hopper", teamID, order)`, with the ID `p_` + 12 hex digits of `rng.Hash64(seasonSeed, "hopper-player-id", teamID, order)`, like E16.2's IDs. New players arrive with no gear.

Worked example: Season 9, the Dreamdeck Snoozers win their third crown; the pool holds the OmniDyne Ironclads' pitcher and 7 fielders from Season 3. At the end of the Reveal the Snoozers' nine enter the pool (17 rows, 8 eligible). Slot 2 (P) draws `u = 0.031 < 0.05`: the Ironclads' pitcher returns at P. Slot 4 (SS) draws `u = 0.048`: `IntN(7) = 4` picks the 5th fielder by ID, who left as LF with proficiency 61 and returns at SS, `positions = [{SS, 61}]`. The other seven slots generate. About 0.45 returns per reset are expected at 5%.

**Config:** `hopper: { returnChance: 0.05 }` in the season config (`config/season.default.yaml`; the dev cycle, `config/cycle.dev.yaml`, and `config/season.dev.yaml` use 0.5 so returns show up). Validated to 0-1; read from season N's stored config (0.05 for a season stored before E22.1); never public. The crown count is a constant, `hopper.Crowns` = 3.

**Stored** (in the Reveal's transaction): the new players and the team's roster and lineup (`store.SaveOffseasonLeague`, `Team.RosterChanged`), the gear moves (`store.SaveOffseasonGear`), then `store.SaveHopper`, which reads the Hopper ledger rows: each `hopper_out` inserts a `hopper_pool` row, each `hopper_in` from the pool deletes one, each `hopper_reset` sets the team's crowns to 0.

**The ledger** (source `hopper`, reveal order n + 1, after every other row): one `hopper_reset` (before `{crowns, players}`, after `{crowns: 0, players}`), a `hopper_out` per departing player in batting order (before `{teamId, order, position}`, after `{pool: true}`), the `gear` rows of their pieces, and a `hopper_in` per arrival (after `{teamId, order, position, source: generated|pool}`, plus `lastTeamId` and `lastSeasonNumber` for a return). Heirloom (E19.3) reads the latest reset's `hopper_out` players (`store.LoadHopperHistory`, set as `Context.Hopper` in the Audit and the Reveal).

**API:** `reveal.hopper` on `GET /seasons/{id}/offseason`, `GET /hopper` (the pool and the resets) and `hopper` on `GET /players/{id}` ([api.md](api.md)).

## The persistent league (M5)

The same teams play season after season ([persistent-league-plan.md](../persistent-league-plan.md)).
This is the overview; each part's detail is in its own section or doc.

- **The league file.** `config/league.yaml` (`config/league.dev.yaml`: 6 teams) lists the leagues,
  divisions and 20 teams: a stable slug ID, prefix, mascot, abbreviation, colours, park, and a
  sponsor that stays behind the scenes. Players aren't in it: they're generated from the seed and
  the team ID ([generation.md](generation.md)). A fresh database is seeded from it on the server's
  first boot; later boots apply cosmetic edits and refuse structural ones
  ([The persistent league (E16.2)](#the-persistent-league-e162)).
- **Seasons.** Season N is `S<N>`, named "Season N", seeded `hash(leagueSeed, N)`, linked to season
  N-1, and gets its rosters and lineups from the league's current state, snapshotted
  ([Numbered seasons](#numbered-seasons-e163)). Every random part of a season uses its own named
  stream of that seed.
- **The week** (UTC, configurable; [The weekly cycle](#the-weekly-cycle-e164)):

  | When | What |
  |---|---|
  | Monday 00:00 – Friday ~18:00 | Season N: 114 game-days, hourly. Season stats are sealed ([Sealed stats](#sealed-stats-e171)). |
  | Friday, after the last game | The close: final standings, champion, runner-up, last place ([Closing a season](#closing-a-season-e182)). |
  | Saturday 00:00 | The Audit: stats unseal, awards, Grievance verdicts, three candidates per team ([offseason.md](offseason.md)). |
  | Sunday 12:00 | The Reveal: every team's item, Settlements, gear, team abilities, the Hopper last ([offseason.md](offseason.md), [The Hopper](#the-hopper-e221)). |
  | Monday 00:00 | Season N+1: new schedule, Grievances, team abilities ([Grievances](#grievances-e211), [Team ability grants](#team-ability-grants-e213)). |

  The server runs this as a crash-safe state machine (`running → closed → audited → revealed →
  running`), one transaction per step; a restart resumes where it stopped and catches up.
  `make cycle` runs a whole week in half an hour (E16.5).
- **What changes between seasons.** Only what the offseason does: items, Settlements, gear and
  team abilities, under caps (+15 per attribute over generated, 3 abilities, 5 pitches); after a
  third crown, the Hopper reset. No aging, injuries, trades or removals.
- **What a game may read.** Its own `setup_snapshot` and `hooks`, which include any team ability.
  Never live standings or other games, so every game replays by itself.
- **What the site shows.** The Offseason page (`/offseason`), the History page (`/history`), and
  crowns, team abilities and offseason history on the Standings, Team and Player pages
  ([ui-page-inventory.md](ui-page-inventory.md)).
- **Random leagues** (`cmd/seed --teams`, `make demo`, `make season`) still work and never run the
  cycle.
