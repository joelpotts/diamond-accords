import type {
  ChangeDTO,
  PlayerHistoryDTO,
  PlayerHopperDTO,
  TeamHistorySeasonDTO,
} from '../types/api'
import { ordinal } from '../utils/format'
import { changeLine, rarePieceLine, teamName } from './copy'

// The Team page's History tab and the Player page's History section
// (E23.3): pure helpers so the wording is tested without mounting.

/** "Season 9 · 3rd · 68-46" (a Reveal's season, place and record) */
export function seasonHeading(s: TeamHistorySeasonDTO): string {
  const season = s.number ? `Season ${s.number}` : s.seasonId
  const rank = s.rank ? ` · ${ordinal(s.rank)}` : ''
  return `${season}${rank} · ${s.w}-${s.l}`
}

/**
 * A change on the player's own page, without their name: "Contact +5",
 * "Moonshot", "forgets Night Owl", "adds a Slider (grade 52)", "moves to SS".
 */
export function ownChangeLine(c: ChangeDTO): string {
  const line = changeLine({ ...c, player: undefined })
  switch (c.kind) {
    case 'forget':
      return `forgets ${c.label}`
    case 'pitch':
      return line.replace(/^The team adds/, 'adds')
    case 'position':
      return line.replace(/^A player moves/, 'moves')
    default:
      return line
  }
}

/** One line of a player's history, oldest first. */
export interface PlayerHistoryLine {
  key: string
  seasonNumber: number
  text: string
  /** a gear line links to the piece */
  serial?: string
}

/**
 * The player's upgrades and abilities ("Season 3: Remedial Batting Clinic,
 * Contact +5"), gear moves and Hopper events ("Season 9: entered the Hopper
 * from the Dreamdeck Snoozers", "Season 12: back from the Hopper with the
 * OmniDyne Ironclads"), merged by season, oldest first; within a season the
 * Reveal's changes, then its gear, then the Hopper.
 */
export function playerHistoryLines(
  h: PlayerHistoryDTO | undefined,
  hopper: PlayerHopperDTO | undefined,
): PlayerHistoryLine[] {
  const lines: PlayerHistoryLine[] = []
  for (const [i, c] of (h?.changes ?? []).entries()) {
    lines.push({
      key: `c${i}`,
      seasonNumber: c.seasonNumber,
      text: `Season ${c.seasonNumber}: ${c.itemName}, ${ownChangeLine(c.change)}`,
    })
  }
  for (const [i, g] of (h?.gear ?? []).entries()) {
    lines.push({
      key: `g${i}`,
      seasonNumber: g.seasonNumber,
      text: `Season ${g.seasonNumber}: ${rarePieceLine(g.change)}`,
      serial: g.change.serial,
    })
  }
  for (const [i, e] of (hopper?.events ?? []).entries()) {
    lines.push({
      key: `h${i}`,
      seasonNumber: e.seasonNumber,
      text:
        e.kind === 'entered'
          ? `Season ${e.seasonNumber}: entered the Hopper from the ${teamName(e.team)}`
          : `Season ${e.seasonNumber}: back from the Hopper with the ${teamName(e.team)}`,
    })
  }
  // a stable sort keeps changes, gear, then the Hopper within a season
  return lines.sort((a, b) => a.seasonNumber - b.seasonNumber)
}
