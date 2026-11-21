import { describe, expect, it } from 'vitest'
import {
  abilityHint,
  batCells,
  divisionShort,
  handsLine,
  pitcherLine,
  ratingRows,
  rate,
  signed,
  two,
} from '../teamSummary'
import type { LineupEntryDTO } from '@/types/api'

describe('teamSummary', () => {
  it('words the hands, the pitcher line and the ability count', () => {
    expect(handsLine({ bats: 'S', throws: 'R' })).toBe('Bats switch · Throws right')
    const e = { slot: 9, player: { bats: 'L', throws: 'L' } } as LineupEntryDTO
    expect(pitcherLine(e)).toBe('Throws left · Bats left · 9th in the batting order')
    expect(abilityHint(0)).toBe('')
    expect(abilityHint(1)).toBe(' · 1 ability')
    expect(abilityHint(2)).toBe(' · 2 abilities')
  })

  it('rates fielding, or catching for a catcher rated only there', () => {
    const base = { batting: 60, power: 38, running: 74, overall: 55 }
    expect(ratingRows({ ...base, fielding: 56 }).map((r) => r.label)).toEqual([
      'Batting',
      'Power',
      'Running',
      'Fielding',
    ])
    expect(ratingRows({ ...base, catching: 77 }).at(-1)).toEqual({ label: 'Catching', value: 77 })
    expect(ratingRows({ ...base, fielding: 60, catching: 77 }).at(-1)!.label).toBe('Fielding')
    expect(ratingRows(base)).toHaveLength(3)
  })

  it('formats rates, two-decimal stats, the run differential and the division', () => {
    expect(rate(0.32)).toBe('.320')
    expect(rate(1.105)).toBe('1.105')
    expect(rate(undefined)).toBe('.---')
    expect(two(2.9373)).toBe('2.94')
    expect(two(undefined)).toBe('-.--')
    expect(signed(59)).toBe('+59')
    expect(signed(-3)).toBe('-3')
    expect(signed(0)).toBe('0')
    expect(divisionShort('Rustline Division')).toBe('Rustline')
    expect(divisionShort('North')).toBe('North')
  })

  it('shows zeros and dashes for a player with no batting yet', () => {
    expect(batCells(undefined)).toEqual({
      h: '0',
      hr: '0',
      rbi: '0',
      r: '0',
      sb: '0',
      bb: '0',
      avg: '.---',
      obp: '.---',
      ops: '.---',
    })
  })
})
