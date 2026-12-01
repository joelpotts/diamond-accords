// Wording and records for the Schedule page (redesign): pure helpers over
// the schedule items the server returns, so they can be unit-tested.
// Times show in the viewer's zone; game-days are not calendar days.
import type { ScheduleGameDTO, SeasonStatus } from '@/types/api'

/** "6:20 PM" in the viewer's zone, or '' without a time. */
export function clock(iso?: string): string {
  if (!iso || Number.isNaN(Date.parse(iso))) return ''
  return new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' }).format(
    new Date(iso),
  )
}

/** "Fri 6:20 PM" in the viewer's zone, or '' without a time. */
export function dayClock(iso?: string): string {
  if (!iso || Number.isNaN(Date.parse(iso))) return ''
  return new Intl.DateTimeFormat(undefined, {
    weekday: 'short',
    hour: 'numeric',
    minute: '2-digit',
  }).format(new Date(iso))
}

export type DayState = 'played' | 'current' | 'upcoming'

/**
 * Where game-day n stands: before the current one it is played, the current
 * one is the game-day "now" falls in (or the first, before the season
 * starts), the rest are upcoming. A completed season is all played.
 */
export function dayState(n: number, current: number, status?: SeasonStatus): DayState {
  if (status === 'completed') return 'played'
  if (n < current) return 'played'
  return n === current ? 'current' : 'upcoming'
}

const games = (n: number) => `${n} game${n === 1 ? '' : 's'}`
const isNotPlayed = (g: ScheduleGameDTO) => g.status === 'failed' || g.status === 'aborted'

/**
 * The line beside a game-day's title: its first pitch, then how its games
 * stand. "Fri 6:10 PM · 6 games, all final · 1 went extra",
 * "Fri 7:10 PM · 6 games · 2 live", "Current · 6 games scheduled".
 */
export function dayMeta(items: ScheduleGameDTO[], current: boolean): string {
  const n = items.length
  const final = items.filter((g) => g.status === 'final')
  const live = items.filter((g) => g.status === 'in_progress').length
  const broken = items.filter(isNotPlayed).length
  const extra = final.filter((g) => (g.innings ?? 9) > 9).length
  let state: string
  if (live > 0) state = `${games(n)} · ${live} live`
  else if (final.length > 0 && final.length + broken === n)
    state = broken
      ? `${final.length} final · ${broken} not played`
      : `${games(n)}, all final${extra ? ` · ${extra} went extra` : ''}`
  else if (final.length > 0) state = `${games(n)} · ${final.length} final`
  else state = `${current ? 'Current · ' : ''}${games(n)} scheduled`
  return [dayClock(items[0]?.scheduledAt), state].filter(Boolean).join(' · ')
}

/** One game from a team's side. */
export interface TeamGame {
  game: ScheduleGameDTO
  home: boolean
  opp: { id: string; abbrev: string }
  /** final only */
  win?: boolean
  mine?: number
  theirs?: number
}

export function teamGame(g: ScheduleGameDTO, teamId: string): TeamGame {
  const home = g.home.id === teamId
  const out: TeamGame = { game: g, home, opp: home ? g.away : g.home }
  if (g.status === 'final' && g.awayScore !== undefined && g.homeScore !== undefined) {
    out.mine = home ? g.homeScore : g.awayScore
    out.theirs = home ? g.awayScore : g.homeScore
    out.win = out.mine > out.theirs
  }
  return out
}

/** A team's record over its final games, home and away, and its streak. */
export interface TeamRecord {
  w: number
  l: number
  homeW: number
  homeL: number
  awayW: number
  awayL: number
  /** "W3", "L1", or '' before any game */
  streak: string
}

export function teamRecord(rows: TeamGame[]): TeamRecord {
  const r: TeamRecord = { w: 0, l: 0, homeW: 0, homeL: 0, awayW: 0, awayL: 0, streak: '' }
  let last: boolean | undefined
  let run = 0
  for (const t of rows) {
    if (t.win === undefined) continue
    if (t.win) {
      r.w++
      if (t.home) r.homeW++
      else r.awayW++
    } else {
      r.l++
      if (t.home) r.homeL++
      else r.awayL++
    }
    run = t.win === last ? run + 1 : 1
    last = t.win
  }
  if (last !== undefined) r.streak = `${last ? 'W' : 'L'}${run}`
  return r
}

/** The team's next game: the first still to finish (scheduled or live). */
export function nextGame(rows: TeamGame[]): TeamGame | undefined {
  return rows.find((t) => t.game.status === 'scheduled' || t.game.status === 'in_progress')
}

/** "Next: game-day 6, at RRN · 6:20 PM", or "Season complete". */
export function nextLine(next: TeamGame | undefined): string {
  if (!next) return 'Season complete'
  const where = next.home ? `vs ${next.opp.abbrev}` : `at ${next.opp.abbrev}`
  if (next.game.status === 'in_progress')
    return `Now: game-day ${next.game.gameDay}, ${where} · live`
  const time = clock(next.game.scheduledAt)
  return `Next: game-day ${next.game.gameDay}, ${where}${time ? ` · ${time}` : ''}`
}

/** The extra-innings mark for a final game: "F/10", or '' in nine. */
export function extraMark(g: ScheduleGameDTO): string {
  return g.status === 'final' && (g.innings ?? 9) > 9 ? `F/${g.innings}` : ''
}
