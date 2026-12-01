// Client-side sorting of one division's standings (E12.3). The server's
// order is the default; a column sort only reorders the server's values,
// it never recomputes them.

import type { StandingsRowDTO } from '@/types/api'

export type StandingsKey =
  'team' | 'w' | 'l' | 'pct' | 'gb' | 'rs' | 'ra' | 'diff' | 'streak' | 'last10'
export type SortDir = 'asc' | 'desc'

/** sortValue is a row's value for a column, as a number or a string. */
export function sortValue(r: StandingsRowDTO, key: StandingsKey): number | string {
  switch (key) {
    case 'team':
      return r.team.abbrev
    case 'pct':
      return Number(r.pct)
    case 'gb':
      return r.gb === '-' ? 0 : Number(r.gb)
    case 'streak':
      return r.streak === '' ? 0 : (r.streak.startsWith('W') ? 1 : -1) * Number(r.streak.slice(1))
    case 'last10':
      return r.last10.filter((x) => x === 'W').length
    default:
      return r[key] ?? 0 // rs, ra and diff are absent while sealed (E17.1)
  }
}

/** sortStandings returns the rows by key, ties kept in server order. */
export function sortStandings(
  rows: readonly StandingsRowDTO[],
  key: StandingsKey | null,
  dir: SortDir,
): StandingsRowDTO[] {
  if (!key) return [...rows]
  const sign = dir === 'asc' ? 1 : -1
  return rows
    .map((r, i) => ({ r, i }))
    .sort((a, b) => {
      const va = sortValue(a.r, key)
      const vb = sortValue(b.r, key)
      const c =
        typeof va === 'number' && typeof vb === 'number'
          ? va - vb
          : String(va).localeCompare(String(vb))
      return c * sign || a.i - b.i
    })
    .map((x) => x.r)
}
