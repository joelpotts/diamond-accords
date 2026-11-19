// The columns of a batting or pitching line (E12.4), shared by the player's
// season line, the game log and the team's Stats tab.

import { avg } from '@/utils/format'
import type { SeasonBattingDTO, SeasonPitchingDTO } from '@/types/api'

export interface StatColumn<T> {
  key: string
  label: string
  /** the full name, for the header's title and screen readers */
  title: string
  value: (line: T) => string
}

const n = (v: number | undefined) => String(v ?? 0)
const rate = (v: number | undefined) => (v === undefined ? '.---' : avg(v))
const two = (v: number | undefined) => (v === undefined ? '-.--' : v.toFixed(2))

export const BATTING: readonly StatColumn<SeasonBattingDTO>[] = [
  { key: 'g', label: 'G', title: 'Games', value: (l) => n(l.g) },
  { key: 'pa', label: 'PA', title: 'Plate appearances', value: (l) => n(l.pa) },
  { key: 'ab', label: 'AB', title: 'At-bats', value: (l) => n(l.ab) },
  { key: 'h', label: 'H', title: 'Hits', value: (l) => n(l.h) },
  { key: 'd2b', label: '2B', title: 'Doubles', value: (l) => n(l.d2b) },
  { key: 'd3b', label: '3B', title: 'Triples', value: (l) => n(l.d3b) },
  { key: 'hr', label: 'HR', title: 'Home runs', value: (l) => n(l.hr) },
  { key: 'rbi', label: 'RBI', title: 'Runs batted in', value: (l) => n(l.rbi) },
  { key: 'bb', label: 'BB', title: 'Walks', value: (l) => n(l.bb) },
  { key: 'so', label: 'SO', title: 'Strikeouts', value: (l) => n(l.so) },
  { key: 'sb', label: 'SB', title: 'Stolen bases', value: (l) => n(l.sb) },
  { key: 'avg', label: 'AVG', title: 'Batting average', value: (l) => rate(l.avg) },
  { key: 'obp', label: 'OBP', title: 'On-base percentage', value: (l) => rate(l.obp) },
  { key: 'slg', label: 'SLG', title: 'Slugging percentage', value: (l) => rate(l.slg) },
  { key: 'ops', label: 'OPS', title: 'On-base plus slugging', value: (l) => rate(l.ops) },
]

export const PITCHING: readonly StatColumn<SeasonPitchingDTO>[] = [
  { key: 'g', label: 'G', title: 'Games', value: (l) => n(l.g) },
  { key: 'ip', label: 'IP', title: 'Innings pitched', value: (l) => l.ip },
  { key: 'h', label: 'H', title: 'Hits allowed', value: (l) => n(l.h) },
  { key: 'er', label: 'ER', title: 'Earned runs', value: (l) => n(l.er) },
  { key: 'bb', label: 'BB', title: 'Walks', value: (l) => n(l.bb) },
  { key: 'so', label: 'SO', title: 'Strikeouts', value: (l) => n(l.so) },
  { key: 'hr', label: 'HR', title: 'Home runs allowed', value: (l) => n(l.hr) },
  { key: 'wl', label: 'W-L', title: 'Wins and losses', value: (l) => `${l.w}-${l.l}` },
  { key: 'era', label: 'ERA', title: 'Earned run average', value: (l) => two(l.era) },
  { key: 'whip', label: 'WHIP', title: 'Walks and hits per inning', value: (l) => two(l.whip) },
]

/** A game's batting line, short: "2-4, HR, 2 RBI". */
export function battingSummary(l: SeasonBattingDTO): string {
  const parts = [`${l.h}-${l.ab}`]
  const add = (count: number, label: string) => {
    if (count > 0) parts.push(count > 1 ? `${count} ${label}` : label)
  }
  add(l.d2b, '2B')
  add(l.d3b, '3B')
  add(l.hr, 'HR')
  add(l.rbi, 'RBI')
  add(l.bb, 'BB')
  add(l.so, 'K')
  add(l.sb, 'SB')
  return parts.join(', ')
}

/** A game's pitching line, short: "9.0 IP, 6 H, 2 ER, 1 BB, 7 K". */
export function pitchingSummary(l: SeasonPitchingDTO): string {
  return `${l.ip} IP, ${l.h} H, ${l.er} ER, ${l.bb} BB, ${l.so} K`
}
