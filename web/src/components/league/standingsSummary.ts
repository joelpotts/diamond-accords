// Display values for the redesigned standings, derived only from the
// server's rows (never recomputing a standing): the page summary, a
// division's "X lead by N games" line, games-back wording, the last ten
// results and the run-differential scale.

import type { StandingsDTO, StandingsRowDTO } from '@/types/api'

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

/** teamName is a team's full name: city (a sponsor or district) then name. */
export const teamName = (r: StandingsRowDTO) => `${r.team.city} ${r.team.name}`

/** pageSummary: "2 leagues · 4 divisions · 20 teams · 24 games played" */
export function pageSummary(s: StandingsDTO): string {
  const divisions = s.leagues.flatMap((l) => l.divisions)
  const rows = divisions.flatMap((d) => d.teams)
  const played = Math.max(0, ...rows.map((r) => r.w + r.l))
  return [
    plural(s.leagues.length, 'league'),
    plural(divisions.length, 'division'),
    plural(rows.length, 'team'),
    `${plural(played, 'game')} played`,
  ].join(' · ')
}

/** gbNumber reads the server's games back: "-" (the leader) is 0. */
export const gbNumber = (gb: string) => (gb === '-' || gb === '' ? 0 : Number(gb))

/** gbText: the leader's dash, or the server's value ("1.5") */
export const gbText = (gb: string) => (gbNumber(gb) === 0 ? '—' : gb)

/**
 * divisionSummary: "Beacon Comets lead by 4 games" from the server's order
 * (the first row leads), "Tied at the top" when the second row has no games
 * back, or nothing for a one-team division.
 */
export function divisionSummary(rows: readonly StandingsRowDTO[]): string {
  const [lead, second] = rows
  if (!lead || !second) return ''
  const gap = gbNumber(second.gb)
  if (gap === 0) return 'Tied at the top'
  return `${teamName(lead)} lead by ${second.gb} ${gap === 1 ? 'game' : 'games'}`
}

/** gbLine: "Division leader" or "4 games back" (mobile rows) */
export function gbLine(r: StandingsRowDTO): string {
  const gb = gbNumber(r.gb)
  if (gb === 0) return 'Division leader'
  return `${r.gb} ${gb === 1 ? 'game' : 'games'} back`
}

export interface LastTen {
  /** true for a win, oldest first (the server sends newest first) */
  results: boolean[]
  /** "7-3" */
  text: string
  /** "Last 10: 7 wins, 3 losses" */
  label: string
}

/** lastTen: the last results, oldest first, with their record. */
export function lastTen(r: StandingsRowDTO): LastTen {
  const results = [...r.last10].reverse().map((x) => x === 'W')
  const w = results.filter(Boolean).length
  const l = results.length - w
  return {
    results,
    text: `${w}-${l}`,
    label: `Last ${results.length}: ${plural(w, 'win')}, ${plural(l, 'loss', 'losses')}`,
  }
}

/** diffText: "+41", "0", "-9" */
export const diffText = (n: number | undefined) =>
  n === undefined ? '—' : n > 0 ? `+${n}` : String(n)

/** maxAbsDiff is the biggest run differential, so every bar shares one scale. */
export function maxAbsDiff(s: StandingsDTO): number {
  const all = s.leagues.flatMap((l) =>
    // a sealed season has no diffs (E17.1): they are skipped
    l.divisions.flatMap((d) => d.teams.map((r) => Math.abs(r.diff ?? 0))),
  )
  return Math.max(1, ...all)
}
