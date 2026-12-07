# HTTP API

Base path `/api/v1`, JSON (`internal/api`). Every error has the same shape:

```json
{"error": {"code": "not_found", "message": "team not found: t_zzz"}}
```

Common codes: `bad_request` (400), `unauthorized` (401), `not_found` (404), `method_not_allowed` (405), `conflict` and the specific 409 codes below, `unavailable` (503), `internal` (500, whose message never includes the internal error).

Ops endpoints sit outside `/api/v1`: `GET /healthz` (`{"status":"ok"}` while the process is up) and `GET /readyz` (200 `{"status":"ready","checks":{"db":"ok"}}`, or 503 with the failing checks marked `"fail"`).

## Admin

Admin routes need `Authorization: Bearer <ADMIN_TOKEN>`: 401 `unauthorized` without it or with a wrong one, 503 `unavailable` when `ADMIN_TOKEN` is unset (allowed outside prod).

### `POST /admin/exhibition`

Starts an ad-hoc game between two teams (rosters of the `exhibition` season, which `cmd/seed` creates by default).

```json
{"awayTeamId": "t_1", "homeTeamId": "t_2", "seed": "18446744073709551615", "mode": "live", "pace": 1.0}
```

| Field | |
|---|---|
| `awayTeamId`, `homeTeamId` | required, different |
| `seed` | optional; a string (seeds go up to 2^64−1, beyond JavaScript's 2^53) or a number. Random when absent. |
| `mode` | `live` (default: paced, broadcast, stored) or `fast` (unpaced, stored, not broadcast) |
| `pace` | live only; wait multiplier ≥ 0, default 1.0 (1 event/sec); 0 runs unpaced but still broadcasts |
| `events` | optional (E10.5): the global events (wind, flavor events) for this game, as the string `"off"` or a partial block merged over `config/events.yaml`, e.g. `{"wind": {"ft_per_mph": 4}, "flavor": {"events": {"brownout": {"enabled": false}}}}`. See [flavor.md](flavor.md#global-events-config-e105). An invalid block (unknown key, range error, unknown flavor event ID) is `400 bad_request` naming its path. Without it, exhibitions use the defaults. |

`201 Created`:

```json
{"gameId": "EX-01M704CZN9F7WS4ZX0Q957S586", "status": "in_progress", "mode": "live",
 "seed": "18446744073709551615", "streamUrl": "/api/v1/stream/games/EX-01M7...", "gameUrl": "/api/v1/games/EX-01M7..."}
```

The game row records the seed, engine version, event schema version and the full setup snapshot (rosters with hidden attributes, park, rules), so it can be replayed exactly.

Errors: 400 `bad_request` (bad JSON, unknown field, same team twice, bad seed, mode or pace), 404 `not_found` (unknown team), 422 `invalid_roster`, 503 `at_capacity` (already `MAX_CONCURRENT_GAMES` running; the game is not created), 503 `unavailable` (shutting down).

### `POST /admin/games/{id}/run?mode=live|fast&pace=1`

Runs a stored game. `202 {"gameId", "status": "in_progress", "mode"}` for a `scheduled` game: it runs from its stored setup, or one built from its teams when it has none.

An `in_progress` game the server isn't running (left by a crash or a shutdown) is recovered instead (E3.4): replayed from its stored log, verified, and continued from the last stored event. If it can't be recovered (another engine version, no stored setup) it's marked `failed` and the call returns 409 `game_failed`.

Errors: 404 `not_found`; 400 `bad_request` (mode or pace); 409 `already_running`; 409 `game_final`; 409 `game_failed` (use replay); 409 `game_aborted`; 503 `at_capacity`.

A **season** game (E11.7) goes through the season scheduler instead: the same setup and claim as a scheduled start (E11.4), at the season's pace (`pace` is ignored), whatever its slot time or the season's status. It must be `scheduled` and its teams must have no earlier game still scheduled or in progress, else 409 `invalid_state`; a failed one is 409 `game_failed` (replay it).

### `POST /admin/games/{id}/replay?mode=live|fast&pace=1`

Replays a `failed` game from the start: its events (and any stat lines) are deleted, it moves back to `scheduled` with the current engine version, and it runs from its stored setup (same teams and seed). `202` like `run`. Nothing replays automatically. Errors: 404 `not_found`, 409 `not_failed`, 409 `season_closed` (the game's season is closed, E16.4, E18.2: its results are final, so it stays failed), and those of `run`.

### `GET /admin/runners`

The games running now:

```json
[{"gameId": "EX-01M7...", "mode": "live", "state": "running", "lastSeq": 42, "pace": 1, "startedAt": "2026-11-09T12:26:47Z"}]
```

`state` is `running` or `paused`.

### Seasons (E11.7)

Creating and operating a season. Status changes are stored before the scheduler acts, so a restart keeps a season paused or running. Every action is logged with `actor=admin`.

| Method | Path | |
|---|---|---|
| POST | `/admin/seasons` | create a season: `201 {id, status: "scheduled", gameDays, totalGames, startsAt, endsAt, scheduleReport}` |
| POST | `/admin/seasons/{id}/start` | `scheduled` → `running`: `200 {id, status, gamesBehind}` (games already due catch up in fast mode) |
| POST | `/admin/seasons/{id}/pause` | `running` → `paused`: no new starts, live games paused |
| POST | `/admin/seasons/{id}/resume` | `paused` → `running`; time spent paused is **not** added to the schedule, so games that fell due catch up in fast mode |
| POST | `/admin/seasons/{id}/speed` | body `{"paceMultiplier": 0.5}`: stored in the season's config, applied to its live games and future starts (0: new games run fast) |
| POST | `/admin/seasons/{id}/fast-forward` | body `{"throughGameDay": 40}`, or `{}` for every remaining game: those games run fast, in game-day order, as their teams free up; `202 {id, throughGameDay, games}` |
| GET | `/admin/seasons/{id}/status` | `{id, name, status, startsAt, endsAt, gameDays, totalGames, currentGameDay, nextSlotAt, live, fast, queued, behind, scheduled, final, failed, paceMultiplier}`; `queued` is due but not started, `behind` the part of it late enough to run fast |
| GET | `/admin/games?status=failed[&seasonId=]` | failed games, newest first: `{games: [{id, seasonId, gameDay, away, home, failureReason, endedAt}]}`; replay one with `POST /admin/games/{id}/replay` |

The create body is the season config (see [league.md](league.md#the-config)) with only the keys that change, e.g. `{"teams": 6, "leagues": 2, "divisionsPerLeague": 1, "gamesPerTeam": 20, "slotLength": "2m", "seasonDuration": "48m", "restDays": [], "startsAt": "2027-01-04T00:00:00Z"}`. Creating the default season (20 × 114) takes about 30 ms, so it runs in the request.

Repeating the current state (start on a running season, pause on a paused one) is a `200` no-op. Errors: 401 `unauthorized`; 404 `not_found`; 409 `cycle_managed` (`POST /admin/seasons` on the persistent league: the weekly cycle creates its seasons, E16.4); 409 `invalid_state` (an illegal transition, e.g. resume on a scheduled season, or anything on a completed one); 422 `invalid_config` (the config fails validation, doesn't fit the stored league's shape, or can't be scheduled), with the validation messages; 422 `invalid_value` (a negative pace or game-day); 400 `bad_request` (malformed body, unknown key).

### The weekly cycle (E16.5)

The persistent league's weekly cycle (E16.4), behind the admin token like every admin route.

| Method | Path | Result |
|---|---|---|
| GET | `/admin/cycle` | `200` the status below. Without a cycle (a random league): `200 {"enabled": false}` |
| POST | `/admin/cycle/advance` | **`APP_ENV=dev` only.** Does the next thing now: while the season has games left, `202 {"action": "fast_forward", "games": 24}` (the close follows when they finish); otherwise runs the next step at once, ignoring its time but never the order: `200 {"action": "step", "step": "audit", "state": "audited"}`. A next season advanced early starts at the current slot. 403 `dev_only` in any other environment; 409 `invalid_state` while a step is failing (retry it first) or the season is paused; 404 `not_found` without a cycle |
| POST | `/admin/cycle/retry` | In any environment: runs the failing step now if it is due apart from its backoff. `200 {"step": "audit", "state": "audited"}`; 409 `invalid_state` when nothing is failing or the step isn't due; 500 `step_failed` with the new error when it fails again (recorded as usual); 404 `not_found` without a cycle |

The status:

```json
{
  "enabled": true,
  "season": {"id": "S3", "number": 3, "status": "running"},
  "state": "running",
  "times": {"startsAt": "2026-12-14T00:00:00Z", "closeAt": "2026-12-18T18:00:00Z",
            "auditAt": "2026-12-19T00:00:00Z", "revealAt": "2026-12-20T12:00:00Z",
            "nextSeasonAt": "2026-12-21T00:00:00Z"},
  "next": {"step": "close", "dueAt": null, "waitingFor": "games"},
  "failed": null,
  "history": [{"seasonId": "S2", "step": "next_season", "status": "done", "attempts": 1,
               "dueAt": "2026-12-14T00:00:00Z", "doneAt": "2026-12-14T00:00:00Z", "error": null}],
  "canAdvance": true
}
```

- `season`, `state` and `times` are absent before season 1 (`next.step` is `first_season`). `state` is `running`, `closed`, `audited` or `revealed`.
- `next.dueAt` is null for the close, which waits for the games. `next.waitingFor`, a failure's backoff aside: `games` (games remain), `paused` (the season is paused), `time` (before its time) or `nothing` (due now).
- `failed` is `{step, attempts, error, lastAttemptAt, retryAt}` or null; `history` is the last 20 steps, newest first; `canAdvance` is true only with `APP_ENV=dev`.
- Times are RFC 3339 UTC. No seeds, no lore. A step's error text may hold internal details: it is admin-only.

### `GET` / `PUT /admin/seasons/{id}/seal`

The seal toggle, for checking the sealed pages while developing. `GET` is `{season, statsSealed, unsealsAt?, canToggle}`: whether the season's stats are sealed (E17.1), the planned Audit, and whether this server lets you change it (`APP_ENV=dev` only). `PUT` with `{"sealed": true|false}` seals or unseals the stats and answers the same body; setting the state it already has is a no-op, and `unsealsAt` is left as it is. Outside dev the `PUT` is `403 dev_only`, because unsealing early would show the weekend's numbers before the Audit. `400 bad_request` without `sealed` or with another key, `404 not_found` for an unknown season. Sealing a season after its Audit keeps it sealed until you unseal it (the Audit doesn't run again). The admin panel's Season section shows it with a Seal/Unseal button.

### `GET /admin/ping`

`{"ok": true}`: checks the token.

## Public

### `GET /version`

`{"engineVersion", "goVersion", "revision"}`.

### `GET /games/live`

The games `in_progress`, by scheduled time then id: `{"games": [{id, kind, seasonId, gameDay, status, scheduledAt, startedAt, away, home, score, inning, half, outs}]}`. The score, inning, half and outs come from the hub when it has the game (current to the event), else from the latest stored event (up to ~20 events behind), and are null before the first event. `Cache-Control: no-store`.

### `GET /games/{id}`

A game's metadata and result:

```json
{"id": "EX-01M7...", "kind": "exhibition", "seasonId": null, "gameDay": null, "status": "final",
 "scheduledAt": "...", "startedAt": "...", "endedAt": "...", "engineVersion": "...", "schemaVersion": 1,
 "away": {"id": "t_1", "abbrev": "ODI", "city": "OmniDyne", "name": "Ironclads", "colors": ["#4A4F55", "#D7262E"]}, "home": {...},
 "score": {"away": 5, "home": 4}, "innings": 10,
 "lineScore": {"away": [0, 1, 0, ...], "home": [...]},
 "rhe": {"away": {"r": 5, "h": 9, "e": 1}, "home": {...}},
 "decisions": {"w": PlayerRef, "l": PlayerRef},
 "state": {...}, "partial": false}
```

| Status | What it has |
|---|---|
| `final` | From the stored final state. `Cache-Control: public, max-age=3600` and an `ETag`; `If-None-Match` gets 304. |
| `in_progress`, `failed`, `aborted` | Scored from the stored events so far (`partial: true`): `lineScore`, `rhe`, the latest `state`. No `decisions`. `no-store`. `failed` adds `failureReason` (public by product decision). |
| `scheduled` | Metadata only: empty `lineScore`, `score`, `rhe` and `state` null. |

Three more fields on every game:
- **`hooks`** lists the game's hooks in the order they run: `[{id, kind, version}]`, where `kind` is `global`, `ability` or `debug` (E8.5). Their parameters aren't served. It's empty for a game without hooks.
- **`asOfSeq`** is the latest event the response reflects (0 before any). A client adds live events after it, so nothing is counted twice. `/boxscore` has it too.
- **`lineups`** is null before the game's `lineups_announced` event. Each side is a list of `{player: PlayerRef, order, pos, bats, throws, ratings}`. `ratings` holds the player's visible ratings `{batting, power, running, fielding?, catching?, pitching?, overall}` (no stamina; null when unknown). Hidden attributes are never read: the leak test allows only these keys inside `ratings`.

A team (`TeamRef`) is `{id, abbrev, city, name, colors}`. Its full name is `city` then `name` (*OmniDyne Ironclads*). `city` is the first part of the name: a sponsor, subsidiary or district (E1.7, [generation.md](generation.md)), not necessarily a place. No response says which sponsor or faction a team belongs to.

`PlayerRef` is `{id, firstName, lastName, displayName}` (`Rex "Hot Sauce" Voltz` with a nickname). No response carries ratings, attributes, the seed or the setup snapshot; a test checks every key.

### `GET /games/{id}/boxscore`

```json
{"gameId": "...", "status": "final", "partial": false,
 "teams": {"away": {"team": TeamRef,
     "batting": [{"player": PlayerRef, "order": 1, "pos": "SS", "pa": 4, "ab": 4, "r": 1, "h": 2, "d2b": 1, "d3b": 0, "hr": 0,
                  "rbi": 1, "bb": 0, "so": 1, "hbp": 0, "sb": 0, "cs": 0, "sf": 0, "sh": 0, "lob": 2}],
     "pitching": [{"player": PlayerRef, "ip": "9.0", "outs": 27, "bf": 38, "h": 5, "r": 2, "er": 2, "bb": 1, "so": 7,
                   "hbp": 0, "hr": 1, "pitches": 131, "strikes": 84, "decision": "W"}],
     "fielding": [{"player": PlayerRef, "pos": "SS", "po": 2, "a": 4, "e": 0, "dp": 1}],
     "totals": {"pa": 38, "ab": 34, "r": 5, "h": 9, ..., "lob": 7, "e": 1}},
   "home": {...}},
 "decisions": {"w": PlayerRef, "l": PlayerRef}}
```

- **Lists:** batters are in batting order, 9 per team; `pitching` has the team's one pitcher (none before the first pitch).
- **Totals** sum the batting lines, plus the team's errors and its runners left on base. Team LOB is counted per half-inning, so it isn't the sum of the batters' LOB.
- **Final games** read the stored stat lines and are cacheable like `/games/{id}`.
- **Other games** are scored from the stored events (`partial: true`, `no-store`). Each game is scored at most every 2 s, however many viewers ask.

### `GET /games/{id}/events?after=0&limit=200&inning=`

The stored event log, a page at a time, for replay (E6.5):

```json
{"gameId": "...", "events": [Envelope, ...], "nextAfter": 400, "hasMore": true, "gameStatus": "final"}
```

| Parameter | |
|---|---|
| `after` | The events with seq after this (default 0, from the start). Pass the last page's `nextAfter` to get the next one. |
| `limit` | 1 to 1000, default 200. |
| `inning` | Optional, at least 1: start at that inning's first event (either half); an inning not reached gives an empty page. It overrides `after`. |

- **Envelopes:** each one is exactly what the game stream sends.
- **End of the log:** `nextAfter` is null on an empty page, and `hasMore` is false at the end.
- **Caching:** a final game's pages are immutable: `Cache-Control: public, max-age=86400` and a weak `ETag` (`If-None-Match` gets 304). Others are `no-store`, and the newest few events may not be stored yet (live viewers use the stream).
- **Errors:** 400 `bad_request` names the bad parameter.

`404 not_found` for an unknown game, on all four.

## League pages (E12.6)

Public, read-only, JSON. In `APP_ENV=dev` every league read is `Cache-Control: no-cache` instead of the `max-age` given below, so changes made from the admin panel show at once. Visible data only: players have their visible ratings (batting, power, running, fielding, catching, pitching, overall), never their attributes. Errors are the usual `{"error": {"code", "message"}}`: `404 not_found` for an unknown id, `400 bad_request` for a bad parameter (the error names it). Lists are `{items, limit, offset, total}`, `limit` default 50 and at most 200. `?season=` defaults to the season running, else paused, else scheduled, else the latest, and an unknown one is a 404.

### `GET /teams`

Every team: `{"teams": [{id, abbrev, city, name, colors, league, division, record?}]}`, by league, division and id. `record` is `{w, l}` in the default season, absent before it has a standings row. `Cache-Control: public, max-age=300`.

### `GET /teams/{id}[?season=]`

`{...team, leagueName, divisionName, divisionRank, park, season, lineup: [{slot, position, player: PlayerSummary, abilities, pitches?, batting?, pitching?}], pitcherId, stats, teamAbilities, crowns, titles, allTime}`. `crowns` (E23.3) are the team's crowns now (0-2 during a season; a Hopper reset sets them to 0), `titles` its championships ever, `allTime` `{w, l, pct, seasons}` its record over the closed seasons (`season_results`; zeros before the first close). `teamAbilities` (E21.3) are the team's abilities for the season, `[]` for none: `{id, family, name, description}` (`family` is the badge, e.g. `Grudge`; `description` has the opponent's full name filled in). Never a grant's params, faction or origin. `grievances` (E21.1, absent when the season has none): `{filed, named}`, the Grievance the team filed and the one filed against it (each `null` when there is none), in the shape of `GET /seasons/{id}/grievances`. The lineup is the season's fixed batting order, pitcher included (there is no bench or bullpen); each entry carries the player's `abilities` (as on `GET /players/{id}`, `[]` for none), their season `batting` line (the pitcher bats) and, for the pitcher, the repertoire (`pitches`) and the `pitching` line (the lines are absent before the player's first game). `divisionRank` is the team's place in its division as the standings order it (absent before any game). `stats` has the season's `games`, `rs`, `ra`, and summed `batting` and `pitching` lines. **Sealed season** (E17.1): no `stats` and no lineup `batting`/`pitching`, plus `sealed: true` and `unsealsAt?`; `record` and `divisionRank` stay. `max-age=15`.

### `GET /players[?team=&position=&sort=&season=&limit=&offset=]`

Players on a roster of the season. `team` is a team id, `position` one of P, C, 1B...RF. `sort` is `name` (default), `overall`, `batting`, `pitching`, `running` or `fielding`, with `-` for descending; a rating a player doesn't have (no repertoire) sorts last, and ties end by id. `total` reflects the filters. A `PlayerSummary` is `{id, firstName, lastName, displayName, nickname?, bats, throws, positions, team?, ratings}`.

### `GET /players/{id}[?season=&gameLogLimit=&gameLogOffset=]`

A `PlayerSummary` plus `pitches: [{kind, grade}]`, `abilities: [{id, name, description, polarity, owner}]` (never the faction or origin), `gear` (E20.3: the pieces the player holds as `GearDTO`, slot order bat, glove, kit; empty slots absent; `[]` for none), `hopper?` (E22.1: only for a player who has been in the Hopper pool: `{inPool, events: [{seasonNumber, kind, team}]}`, oldest first; `entered` names the team they left, `returned` the team they joined; a player in the pool has no `team`), `season: {id, avg?, hr?, era?, batting?, pitching?}` (the Live Game cards read `avg`, `hr` and `era`), and `gameLog`, a page of the player's final games in the season, latest first (default 20): `{gameId, gameDay, endedAt, opponent, home, score, batting?, pitching?}`. **Sealed season** (E17.1): `season` is `{id, sealed: true, unsealsAt?}` with no lines, and `gameLog` is empty (`total: 0`): a game log is the season line in pieces.

`career` (E17.3) is the player's lines by season and team over every **unsealed** season, whatever `?season=` asks for: `{seasons: [{season: {id, name}, team: TeamRef, batting?, pitching?}], batting?, pitching?}`. `seasons` is oldest first (start time, season number, id, then team id; `[]` for none), one entry per season and team, so a player who changed teams has two in that season. The top-level `batting` and `pitching` are the sums of the rows, with rates recomputed from the summed counts (career AVG is total H / total AB, never an average of averages); absent with no rows of that kind. A sealed season's line never appears; it joins the career when its Audit unseals it. The Live Game and Replay cards read the season before the game's from it ("Last season").

### `GET /gear/{serial}` (E20.3)

One piece of gear and its history: `{piece: GearDTO, history: [{seq, season, kind, text, fromPlayer?, toPlayer?, fromTeam?, toTeam?}]}`, history oldest first. A `GearDTO` is `{serial, name, serialName, typeName, description, slot, rarity, bonuses: [{attr, amount}], ability?, madeFor?, holder?, holderTeam?, provenance}`: `bonuses` largest first (amounts, like ability effects, never attribute values), `ability` a Prototype's (`AbilityDTO`), `holder` and `holderTeam` absent in the Lost & Found. `provenance` is the piece's last event into its holder: "Issued before Season 1", "Made in Season N" ("A Sponsor Prototype, Season N"), "Claimed from the Lost & Found, Season N", "Stolen from the <team>, Season N" (likewise seized, repossessed), "Handed down by <player>, Season N", "Crafted in Season N", "Refitted in Season N"; in the Lost & Found "In the Lost & Found since Season N"; melted "Melted into <name>". Each history entry's `text` uses the same wording (plus "Sent to the Lost & Found, Season N" and "Melted into <name>, Season N"). A melted piece is still served, in its last state. Unknown serial: `404 not_found`. `max-age=60` (gear only changes during the Reveal). Never a faction, an origin or an attribute value.

### `GET /gear/lost-and-found[?limit=&offset=]` (E20.3)

`Page[GearDTO]` of the pieces without a holder (not melted), by serial; `limit` defaults to 50, at most 200. `max-age=60`.

### `GET /hopper` (E22.1)

`{pool: {count, players: [{player: PlayerSummary, lastTeam, enteredSeasonNumber}]}, resets: [{seasonId, seasonNumber, team, returns, arrived: [{player, order, position, fromHopper, lastTeam?, lastSeasonNumber?}]}]}`: the pool by entered season then player ID (visible ratings only), every reset newest first. Never `hopper.returnChance`, an attribute, a faction or an origin. `max-age=60`.

### `GET /cycle` (E23.1)

Where the persistent league's weekly cycle is, for the Offseason page and the Live page's weekend banner: `{enabled, state?, seasonId?, seasonNumber?, auditAt?, revealAt?, nextSeasonAt?}`. `state` is `running`, `closed`, `audited` or `revealed` (as `GET /admin/cycle`), on the season `seasonId`; the times are that season's steps, RFC 3339 UTC. Before season 1 only `{"enabled": true}`; a league without a cycle (a random league) is `{"enabled": false}`. Never a failed step, an error or the step history (those are `GET /admin/cycle`'s). `max-age=15`.

### `GET /teams/{id}/history`, `GET /players/{id}/history` (E23.3)

The offseason history, taken from each season's published Reveal in the same public form as `GET /seasons/{id}/offseason` (so the pages word it the same way). Unknown id: `404 not_found`. `max-age=300`.

- **Team:** `{seasons: [{seasonId, number, rank, w, l, champion, item, settlement, gear, teamAbility, hopper?}]}`, one entry per Reveal the team was in, newest first. `rank`, `w`, `l` and `champion` are the team's final place that season; `item`, `settlement`, `gear` and `teamAbility` are its `reveal.teams[]` entry; `hopper` `{departed, arrived, returns}` only when that Reveal's Hopper reset was this team's. A Hostile Takeover's loss (E19.5) stays in the receiver's entry, as on the Offseason page.
- **Player:** `{changes: [{seasonId, seasonNumber, team, itemId, itemName, change}], gear: [{seasonId, seasonNumber, change}]}`, oldest first: every `ChangeDTO` naming the player (an item's or a Settlement's; `team` is the team whose Reveal made it, `itemName` the item or Settlement) and every `GearChangeDTO` the player gave or got. Hopper trips are `GET /players/{id}`'s `hopper`.
- Never an attribute value, a ledger `before`/`after`/`targets`, a faction or an origin.

### `GET /history` (E23.2)

The History page: every **audited** season (a closed season is public once its Audit is published; the running season and a closed but unaudited one never appear), every team's honours, the all-time records and the Hopper's resets. `max-age=300` (it changes only at an Audit or a Reveal).

- `seasons`: newest first, `{id, number, name, champion, runnerUp, last, championCrowns, sky?, hopper?}`. `champion`, `runnerUp` and `last` are `{team, w, l}`; `championCrowns` is the champion's crowns after that close; `sky` `{name, color}` is the sky that champion chose for the next season, once that season's Reveal announced it; `hopper` `{team}` names the team that season's Reveal sent to the Hopper.
- `teams`: every team, by ID, `{team, crowns, titles, seasons, w, l, pct, lastPlaces, hoppered}` over the audited seasons. `crowns` are those after the team's latest audited season, or 0 when a Reveal since Hoppered it; `hoppered` lists the season numbers of its resets (`[]` for none).
- `records`: in this order, each `{id, label, value, team, seasonNumber?}` (`seasonNumber` on single-season records): `best_season` ("Best record", `"98-16"`, the highest win percentage), `worst_season`, `most_titles` (`"4"`), `most_last_places`, `most_runs` ("Most runs in a season"), `fewest_runs_allowed`, `biggest_margin` ("Biggest title margin", `"9 games"`, the champion's wins minus the runner-up's). A tie goes to the earlier season (for counts, the team that reached the count first), then the lower team ID. `[]` before any audited season.
- `hopper`: `{poolCount, resets: [{seasonId, seasonNumber, team, returns}]}`, newest first; `returns` counts the new players who came back from the pool.
- An empty league: `{seasons: [], teams: [every team with zeros], records: [], hopper: {poolCount, resets: []}}`. Never an attribute, a faction or an origin.

### `GET /seasons`, `GET /seasons/{id}`

`{id, name, status, startsAt?, endsAt?, config, number?, statsSealed, unsealsAt?, sky?}`. `sky` (E23.3) is the season's sky `{name, color}`, the one chosen at the previous season's close; absent when there is none. `statsSealed` says the season's cumulative stats are sealed until its Audit (E17.1); `unsealsAt` is the planned Audit when known (it stays on the row after the Audit, for history). `number` is a persistent-league season's number (E16.3: `S3` is season 3); other seasons have no `number` key. `config` has only the public keys of the season config (`teams`, `gamesPerTeam`, `slotLength`, `ruleset`): never seeds. `max-age=15`. `GET /seasons/{id}` also has `gameDays` (how many the season has) and `currentGameDay`: the latest game-day scheduled at or before now, else the first (E12.3: the schedule page opens on it); both 0 for a season without games.

### `GET /seasons/{id}/schedule[?date=&team=&gameDay=&limit=&offset=]`

The season's games in scheduled order: `{gameId, gameDay, scheduledAt, status, away: {id, abbrev}, home, awayScore?, homeScore?, innings?}`. `date` is `YYYY-MM-DD`, the UTC day of `scheduledAt`. Exhibitions have no season and never show.

### `GET /seasons/{id}/standings`

`{season, leagues: [{name, divisions: [{name, teams: [{team, w, l, pct, gb, rs?, ra?, diff?, streak, last10, crowns, teamAbilities, grievance?}]}]}], sealed?, unsealsAt?}`, `crowns` the team's crowns now (E23.3), `teamAbilities` as on `GET /teams/{id}` (E21.3), `grievance` the team's own filing (E21.1, absent when the season has none): `{defendant: TeamRef, plaintiffWins, defendantWins, remaining}`, each division best first (win percentage, then head-to-head among tied teams, then team id; see [stats.md](stats.md#standings-order-e172)), `gb` the games behind its leader (`"-"` for the leader). Every team shows, with zeros before it has played. The run differential never orders anything. **Sealed season** (E17.1): `sealed: true`, and no `rs`, `ra` or `diff` on any row.

### `GET /seasons/{id}/head-to-head`

E17.2. `{season, records: [{team, opponent, w, l}]}`: every ordered pair of teams that has met this season, both ways (`a` vs `b` and `b` vs `a`), by `team` then `opponent` id, with team ids. Final season games only; wins and losses only, no runs. A pair that hasn't met is absent. Not sealed: the same while the season's stats are. An unknown season is a 404. `max-age=15`.

### `GET /seasons/{id}/grievances` (E21.1)

`{season, grievances: [{plaintiff: TeamRef, defendant: TeamRef, stakes, series: {plaintiffWins, defendantWins, remaining}, verdict}]}`: every team's Grievance against a division rival, filed when the season was created, in division order (league, division), plaintiff by name; `[]` for a season without them. `series` counts head-to-head wins from final games only (as `GET /seasons/{id}/head-to-head`), and `remaining` the pair's games still to play (scheduled or in progress). `verdict` is `null` until the Audit decides it (E21.2): `"upheld"` (the plaintiff won more of the series) or `"dismissed"`. Wins and losses only, so it stays open while the season's stats are sealed. `max-age=15`.

### `GET /seasons/{id}/leaders?stat=[&limit=]`

`{season, stat, qualified, rows: [{rank, playerId, name, teamAbbrev, value}]}` over final games, `limit` default 10, at most 100; ties share a rank. Batting: `hr`, `rbi`, `h`, `r`, `sb`, `bb`, `so`, `d2b`, `d3b`, and the rates `avg`, `obp`, `slg`, `ops`. Pitching: `k` (strikeouts; `so` is the batters'), `w`, `l`, `pitches`, and the rates `era` and `whip` (lowest first) and `k9`. Rate stats rank qualified players only (`qualified: true`): `qualifyPAPerGame` (3.1) plate appearances, or `qualifyOutsPerGame` (3) outs, per game the player's team has played, from the season config (E12.1). Read from the season summary tables, so current as soon as a game is final. A missing or unknown `stat` is a 400. **Sealed season** (E17.1): `200 {season, stat, qualified, rows: [], sealed: true, unsealsAt?}` (an unknown `stat` is still a 400).

### `GET /seasons/{id}/offseason`

The offseason page (E18.4's Audit, E19.6's Reveal). `{season: {id, number}, audit, reveal}`: `audit` is `null` until the season's Audit has run (Saturday 00:00 UTC on the persistent league), `reveal` is `null` until its Reveal has run (Sunday 12:00 UTC). An unknown season is 404 `not_found`. Cached 60 s.

- `audit.publishedAt`: when the Audit ran (RFC3339 UTC).
- `audit.results`: `champion`, `runnerUp` and `last` from the season's close (E18.2), each `{team, w, l, crowns}` with the team's crowns after that season; `null` when missing.
- `audit.categories`: the week's drawn categories in draw order, `{id, label, awardName, kind, scope, winner: {team, player?}, value}`. `label` is the category's name, `awardName` its award, `value` the winner's value as shown (`"41"`, `".287"`, `"463 ft"`); `winner.player` only for player categories.
- `audit.verdicts` (E21.2): the season's decided Grievances, shaped and ordered as `GET /seasons/{id}/grievances` (`{plaintiff, defendant, stakes, series: {plaintiffWins, defendantWins, remaining}, verdict}`, `verdict` `"upheld"` or `"dismissed"`, `remaining` 0 once the season is closed); `[]` for a season without Grievances.
- `audit.teams`: every team in final-rank order, champion first: `{team, rank, crowns, knownFor, candidates}`. `knownFor` are its three drawn categories with its best ranks (`{categoryId, label, rank}`), `candidates` the items it may get on Sunday (`{slot, itemId, name, description, categoryId}`), one per known-for slot: up to 3, fewer while the item pool is small, `[]` for a team the Hopper calls.
- `reveal.publishedAt`: when the Reveal ran (RFC3339 UTC). `reveal.sky`: next season's sky `{name, color}` from the close (E18.2); omitted when not set.
- `reveal.teams`: every team in **reveal order, last place first** (the champion last): `{team, rank, item, settlement, gear, teamAbility}`. `rank` is the final rank. `item` is `null` for a team the Hopper takes; `settlement` (E21.2) is the team's Settlement when its Grievance was upheld, else `null`: `{stakes, defendant: TeamRef, itemId, name, description, changes, teamAbility?}`, `changes` as `item.changes` and `teamAbility` the ability it granted for next season (the Injunction). A plaintiff the Hopper takes keeps its verdict but gets no Settlement: `{stakes, defendant, skipped: "hopper", changes: []}`, without `itemId`, `name` or `description`. `teamAbility` (E21.3) is the team's ability for next season, `{id, family, name, description}` as on `GET /teams/{id}`, or `null`; a Settlement's grant (E21.2) shows with the Settlement instead. `gear` (E20.2) lists the item's and the Settlement's gear changes in ledger order (`[]` when it made none); they aren't repeated in `item.changes` or `settlement.changes`.
- `gear` (`GearChangeDTO`): `{kind, serial, name, rarity, slot, to?: {team, player}, from?: {team, player}, bonuses: [{label, delta}], ability?: {id, name}}`. `kind` is `granted` (a new piece), `crafted` (the Workshop's result), `upgraded`, `claimed` (from the Lost & Found), `stolen`, `seized` (a Settlement's Seized Property, E21.2), `repossessed`, `handed_down` or `lost` (pushed to the Lost & Found by a stronger piece: `from` only). A piece the Workshop melts isn't listed. `to` is the holder after, `from` the holder before when it changed. `bonuses` are the piece's, largest first; `ability` a Prototype's.
- `item` (`RevealChangeDTO`): `{itemId, name, description, drawnFrom, fallbackFrom?, changes}`. The item is the one that applied, or the drawn one when none could (`changes` is then one `none` entry). `drawnFrom` is the names of the team's candidates in slot order. `fallbackFrom` is the drawn item's name, present only when it couldn't apply and another candidate did.
- `changes` (`ChangeDTO`): `{kind, player?, from?: {team, player?}, label, delta?, detail?}`. One ledger row can give several entries:
  - `attribute`: one per attribute that moved, `label` the attribute (`"Contact"`), `delta` the change (`5`, `-3`); never the value.
  - `ability` (`label`: the ability's name), followed by `forget` when the player forgot one to make room.
  - `pitch` (`label`: the pitch, `detail`: the new grade `"grade 52"`, `delta` when an existing pitch's grade rose: `6`), `bats` (`label: "Bats"`, `detail: "S"`), `position` (`label`: the new position, `detail`: `"from SS"`, plus the new repertoire for a new pitcher: `"from SS; Sinker 55, Slider 48, Curve 61"`), `lineup` (`label: "Batting order"`, no player; `detail` the new order by last name when the order changed, none when only positions swapped), `none` (`label: "No change"`).
  - `from` is set for changes taken or copied from another team, with the source player when there is one. A Hostile Takeover's loss (E19.5) is listed in the receiver's item: the source player's `attribute` entries with negative deltas, `from` naming the receiving team and player.
- `reveal.hopper` (E22.1): `null`, or the Reveal's Hopper reset: `{team, crownsBefore, departed: [{player, order, position}], arrived: [{player, order, position, fromHopper, lastTeam?, lastSeasonNumber?}]}`, both lists in batting order. A returning player (`fromHopper: true`) names the team they left and the season their old team's Reveal sent them. It never says why the team was Hoppered.
- Never served: factions, origins, tags, metric keys, every team's ranks, the candidates' preview targets, the ledger's `targets`/`before`/`after`, or attribute values.

### `GET /admin/players/{id}/attributes`

Admin only (`Authorization: Bearer <ADMIN_TOKEN>`), `Cache-Control: no-store`: `{playerId, version, validFrom, attrs}`, the current hidden attributes. 401 without the token.

## Streams

Server-Sent Events, public. Format, resume rules and examples: [live-stream.md](live-stream.md#endpoints).

- `GET /stream/live[?games=a,b]`: every active game's summaries, starting with a snapshot. No resume.
- `GET /stream/games/{id}`: one game's full envelopes, `id:` = seq, resumable with `Last-Event-ID`. `404 not_found` for an unknown game.
