// Wording and numbers for the Team page (redesign), over the team read
// (GET /teams/{id}) and the standings. Pure, so it is unit-tested.

import type { LineupEntryDTO, RatingsDTO, SeasonBattingDTO } from '@/types/api'
import { avg, ordinal } from '@/utils/format'
import type { LineupSort } from './lineupSort'

const HANDS: Record<string, string> = { L: 'left', R: 'right', S: 'switch' }
/** "right", "left", "switch" */
export const hand = (h: string) => HANDS[h] ?? h

/** "Bats left · Throws right" */
export const handsLine = (p: { bats: string; throws: string }) =>
  `Bats ${hand(p.bats)} · Throws ${hand(p.throws)}`

/** "Throws left · Bats left · 9th in the batting order" (the pitcher's card) */
export const pitcherLine = (e: LineupEntryDTO) =>
  `Throws ${hand(e.player.throws)} · Bats ${hand(e.player.bats)} · ${ordinal(e.slot)} in the batting order`

/** " · 2 abilities" after the hands on a phone row, or nothing */
export const abilityHint = (n: number) => (n ? ` · ${n} ${n === 1 ? 'ability' : 'abilities'}` : '')

/** Batting, Power, Running, then Fielding (Catching for a catcher rated only there) */
export function ratingRows(r: RatingsDTO): { label: string; value: number }[] {
  const field =
    r.fielding !== undefined && r.fielding > 0
      ? { label: 'Fielding', value: r.fielding }
      : r.catching !== undefined && r.catching > 0
        ? { label: 'Catching', value: r.catching }
        : undefined
  return [
    { label: 'Batting', value: r.batting },
    { label: 'Power', value: r.power },
    { label: 'Running', value: r.running },
    ...(field ? [field] : []),
  ]
}

/** a rate like .320, or .--- before any at-bat */
export const rate = (v: number | undefined) => (v === undefined ? '.---' : avg(v))
/** two decimals (ERA, WHIP), or -.-- before any inning */
export const two = (v: number | undefined) => (v === undefined ? '-.--' : v.toFixed(2))
/** +59, -3, 0 */
export const signed = (n: number) => (n > 0 ? `+${n}` : String(n))
/** "Rustline Division" → "Rustline" (the header's "In Rustline") */
export const divisionShort = (name: string) => name.replace(/\s+Division$/i, '')

/** the batting table's columns, in order */
export const BAT_COLS = [
  { key: 'h', full: 'Hits', abbr: 'H' },
  { key: 'hr', full: 'Home runs', abbr: 'HR' },
  { key: 'rbi', full: 'Runs batted in', abbr: 'RBI' },
  { key: 'r', full: 'Runs', abbr: 'R' },
  { key: 'sb', full: 'Stolen bases', abbr: 'SB' },
  { key: 'bb', full: 'Walks', abbr: 'BB' },
  { key: 'avg', full: 'Batting avg.', abbr: 'AVG' },
  { key: 'obp', full: 'On-base %', abbr: 'OBP' },
  { key: 'ops', full: 'OPS', abbr: 'OPS' },
] as const
export type BatKey = (typeof BAT_COLS)[number]['key']

/** a season batting line as the table shows it (zeros before any game) */
export function batCells(b: SeasonBattingDTO | undefined): Record<BatKey, string> {
  return {
    h: String(b?.h ?? 0),
    hr: String(b?.hr ?? 0),
    rbi: String(b?.rbi ?? 0),
    r: String(b?.r ?? 0),
    sb: String(b?.sb ?? 0),
    bb: String(b?.bb ?? 0),
    avg: rate(b?.avg),
    obp: rate(b?.obp),
    ops: rate(b?.ops),
  }
}

/** the lineup's sort choices: batting order, or a rating best first */
export const LINEUP_SORTS: { value: string; label: string; sort: LineupSort }[] = [
  { value: 'slot', label: 'Batting order', sort: { key: 'slot', dir: 'asc' } },
  { value: 'overall', label: 'Overall', sort: { key: 'overall', dir: 'desc' } },
  { value: 'batting', label: 'Batting', sort: { key: 'batting', dir: 'desc' } },
  { value: 'power', label: 'Power', sort: { key: 'power', dir: 'desc' } },
  { value: 'running', label: 'Running', sort: { key: 'running', dir: 'desc' } },
  { value: 'fielding', label: 'Fielding', sort: { key: 'fielding', dir: 'desc' } },
]

export const GLOSSARY_LINEUP = [
  {
    term: 'Batting order',
    abbr: '1–9',
    text: 'The order players come up to bat. Every team has exactly nine players and no bench, so the nine who start are the nine who finish.',
  },
  {
    term: 'Positions',
    abbr: 'POS',
    text: 'P pitcher · C catcher · 1B first base · 2B second base · 3B third base · SS shortstop · LF left field · CF center field · RF right field.',
  },
  {
    term: 'Overall',
    abbr: 'OVR',
    text: "All of a player's ratings combined into one number, 1–100. 50 is the league average.",
  },
  {
    term: 'Ratings',
    abbr: '1–100',
    text: 'Batting, Power, Running and Fielding (plus Pitching for the pitcher). The line on each bar marks 50, the league average.',
  },
  {
    term: 'Bats and throws',
    abbr: 'B/T',
    text: 'Which hand a player bats and throws with. "Switch" hitters can bat from either side.',
  },
  {
    term: 'Abilities',
    abbr: 'TAGS',
    text: 'Special traits that change ratings in certain situations. Hover or tap a tag (or open a player on a phone) to read what it does.',
  },
  {
    term: 'Repertoire',
    abbr: 'PITCHES',
    text: 'The pitches the pitcher throws, each rated 1–100.',
  },
]

export const GLOSSARY_STATS = [
  {
    term: 'Hits',
    abbr: 'H',
    text: 'Times the batter reached base on a ball in play without an error.',
  },
  { term: 'Home runs', abbr: 'HR', text: 'Hits where the batter rounds all four bases.' },
  {
    term: 'Runs batted in',
    abbr: 'RBI',
    text: "Runs that scored because of the batter's plate appearance.",
  },
  { term: 'Runs', abbr: 'R', text: 'Times the player crossed home plate.' },
  { term: 'Stolen bases', abbr: 'SB', text: 'Bases taken by running while the pitcher throws.' },
  { term: 'Walks', abbr: 'BB', text: 'Four balls, and the batter takes first base.' },
  { term: 'Batting average', abbr: 'AVG', text: 'Hits divided by at-bats.' },
  {
    term: 'On-base percentage',
    abbr: 'OBP',
    text: 'How often the batter reaches base by a hit or walk.',
  },
  {
    term: 'On-base plus slugging',
    abbr: 'OPS',
    text: 'On-base percentage plus slugging (total bases per at-bat). One number for overall hitting.',
  },
  {
    term: 'Earned run average',
    abbr: 'ERA',
    text: 'Earned runs the pitcher allows per nine innings. Lower is better.',
  },
  {
    term: 'Walks + hits per inning',
    abbr: 'WHIP',
    text: 'Batters reaching base by walk or hit per inning pitched. Lower is better.',
  },
  {
    term: 'Innings pitched',
    abbr: 'IP',
    text: 'Outs recorded, written as innings: 214.1 means 214 innings and one out.',
  },
]
