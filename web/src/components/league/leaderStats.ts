// The leaderboard categories (E12.3) and how each value reads. The keys are
// the server's (E12.1): pitching strikeouts are "k", since "so" is the
// batters'.

import { avg } from '@/utils/format'

export type LeaderTab = 'batting' | 'pitching'

export interface LeaderCategory {
  stat: string
  label: string
  format: (v: number) => string
}

const whole = (v: number) => String(Math.round(v))
const fixed = (n: number) => (v: number) => v.toFixed(n)

export const CATEGORIES: Record<LeaderTab, LeaderCategory[]> = {
  batting: [
    { stat: 'avg', label: 'Batting average', format: avg },
    { stat: 'obp', label: 'On-base percentage', format: avg },
    { stat: 'slg', label: 'Slugging', format: avg },
    { stat: 'ops', label: 'OPS', format: avg },
    { stat: 'hr', label: 'Home runs', format: whole },
    { stat: 'rbi', label: 'Runs batted in', format: whole },
    { stat: 'r', label: 'Runs', format: whole },
    { stat: 'h', label: 'Hits', format: whole },
    { stat: 'sb', label: 'Stolen bases', format: whole },
    { stat: 'bb', label: 'Walks', format: whole },
  ],
  pitching: [
    { stat: 'era', label: 'ERA', format: fixed(2) },
    { stat: 'whip', label: 'WHIP', format: fixed(2) },
    { stat: 'k', label: 'Strikeouts', format: whole },
    { stat: 'w', label: 'Wins', format: whole },
    { stat: 'k9', label: 'Strikeouts per 9', format: fixed(1) },
    { stat: 'pitches', label: 'Pitches', format: whole },
  ],
}

/** findCategory is the tab and category of a stat key, if it is one. */
export function findCategory(
  stat: string,
): { tab: LeaderTab; category: LeaderCategory } | undefined {
  for (const tab of ['batting', 'pitching'] as const) {
    const category = CATEGORIES[tab].find((c) => c.stat === stat)
    if (category) return { tab, category }
  }
  return undefined
}
