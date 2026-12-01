// The Standings page's head-to-head matrix (E17.2), as plain data: each row
// team's record against each column team, and against the other league.
import type { PairRecordDTO, StandingsRowDTO, TeamRef } from '@/types/api'

/** A won-lost record. */
export interface WL {
  w: number
  l: number
}

/** A cell: the row team's record against the column team, 'self' on the
 * diagonal, null when they haven't met. */
export type Cell = WL | 'self' | null

/** One row of the matrix. */
export interface MatrixRow {
  team: TeamRef
  cells: Cell[]
  /** the row team's record against every team in others, summed */
  other: WL
}

const key = (team: string, opponent: string) => `${team}\u0000${opponent}`

/**
 * matrix lays out rows × rows (in the given order): rows[i]'s record against
 * rows[j] in cells[j]. others are the teams whose games are only totalled.
 */
export function matrix(
  rows: StandingsRowDTO[],
  others: StandingsRowDTO[],
  records: PairRecordDTO[],
): MatrixRow[] {
  const byPair = new Map(records.map((r) => [key(r.team, r.opponent), r]))
  return rows.map((row) => {
    const me = row.team.id
    const cells = rows.map((col): Cell => {
      if (col.team.id === me) return 'self'
      const r = byPair.get(key(me, col.team.id))
      return r ? { w: r.w, l: r.l } : null
    })
    const other = { w: 0, l: 0 }
    for (const o of others) {
      const r = byPair.get(key(me, o.team.id))
      if (r) {
        other.w += r.w
        other.l += r.l
      }
    }
    return { team: row.team, cells, other }
  })
}

/** isWinning: more wins than losses. */
export const isWinning = (c: WL) => c.w > c.l
