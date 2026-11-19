// Live Board orderings. Schedule order is the store's `order`; "close
// games first" ranks live games by run differential, later innings first.

import type { TileState } from '@/stores/liveBoardReducer'

export type BoardSort = 'schedule' | 'close'

/**
 * closeGamesOrder: live games before finals; among live games the smallest
 * run differential first, then the later inning; ties keep schedule order.
 */
export function closeGamesOrder(
  order: readonly string[],
  tiles: ReadonlyMap<string, TileState>,
): string[] {
  const rank = new Map(order.map((id, i) => [id, i]))
  const key = (t: TileState) => ({
    final: t.status === 'final' ? 1 : 0,
    diff: Math.abs(t.s.score[0] - t.s.score[1]),
    inning: t.s.inn,
  })
  return [...order]
    .filter((id) => tiles.has(id))
    .sort((a, b) => {
      const ka = key(tiles.get(a)!)
      const kb = key(tiles.get(b)!)
      return (
        ka.final - kb.final ||
        ka.diff - kb.diff ||
        kb.inning - ka.inning ||
        rank.get(a)! - rank.get(b)!
      )
    })
}

const STORAGE_KEY = 'baseball-sim.liveBoard.sort'

export function loadSort(): BoardSort {
  try {
    return localStorage.getItem(STORAGE_KEY) === 'close' ? 'close' : 'schedule'
  } catch {
    return 'schedule'
  }
}

export function saveSort(sort: BoardSort): void {
  try {
    localStorage.setItem(STORAGE_KEY, sort)
  } catch {
    // not remembered
  }
}
