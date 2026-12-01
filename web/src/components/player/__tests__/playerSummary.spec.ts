import { describe, expect, it } from 'vitest'
import type { GameLogRowDTO, PlayerDetailDTO } from '@/types/api'
import {
  battingBlock,
  formLine,
  glossary,
  keyStats,
  logCard,
  outs,
  perNine,
  pitchRows,
  pitchingBlock,
  positionsLine,
  ratingRows,
  result,
} from '../playerSummary'

const bat = (h: number, ab: number, extra: Partial<Record<string, number>> = {}) => ({
  g: 1,
  pa: ab,
  ab,
  r: 0,
  h,
  d2b: 0,
  d3b: 0,
  hr: 0,
  rbi: 0,
  bb: 0,
  so: 0,
  hbp: 0,
  sb: 0,
  cs: 0,
  ...extra,
})
const row = (over: Partial<GameLogRowDTO>): GameLogRowDTO => ({
  gameId: 'G1',
  gameDay: 3,
  opponent: 'POR',
  home: true,
  score: { away: 2, home: 5 },
  ...over,
})
const pitchLine = (ip: string, er: number, so: number) => ({
  g: 1,
  ip,
  h: 5,
  r: er,
  er,
  bb: 1,
  so,
  hr: 0,
  w: 0,
  l: 0,
})

describe('playerSummary', () => {
  it('names positions', () => {
    expect(positionsLine(['SS', '2B'])).toBe('Shortstop · Second base')
    expect(positionsLine(['DH'])).toBe('DH')
  })

  it("orders the ratings with what each covers, a pitcher's Pitching second, never stamina", () => {
    const ratings = { overall: 61, batting: 55, power: 44, running: 46, fielding: 42, pitching: 68 }
    const pitcher = ratingRows({ ratings, positions: ['P'], pitches: [] })
    expect(pitcher.map((r) => r.label)).toEqual([
      'Overall',
      'Pitching',
      'Batting',
      'Power',
      'Running',
      'Fielding',
    ])
    expect(pitcher[1]!.description).not.toMatch(/stamina/i)
    const batter = ratingRows({
      ratings: { ...ratings, pitching: undefined },
      positions: ['2B'],
      pitches: [],
    })
    expect(batter.map((r) => r.key)).toEqual(['overall', 'batting', 'power', 'running', 'fielding'])
    expect(pitchRows({ pitches: [{ kind: 'Curve', grade: 57 }] })[0]).toEqual({
      key: 'Curve',
      label: 'Curveball',
      value: 57,
      description: 'Slow and looping, drops off the table.',
    })
  })

  it('reads innings as outs and strikeouts per nine', () => {
    expect(outs('215.2')).toBe(647)
    expect(outs('9.0')).toBe(27)
    expect(perNine(182, '215.2')).toBe('7.6')
    expect(perNine(0, '0.0')).toBe('-.-')
  })

  it('picks the header tiles for a batter or a pitcher', () => {
    const base = {
      positions: ['2B'],
      pitches: [],
      season: { id: 'S1', batting: { ...bat(34, 96), avg: 0.354, ops: 0.841, sb: 4 } },
    }
    expect(keyStats(base as unknown as PlayerDetailDTO).map((k) => k.value)).toEqual([
      '.354',
      '.841',
      '34',
      '4',
    ])
    const p = {
      positions: ['P'],
      pitches: [{ kind: 'Slider', grade: 60 }],
      season: {
        id: 'S1',
        pitching: { ...pitchLine('215.2', 53, 182), w: 18, l: 6, era: 2.21, whip: 1 },
      },
    }
    expect(keyStats(p as unknown as PlayerDetailDTO).map((k) => k.value)).toEqual([
      '2.21',
      '182',
      '18-6',
      '1.00',
    ])
  })

  it('builds the season blocks', () => {
    const b = battingBlock({ ...bat(34, 96), g: 24, pa: 104, avg: 0.354 })
    expect(b.meta).toBe('24 games · 104 plate appearances')
    expect(b.rates[0]).toEqual({ label: 'Batting average', abbr: 'AVG', value: '.354' })
    expect(b.counts).toHaveLength(12)
    const p = pitchingBlock({
      ...pitchLine('215.2', 53, 182),
      g: 24,
      w: 18,
      l: 6,
      era: 2.21,
      whip: 1,
    })
    expect(p.meta).toBe('24 starts · 215.2 innings')
    expect(p.rates.map((r) => r.value)).toEqual(['2.21', '1.00', '7.6', '18-6'])
  })

  it('reads the result from the player team side', () => {
    expect(result(row({ home: true }))).toEqual({ win: true, mine: 5, theirs: 2 })
    expect(result(row({ home: false }))).toEqual({ win: false, mine: 2, theirs: 5 })
  })

  it('makes a batting card: the line, only the events that happened, big and quiet games', () => {
    const c = logCard(row({ batting: bat(2, 4, { rbi: 2, so: 1 }) }), 'batting', 'Porto Pilots')!
    expect(c).toMatchObject({
      where: 'vs',
      result: 'W 5-2',
      main: '2-4',
      chips: ['2 RBI', '1 K'],
      great: true,
      dim: false,
    })
    expect(c.label).toBe('Game-day 3, vs Porto Pilots, won 5 to 2. 2 for 4, 2 RBI, 1 K')
    expect(logCard(row({ batting: bat(0, 3) }), 'batting', 'x')!.dim).toBe(true)
    expect(logCard(row({}), 'batting', 'x')).toBeUndefined()
  })

  it('makes a pitching card: innings, earned runs always, a gem framed', () => {
    const c = logCard(
      row({ home: false, pitching: pitchLine('9.0', 0, 7) }),
      'pitching',
      'Porto Pilots',
    )!
    expect(c).toMatchObject({
      where: '@',
      result: 'L 2-5',
      main: '9.0 IP',
      chips: ['0 ER', '7 K'],
      great: true,
    })
    expect(logCard(row({ pitching: pitchLine('6.0', 5, 0) }), 'pitching', 'x')).toMatchObject({
      chips: ['5 ER'],
      dim: true,
    })
  })

  it('sums up recent form from the latest games', () => {
    const log = [2, 1, 1, 0, 3].map((h) => row({ batting: bat(h, 4) }))
    expect(formLine(log, 'batting')).toBe('Last 5: 7 for 20 (.350) · 3-game hit streak')
    expect(formLine([row({ batting: bat(0, 4) })], 'batting')).toBe('Last 1: 0 for 4 (.000)')
    const starts = [pitchLine('9.0', 1, 8), pitchLine('9.0', 3, 6)].map((p) => row({ pitching: p }))
    expect(formLine(starts, 'pitching')).toBe('Last 2 starts: 2.00 ERA · 14 strikeouts')
    expect(formLine([], 'pitching')).toBe('')
  })

  it('has a glossary without lore, with the pitching terms for a pitcher', () => {
    const all = JSON.stringify(glossary(true))
    expect(all).not.toMatch(/Iron Arm|Hopper|story|came from|drawback/i)
    expect(
      glossary(true)
        .map((g) => g.abbr)
        .slice(0, 3),
    ).toEqual(['1–100', 'TAGS', 'PITCHES'])
    expect(glossary(false)).toHaveLength(15)
  })
})
