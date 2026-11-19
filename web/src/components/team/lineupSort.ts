// Sorting a team's lineup (E12.4): batting order by default, or by a visible
// rating. A rating the player doesn't have (0 or absent) sorts last either
// way, and ties keep batting order, so the order is always the same.

import type { LineupEntryDTO, RatingsDTO } from '@/types/api'

export type LineupSortKey = 'slot' | keyof RatingsDTO
export type SortDir = 'asc' | 'desc'

export interface LineupSort {
  key: LineupSortKey
  dir: SortDir
}

export const BATTING_ORDER: LineupSort = { key: 'slot', dir: 'asc' }

/** sortLineup returns a sorted copy. */
export function sortLineup(lineup: readonly LineupEntryDTO[], sort: LineupSort): LineupEntryDTO[] {
  const value = (e: LineupEntryDTO): number | undefined => {
    const v = sort.key === 'slot' ? e.slot : e.player.ratings[sort.key]
    return typeof v === 'number' && v > 0 ? v : undefined
  }
  const sign = sort.dir === 'asc' ? 1 : -1
  return [...lineup].sort((a, b) => {
    const va = value(a)
    const vb = value(b)
    if (va === undefined || vb === undefined) {
      if (va !== vb) return va === undefined ? 1 : -1
    } else if (va !== vb) return sign * (va - vb)
    return a.slot - b.slot
  })
}

/**
 * nextSort is the sort after clicking a column: the same column flips
 * direction; another starts with the best first (ratings descending,
 * batting order ascending).
 */
export function nextSort(current: LineupSort, key: LineupSortKey): LineupSort {
  if (current.key === key) return { key, dir: current.dir === 'asc' ? 'desc' : 'asc' }
  return { key, dir: key === 'slot' ? 'asc' : 'desc' }
}
