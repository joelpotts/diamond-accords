// A 6-team × 20-game dev season for the league pages' tests (E12.3): a
// fetch stub that answers /seasons, /teams, the schedule, standings and
// leaders the way the server does.

import type {
  LeadersDTO,
  Page,
  ScheduleGameDTO,
  SeasonDetailDTO,
  HeadToHeadDTO,
  StandingsDTO,
  StandingsRowDTO,
} from '../types/api'

export const TEAMS = ['BCN', 'POR', 'LIS', 'OSL', 'ROM', 'VIE'].map((abbrev, i) => ({
  id: `t_${i + 1}`,
  abbrev,
  city: `City ${i + 1}`,
  name: abbrev,
  colors: ['#000000', '#ffffff'] as [string, string],
  league: i < 3 ? 'L1' : 'L2',
  division: i < 3 ? 'D1' : 'D2',
}))

/**
 * Every team plays every game-day. Game-day 3 is today: days 1-2 are final,
 * day 3 has a final (in extras), a live and a failed game.
 */
export function seasonGames(days = 20): ScheduleGameDTO[] {
  const out: ScheduleGameDTO[] = []
  for (let day = 1; day <= days; day++) {
    for (let k = 0; k < 3; k++) {
      const away = TEAMS[(day + k) % 6]!
      const home = TEAMS[(day + k + 3) % 6]!
      const g: ScheduleGameDTO = {
        gameId: `S1-G${String((day - 1) * 3 + k + 1).padStart(4, '0')}`,
        gameDay: day,
        scheduledAt: new Date(Date.UTC(2026, 0, 5, 0, (day - 1) * 2))
          .toISOString()
          .replace('.000', ''),
        status: 'scheduled',
        away: { id: away.id, abbrev: away.abbrev },
        home: { id: home.id, abbrev: home.abbrev },
      }
      if (day < 3 || (day === 3 && k === 0)) {
        Object.assign(g, {
          status: 'final',
          awayScore: 3 + k,
          homeScore: 2,
          innings: day === 3 ? 10 : 9,
        })
      } else if (day === 3 && k === 1) g.status = 'in_progress'
      else if (day === 3 && k === 2) g.status = 'failed'
      out.push(g)
    }
  }
  return out
}

const row = (
  i: number,
  w: number,
  l: number,
  pct: string,
  gb: string,
  streak: string,
): StandingsRowDTO => ({
  team: { ...TEAMS[i]!, colors: TEAMS[i]!.colors },
  w,
  l,
  pct,
  gb,
  rs: 10 + w,
  ra: 10 + l,
  diff: w - l,
  streak,
  last10: Array.from({ length: w + l }, (_, k) => (k < w ? 'W' : 'L')),
  // BCN has two crowns and an Underdog, OSL one crown (E23.3)
  crowns: i === 0 ? 2 : i === 3 ? 1 : 0,
  teamAbilities:
    i === 0
      ? [
          {
            id: 'underdog',
            family: 'Underdog',
            name: 'Underdog',
            description: 'Every hitter gets a little lift when trailing late.',
          },
        ]
      : [],
})

export const STANDINGS: StandingsDTO = {
  season: 'S1',
  leagues: [
    {
      name: 'League 1',
      divisions: [
        {
          name: 'Division 1',
          teams: [
            row(0, 2, 0, '1.000', '-', 'W2'),
            row(1, 1, 1, '.500', '1', 'L1'),
            row(2, 0, 2, '.000', '2', 'L2'),
          ],
        },
      ],
    },
    {
      name: 'League 2',
      divisions: [
        {
          name: 'Division 2',
          teams: [
            row(3, 2, 1, '.667', '-', 'W1'),
            row(4, 1, 1, '.500', '.5', 'W1'),
            row(5, 0, 2, '.000', '1.5', 'L2'),
          ],
        },
      ],
    },
  ],
}

// Each pair once, as [team, opponent, team's wins, team's losses]; the
// fixture lists both directions. t_5 and t_6 never met.
const PAIRS: [number, number, number, number][] = [
  [1, 2, 1, 0],
  [1, 3, 1, 0],
  [2, 3, 1, 0],
  [4, 5, 1, 1],
  [4, 6, 1, 0],
  [1, 4, 2, 0], // interleague
  [2, 5, 0, 1], // interleague
]

export const HEAD_TO_HEAD: HeadToHeadDTO = {
  season: 'S1',
  records: PAIRS.flatMap(([a, b, w, l]) => [
    { team: `t_${a}`, opponent: `t_${b}`, w, l },
    { team: `t_${b}`, opponent: `t_${a}`, w: l, l: w },
  ]).sort((x, y) => x.team.localeCompare(y.team) || x.opponent.localeCompare(y.opponent)),
}

export function leaders(stat: string, limit: number): LeadersDTO {
  const rate = ['avg', 'obp', 'slg', 'ops', 'era', 'whip', 'k9'].includes(stat)
  return {
    season: 'S1',
    stat,
    qualified: rate,
    rows: Array.from({ length: Math.min(limit, 12) }, (_, i) => ({
      rank: i + 1,
      playerId: `p_${stat}_${i}`,
      name: `Player ${i}`,
      teamAbbrev: TEAMS[i % 6]!.abbrev,
      value: rate ? 0.4 - i / 100 : 20 - i,
    })),
  }
}

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status })

/** leagueFetch answers the league endpoints; calls records every URL. */
export function leagueFetch(calls: string[] = [], days = 20) {
  const games = seasonGames(days)
  const detail: SeasonDetailDTO = {
    id: 'S1',
    name: 'Dev',
    status: 'running',
    statsSealed: false,
    gameDays: 20,
    currentGameDay: 3,
    // the season's sky, chosen at the last Reveal (E23.3)
    sky: { name: 'Warning-Light Red', color: '#C8102E' },
  }
  return async (u: string): Promise<Response> => {
    const url = new URL(u, 'http://x')
    calls.push(url.pathname + url.search)
    const p = url.pathname
    const q = url.searchParams
    if (p === '/api/v1/seasons')
      return json(200, { seasons: [detail, { id: 'S0', name: 'Old', status: 'completed' }] })
    if (p === '/api/v1/teams') return json(200, { teams: TEAMS })
    const m = p.match(/^\/api\/v1\/seasons\/([^/]+)(\/[\w-]+)?$/)
    if (!m || (m[1] !== 'S1' && m[1] !== 'S0'))
      return json(404, { error: { code: 'not_found', message: 'season not found' } })
    switch (m[2]) {
      case undefined:
        return json(200, { ...detail, id: m[1] })
      case '/schedule': {
        let items = games
        if (q.get('gameDay')) items = items.filter((g) => g.gameDay === Number(q.get('gameDay')))
        if (q.get('team'))
          items = items.filter((g) => g.away.id === q.get('team') || g.home.id === q.get('team'))
        const limit = Number(q.get('limit') ?? 50)
        const offset = Number(q.get('offset') ?? 0)
        const page: Page<ScheduleGameDTO> = {
          items: items.slice(offset, offset + limit),
          limit,
          offset,
          total: items.length,
        }
        return json(200, page)
      }
      case '/standings':
        return json(200, STANDINGS)
      case '/head-to-head':
        return json(200, { ...HEAD_TO_HEAD, season: m[1] })
      case '/leaders':
        return json(200, leaders(q.get('stat') ?? '', Number(q.get('limit') ?? 10)))
    }
    return json(404, { error: { code: 'not_found', message: 'no route' } })
  }
}
