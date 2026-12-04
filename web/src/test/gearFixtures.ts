// Gear fixtures (E20.3): pieces for the player page, a gear page and the
// Lost & Found, and gearFetch answering their requests. Relative imports
// only: Playwright specs import this file too.
import type { GearDTO, GearPageDTO, Page, PlayerRef, TeamRef } from '../types/api'

const HOLDER: PlayerRef = {
  id: 'p_ss',
  firstName: 'Rex',
  lastName: 'Calloway',
  displayName: 'Rex "Hot Sauce" Calloway',
}
const TEAM: TeamRef = {
  id: 't_1',
  abbrev: 'GCS',
  city: 'Gulp City',
  name: 'Snackhawks',
  colors: ['#c8102e', '#ffd100'],
}
const VICTIM_TEAM: TeamRef = {
  id: 't_2',
  abbrev: 'HBO',
  city: 'Helios',
  name: 'Blackout',
  colors: ['#111111', '#ff8800'],
}

/** A Custom bat made for its holder and a stolen Prototype glove. */
export function heldGear(holder: PlayerRef = HOLDER, team: TeamRef = TEAM): GearDTO[] {
  return [
    {
      serial: 'piston-bat-0042',
      name: "Hot Sauce's Thunderclap Bat",
      serialName: 'Piston Bat #0042',
      typeName: 'Piston Bat',
      description: "There's a piston in the handle. It hisses on the follow-through.",
      slot: 'bat',
      rarity: 'custom',
      bonuses: [
        { attr: 'Power', amount: 4 },
        { attr: 'Gap', amount: 2 },
      ],
      madeFor: holder,
      holder,
      holderTeam: team,
      provenance: 'Issued before Season 1',
    },
    {
      serial: 'recoil-glove-0001',
      name: 'Recoil Glove MK-II',
      serialName: 'Recoil Glove #0001',
      typeName: 'Recoil Glove',
      description: 'Stores the sting of every catch and gives it back on the throw.',
      slot: 'glove',
      rarity: 'prototype',
      bonuses: [
        { attr: 'ArmStrength', amount: 4 },
        { attr: 'ArmAccuracy', amount: 2 },
      ],
      ability: {
        id: 'cannon_arm',
        name: 'Cannon Arm',
        description: 'Throws hard.',
        polarity: 'positive',
        owner: 'fielder',
      },
      holder,
      holderTeam: team,
      provenance: 'Stolen from the Helios Blackout, Season 3',
    },
  ]
}

/** GET /gear/recoil-glove-0001. */
export function gearPage(): GearPageDTO {
  const piece = heldGear()[1]!
  return {
    piece,
    history: [
      { seq: 1, season: 0, kind: 'issued', text: 'Issued before Season 1', toTeam: VICTIM_TEAM },
      {
        seq: 2,
        season: 3,
        kind: 'stolen',
        text: 'Stolen from the Helios Blackout, Season 3',
        fromTeam: VICTIM_TEAM,
        toPlayer: HOLDER,
        toTeam: TEAM,
      },
    ],
  }
}

/** n Lost & Found pieces, by serial. */
export function lostPieces(n: number): GearDTO[] {
  return Array.from({ length: n }, (_, i) => ({
    serial: `gavel-bat-${String(i + 1).padStart(4, '0')}`,
    name: `Gavel Bat #${String(i + 1).padStart(4, '0')}`,
    serialName: `Gavel Bat #${String(i + 1).padStart(4, '0')}`,
    typeName: 'Gavel Bat',
    description: 'Turned from courtroom hardwood. Every hit sounds like a ruling.',
    slot: 'bat' as const,
    rarity: 'standard' as const,
    bonuses: [{ attr: 'Contact', amount: 3 }],
    provenance: 'In the Lost & Found since Season 2',
  }))
}

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

/** gearFetch answers the gear pages' requests (a Lost & Found of lost pieces), recording each URL. */
export function gearFetch(calls: string[] = [], lost = 60) {
  const all = lostPieces(lost)
  return async (input: string | URL | Request): Promise<Response> => {
    const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    calls.push(raw)
    const url = new URL(raw, 'http://localhost')
    const path = url.pathname.replace(/^\/api\/v1/, '')
    if (path === '/gear/lost-and-found') {
      const limit = Number(url.searchParams.get('limit') ?? 50)
      const offset = Number(url.searchParams.get('offset') ?? 0)
      const page: Page<GearDTO> = {
        items: all.slice(offset, offset + limit),
        limit,
        offset,
        total: all.length,
      }
      return json(page)
    }
    if (path === '/gear/recoil-glove-0001') return json(gearPage())
    return json({ error: { code: 'not_found', message: 'gear nope-0001: not found' } }, 404)
  }
}
