// The history reads' fixtures (E23.3): GET /teams/{id}/history and
// GET /players/{id}/history for the team fixtures' Comets. Relative
// imports: the e2e tests use it too. Made-up names only.

import type {
  GearChangeDTO,
  HistoryDTO,
  HistorySeasonDTO,
  HistoryTeamDTO,
  PlayerHistoryDTO,
  PlayerRef,
  TeamHistoryDTO,
  TeamRef,
} from '../types/api'

const COMETS: TeamRef = {
  id: 't_1',
  abbrev: 'BCN',
  city: 'Barcelona',
  name: 'Comets',
  colors: ['#002D72', '#FFC72C'],
}
const PILOTS: TeamRef = {
  id: 't_2',
  abbrev: 'POR',
  city: 'Porto',
  name: 'Pilots',
  colors: ['#5B2C83', '#F2F2F2'],
}

/** the team fixtures' shortstop, as a change names them */
export const SS: PlayerRef = {
  id: 'p_ss',
  firstName: 'Sam',
  lastName: 'Rivera',
  displayName: 'Sam Rivera',
}
const CF: PlayerRef = { id: 'p_cf', firstName: 'Ada', lastName: 'Abe', displayName: 'Ada Abe' }

const stolenBat: GearChangeDTO = {
  kind: 'stolen',
  serial: 'piston-bat-0042',
  name: 'Piston Bat',
  rarity: 'custom',
  slot: 'bat',
  to: { team: COMETS, player: SS },
  from: {
    team: PILOTS,
    player: { id: 'p_x', firstName: 'Kit', lastName: 'Moss', displayName: 'Kit Moss' },
  },
  bonuses: [{ label: 'Power', delta: 4 }],
}

/** the Comets' history: season 3 (champions, then the Hopper) and season 2 */
export function teamHistory(): TeamHistoryDTO {
  return {
    seasons: [
      {
        seasonId: 'S3',
        number: 3,
        rank: 1,
        w: 68,
        l: 46,
        champion: true,
        item: null,
        settlement: null,
        gear: [],
        teamAbility: null,
        hopper: { departed: 9, arrived: 9, returns: 2 },
      },
      {
        seasonId: 'S2',
        number: 2,
        rank: 3,
        w: 60,
        l: 54,
        champion: false,
        item: {
          itemId: 'remedial-batting-clinic',
          name: 'Remedial Batting Clinic',
          description: '+5 Contact for one player',
          drawnFrom: ['Remedial Batting Clinic', 'Capsule Gift', 'Spring Training'],
          changes: [
            { kind: 'attribute', player: SS, label: 'Contact', delta: 5 },
            { kind: 'ability', player: CF, label: 'Moonshot' },
            { kind: 'forget', player: CF, label: 'Night Owl' },
          ],
        },
        settlement: {
          stakes: 'Seized Property',
          defendant: PILOTS,
          itemId: 'seized-property',
          name: 'Seized Property',
          description: "Take a piece of the defendant's gear.",
          changes: [],
        },
        gear: [
          stolenBat,
          {
            kind: 'granted',
            serial: 'kit-0007',
            name: 'Plain Kit',
            rarity: 'standard',
            slot: 'kit',
            to: { team: COMETS, player: CF },
            bonuses: [{ label: 'Speed', delta: 2 }],
          },
        ],
        teamAbility: {
          id: 'grudge',
          family: 'Grudge',
          name: 'Grudge',
          description: 'Every hitter is sharper against the Porto Pilots.',
        },
      },
    ],
  }
}

/** the shortstop's history; everyone else has none */
export function playerHistory(id: string): PlayerHistoryDTO {
  if (id !== SS.id) return { changes: [], gear: [] }
  return {
    changes: [
      {
        seasonId: 'S2',
        seasonNumber: 2,
        team: COMETS,
        itemId: 'remedial-batting-clinic',
        itemName: 'Remedial Batting Clinic',
        change: { kind: 'attribute', player: SS, label: 'Contact', delta: 5 },
      },
      {
        seasonId: 'S2',
        seasonNumber: 2,
        team: COMETS,
        itemId: 'capsule-gift',
        itemName: 'Capsule Gift',
        change: { kind: 'forget', player: SS, label: 'Night Owl' },
      },
    ],
    gear: [{ seasonId: 'S2', seasonNumber: 2, change: stolenBat }],
  }
}

// GET /history (E23.2): six audited seasons over six teams. The Comets won
// three in a row and were Hoppered in Season 3's Reveal (two returns);
// Season 6's Reveal isn't out, so it has no sky yet. The best record is a
// tie (70-44 in Seasons 1 and 6): the earlier season holds it.

const LEAGUE: TeamRef[] = [
  COMETS,
  PILOTS,
  { id: 't_3', abbrev: 'LIS', city: 'Lisbon', name: 'Larks', colors: ['#1B5E20', '#FFFFFF'] },
  { id: 't_4', abbrev: 'OSL', city: 'Oslo', name: 'Owls', colors: ['#B71C1C', '#FFFFFF'] },
  {
    id: 't_5',
    abbrev: 'GCS',
    city: 'Gulp City',
    name: 'Snackhawks',
    colors: ['#F57F17', '#000000'],
  },
  { id: 't_6', abbrev: 'DDS', city: 'Dreamdeck', name: 'Snoozers', colors: ['#4A148C', '#FFFFFF'] },
]
const [BCN, POR, LIS, OSL, GCS, DDS] = LEAGUE as [
  TeamRef,
  TeamRef,
  TeamRef,
  TeamRef,
  TeamRef,
  TeamRef,
]

const place = (team: TeamRef, w: number, l: number) => ({ team, w, l })
const sky = (name: string, color: string) => ({ name, color })

/** the six seasons, newest first */
function historySeasons(): HistorySeasonDTO[] {
  return [
    {
      id: 'S6',
      number: 6,
      name: 'Season 6',
      champion: place(POR, 70, 44),
      runnerUp: place(LIS, 66, 48),
      last: place(DDS, 40, 74),
      championCrowns: 2,
    },
    {
      id: 'S5',
      number: 5,
      name: 'Season 5',
      champion: place(LIS, 68, 46),
      runnerUp: place(POR, 65, 49),
      last: place(GCS, 42, 72),
      championCrowns: 1,
      sky: sky('Pilot-Light Blue', '#1E88E5'),
    },
    {
      id: 'S4',
      number: 4,
      name: 'Season 4',
      champion: place(POR, 64, 50),
      runnerUp: place(OSL, 63, 51),
      last: place(DDS, 31, 83),
      championCrowns: 1,
      sky: sky('Larkspur', '#7E57C2'),
    },
    {
      id: 'S3',
      number: 3,
      name: 'Season 3',
      champion: place(BCN, 69, 45),
      runnerUp: place(GCS, 60, 54),
      last: place(DDS, 45, 69),
      championCrowns: 3,
      sky: sky('Comet Gold', '#FFC72C'),
      hopper: { team: BCN },
    },
    {
      id: 'S2',
      number: 2,
      name: 'Season 2',
      champion: place(BCN, 66, 48),
      runnerUp: place(POR, 64, 50),
      last: place(OSL, 44, 70),
      championCrowns: 2,
      sky: sky('Harbour Navy', '#002D72'),
    },
    {
      id: 'S1',
      number: 1,
      name: 'Season 1',
      champion: place(BCN, 70, 44),
      runnerUp: place(LIS, 61, 53),
      last: place(DDS, 39, 75),
      championCrowns: 1,
      sky: sky('Warning-Light Red', '#C8102E'),
    },
  ]
}

const team = (
  t: TeamRef,
  crowns: number,
  titles: number,
  w: number,
  l: number,
  pct: string,
  lastPlaces: number,
  hoppered: number[] = [],
): HistoryTeamDTO => ({ team: t, crowns, titles, seasons: 6, w, l, pct, lastPlaces, hoppered })

/** the History page's fixture league */
export function leagueHistory(): HistoryDTO {
  return {
    seasons: historySeasons(),
    teams: [
      team(BCN, 0, 3, 380, 304, '.556', 0, [3]),
      team(POR, 2, 2, 378, 306, '.553', 0),
      team(LIS, 1, 1, 360, 324, '.526', 0),
      team(OSL, 0, 0, 330, 354, '.482', 1),
      team(GCS, 0, 0, 320, 364, '.468', 1),
      team(DDS, 0, 0, 284, 400, '.415', 4),
    ],
    records: [
      { id: 'best_season', label: 'Best record', value: '70-44', team: BCN, seasonNumber: 1 },
      { id: 'worst_season', label: 'Worst record', value: '31-83', team: DDS, seasonNumber: 4 },
      { id: 'most_titles', label: 'Most titles', value: '3', team: BCN },
      { id: 'most_last_places', label: 'Most last-place finishes', value: '4', team: DDS },
      { id: 'most_runs', label: 'Most runs in a season', value: '712', team: POR, seasonNumber: 6 },
      {
        id: 'fewest_runs_allowed',
        label: 'Fewest runs allowed in a season',
        value: '401',
        team: LIS,
        seasonNumber: 5,
      },
      {
        id: 'biggest_margin',
        label: 'Biggest title margin',
        value: '9 games',
        team: BCN,
        seasonNumber: 3,
      },
    ],
    hopper: { poolCount: 17, resets: [{ seasonId: 'S3', seasonNumber: 3, team: BCN, returns: 2 }] },
  }
}

/** an empty league: every team with zeros */
export function emptyHistory(): HistoryDTO {
  return {
    seasons: [],
    teams: LEAGUE.map((t) => ({
      team: t,
      crowns: 0,
      titles: 0,
      seasons: 0,
      w: 0,
      l: 0,
      pct: '.000',
      lastPlaces: 0,
      hoppered: [],
    })),
    records: [],
    hopper: { poolCount: 0, resets: [] },
  }
}

/** historyFetch answers GET /history (and records every URL). */
export function historyFetch(calls: string[] = [], body: HistoryDTO = leagueHistory()) {
  return async (u: string): Promise<Response> => {
    const url = new URL(u, 'http://x')
    calls.push(url.pathname + url.search)
    if (url.pathname === '/api/v1/history')
      return new Response(JSON.stringify(body), { status: 200 })
    if (url.pathname === '/api/v1/seasons')
      return new Response(JSON.stringify({ seasons: [] }), { status: 200 })
    return new Response(JSON.stringify({ error: { code: 'not_found', message: 'no' } }), {
      status: 404,
    })
  }
}
