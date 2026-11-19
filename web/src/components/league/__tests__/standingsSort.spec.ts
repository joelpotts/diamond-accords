import { describe, expect, it } from 'vitest'
import { sortStandings, sortValue } from '../standingsSort'
import { STANDINGS } from '@/test/leagueFixtures'

const rows = STANDINGS.leagues[1]!.divisions[0]!.teams // OSL .667 -, ROM .500 .5, VIE .000 1.5

describe('sortStandings', () => {
  it('keeps the server order without a key', () => {
    expect(sortStandings(rows, null, 'desc').map((r) => r.team.abbrev)).toEqual([
      'OSL',
      'ROM',
      'VIE',
    ])
  })
  it('sorts by a column either way, ties in server order', () => {
    expect(sortStandings(rows, 'gb', 'desc').map((r) => r.team.abbrev)).toEqual([
      'VIE',
      'ROM',
      'OSL',
    ])
    expect(sortStandings(rows, 'team', 'asc').map((r) => r.team.abbrev)).toEqual([
      'OSL',
      'ROM',
      'VIE',
    ])
    expect(sortStandings(rows, 'l', 'asc').map((r) => r.team.abbrev)).toEqual(['OSL', 'ROM', 'VIE'])
  })
  it('reads the formatted values', () => {
    expect(sortValue(rows[0]!, 'pct')).toBeCloseTo(0.667)
    expect(sortValue(rows[0]!, 'gb')).toBe(0)
    expect(sortValue(rows[2]!, 'streak')).toBe(-2)
    expect(sortValue(rows[0]!, 'last10')).toBe(2)
  })
})
