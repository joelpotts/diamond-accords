// The History page's Teams table (E23.2): client-side sorting of the
// server's rows, and the page's summary line. Ties keep the server's order
// (by team ID).

import type { HistoryDTO, HistoryTeamDTO } from '../../types/api'

export type HistoryTeamKey = 'team' | 'titles' | 'crowns' | 'pct' | 'seasons' | 'lastPlaces'
export type SortDir = 'asc' | 'desc'

/** the default sort: titles, most first */
export const DEFAULT_SORT: { key: HistoryTeamKey; dir: SortDir } = { key: 'titles', dir: 'desc' }

/** a row's value for a column */
export function teamSortValue(r: HistoryTeamDTO, key: HistoryTeamKey): number | string {
  switch (key) {
    case 'team':
      return `${r.team.city} ${r.team.name}`
    case 'pct':
      return r.w + r.l ? r.w / (r.w + r.l) : 0
    default:
      return r[key]
  }
}

/** sortTeams returns the rows by key, ties in the server's order */
export function sortTeams(
  rows: readonly HistoryTeamDTO[],
  key: HistoryTeamKey,
  dir: SortDir,
): HistoryTeamDTO[] {
  const sign = dir === 'asc' ? 1 : -1
  return rows
    .map((r, i) => ({ r, i }))
    .sort((a, b) => {
      const va = teamSortValue(a.r, key)
      const vb = teamSortValue(b.r, key)
      const c =
        typeof va === 'number' && typeof vb === 'number'
          ? va - vb
          : String(va).localeCompare(String(vb))
      return c * sign || a.i - b.i
    })
    .map((x) => x.r)
}

/** the first sort direction for a column: names A-Z, last places fewest first, the rest most first */
export function firstDir(key: HistoryTeamKey): SortDir {
  return key === 'team' || key === 'lastPlaces' ? 'asc' : 'desc'
}

/** "6 seasons · 1 Hopper reset" */
export function historySummary(h: HistoryDTO): string {
  const n = h.seasons.length
  const r = h.hopper.resets.length
  const seasons = `${n} season${n === 1 ? '' : 's'}`
  return `${seasons} · ${r} Hopper reset${r === 1 ? '' : 's'}`
}

/** "70-44" */
export function record(w: number, l: number): string {
  return `${w}-${l}`
}
