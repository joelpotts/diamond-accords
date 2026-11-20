// Live Board orderings. Schedule order is the store's `order`; "closest
// games first" ranks live games by run differential, later innings first;
// "latest inning first" ranks them by how far along they are.

import type { TileState } from '@/stores/liveBoardReducer'

export type BoardSort = 'schedule' | 'close' | 'latest'

export const SORTS: readonly BoardSort[] = ['schedule', 'close', 'latest']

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

/**
 * latestInningOrder: live games before finals; among live games the later
 * inning first, the bottom half before the top; ties keep schedule order.
 */
export function latestInningOrder(
  order: readonly string[],
  tiles: ReadonlyMap<string, TileState>,
): string[] {
  const rank = new Map(order.map((id, i) => [id, i]))
  const key = (t: TileState) => ({
    final: t.status === 'final' ? 1 : 0,
    // half-innings played: the bottom of the 3rd is later than the top
    progress: t.s.inn * 2 + (t.s.half === 'B' ? 1 : 0),
  })
  return [...order]
    .filter((id) => tiles.has(id))
    .sort((a, b) => {
      const ka = key(tiles.get(a)!)
      const kb = key(tiles.get(b)!)
      return ka.final - kb.final || kb.progress - ka.progress || rank.get(a)! - rank.get(b)!
    })
}

const STORAGE_KEY = 'baseball-sim.liveBoard.sort'

export function loadSort(): BoardSort {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    return (SORTS as readonly string[]).includes(v ?? '') ? (v as BoardSort) : 'schedule'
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
