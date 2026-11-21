import { describe, expect, it } from 'vitest'
import type { LeaderRowDTO } from '@/types/api'
import { CATEGORIES, barWidth, findCategory, rankLabel, spotNote } from '../leaderStats'

const row = (rank: number, name: string, value: number): LeaderRowDTO => ({
  rank,
  playerId: name,
  name,
  teamAbbrev: 'AAA',
  value,
})
const hr = findCategory('hr')!.category
const era = findCategory('era')!.category

describe('rankLabel', () => {
  it('marks shared ranks with a T, as the server ranks them', () => {
    const rows = [row(1, 'A', 9), row(2, 'B', 7), row(2, 'C', 7), row(4, 'D', 6)]
    expect(rows.map((_, i) => rankLabel(rows, i))).toEqual(['1', 'T2', 'T2', '4'])
  })
})

describe('barWidth', () => {
  it('measures against the leader', () => {
    expect(barWidth(hr, 10, 10)).toBe(100)
    expect(barWidth(hr, 10, 5)).toBe(50)
  })
  it('inverts lowest-first stats', () => {
    expect(barWidth(era, 2, 4)).toBe(50)
  })
  it('keeps a sliver and never divides by zero', () => {
    expect(barWidth(hr, 50, 0)).toBe(4)
    expect(barWidth(hr, 0, 0)).toBe(100)
    expect(barWidth(era, 0, 0)).toBe(100)
  })
})

describe('spotNote', () => {
  it('says whom the leader is ahead of', () => {
    expect(spotNote(era, [row(1, 'A', 2.5), row(2, 'B', 3.27)])).toBe('Ahead of B (3.27)')
  })
  it('names everyone tied for first', () => {
    expect(spotNote(hr, [row(1, 'A', 9), row(1, 'B', 9), row(1, 'C', 9), row(4, 'D', 6)])).toBe(
      'Tied for first with B, C',
    )
  })
  it('is empty with one row or none', () => {
    expect(spotNote(hr, [row(1, 'A', 9)])).toBe('')
    expect(spotNote(hr, [])).toBe('')
  })
})

describe('CATEGORIES', () => {
  it('give every category a code and a definition, with no lore explained', () => {
    for (const c of [...CATEGORIES.batting, ...CATEGORIES.pitching]) {
      expect(c.abbr).not.toBe('')
      expect(c.def).not.toBe('')
      expect(c.def).not.toMatch(/Iron Arm|Clause/)
    }
  })
})
