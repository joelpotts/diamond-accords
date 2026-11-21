// The leaderboard categories (E12.3, redesigned) and how each value reads.
// The keys are the server's (E12.1): pitching strikeouts are "k", since
// "so" is the batters'. The definitions are the glossary's copy.

import type { LeaderRowDTO } from '@/types/api'
import { avg } from '@/utils/format'

export type LeaderTab = 'batting' | 'pitching'

export interface LeaderCategory {
  stat: string
  /** the full name: "Batting average" */
  label: string
  /** the scorebook code: "AVG" */
  abbr: string
  /** what it measures, for the featured panel and the glossary */
  def: string
  /** lowest first (ERA, WHIP) */
  low?: boolean
  format: (v: number) => string
}

const whole = (v: number) => String(Math.round(v))
const fixed = (n: number) => (v: number) => v.toFixed(n)

export const CATEGORIES: Record<LeaderTab, LeaderCategory[]> = {
  batting: [
    {
      stat: 'avg',
      label: 'Batting average',
      abbr: 'AVG',
      format: avg,
      def: 'Hits divided by at-bats. The classic measure of how often a batter gets a hit.',
    },
    {
      stat: 'obp',
      label: 'On-base percentage',
      abbr: 'OBP',
      format: avg,
      def: 'How often a batter reaches base by a hit or a walk, per plate appearance.',
    },
    {
      stat: 'slg',
      label: 'Slugging percentage',
      abbr: 'SLG',
      format: avg,
      def: 'Total bases divided by at-bats: a single counts 1, a double 2, a triple 3, a home run 4. Rewards power.',
    },
    {
      stat: 'ops',
      label: 'On-base plus slugging',
      abbr: 'OPS',
      format: avg,
      def: 'On-base percentage plus slugging percentage: one number for overall hitting. Over 1.000 is elite.',
    },
    {
      stat: 'hr',
      label: 'Home runs',
      abbr: 'HR',
      format: whole,
      def: 'Balls hit out of the park (or around the bases without an error). That ball is headed for the moon.',
    },
    {
      stat: 'rbi',
      label: 'Runs batted in',
      abbr: 'RBI',
      format: whole,
      def: "Runs that score because of the batter's plate appearance, their own home runs included.",
    },
    {
      stat: 'r',
      label: 'Runs',
      abbr: 'R',
      format: whole,
      def: 'Times the player crossed home plate to score.',
    },
    {
      stat: 'h',
      label: 'Hits',
      abbr: 'H',
      format: whole,
      def: "Times the batter reached base on a ball in play without an error or a fielder's choice.",
    },
    {
      stat: 'sb',
      label: 'Stolen bases',
      abbr: 'SB',
      format: whole,
      def: 'Bases a runner takes on their own while the pitcher throws, without a hit, walk or error.',
    },
    {
      stat: 'bb',
      label: 'Walks',
      abbr: 'BB',
      format: whole,
      def: 'Times the batter took four balls and walked to first base. BB stands for "base on balls".',
    },
  ],
  pitching: [
    {
      stat: 'era',
      label: 'Earned run average',
      abbr: 'ERA',
      low: true,
      format: fixed(2),
      def: 'Earned runs allowed per nine innings. Runs caused by fielding errors do not count. Lower is better.',
    },
    {
      stat: 'whip',
      label: 'Walks + hits per inning',
      abbr: 'WHIP',
      low: true,
      format: fixed(2),
      def: 'How many batters reach base by a walk or hit per inning pitched. Lower is better; under 1.00 is superb.',
    },
    {
      stat: 'k',
      label: 'Strikeouts',
      abbr: 'K',
      format: whole,
      def: 'Batters retired on strike three. K is the scorebook mark for a strikeout.',
    },
    {
      stat: 'w',
      label: 'Wins',
      abbr: 'W',
      format: whole,
      def: 'Games won with this pitcher on the mound.',
    },
    {
      stat: 'k9',
      label: 'Strikeouts per 9 innings',
      abbr: 'K/9',
      format: fixed(1),
      def: 'Strikeouts averaged over nine innings, so pitchers can be compared however much they have thrown.',
    },
    {
      stat: 'pitches',
      label: 'Pitches thrown',
      abbr: 'PIT',
      format: whole,
      def: 'Every pitch thrown this season: a measure of how hard an arm has worked.',
    },
  ],
}

/** The category each tab features when ?stat= names none. */
export const DEFAULT_STAT: Record<LeaderTab, string> = { batting: 'hr', pitching: 'era' }

/** The glossary entries after the categories', per tab. */
export const EXTRA_GLOSSARY: Record<LeaderTab, { term: string; abbr: string; text: string }[]> = {
  batting: [
    {
      term: 'Qualified players',
      abbr: 'QUAL',
      text: "Rate stats (AVG, OBP, SLG, OPS) only rank batters with enough plate appearances per team game, so one hot week can't top the board.",
    },
    {
      term: 'Ties',
      abbr: 'T',
      text: 'Players with the same value share a rank, shown with a T (T2). The next rank skips ahead.',
    },
  ],
  pitching: [
    {
      term: 'Qualified players',
      abbr: 'QUAL',
      text: 'Rate stats (ERA, WHIP, K/9) only rank pitchers with enough innings pitched per team game.',
    },
    {
      term: 'Ties',
      abbr: 'T',
      text: 'Players with the same value share a rank, shown with a T (T2). The next rank skips ahead.',
    },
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

/**
 * rankLabel is a row's rank as shown: "2", or "T2" when another row shares
 * it. The ranks are the server's.
 */
export function rankLabel(rows: readonly LeaderRowDTO[], i: number): string {
  const r = rows[i]!.rank
  const tied = rows.some((o, j) => j !== i && o.rank === r)
  return `${tied ? 'T' : ''}${r}`
}

/**
 * barWidth is a value's bar as a percentage of the leader's, at least 4 so
 * every row shows one. Lowest-first stats invert the ratio.
 */
export function barWidth(c: LeaderCategory, leader: number, v: number): number {
  let ratio: number
  if (c.low) ratio = v > 0 ? leader / v : 1
  else ratio = leader > 0 ? v / leader : 1
  return Math.max(4, Math.min(100, Math.round(ratio * 100)))
}

/**
 * spotNote is the line under the leader's value: who else shares first, or
 * whom the leader is ahead of.
 */
export function spotNote(c: LeaderCategory, rows: readonly LeaderRowDTO[]): string {
  const first = rows[0]
  if (!first) return ''
  const tied = rows.filter((r) => r.rank === first.rank).slice(1)
  if (tied.length) return `Tied for first with ${tied.map((r) => r.name).join(', ')}`
  const second = rows[1]
  return second ? `Ahead of ${second.name} (${c.format(second.value)})` : ''
}
