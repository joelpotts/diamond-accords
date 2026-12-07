// A team and its players for the team and player pages' tests (E12.4): a
// fetch stub answering GET /teams/{id}, GET /players/{id} and GET /seasons
// the way the server does, with 404s for anything else. Relative imports:
// the e2e tests use it too.

import type {
  CareerDTO,
  CareerSeasonDTO,
  GameLogRowDTO,
  LineupEntryDTO,
  PlayerDetailDTO,
  PlayerSummaryDTO,
  RatingsDTO,
  SeasonBattingDTO,
  SeasonPitchingDTO,
  TeamDetailDTO,
} from '../types/api'
import type { AbilitySummary } from '../types/abilities'
import { heldGear } from './gearFixtures'
import { playerHistory, teamHistory } from './historyFixtures'

export const TEAM_REF = {
  id: 't_1',
  abbrev: 'BCN',
  city: 'Barcelona',
  name: 'Comets',
  colors: ['#002D72', '#FFC72C'] as [string, string],
}

const CLUTCH: AbilitySummary = {
  id: 'clutch_gene',
  name: 'Clutch Gene',
  description: '+12 Contact with runners in scoring position after the 6th inning.',
  polarity: 'positive',
  owner: 'batter',
}
const ICE: AbilitySummary = {
  id: 'ice_veins',
  name: 'Ice Veins',
  description: 'Keeps control with the bases loaded.',
  polarity: 'positive',
  owner: 'pitcher',
}

// Batting order: position, last name, ratings (fielding/catching/pitching
// only where they apply).
const ORDER: [string, string, RatingsDTO][] = [
  ['CF', 'Abe', { batting: 61, power: 45, running: 80, fielding: 70, overall: 64 }],
  ['SS', 'Rivera', { batting: 66, power: 52, running: 71, fielding: 74, overall: 68 }],
  ['1B', 'Okafor', { batting: 72, power: 85, running: 30, fielding: 50, overall: 66 }],
  ['LF', 'Berg', { batting: 58, power: 63, running: 55, fielding: 47, overall: 56 }],
  ['3B', 'Silva', { batting: 55, power: 60, running: 40, fielding: 62, overall: 55 }],
  ['RF', 'Mori', { batting: 50, power: 57, running: 61, fielding: 58, overall: 54 }],
  ['C', 'Duarte', { batting: 44, power: 41, running: 25, fielding: 60, catching: 77, overall: 52 }],
  ['2B', 'Lund', { batting: 52, power: 35, running: 66, fielding: 69, overall: 53 }],
  ['P', 'Novak', { batting: 22, power: 18, running: 35, pitching: 81, overall: 70 }],
]

export const playerId = (pos: string) => `p_${pos.toLowerCase()}`

function summary([pos, last, ratings]: (typeof ORDER)[number]): PlayerSummaryDTO {
  return {
    id: playerId(pos),
    firstName: 'Sam',
    lastName: last,
    displayName: pos === 'SS' ? `Sam "Flash" ${last}` : `Sam ${last}`,
    nickname: pos === 'SS' ? 'Flash' : undefined,
    bats: pos === 'P' ? 'L' : 'R',
    throws: 'R',
    positions: [pos],
    team: TEAM_REF,
    ratings,
  }
}

export function batting(g: number, i = 0): SeasonBattingDTO {
  return {
    g,
    pa: 4 * g,
    ab: 3 * g + i,
    r: i,
    h: g + i,
    d2b: 1,
    d3b: 0,
    hr: i,
    rbi: 2 * i,
    bb: g,
    so: g - 1,
    hbp: 0,
    sb: i % 3,
    cs: 0,
    avg: (g + i) / (3 * g + i),
    obp: 0.35,
    slg: 0.45,
    ops: 0.8,
  }
}

export const PITCHING_LINE: SeasonPitchingDTO = {
  g: 10,
  ip: '88.2',
  h: 70,
  r: 30,
  er: 27,
  bb: 20,
  so: 95,
  hr: 8,
  w: 7,
  l: 3,
  era: 2.74,
  whip: 1.02,
}

export function lineup(): LineupEntryDTO[] {
  return ORDER.map((o, i) => ({
    slot: i + 1,
    position: o[0],
    player: summary(o),
    abilities: o[0] === 'SS' ? [CLUTCH] : o[0] === 'P' ? [ICE] : [],
    pitches:
      o[0] === 'P'
        ? [
            { kind: 'FourSeam', grade: 75 },
            { kind: 'Slider', grade: 68 },
            { kind: 'Changeup', grade: 55 },
          ]
        : undefined,
    batting: batting(10, i),
    pitching: o[0] === 'P' ? PITCHING_LINE : undefined,
  }))
}

/** the Comets' team ability this season (E21.3) */
export const GRUDGE = {
  id: 'grudge',
  family: 'Grudge',
  name: 'Grudge',
  description: 'Every hitter is sharper against the Porto Pilots.',
}

export function teamDetail(): TeamDetailDTO {
  return {
    ...TEAM_REF,
    league: 'L1',
    division: 'D1',
    teamAbilities: [GRUDGE],
    crowns: 2,
    titles: 3,
    allTime: { w: 412, l: 386, pct: '.516', seasons: 7 },
    leagueName: 'Atlantic League',
    divisionName: 'North',
    record: { w: 7, l: 3 },
    divisionRank: 2,
    park: 'Harbour Field',
    season: 'S1',
    lineup: lineup(),
    pitcherId: playerId('P'),
    stats: {
      games: 10,
      rs: 52,
      ra: 30,
      batting: { ...batting(10, 3), avg: 0.268 },
      pitching: PITCHING_LINE,
    },
  }
}

const LOG_TOTAL = 25

function logRow(i: number, pitcher: boolean): GameLogRowDTO {
  return {
    gameId: `S1-G${String(100 - i).padStart(4, '0')}`,
    gameDay: 25 - i,
    endedAt: '2026-01-05T10:15:00Z',
    opponent: 'POR',
    home: i % 2 === 0,
    score: { away: 2, home: i % 3 === 0 ? 5 : 1 },
    batting: {
      ...batting(1, i % 2),
      avg: undefined,
      obp: undefined,
      slg: undefined,
      ops: undefined,
    },
    pitching: pitcher
      ? { ...PITCHING_LINE, g: 1, ip: '9.0', h: 6, r: 1, er: 1, bb: 2, so: 8, hr: 0, w: 1, l: 0 }
      : undefined,
  }
}

/** the team the shortstop played for too, last season */
export const OTHER_TEAM = {
  id: 't_2',
  abbrev: 'POR',
  city: 'Porto',
  name: 'Pilots',
  colors: ['#5B2C83', '#F2F2F2'] as [string, string],
}

/** LAST_SEASON is the season before S1, the one careers have. */
export const LAST_SEASON = { id: 'S0', name: 'Old' }

/** sumBatting adds lines and recomputes AVG from the sums, as the server does. */
function sumBatting(lines: SeasonBattingDTO[]): SeasonBattingDTO {
  const keys = [
    'g',
    'pa',
    'ab',
    'r',
    'h',
    'd2b',
    'd3b',
    'hr',
    'rbi',
    'bb',
    'so',
    'hbp',
    'sb',
    'cs',
  ] as const
  const out = Object.fromEntries(
    keys.map((k) => [k, lines.reduce((n, l) => n + l[k], 0)]),
  ) as unknown as SeasonBattingDTO
  return { ...out, avg: out.h / out.ab, obp: 0.36, slg: 0.44, ops: 0.8 }
}

/**
 * career is a lineup entry's career: last season (S0) with this team, and
 * for the shortstop a second S0 row with another team (two rows, so a
 * totals row). The pitcher has pitching rows too.
 */
export function career(entry: LineupEntryDTO): CareerDTO {
  const pitcher = entry.position === 'P'
  const seasons: CareerSeasonDTO[] = [
    {
      season: LAST_SEASON,
      team: TEAM_REF,
      batting: batting(20, entry.slot),
      pitching: pitcher
        ? { ...PITCHING_LINE, g: 20, ip: '170.1', era: 3.12, w: 11, l: 9 }
        : undefined,
    },
  ]
  if (entry.position === 'SS')
    seasons.push({ season: LAST_SEASON, team: OTHER_TEAM, batting: batting(5, 1) })
  return {
    seasons,
    batting: sumBatting(seasons.flatMap((r) => (r.batting ? [r.batting] : []))),
    pitching: seasons[0]!.pitching,
  }
}

/** playerDetail is GET /players/{id} for one of the 9, with a page of the log. */
export function playerDetail(id: string, offset = 0, limit = 20): PlayerDetailDTO | undefined {
  const entry = lineup().find((e) => e.player.id === id)
  if (!entry) return undefined
  const pitcher = entry.position === 'P'
  const items = Array.from({ length: Math.max(0, Math.min(limit, LOG_TOTAL - offset)) }, (_, k) =>
    logRow(offset + k, pitcher),
  )
  return {
    ...entry.player,
    pitches: entry.pitches ?? [],
    abilities: entry.abilities,
    // the shortstop carries a Custom bat and a stolen Prototype glove (E20.3)
    gear: entry.position === 'SS' ? heldGear(entry.player, TEAM_REF) : [],
    season: {
      id: 'S1',
      avg: entry.batting?.avg,
      hr: entry.batting?.hr,
      era: entry.pitching?.era,
      batting: entry.batting,
      pitching: entry.pitching,
    },
    gameLog: { items, limit, offset, total: LOG_TOTAL },
    career: career(entry),
    // the shortstop went into the Hopper and came back (E22.1)
    hopper:
      entry.position === 'SS'
        ? {
            inPool: false,
            events: [
              { seasonNumber: 1, kind: 'entered', team: OTHER_TEAM },
              { seasonNumber: 2, kind: 'returned', team: TEAM_REF },
            ],
          }
        : undefined,
  }
}

/** a player in the Hopper pool: no team (E22.1) */
export const POOL_ID = 'p_pool'

export function poolPlayer(): PlayerDetailDTO {
  const base = playerDetail(playerId('C'))!
  const { team: _team, ...rest } = base
  return {
    ...rest,
    id: POOL_ID,
    gameLog: { items: [], limit: 20, offset: 0, total: 0 },
    hopper: { inPool: true, events: [{ seasonNumber: 3, kind: 'entered', team: TEAM_REF }] },
  }
}

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const notFound = () => json({ error: { code: 'not_found', message: 'not found' } }, 404)

/** teamFetch answers the team and player pages' requests, recording each URL in calls. */
export function teamFetch(calls: string[] = []) {
  return async (input: string | URL | Request): Promise<Response> => {
    const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    calls.push(raw)
    const url = new URL(raw, 'http://localhost')
    const path = url.pathname.replace(/^\/api\/v1/, '')
    if (path === '/seasons')
      return json({ seasons: [{ id: 'S1', name: 'Season 1', status: 'running' }] })
    if (path === `/teams/${TEAM_REF.id}`) return json(teamDetail())
    // the Team page's streak comes from the standings
    if (path === '/seasons/S1/standings')
      return json({
        season: 'S1',
        leagues: [
          {
            name: 'Atlantic League',
            divisions: [
              {
                name: 'North',
                teams: [
                  {
                    team: TEAM_REF,
                    w: 7,
                    l: 3,
                    pct: '.700',
                    gb: '-',
                    rs: 52,
                    ra: 30,
                    diff: 22,
                    streak: 'W2',
                    last10: [],
                    crowns: 2,
                    teamAbilities: [GRUDGE],
                  },
                ],
              },
            ],
          },
        ],
      })
    if (path === `/teams/${TEAM_REF.id}/history`) return json(teamHistory())
    const h = /^\/players\/([^/]+)\/history$/.exec(path)
    if (h) {
      const id = decodeURIComponent(h[1]!)
      return id === POOL_ID || playerDetail(id) ? json(playerHistory(id)) : notFound()
    }
    if (path === `/players/${POOL_ID}`) return json(poolPlayer())
    const m = /^\/players\/([^/]+)$/.exec(path)
    if (m) {
      const p = playerDetail(
        decodeURIComponent(m[1]!),
        Number(url.searchParams.get('gameLogOffset') ?? 0),
        Number(url.searchParams.get('gameLogLimit') ?? 20),
      )
      return p ? json(p) : notFound()
    }
    return notFound()
  }
}
