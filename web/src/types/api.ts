import type { AbilitySummary } from './abilities'
// REST DTOs, hand-written to mirror internal/api (see docs/api.md).
// TODO: switch to generated types (`npm run gen:api`, openapi-typescript)
// once api/openapi.yaml exists.

import type { EngineEvent, Half, StateSnapshot } from './events'

/** The body of every error response (E0.7). */
export interface ApiErrorBody {
  error: { code: string; message: string }
}

/** GET /version */
export interface VersionDTO {
  engineVersion: string
  goVersion: string
  revision?: string
}

/** Run modes the admin API accepts. */
export type RunMode = 'live' | 'fast'

/** POST /admin/exhibition request. */
export interface ExhibitionRequest {
  awayTeamId: string
  homeTeamId: string
  /** decimal string: seeds go up to 2^64-1, beyond Number's 2^53 */
  seed?: string
  mode?: RunMode
  /** live only; wait multiplier >= 0, default 1 */
  pace?: number
}

/** POST /admin/exhibition response (201). */
export interface ExhibitionResponse {
  gameId: string
  status: 'in_progress'
  mode: RunMode
  seed: string
  streamUrl: string
  gameUrl: string
}

/** POST /admin/games/{id}/run and /replay response (202). */
export interface StartedResponse {
  gameId: string
  status: 'in_progress'
  mode: RunMode
}

/** GET /admin/runners item. */
export interface RunnerDTO {
  gameId: string
  mode: RunMode
  state: 'running' | 'paused'
  lastSeq: number
  pace: number
  /** RFC 3339 */
  startedAt: string
}

/** A game's status as the game stream's snapshot reports it. */
export type GameStreamStatus = 'scheduled' | 'live' | 'final' | 'failed' | 'aborted'

/**
 * The game stream's `snapshot` data (GET /stream/games/{id}, E5.4):
 * the state (null before the first event), up to 50 latest envelopes, and
 * the status. Mirrors realtime.GameSnapshot.
 */
export interface GameStreamSnapshot {
  state: StateSnapshot | null
  events: EngineEvent[]
  status: GameStreamStatus
}

// ---------------------------------------------------------------- game pages (E6.7)

/** A team in a response. */
export interface TeamRef {
  id: string
  abbrev: string
  city: string
  name: string
  colors: [string, string]
}

/** A player in a response: name only. */
export interface PlayerRef {
  id: string
  firstName: string
  lastName: string
  /** `Diego Rivera`, or `Diego "Flash" Rivera` */
  displayName: string
}

export interface Score {
  away: number
  home: number
}

/** A game's stored status. */
export type GameStatus = 'scheduled' | 'in_progress' | 'final' | 'failed' | 'aborted'

/** GET /games/live item. The state is absent before the first event. */
export interface LiveGameDTO {
  id: string
  kind: 'season' | 'exhibition'
  seasonId: string | null
  gameDay: number | null
  status: GameStatus
  scheduledAt: string | null
  startedAt: string | null
  away: TeamRef
  home: TeamRef
  score: Score | null
  inning: number | null
  half: Half | null
  outs: number | null
}

/** GET /games/live */
export interface LiveGamesResponse {
  games: LiveGameDTO[]
}

export interface RHE {
  r: number
  h: number
  e: number
}

/** Winning and losing pitchers (no saves). */
export interface Decisions {
  w?: PlayerRef
  l?: PlayerRef
}

/** A player's visible ratings (1-100). No stamina: there is no fatigue. */
export interface RatingsDTO {
  batting: number
  power: number
  running: number
  fielding?: number
  catching?: number
  pitching?: number
  overall: number
}

/** One batter in a lineup (the pitcher bats too). */
export interface LineupPlayerDTO {
  player: PlayerRef
  order: number
  pos: string
  bats: string
  throws: string
  ratings: RatingsDTO | null
}

/** GET /games/{id} */
export interface GameDTO {
  id: string
  kind: 'season' | 'exhibition'
  seasonId: string | null
  gameDay: number | null
  status: GameStatus
  scheduledAt: string | null
  startedAt: string | null
  endedAt: string | null
  engineVersion: string
  schemaVersion: number
  /** only for failed games; public by product decision */
  failureReason?: string
  /** the game's hooks (abilities, the wind, flavor events; E8.5), in run order */
  hooks: { id: string; kind: 'global' | 'ability' | 'debug'; version: string }[]
  away: TeamRef
  home: TeamRef
  /** null before the first event */
  score: Score | null
  innings: number
  /** runs per inning; empty before the first event */
  lineScore: { away: number[]; home: number[] }
  rhe: { away: RHE; home: RHE } | null
  /** final games only */
  decisions: Decisions | null
  /** the final state, or the latest stored one; null when scheduled */
  state: StateSnapshot | null
  /** not final: the line score and RHE are as of the latest stored event */
  partial: boolean
  /** the latest event this response reflects (0 before any) */
  asOfSeq: number
  /** the batting orders; null before lineups_announced */
  lineups: { away: LineupPlayerDTO[]; home: LineupPlayerDTO[] } | null
}

export interface BattingLineDTO {
  player: PlayerRef
  order: number
  pos: string
  pa: number
  ab: number
  r: number
  h: number
  d2b: number
  d3b: number
  hr: number
  rbi: number
  bb: number
  so: number
  hbp: number
  sb: number
  cs: number
  sf: number
  sh: number
  lob: number
}

export interface PitchingLineDTO {
  player: PlayerRef
  /** innings pitched, "6.1" */
  ip: string
  outs: number
  bf: number
  h: number
  r: number
  er: number
  bb: number
  so: number
  hbp: number
  hr: number
  pitches: number
  strikes: number
  decision?: 'W' | 'L'
}

export interface FieldingLineDTO {
  player: PlayerRef
  pos: string
  po: number
  a: number
  e: number
  dp: number
}

/** Batting totals plus errors and team LOB (per half-inning, not the batters' sum). */
export interface TeamTotalsDTO {
  pa: number
  ab: number
  r: number
  h: number
  d2b: number
  d3b: number
  hr: number
  rbi: number
  bb: number
  so: number
  hbp: number
  sb: number
  cs: number
  sf: number
  sh: number
  lob: number
  e: number
}

export interface TeamBoxDTO {
  team: TeamRef
  /** in batting order */
  batting: BattingLineDTO[]
  /** one entry (each team has one pitcher), or none before the first pitch */
  pitching: PitchingLineDTO[]
  fielding: FieldingLineDTO[]
  totals: TeamTotalsDTO
}

/** GET /games/{id}/boxscore */
export interface BoxScoreDTO {
  gameId: string
  status: GameStatus
  /** not final: scored from the stored events so far */
  partial: boolean
  /** the latest event the box score reflects */
  asOfSeq: number
  teams: { away: TeamBoxDTO; home: TeamBoxDTO }
  decisions: Decisions | null
}

/** GET /teams item (a thin slice of E12.6's: no season record yet). */
export interface TeamSummaryDTO extends TeamRef {
  league: string
  division: string
}

/** GET /teams */
export interface TeamsResponse {
  teams: TeamSummaryDTO[]
}

/** A season's status (E11.1): draft → scheduled → running ⇄ paused → completed. */
export type SeasonStatus = 'draft' | 'scheduled' | 'running' | 'paused' | 'completed'

/** GET /seasons item (E12.6). */
export interface SeasonDTO {
  id: string
  name: string
  status: SeasonStatus
  startsAt?: string
  endsAt?: string
  /** a persistent-league season's number (E16.3); absent for other seasons */
  number?: number
  /** its cumulative stats are sealed until its Audit (E17.1) */
  statsSealed: boolean
  /** the planned Audit, RFC 3339 UTC, when known */
  unsealsAt?: string
  /** the season's sky, chosen at the previous season's close (E23.3) */
  sky?: SkyDTO
}

/** A sky colour (E18.2). */
export interface SkyDTO {
  name: string
  color: string
}

/** GET /seasons */
export interface SeasonsResponse {
  seasons: SeasonDTO[]
}

/** POST /admin/seasons body (E11.7): only the keys that change. */
export interface SeasonCreateRequest {
  name?: string
  /** a string: seeds go up to 2^64−1 */
  seed?: string
  /** RFC 3339, on a slot boundary of a playing day */
  startsAt?: string
  teams?: number
  leagues?: number
  divisionsPerLeague?: number
  gamesPerTeam?: number
  /** a duration like "1h" */
  slotLength?: string
  seasonDuration?: string
  /** UTC weekday names, e.g. ["saturday", "sunday"] */
  restDays?: string[]
  paceMultiplier?: number
}

/** POST /admin/seasons response */
export interface SeasonCreatedDTO {
  id: string
  status: SeasonStatus
  gameDays: number
  totalGames: number
  startsAt: string
  endsAt: string
  scheduleReport: string
}

/** POST /admin/seasons/{id}/start|pause|resume|speed response */
export interface SeasonControlDTO {
  id: string
  status?: SeasonStatus
  gamesBehind?: number
  paceMultiplier?: number
}

/** POST /admin/seasons/{id}/fast-forward response */
export interface FastForwardDTO {
  id: string
  /** 0: every remaining game-day */
  throughGameDay: number
  games: number
}

/** GET /admin/seasons/{id}/status */
export interface SeasonStatusDTO {
  id: string
  name: string
  status: SeasonStatus
  startsAt: string
  endsAt: string
  gameDays: number
  totalGames: number
  /** the latest game-day with a started game; 0 before the first */
  currentGameDay: number
  /** the next scheduled start, or null when no game is left */
  nextSlotAt: string | null
  live: number
  fast: number
  /** due but not started */
  queued: number
  /** of those, late enough to catch up in fast mode */
  behind: number
  scheduled: number
  final: number
  failed: number
  paceMultiplier: number
}

/** GET /admin/games?status=failed item */
export interface FailedGameDTO {
  id: string
  /** null for an exhibition */
  seasonId: string | null
  gameDay: number | null
  away: { id: string; abbrev: string }
  home: { id: string; abbrev: string }
  failureReason: string
  endedAt: string
}

/** GET /admin/games?status=failed */
export interface FailedGamesResponse {
  games: FailedGameDTO[]
}

// ---------------------------------------------------------------- league pages (E12.3)

/** The E0.7 list envelope. */
export interface Page<T> {
  items: T[]
  limit: number
  offset: number
  total: number
}

/** GET /seasons/{id} */
export interface SeasonDetailDTO extends SeasonDTO {
  /** how many game-days the season has */
  gameDays: number
  /** the game-day "now" falls in (the first before the season starts) */
  currentGameDay: number
}

/** A season game's stored status. */
export type ScheduleStatus = 'scheduled' | 'in_progress' | 'final' | 'failed' | 'aborted'

/** GET /seasons/{id}/schedule item */
export interface ScheduleGameDTO {
  gameId: string
  gameDay?: number
  /** RFC 3339 UTC */
  scheduledAt?: string
  status: ScheduleStatus
  away: { id: string; abbrev: string }
  home: { id: string; abbrev: string }
  awayScore?: number
  homeScore?: number
  innings?: number
}

/** A team's row in the standings, as the server computes it. */
export interface StandingsRowDTO {
  team: TeamRef
  w: number
  l: number
  /** ".613" */
  pct: string
  /** games behind the division leader: "-" for the leader, "1.5" */
  gb: string
  /** absent while the season's stats are sealed (E17.1) */
  rs?: number
  ra?: number
  diff?: number
  /** "W3", "L2" or "" */
  streak: string
  /** "W"/"L", newest first */
  last10: string[]
  /** the team's crowns now (E23.3) */
  crowns: number
  /** the team's abilities for the season (E21.3); [] for none */
  teamAbilities: TeamAbilityDTO[]
  /** the team's own Grievance this season (E21.1); absent when there is none */
  grievance?: StandingsGrievanceDTO
}

/** A Grievance's head-to-head series (E21.1): final games only. */
export interface GrievanceSeriesDTO {
  plaintiffWins: number
  defendantWins: number
  /** the pair's games still to play */
  remaining: number
}

/** "upheld" (the plaintiff won the series) or "dismissed" (E21.2). */
export type GrievanceVerdict = 'upheld' | 'dismissed'

/** One team's Grievance against a division rival (E21.1). */
export interface GrievanceDTO {
  plaintiff: TeamRef
  defendant: TeamRef
  stakes: string
  series: GrievanceSeriesDTO
  /** null until the Audit decides it (E21.2) */
  verdict: GrievanceVerdict | null
}

/** GET /seasons/{id}/grievances: division order, plaintiff by name. */
export interface GrievancesDTO {
  season: string
  grievances: GrievanceDTO[]
}

/** A standings row's own filing: whom the team sued and the series. */
export interface StandingsGrievanceDTO extends GrievanceSeriesDTO {
  defendant: TeamRef
}

/** GET /seasons/{id}/standings */
export interface StandingsDTO {
  season: string
  leagues: { name: string; divisions: { name: string; teams: StandingsRowDTO[] }[] }[]
  /** sealed (E17.1): no runs on any row */
  sealed?: boolean
  unsealsAt?: string
}

/** One team's wins and losses against one opponent this season (E17.2). */
export interface PairRecordDTO {
  team: string
  opponent: string
  w: number
  l: number
}

/** GET /seasons/{id}/head-to-head: every pair that has met, both ways. */
export interface HeadToHeadDTO {
  season: string
  records: PairRecordDTO[]
}

/** GET /seasons/{id}/leaders item */
export interface LeaderRowDTO {
  rank: number
  playerId: string
  name: string
  teamAbbrev: string
  value: number
}

/** GET /seasons/{id}/leaders */
export interface LeadersDTO {
  season: string
  stat: string
  /** only qualified players rank (rate stats) */
  qualified: boolean
  rows: LeaderRowDTO[]
  /** sealed (E17.1): rows is empty until the Audit */
  sealed?: boolean
  unsealsAt?: string
}

// ---------------------------------------------------------------- team and player pages (E12.4)

/** A batting line summed over a season (or one game, in a log). Rates are absent without at-bats. */
export interface SeasonBattingDTO {
  g: number
  pa: number
  ab: number
  r: number
  h: number
  d2b: number
  d3b: number
  hr: number
  rbi: number
  bb: number
  so: number
  hbp: number
  sb: number
  cs: number
  avg?: number
  obp?: number
  slg?: number
  ops?: number
}

/** A pitching line summed over a season (or one game). */
export interface SeasonPitchingDTO {
  g: number
  /** innings pitched, "54.1" */
  ip: string
  h: number
  r: number
  er: number
  bb: number
  so: number
  hr: number
  w: number
  l: number
  era?: number
  whip?: number
}

/** A player in a list or lineup: bio and visible ratings (never hidden attributes). */
export interface PlayerSummaryDTO extends PlayerRef {
  nickname?: string
  /** "R", "L" or "S" */
  bats: string
  throws: string
  /** position codes, e.g. ["SS", "2B"] */
  positions: string[]
  team?: TeamRef
  ratings: RatingsDTO
}

/** One batting-order slot of a team, with the player's season lines. */
export interface LineupEntryDTO {
  /** 1-9 */
  slot: number
  position: string
  player: PlayerSummaryDTO
  /** [] for none */
  abilities: AbilitySummary[]
  /** the pitcher's repertoire only */
  pitches?: PitchDTO[]
  batting?: SeasonBattingDTO
  /** the pitcher's only */
  pitching?: SeasonPitchingDTO
}

/** GET /teams/{id} */
export interface TeamDetailDTO extends TeamRef {
  /** league and division ids */
  league: string
  division: string
  leagueName?: string
  divisionName?: string
  record?: { w: number; l: number }
  /** 1 is first in the division; absent before any game */
  divisionRank?: number
  park: string
  season: string
  lineup: LineupEntryDTO[]
  /** the team's abilities for the season (E21.3); [] for none */
  teamAbilities: TeamAbilityDTO[]
  /** its crowns now and its championships ever (E23.3) */
  crowns: number
  titles: number
  /** its record over the closed seasons (E23.3) */
  allTime: { w: number; l: number; pct: string; seasons: number }
  /** the Grievance it filed and the one against it (E21.1); absent when the season has none */
  grievances?: { filed: GrievanceDTO | null; named: GrievanceDTO | null }
  pitcherId?: string
  /** absent while the season's stats are sealed (E17.1), as are the lineup's lines */
  stats?: {
    games: number
    rs: number
    ra: number
    batting: SeasonBattingDTO
    pitching: SeasonPitchingDTO
  }
  sealed?: boolean
  unsealsAt?: string
}

/** A pitch of a repertoire: its kind and visible grade. */
export interface PitchDTO {
  kind: string
  grade: number
}

/** One game of a player's log. */
export interface GameLogRowDTO {
  gameId: string
  gameDay?: number
  endedAt?: string
  /** the opponent's abbreviation */
  opponent: string
  home: boolean
  score: { away: number; home: number }
  batting?: SeasonBattingDTO
  pitching?: SeasonPitchingDTO
}

/** GET /players/{id} */
export interface PlayerDetailDTO extends PlayerSummaryDTO {
  pitches: PitchDTO[]
  abilities: AbilitySummary[]
  /** the player's gear (E20.3), slot order bat, glove, kit; empty slots absent */
  gear: GearDTO[]
  /** the player's Hopper history (E22.1): only for a player who has been in the pool */
  hopper?: PlayerHopperDTO
  season: {
    id: string
    avg?: number
    hr?: number
    era?: number
    batting?: SeasonBattingDTO
    pitching?: SeasonPitchingDTO
    /** sealed (E17.1): no lines, and the game log is empty */
    sealed?: boolean
    unsealsAt?: string
  }
  gameLog: Page<GameLogRowDTO>
  /** every unsealed season's lines, whatever ?season= (E17.3) */
  career: CareerDTO
}

/** One season and team of a player's career (E17.3). */
export interface CareerSeasonDTO {
  season: { id: string; name: string }
  team: TeamRef
  batting?: SeasonBattingDTO
  pitching?: SeasonPitchingDTO
}

/** A player's lines by season and team over the unsealed seasons, and their sums (rates from the summed counts). */
export interface CareerDTO {
  /** oldest first; [] for none */
  seasons: CareerSeasonDTO[]
  batting?: SeasonBattingDTO
  pitching?: SeasonPitchingDTO
}

/** GET/PUT /admin/seasons/{id}/seal: the dev-only seal toggle. */
export interface SealStateDTO {
  season: string
  statsSealed: boolean
  unsealsAt?: string
  /** false outside APP_ENV=dev: the PUT answers 403 dev_only */
  canToggle: boolean
}

// ---------------------------------------------------------------- the weekly cycle (E16.5, admin)

/** A step of the persistent league's weekly cycle (E16.4). */
export type CycleStep = 'first_season' | 'close' | 'audit' | 'reveal' | 'next_season'

/** Where the cycle is in its week. */
export type CycleState = 'running' | 'closed' | 'audited' | 'revealed'

/** What the next step waits for, a failure's backoff aside. */
export type CycleWaitingFor = 'games' | 'paused' | 'time' | 'nothing'

/** GET /admin/cycle. Only `enabled` without a cycle (a random league). */
export interface CycleStatusDTO {
  enabled: boolean
  /** absent before season 1 */
  season?: { id: string; number: number; status: SeasonStatus }
  state?: CycleState
  /** RFC 3339 UTC */
  times?: {
    startsAt: string
    closeAt: string
    auditAt: string
    revealAt: string
    nextSeasonAt: string
  }
  /** dueAt is null for the close, which waits for the games */
  next?: { step: CycleStep; dueAt: string | null; waitingFor: CycleWaitingFor }
  failed?: {
    step: CycleStep
    attempts: number
    error: string
    lastAttemptAt: string
    retryAt: string
  } | null
  /** the last 20 steps, newest first */
  history?: {
    seasonId: string
    step: CycleStep
    status: 'done' | 'failed'
    attempts: number
    dueAt: string
    doneAt: string | null
    error: string | null
  }[]
  /** advance is allowed (APP_ENV=dev) */
  canAdvance?: boolean
}

/** POST /admin/cycle/advance. */
export interface CycleAdvanceDTO {
  action: 'fast_forward' | 'step'
  games?: number
  step?: CycleStep
  state?: CycleState
}

/** POST /admin/cycle/retry. */
export interface CycleRetriedDTO {
  step: CycleStep
  state: CycleState
}

/** GET /seasons/{id}/offseason (E18.4's Audit; E19.6 fills reveal). Null parts until that step has run. */
export interface OffseasonDTO {
  season: { id: string; number: number | null }
  audit: AuditDTO | null
  /** the Reveal (E19.6); null until it has run */
  reveal: RevealDTO | null
}

/** GET /cycle (E23.1): where the weekly cycle is. Only `enabled` without a cycle. */
export interface PublicCycleDTO {
  enabled: boolean
  /** absent before season 1 */
  state?: CycleState
  seasonId?: string
  seasonNumber?: number
  /** the season's step times, RFC 3339 UTC */
  auditAt?: string
  revealAt?: string
  nextSeasonAt?: string
}

/** The item a team got in the Reveal (E19.6, `RevealChangeDTO`). */
export interface RevealChangeDTO {
  itemId: string
  name: string
  description: string
  /** the team's candidates' names, in slot order */
  drawnFrom: string[]
  /** the drawn item's name, when it couldn't apply and this one did */
  fallbackFrom?: string
  changes: ChangeDTO[]
}

/** A plaintiff's Settlement (E21.2). A Hoppered plaintiff's has `skipped` and no item. */
export interface SettlementDTO {
  stakes: string
  defendant: TeamRef
  itemId?: string
  name?: string
  description?: string
  skipped?: 'hopper'
  changes: ChangeDTO[]
  /** the ability it granted for next season (the Injunction) */
  teamAbility?: TeamAbilityDTO
}

/** One team in the Reveal (E19.6). */
export interface RevealTeamDTO {
  team: TeamRef
  /** the final rank */
  rank: number
  /** null for a team the Hopper takes */
  item: RevealChangeDTO | null
  settlement: SettlementDTO | null
  /** the item's and the Settlement's gear changes, in ledger order */
  gear: GearChangeDTO[]
  /** the team's ability for next season (E21.3) */
  teamAbility: TeamAbilityDTO | null
}

/** One of the nine who left in a Hopper reset (E22.1). */
export interface HopperDepartureDTO {
  player: PlayerRef
  order: number
  position: string
}

/** The Reveal's Hopper reset (E22.1); both lists in batting order. */
export interface RevealHopperDTO {
  team: TeamRef
  crownsBefore: number
  departed: HopperDepartureDTO[]
  arrived: HopperArrivalDTO[]
}

/** Sunday's published Reveal (E19.6). */
export interface RevealDTO {
  publishedAt: string
  /** next season's sky (E18.2); absent when the close set none */
  sky?: SkyDTO
  /** reveal order: last place first, the champion last */
  teams: RevealTeamDTO[]
  hopper: RevealHopperDTO | null
}

/** One of the close's places (E18.2): crowns after the close. */
export interface AuditResultDTO {
  team: TeamRef
  w: number
  l: number
  crowns: number
}

/** Saturday's published Audit (E18.4). */
export interface AuditDTO {
  publishedAt: string
  results: {
    champion: AuditResultDTO | null
    runnerUp: AuditResultDTO | null
    last: AuditResultDTO | null
  }
  /** the drawn categories, in draw order */
  categories: {
    id: string
    label: string
    awardName: string
    kind: 'serious' | 'goofy'
    scope: 'team' | 'player'
    winner: { team: TeamRef; player?: PlayerRef }
    /** "41", ".287", "463 ft" */
    value: string
  }[]
  /** the decided Grievances (E21.2), division order; verdict is set */
  verdicts: GrievanceDTO[]
  /** standings order, champion first */
  teams: {
    team: TeamRef
    rank: number
    crowns: number
    knownFor: { categoryId: string; label: string; rank: number }[]
    /** up to 3 (fewer while the item pool is small); [] for a team the Hopper calls */
    candidates: {
      slot: 1 | 2 | 3
      itemId: string
      name: string
      description: string
      categoryId: string
    }[]
  }[]
}

/** A gear slot (E20.1). */
export type GearSlot = 'bat' | 'glove' | 'kit'

/** A piece's rarity (E20.1). */
export type GearRarity = 'standard' | 'custom' | 'prototype'

/** One bonus a piece gives while carried: an attribute and its points. */
export interface GearBonus {
  attr: string
  amount: number
}

/** A piece of gear on a public page (E20.3). Never a faction, an origin or an attribute value. */
export interface GearDTO {
  /** e.g. "piston-bat-0042" */
  serial: string
  /** display name, e.g. "Hot Sauce's Thunderclap Bat" */
  name: string
  /** e.g. "Piston Bat #0042" */
  serialName: string
  typeName: string
  description: string
  slot: GearSlot
  rarity: GearRarity
  /** largest first */
  bonuses: GearBonus[]
  /** a Prototype's ability */
  ability?: AbilitySummary
  madeFor?: PlayerRef
  /** absent: in the Lost & Found */
  holder?: PlayerRef
  holderTeam?: TeamRef
  /** e.g. "Issued before Season 1", "Stolen from the Helios Blackout, Season 4" */
  provenance: string
}

/** Where a Reveal change came from or went to (E19.5, E20.2). */
export interface ChangeSrcDTO {
  team: TeamRef
  player?: PlayerRef
}

/**
 * One public change in a Reveal (E19.6, `ChangeDTO`): a label and a delta
 * or detail, never an attribute value.
 */
export interface ChangeDTO {
  kind: 'attribute' | 'ability' | 'forget' | 'pitch' | 'bats' | 'position' | 'lineup' | 'none'
  player?: PlayerRef
  /** the team (and player) taken or copied from */
  from?: ChangeSrcDTO
  /** an attribute key ("contact"), an ability or pitch name, "Bats", "Batting order", "No change" */
  label: string
  /** attribute changes, and a pitch grade's rise */
  delta?: number
  /** "grade 52", "from SS", the new batting order */
  detail?: string
}

/** One gear change in a Reveal (E20.2, `GearChangeDTO`). Public facts only. */
export interface GearChangeDTO {
  kind:
    | 'granted'
    | 'crafted'
    | 'upgraded'
    | 'claimed'
    | 'stolen'
    | 'seized'
    | 'repossessed'
    | 'handed_down'
    | 'lost'
  serial: string
  name: string
  rarity: GearRarity
  slot: GearSlot
  /** the holder after */
  to?: ChangeSrcDTO
  /** the holder before, when it changed */
  from?: ChangeSrcDTO
  /** largest first */
  bonuses: { label: string; delta: number }[]
  ability?: { id: string; name: string }
}

/** One entry of a piece's history, oldest first. */
export interface GearEventDTO {
  seq: number
  /** 0: before season 1 */
  season: number
  kind: string
  text: string
  fromPlayer?: PlayerRef
  toPlayer?: PlayerRef
  fromTeam?: TeamRef
  toTeam?: TeamRef
}

/** GET /gear/{serial} (E20.3). */
export interface GearPageDTO {
  piece: GearDTO
  history: GearEventDTO[]
}

/** A player's trips into and out of the Hopper pool (E22.1). */
export interface PlayerHopperDTO {
  inPool: boolean
  /** oldest first: entered names the team they left, returned the team they joined */
  events: { seasonNumber: number; kind: 'entered' | 'returned'; team: TeamRef }[]
}

/** Who took a slot in a Hopper reset (E22.1). */
export interface HopperArrivalDTO {
  player: PlayerRef
  order: number
  position: string
  fromHopper: boolean
  lastTeam?: TeamRef
  lastSeasonNumber?: number
}

/** GET /hopper (E22.1): the pool and every reset, newest first. */
export interface HopperDTO {
  pool: {
    count: number
    /** by entered season, then player ID; visible ratings only */
    players: { player: PlayerSummaryDTO; lastTeam: TeamRef; enteredSeasonNumber: number }[]
  }
  resets: {
    seasonId: string
    seasonNumber: number
    team: TeamRef
    returns: number
    arrived: HopperArrivalDTO[]
  }[]
}

/** A team ability's badge (E21.3): never its params, faction or origin. */
export interface TeamAbilityDTO {
  id: string
  /** the badge: "Grudge", "Underdog", "Injunction" */
  family: string
  name: string
  /** with the opponent's full name filled in */
  description: string
}

/** One season in a team's history (E23.3): its place and its part of the Reveal. */
export interface TeamHistorySeasonDTO {
  seasonId: string
  number: number
  rank: number
  w: number
  l: number
  champion: boolean
  item: RevealChangeDTO | null
  settlement: SettlementDTO | null
  gear: GearChangeDTO[]
  teamAbility: TeamAbilityDTO | null
  /** only when that Reveal's Hopper reset was this team's */
  hopper?: { departed: number; arrived: number; returns: number }
}

/** GET /teams/{id}/history: newest first. */
export interface TeamHistoryDTO {
  seasons: TeamHistorySeasonDTO[]
}

/** GET /players/{id}/history: oldest first. */
export interface PlayerHistoryDTO {
  changes: {
    seasonId: string
    seasonNumber: number
    /** the team whose Reveal made the change */
    team: TeamRef
    itemId: string
    /** the item, or the Settlement */
    itemName: string
    change: ChangeDTO
  }[]
  gear: { seasonId: string; seasonNumber: number; change: GearChangeDTO }[]
}

/** A team's place in a season and its record (E23.2). */
export interface HistoryPlaceDTO {
  team: TeamRef
  w: number
  l: number
}

/** An audited season on the History page (E23.2), newest first. */
export interface HistorySeasonDTO {
  id: string
  number: number
  name: string
  champion: HistoryPlaceDTO
  runnerUp: HistoryPlaceDTO
  last: HistoryPlaceDTO
  /** the champion's crowns after the close */
  championCrowns: number
  /** the sky the champion chose for the next season, once revealed */
  sky?: SkyDTO
  /** the team this season's Reveal sent to the Hopper */
  hopper?: { team: TeamRef }
}

/** A team's honours over the audited seasons (E23.2). */
export interface HistoryTeamDTO {
  team: TeamRef
  crowns: number
  titles: number
  seasons: number
  w: number
  l: number
  pct: string
  lastPlaces: number
  /** the season numbers of its Hopper resets */
  hoppered: number[]
}

/** One all-time record (E23.2); seasonNumber on single-season records. */
export interface HistoryRecordDTO {
  id:
    | 'best_season'
    | 'worst_season'
    | 'most_titles'
    | 'most_last_places'
    | 'most_runs'
    | 'fewest_runs_allowed'
    | 'biggest_margin'
  label: string
  value: string
  team: TeamRef
  seasonNumber?: number
}

/** A Hopper reset on the History page (E23.2). */
export interface HistoryHopperResetDTO {
  seasonId: string
  seasonNumber: number
  team: TeamRef
  /** new players who came back from the pool */
  returns: number
}

/** GET /history (E23.2). */
export interface HistoryDTO {
  seasons: HistorySeasonDTO[]
  teams: HistoryTeamDTO[]
  records: HistoryRecordDTO[]
  hopper: { poolCount: number; resets: HistoryHopperResetDTO[] }
}
