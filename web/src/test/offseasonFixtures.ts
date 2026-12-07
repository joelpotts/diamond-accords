// The Offseason page's fixtures (E23.1): a 20-team league's Audit and
// Reveal as GET /seasons/{id}/offseason serves them, the public cycle, and
// a fetch stub. Relative imports: the e2e tests use it too. Names are made
// up (no real people).

import type {
  AuditDTO,
  GearChangeDTO,
  OffseasonDTO,
  PlayerRef,
  PublicCycleDTO,
  RevealDTO,
  RevealTeamDTO,
  SeasonDTO,
  TeamRef,
} from '../types/api'

const NAMES: [string, string, string][] = [
  ['OmniDyne', 'Ironclads', 'OMI'],
  ['Gulp City', 'Snackhawks', 'GUL'],
  ['Helios', 'Blackout', 'HEL'],
  ['Litigrate', 'Gavels', 'LIT'],
  ['Dreamdeck', 'Snoozers', 'DRM'],
  ['Novacast', 'Static', 'NOV'],
  ['Brightline', 'Couriers', 'BRT'],
  ['Kilnworks', 'Embers', 'KLN'],
  ['Pallas', 'Ledgers', 'PAL'],
  ['Quietus', 'Lanterns', 'QUI'],
  ['Saltmarsh', 'Herons', 'SAL'],
  ['Tidewell', 'Pumps', 'TID'],
  ['Umbra', 'Moths', 'UMB'],
  ['Vantage', 'Spires', 'VAN'],
  ['Westgate', 'Tollkeepers', 'WES'],
  ['Xenith', 'Relays', 'XEN'],
  ['Yardline', 'Cranes', 'YAR'],
  ['Zephyr', 'Kites', 'ZEP'],
  ['Arclight', 'Welders', 'ARC'],
  ['Bellweather', 'Rams', 'BEL'],
]

/** 20 teams; OFF_TEAMS[0] is the champion, [19] last place */
export const OFF_TEAMS: TeamRef[] = NAMES.map(([city, name, abbrev], i) => ({
  id: `t_${String(i + 1).padStart(2, '0')}`,
  abbrev,
  city,
  name,
  colors: [`#${(0x203040 + i * 0x070503).toString(16).padStart(6, '0')}`, '#f5f5f5'],
}))

const FIRST = ['Rex', 'Ana', 'Milo', 'Juno', 'Tamsin', 'Ike', 'Noor', 'Oskar', 'Pia', 'Quinn']
const LAST = [
  'Calloway',
  'Lindqvist',
  'Okafor',
  'Brandt',
  'Ferreira',
  'Mbeki',
  'Halvorsen',
  'Duarte',
  'Kowal',
  'Achterberg',
]

/** a made-up player; n picks the name */
export function offPlayer(n: number, nickname = ''): PlayerRef {
  const firstName = FIRST[n % FIRST.length]!
  const lastName = LAST[Math.floor(n / FIRST.length) % LAST.length]!
  return {
    id: `p_${n}`,
    firstName,
    lastName,
    displayName: nickname ? `${firstName} "${nickname}" ${lastName}` : `${firstName} ${lastName}`,
  }
}

const T = OFF_TEAMS
const CHAMP = T[0]!

export const AUDIT: AuditDTO = {
  publishedAt: '2026-12-19T00:00:05Z',
  results: {
    champion: { team: CHAMP, w: 78, l: 36, crowns: 3 },
    runnerUp: { team: T[1]!, w: 74, l: 40, crowns: 1 },
    last: { team: T[19]!, w: 38, l: 76, crowns: 0 },
  },
  categories: [
    ['most-hr', 'Most Home Runs', 'The Long Ball', 'serious', 'player', '41'],
    ['best-avg', 'Best Average', 'The Batting Crown', 'serious', 'player', '.338'],
    ['fewest-errors', 'Fewest Errors', 'Clean Hands', 'serious', 'team', '31'],
    ['most-triples', 'Most Triples', 'The Long Way Round', 'serious', 'team', '22'],
    ['most-foul-balls', 'Most Foul Balls', 'The Souvenir Stand', 'goofy', 'player', '612'],
    ['longest-hr', 'Longest Home Run', 'The Moonshot', 'goofy', 'player', '463 ft'],
    ['most-pickoffs', 'Most Pickoffs', 'Sticky Fingers', 'goofy', 'player', '9'],
    ['best-era', 'Best ERA', 'The Firewall', 'serious', 'player', '2.41'],
  ].map(([id, label, awardName, kind, scope, value], i) => ({
    id: id!,
    label: label!,
    awardName: awardName!,
    kind: kind as 'serious' | 'goofy',
    scope: scope as 'team' | 'player',
    winner: scope === 'player' ? { team: T[i]!, player: offPlayer(i * 3) } : { team: T[i]! },
    value: value!,
  })),
  verdicts: [
    {
      plaintiff: T[3]!,
      defendant: T[2]!,
      stakes: 'Seized Property',
      series: { plaintiffWins: 4, defendantWins: 2, remaining: 0 },
      verdict: 'upheld',
    },
    {
      plaintiff: T[0]!,
      defendant: T[5]!,
      stakes: 'An Injunction',
      series: { plaintiffWins: 4, defendantWins: 2, remaining: 0 },
      verdict: 'upheld',
    },
    {
      plaintiff: T[8]!,
      defendant: T[9]!,
      stakes: 'Damages',
      series: { plaintiffWins: 2, defendantWins: 4, remaining: 0 },
      verdict: 'dismissed',
    },
  ],
  teams: T.map((team, i) => ({
    team,
    rank: i + 1,
    crowns: i === 0 ? 3 : i === 1 ? 1 : 0,
    knownFor: [
      { categoryId: 'most-foul-balls', label: 'Most Foul Balls', rank: 2 },
      { categoryId: 'most-triples', label: 'Most Triples', rank: 4 },
      { categoryId: 'fewest-errors', label: 'Fewest Errors', rank: 1 },
    ],
    // The champion's third crown: the Hopper calls, no candidates.
    candidates:
      i === 0
        ? []
        : ([1, 2, 3] as const).map((slot) => ({
            slot,
            itemId: `item-${i}-${slot}`,
            name: ['Batting Gloves', 'Spring Training', 'Lucky Charm'][slot - 1]!,
            description: ['+5 Contact for one player', 'Every hitter +2', 'A new ability'][
              slot - 1
            ]!,
            categoryId: 'most-triples',
          })),
  })),
}

const gear = (g: Partial<GearChangeDTO>): GearChangeDTO => ({
  kind: 'granted',
  serial: 'thunderclap-bat-0042',
  name: "Hot Sauce's Thunderclap Bat",
  rarity: 'standard',
  slot: 'bat',
  bonuses: [{ label: 'Power', delta: 4 }],
  ...g,
})

/** the Reveal's team entries, last place first */
function revealTeams(hoppered: boolean): RevealTeamDTO[] {
  return [...T].reverse().map((team, j) => {
    const rank = 20 - j
    const i = rank - 1
    const entry: RevealTeamDTO = {
      team,
      rank,
      item:
        hoppered && i === 0
          ? null
          : {
              itemId: `item-${i}-1`,
              name: 'Batting Gloves',
              description: '+5 Contact for one player',
              drawnFrom: ['Batting Gloves', 'Spring Training', 'Lucky Charm'],
              changes: [
                { kind: 'attribute', player: offPlayer(i * 9), label: 'Contact', delta: 5 },
              ],
            },
      settlement: null,
      gear: [],
      teamAbility: null,
    }
    if (rank === 20) {
      // Last place: a Standard piece listed before a Custom one in the
      // ledger; the card still shows the Custom piece first.
      entry.gear = [
        gear({
          serial: 'kit-0007',
          name: 'Plain Kit',
          slot: 'kit',
          to: { team, player: offPlayer(5) },
        }),
        gear({ rarity: 'custom', to: { team, player: offPlayer(0, 'The Piston') } }),
      ]
      entry.item!.changes.push(
        { kind: 'ability', player: offPlayer(0, 'The Piston'), label: 'Moonshot' },
        { kind: 'forget', player: offPlayer(0, 'The Piston'), label: 'Night Owl' },
      )
      entry.teamAbility = {
        id: 'underdog',
        family: 'Underdog',
        name: 'Underdog',
        description: 'Every hitter gets a little lift when trailing late.',
      }
    }
    if (rank === 19) {
      entry.gear = [
        gear({
          kind: 'crafted',
          rarity: 'prototype',
          serial: 'proto-glove-0001',
          name: 'Sponsor Prototype Glove',
          slot: 'glove',
          to: { team, player: offPlayer(11) },
          ability: { id: 'soft-hands', name: 'Soft Hands' },
        }),
      ]
    }
    if (rank === 4) {
      // An upheld Grievance's Settlement, with Seized Property.
      entry.settlement = {
        stakes: 'Seized Property',
        defendant: T[2]!,
        itemId: 'seized-property',
        name: 'Seized Property',
        description: "Take a piece of the defendant's gear.",
        changes: [],
      }
      entry.gear = [
        gear({
          kind: 'seized',
          to: { team, player: offPlayer(31) },
          from: { team: T[2]!, player: offPlayer(22) },
        }),
      ]
    }
    if (rank === 1 && hoppered) {
      entry.settlement = {
        stakes: 'An Injunction',
        defendant: T[5]!,
        skipped: 'hopper',
        changes: [],
      }
    }
    return entry
  })
}

const positions = ['C', '1B', '2B', '3B', 'SS', 'LF', 'CF', 'RF', 'P']

export const REVEAL: RevealDTO = {
  publishedAt: '2026-12-20T12:00:05Z',
  sky: { name: 'Warning-Light Red', color: '#c8323c' },
  teams: revealTeams(true),
  hopper: {
    team: CHAMP,
    crownsBefore: 3,
    departed: positions.map((position, k) => ({
      player: offPlayer(k),
      order: k + 1,
      position,
    })),
    arrived: positions.map((position, k) => ({
      player: offPlayer(50 + k, k === 2 ? 'Second Wind' : ''),
      order: k + 1,
      position,
      fromHopper: k === 2 || k === 6,
      ...(k === 2 || k === 6 ? { lastTeam: T[7]!, lastSeasonNumber: 1 } : {}),
    })),
  },
}

/** a Reveal whose champion had two crowns: no Hopper */
export const REVEAL_NO_HOPPER: RevealDTO = {
  publishedAt: '2026-12-13T12:00:05Z',
  teams: revealTeams(false),
  hopper: null,
}

export const AUDIT_NO_HOPPER: AuditDTO = {
  ...AUDIT,
  publishedAt: '2026-12-12T00:00:05Z',
  results: { ...AUDIT.results, champion: { team: CHAMP, w: 70, l: 44, crowns: 2 } },
  teams: AUDIT.teams.map((t, i) =>
    i === 0 ? { ...t, crowns: 2, candidates: AUDIT.teams[1]!.candidates } : t,
  ),
}

export const OFF_SEASONS: SeasonDTO[] = [
  {
    id: 'S1',
    name: 'Season 1',
    number: 1,
    status: 'completed',
    statsSealed: false,
    startsAt: '2026-12-07T00:00:00Z',
  },
  {
    id: 'S2',
    name: 'Season 2',
    number: 2,
    status: 'completed',
    statsSealed: false,
    startsAt: '2026-12-14T00:00:00Z',
  },
  {
    id: 'S3',
    name: 'Season 3',
    number: 3,
    status: 'scheduled',
    statsSealed: true,
    startsAt: '2026-12-21T00:00:00Z',
  },
]

/** the cycle on a weekend, on season 2 */
export function offCycle(state: PublicCycleDTO['state'], seasonId = 'S2'): PublicCycleDTO {
  return {
    enabled: true,
    state,
    seasonId,
    seasonNumber: Number(seasonId.slice(1)),
    auditAt: '2026-12-19T00:00:00Z',
    revealAt: '2026-12-20T12:00:00Z',
    nextSeasonAt: '2026-12-21T00:00:00Z',
  }
}

/** what each season's offseason holds in a scenario */
export type OffseasonScenario = Record<string, Pick<OffseasonDTO, 'audit' | 'reveal'>>

/** S1 revealed without a Hopper; S2 revealed with one (the default) */
export const REVEALED: OffseasonScenario = {
  S1: { audit: AUDIT_NO_HOPPER, reveal: REVEAL_NO_HOPPER },
  S2: { audit: AUDIT, reveal: REVEAL },
}

/** Saturday: S2's Audit is out, its Reveal isn't */
export const AUDITED: OffseasonScenario = {
  S1: REVEALED.S1!,
  S2: { audit: AUDIT, reveal: null },
}

/** no Audit anywhere yet */
export const NONE: OffseasonScenario = {}

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

/**
 * offseasonFetch answers /cycle, /seasons and /seasons/{id}/offseason;
 * calls records every URL. A season with nothing in the scenario answers
 * with null parts, an unknown one 404.
 */
export function offseasonFetch(
  calls: string[] = [],
  scenario: OffseasonScenario = REVEALED,
  cycle: PublicCycleDTO = offCycle('revealed'),
  seasons: SeasonDTO[] = OFF_SEASONS,
) {
  return async (u: string): Promise<Response> => {
    const url = new URL(u, 'http://x')
    calls.push(url.pathname + url.search)
    const p = url.pathname
    if (p === '/api/v1/cycle') return json(200, cycle)
    if (p === '/api/v1/seasons') return json(200, { seasons })
    const m = p.match(/^\/api\/v1\/seasons\/([^/]+)\/offseason$/)
    if (m && seasons.some((s) => s.id === m[1])) {
      const s = seasons.find((x) => x.id === m[1])!
      const body: OffseasonDTO = {
        season: { id: s.id, number: s.number ?? null },
        audit: scenario[s.id]?.audit ?? null,
        reveal: scenario[s.id]?.reveal ?? null,
      }
      return json(200, body)
    }
    return json(404, { error: { code: 'not_found', message: 'not found' } })
  }
}
