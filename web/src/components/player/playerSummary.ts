// Wording and numbers for the Player page (redesign), over GET /players/{id}.
// Pure, so it is unit-tested. Visible ratings only; never stamina or other
// hidden attributes, and no ability origins (lore stays behind the scenes).

import type {
  GameLogRowDTO,
  PlayerDetailDTO,
  SeasonBattingDTO,
  SeasonPitchingDTO,
} from '@/types/api'
import { applicableRatings, pitchLabel } from '@/game/ratings'
import { avg } from '@/utils/format'

const POSITIONS: Record<string, string> = {
  P: 'Pitcher',
  C: 'Catcher',
  '1B': 'First base',
  '2B': 'Second base',
  '3B': 'Third base',
  SS: 'Shortstop',
  LF: 'Left field',
  CF: 'Center field',
  RF: 'Right field',
}
/** "2B" → "Second base" */
export const positionName = (code: string) => POSITIONS[code] ?? code
/** ["SS", "2B"] → "Shortstop · Second base" */
export const positionsLine = (codes: readonly string[]) => codes.map(positionName).join(' · ')

/** a pitcher by position, or by having a repertoire */
export const isPitcher = (p: Pick<PlayerDetailDTO, 'positions' | 'pitches'>) =>
  p.positions[0] === 'P' || p.pitches.length > 0

const RATING_TEXT: Record<string, string> = {
  overall: 'All skills combined into one number.',
  pitching: 'Stuff and command on the mound.',
  batting: 'Making contact and getting on base.',
  power: 'Driving the ball for extra bases and home runs.',
  running: 'Speed on the bases and range in the field.',
  fielding: 'Catching, throwing and avoiding errors.',
  catching: 'Handling pitches and throwing out runners behind the plate.',
}

/** the applicable ratings with what each covers; a pitcher's Pitching comes second */
export function ratingRows(p: Pick<PlayerDetailDTO, 'ratings' | 'positions' | 'pitches'>) {
  const rows = applicableRatings(p.ratings).map((r) => ({ ...r, description: RATING_TEXT[r.key] }))
  if (!isPitcher(p)) return rows
  const pitching = rows.find((r) => r.key === 'pitching')
  return pitching
    ? [rows[0]!, pitching, ...rows.slice(1).filter((r) => r.key !== 'pitching')]
    : rows
}

const PITCH_TEXT: Record<string, string> = {
  FourSeam: 'Straight and fast: the pitch everything else is built on.',
  Sinker: 'A fastball that dives late, for ground balls.',
  Cutter: 'A fastball with a late sideways break.',
  Slider: 'Fast, with a sharp late break.',
  Curve: 'Slow and looping, drops off the table.',
  Changeup: 'Looks like a fastball, arrives late.',
  Splitter: 'Looks like a fastball, then falls away at the plate.',
  Knuckle: 'Barely spins, so it flutters on its way.',
}
export const pitchRows = (p: Pick<PlayerDetailDTO, 'pitches'>) =>
  p.pitches.map((pt) => ({
    key: pt.kind,
    label: pitchLabel(pt.kind),
    value: pt.grade,
    description: PITCH_TEXT[pt.kind],
  }))

/** a rate like .320, or .--- before any at-bat */
export const rate = (v: number | undefined) => (v === undefined ? '.---' : avg(v))
/** two decimals (ERA, WHIP), or -.-- before any inning */
export const two = (v: number | undefined) => (v === undefined ? '-.--' : v.toFixed(2))
/** "215.2" (innings pitched) → 647 outs */
export function outs(ip: string): number {
  const [whole, part] = ip.split('.')
  return Number(whole || 0) * 3 + Number(part || 0)
}
/** strikeouts per nine innings, one decimal, or -.- before any inning */
export function perNine(so: number, ip: string): string {
  const o = outs(ip)
  return o ? ((so * 27) / o).toFixed(1) : '-.-'
}
const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

/** the header's four tiles: a pitcher's or a batter's season at a glance */
export function keyStats(p: PlayerDetailDTO): { label: string; value: string }[] {
  const pi = p.season.pitching
  const b = p.season.batting
  if (isPitcher(p))
    return [
      { label: 'Earned run average', value: two(pi?.era) },
      { label: 'Strikeouts', value: String(pi?.so ?? 0) },
      { label: 'Win-loss record', value: `${pi?.w ?? 0}-${pi?.l ?? 0}` },
      { label: 'Walks + hits per inning', value: two(pi?.whip) },
    ]
  return [
    { label: 'Batting average', value: rate(b?.avg) },
    { label: 'On-base plus slugging', value: rate(b?.ops) },
    { label: 'Hits', value: String(b?.h ?? 0) },
    { label: 'Stolen bases', value: String(b?.sb ?? 0) },
  ]
}

export interface SeasonBlock {
  key: 'batting' | 'pitching'
  title: string
  meta: string
  rates: { label: string; abbr: string; value: string }[]
  counts: { label: string; abbr: string; value: string }[]
}

export function battingBlock(b: SeasonBattingDTO): SeasonBlock {
  return {
    key: 'batting',
    title: 'Season batting',
    meta: `${plural(b.g, 'game')} · ${plural(b.pa, 'plate appearance')}`,
    rates: [
      { label: 'Batting average', abbr: 'AVG', value: rate(b.avg) },
      { label: 'On-base percentage', abbr: 'OBP', value: rate(b.obp) },
      { label: 'Slugging', abbr: 'SLG', value: rate(b.slg) },
      { label: 'On-base plus slugging', abbr: 'OPS', value: rate(b.ops) },
    ],
    counts: [
      { label: 'Games', abbr: 'G', value: String(b.g) },
      { label: 'Plate app.', abbr: 'PA', value: String(b.pa) },
      { label: 'At-bats', abbr: 'AB', value: String(b.ab) },
      { label: 'Hits', abbr: 'H', value: String(b.h) },
      { label: 'Doubles', abbr: '2B', value: String(b.d2b) },
      { label: 'Triples', abbr: '3B', value: String(b.d3b) },
      { label: 'Home runs', abbr: 'HR', value: String(b.hr) },
      { label: 'Runs batted in', abbr: 'RBI', value: String(b.rbi) },
      { label: 'Runs', abbr: 'R', value: String(b.r) },
      { label: 'Walks', abbr: 'BB', value: String(b.bb) },
      { label: 'Strikeouts', abbr: 'SO', value: String(b.so) },
      { label: 'Stolen bases', abbr: 'SB', value: String(b.sb) },
    ],
  }
}

export function pitchingBlock(p: SeasonPitchingDTO): SeasonBlock {
  return {
    key: 'pitching',
    title: 'Season pitching',
    meta: `${plural(p.g, 'start')} · ${p.ip} innings`,
    rates: [
      { label: 'Earned run average', abbr: 'ERA', value: two(p.era) },
      { label: 'Walks + hits per inning', abbr: 'WHIP', value: two(p.whip) },
      { label: 'Strikeouts per 9', abbr: 'K/9', value: perNine(p.so, p.ip) },
      { label: 'Win-loss record', abbr: 'W-L', value: `${p.w}-${p.l}` },
    ],
    counts: [
      { label: 'Games', abbr: 'G', value: String(p.g) },
      { label: 'Innings pitched', abbr: 'IP', value: p.ip },
      { label: 'Hits allowed', abbr: 'H', value: String(p.h) },
      { label: 'Earned runs', abbr: 'ER', value: String(p.er) },
      { label: 'Walks', abbr: 'BB', value: String(p.bb) },
      { label: 'Strikeouts', abbr: 'SO', value: String(p.so) },
      { label: 'Home runs allowed', abbr: 'HR', value: String(p.hr) },
    ],
  }
}

export type LogKind = 'batting' | 'pitching'

/** the player's team's score first */
export function result(g: GameLogRowDTO): { win: boolean; mine: number; theirs: number } {
  const mine = g.home ? g.score.home : g.score.away
  const theirs = g.home ? g.score.away : g.score.home
  return { win: mine > theirs, mine, theirs }
}

export interface LogCard {
  id: string
  day?: number
  where: 'vs' | '@'
  opp: string
  result: string
  win: boolean
  /** "2-4" (hits-at-bats) or "9.0 IP" */
  main: string
  chips: string[]
  /** a big game: the accent-2 frame */
  great: boolean
  /** a quiet one: the ground fill, the line muted */
  dim: boolean
  label: string
}

/** one game-log card, or undefined when the player has no line of that kind in it */
export function logCard(g: GameLogRowDTO, kind: LogKind, oppName: string): LogCard | undefined {
  const r = result(g)
  const base = {
    id: g.gameId,
    day: g.gameDay,
    where: g.home ? ('vs' as const) : ('@' as const),
    opp: g.opponent,
    result: `${r.win ? 'W' : 'L'} ${r.mine}-${r.theirs}`,
    win: r.win,
  }
  const where = `${g.gameDay ? `Game-day ${g.gameDay}, ` : ''}${g.home ? 'vs' : 'at'} ${oppName}, ${r.win ? 'won' : 'lost'} ${r.mine} to ${r.theirs}`
  if (kind === 'pitching') {
    const p = g.pitching
    if (!p) return undefined
    const o = outs(p.ip)
    return {
      ...base,
      main: `${p.ip} IP`,
      chips: [`${p.er} ER`, ...(p.so ? [`${p.so} K`] : [])],
      great: p.er <= 1 && o >= 24,
      dim: p.er >= 5,
      label: `${where}. Pitched ${p.ip} innings, ${plural(p.h, 'hit')}, ${plural(p.er, 'earned run')}, ${plural(p.bb, 'walk')}, ${plural(p.so, 'strikeout')}`,
    }
  }
  const b = g.batting
  if (!b) return undefined
  const counts: [number, string][] = [
    [b.d2b, '2B'],
    [b.d3b, '3B'],
    [b.hr, 'HR'],
    [b.rbi, 'RBI'],
    [b.bb, 'BB'],
    [b.sb, 'SB'],
    [b.so, 'K'],
  ]
  const chips = counts.filter(([n]) => n > 0).map(([n, t]) => `${n} ${t}`)
  return {
    ...base,
    main: `${b.h}-${b.ab}`,
    chips,
    great: b.h >= 2,
    dim: b.h === 0,
    label: `${where}. ${b.h} for ${b.ab}${chips.length ? `, ${chips.join(', ')}` : ''}`,
  }
}

/**
 * formLine sums up recent form from the loaded log (latest first): the last
 * 10 games' hitting and any hit streak, or the last 5 starts' ERA and
 * strikeouts.
 */
export function formLine(log: readonly GameLogRowDTO[], kind: LogKind): string {
  if (kind === 'pitching') {
    const starts = log.filter((g) => g.pitching).slice(0, 5)
    if (!starts.length) return ''
    const o = starts.reduce((n, g) => n + outs(g.pitching!.ip), 0)
    const er = starts.reduce((n, g) => n + g.pitching!.er, 0)
    const k = starts.reduce((n, g) => n + g.pitching!.so, 0)
    const era = o ? ((er * 27) / o).toFixed(2) : '-.--'
    return `Last ${plural(starts.length, 'start')}: ${era} ERA · ${plural(k, 'strikeout')}`
  }
  const games = log.filter((g) => g.batting)
  if (!games.length) return ''
  const ten = games.slice(0, 10)
  const h = ten.reduce((n, g) => n + g.batting!.h, 0)
  const ab = ten.reduce((n, g) => n + g.batting!.ab, 0)
  let streak = 0
  for (const g of games) {
    if (g.batting!.h > 0) streak++
    else break
  }
  return [
    `Last ${ten.length}: ${h} for ${ab}${ab ? ` (${avg(h / ab)})` : ''}`,
    streak > 1 ? `${streak}-game hit streak` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

const GLOSS_BASE = [
  {
    term: 'Ratings',
    abbr: '1–100',
    text: 'How good a player is at each skill. 50 is the league average, 70 and up is great. Ratings do not change during the season.',
  },
  {
    term: 'Abilities',
    abbr: 'TAGS',
    text: "Special traits that change a player's ratings in certain situations. The tag says when each one applies.",
  },
  {
    term: 'Game line',
    abbr: '1-4',
    text: 'Hits and at-bats in one game: 1-4 means one hit in four at-bats. The chips underneath count extra events, like 1 2B (a double), 2 BB (two walks) or 1 K (a strikeout). Events that did not happen are left out.',
  },
  { term: 'Plate appearances', abbr: 'PA', text: 'Every trip to the plate, including walks.' },
  {
    term: 'At-bats',
    abbr: 'AB',
    text: 'Plate appearances that end in a hit or an out. Walks do not count.',
  },
  {
    term: 'Hits',
    abbr: 'H',
    text: 'Times the batter reached base on a ball in play without an error.',
  },
  {
    term: 'Doubles and triples',
    abbr: '2B · 3B',
    text: 'Hits where the batter reached second or third base.',
  },
  { term: 'Home runs', abbr: 'HR', text: 'Hits where the batter rounds all four bases.' },
  {
    term: 'Runs batted in',
    abbr: 'RBI',
    text: "Runs that scored because of the batter's plate appearance.",
  },
  { term: 'Walks', abbr: 'BB', text: 'Four balls, and the batter takes first base.' },
  {
    term: 'Strikeouts',
    abbr: 'SO · K',
    text: 'Out on strike three. SO in the season totals, K in game lines.',
  },
  { term: 'Stolen bases', abbr: 'SB', text: 'Bases taken by running while the pitcher throws.' },
  { term: 'Batting average', abbr: 'AVG', text: 'Hits divided by at-bats.' },
  {
    term: 'On-base percentage',
    abbr: 'OBP',
    text: 'How often the batter reaches base by a hit or walk.',
  },
  {
    term: 'Slugging and OPS',
    abbr: 'SLG · OPS',
    text: 'Slugging is total bases per at-bat (rewards power). OPS adds on-base percentage and slugging together.',
  },
]
const GLOSS_PITCH = [
  {
    term: 'Repertoire',
    abbr: 'PITCHES',
    text: 'The pitches this pitcher throws, each rated 1–100 like the other ratings. Better pitches get more swings and misses.',
  },
  {
    term: 'Pitching line',
    abbr: '9.0 IP',
    text: 'In the Pitching game log: innings pitched in that game, with earned runs (ER) and strikeouts (K) underneath. Earned runs always show, even 0 ER, because a scoreless outing is the point. Open the game for hits and walks.',
  },
  {
    term: 'Innings pitched',
    abbr: 'IP',
    text: 'Outs recorded, written as innings: 8.2 means eight full innings plus two outs.',
  },
  {
    term: 'Earned runs',
    abbr: 'ER',
    text: 'Runs allowed that were not caused by a fielding error.',
  },
  {
    term: 'Earned run average',
    abbr: 'ERA',
    text: 'Earned runs allowed per nine innings. Lower is better.',
  },
  {
    term: 'Walks + hits per inning',
    abbr: 'WHIP',
    text: 'How many batters reach base by walk or hit each inning. Lower is better; under 1.00 is superb.',
  },
  { term: 'Strikeouts per 9', abbr: 'K/9', text: 'Strikeouts per nine innings pitched.' },
  { term: 'Win-loss record', abbr: 'W-L', text: 'Wins and losses in the games they pitched.' },
]

/** the glossary: a pitcher's adds the pitching terms after Ratings and Abilities */
export const glossary = (pitcher: boolean) =>
  pitcher ? [GLOSS_BASE[0]!, GLOSS_BASE[1]!, ...GLOSS_PITCH, ...GLOSS_BASE.slice(2)] : GLOSS_BASE
