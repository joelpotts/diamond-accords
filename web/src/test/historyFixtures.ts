// The history reads' fixtures (E23.3): GET /teams/{id}/history and
// GET /players/{id}/history for the team fixtures' Comets. Relative
// imports: the e2e tests use it too. Made-up names only.

import type {
  GearChangeDTO,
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
