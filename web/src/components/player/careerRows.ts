// The Player page's career tables (E17.3): one row per season and team from
// GET /players/{id}'s `career` (unsealed seasons only, oldest first: the
// server's order), and a "Career" totals row from the server's sums when
// there are two or more rows.

import type { CareerDTO, SeasonBattingDTO, SeasonPitchingDTO, TeamRef } from '@/types/api'
import { rate, two } from './playerSummary'

export type CareerKind = 'batting' | 'pitching'

export interface CareerCol {
  key: string
  abbr: string
  full: string
  /** a rate: shown in the display face */
  rate?: boolean
}

export const BATTING_COLS: readonly CareerCol[] = [
  { key: 'g', abbr: 'G', full: 'Games' },
  { key: 'pa', abbr: 'PA', full: 'Plate appearances' },
  { key: 'avg', abbr: 'AVG', full: 'Batting average', rate: true },
  { key: 'obp', abbr: 'OBP', full: 'On-base percentage', rate: true },
  { key: 'slg', abbr: 'SLG', full: 'Slugging', rate: true },
  { key: 'ops', abbr: 'OPS', full: 'On-base plus slugging', rate: true },
  { key: 'h', abbr: 'H', full: 'Hits' },
  { key: 'hr', abbr: 'HR', full: 'Home runs' },
  { key: 'rbi', abbr: 'RBI', full: 'Runs batted in' },
  { key: 'bb', abbr: 'BB', full: 'Walks' },
  { key: 'so', abbr: 'SO', full: 'Strikeouts' },
  { key: 'sb', abbr: 'SB', full: 'Stolen bases' },
]

export const PITCHING_COLS: readonly CareerCol[] = [
  { key: 'g', abbr: 'G', full: 'Games' },
  { key: 'wl', abbr: 'W-L', full: 'Win-loss' },
  { key: 'era', abbr: 'ERA', full: 'Earned run average', rate: true },
  { key: 'ip', abbr: 'IP', full: 'Innings pitched' },
  { key: 'so', abbr: 'SO', full: 'Strikeouts' },
  { key: 'bb', abbr: 'BB', full: 'Walks' },
  { key: 'hr', abbr: 'HR', full: 'Home runs allowed' },
  { key: 'whip', abbr: 'WHIP', full: 'Walks + hits per inning', rate: true },
]

export function battingCells(b: SeasonBattingDTO): Record<string, string> {
  return {
    g: String(b.g),
    pa: String(b.pa),
    avg: rate(b.avg),
    obp: rate(b.obp),
    slg: rate(b.slg),
    ops: rate(b.ops),
    h: String(b.h),
    hr: String(b.hr),
    rbi: String(b.rbi),
    bb: String(b.bb),
    so: String(b.so),
    sb: String(b.sb),
  }
}

export function pitchingCells(p: SeasonPitchingDTO): Record<string, string> {
  return {
    g: String(p.g),
    wl: `${p.w}-${p.l}`,
    era: two(p.era),
    ip: p.ip,
    so: String(p.so),
    bb: String(p.bb),
    hr: String(p.hr),
    whip: two(p.whip),
  }
}

export interface CareerRow {
  key: string
  season: { id: string; name: string }
  team: TeamRef
  cells: Record<string, string>
}

export interface CareerTable {
  kind: CareerKind
  cols: readonly CareerCol[]
  rows: CareerRow[]
  /** the "Career" row's cells: two or more rows only */
  total?: Record<string, string>
}

/** careerTable is one kind's rows (the seasons with a line of that kind). */
export function careerTable(c: CareerDTO, kind: CareerKind): CareerTable {
  const cells = (line: SeasonBattingDTO | SeasonPitchingDTO) =>
    kind === 'batting'
      ? battingCells(line as SeasonBattingDTO)
      : pitchingCells(line as SeasonPitchingDTO)
  const rows = c.seasons.flatMap((s) => {
    const line = s[kind]
    return line
      ? [{ key: `${s.season.id}/${s.team.id}`, season: s.season, team: s.team, cells: cells(line) }]
      : []
  })
  const sum = c[kind]
  return {
    kind,
    cols: kind === 'batting' ? BATTING_COLS : PITCHING_COLS,
    rows,
    total: rows.length >= 2 && sum ? cells(sum) : undefined,
  }
}

/**
 * careerTables: batting for everyone with batting rows (the pitcher bats),
 * pitching for anyone with pitching rows; [] for an empty career.
 */
export function careerTables(c: CareerDTO | undefined): CareerTable[] {
  if (!c) return []
  return (['batting', 'pitching'] as const)
    .map((k) => careerTable(c, k))
    .filter((t) => t.rows.length > 0)
}
