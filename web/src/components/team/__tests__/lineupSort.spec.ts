import { describe, expect, it } from 'vitest'
import { BATTING_ORDER, nextSort, sortLineup } from '../lineupSort'
import { lineup } from '@/test/teamFixtures'

const positions = (l: { position: string }[]) => l.map((e) => e.position)

describe('sortLineup', () => {
  it('is batting order by default', () => {
    expect(positions(sortLineup(lineup(), BATTING_ORDER))).toEqual([
      'CF',
      'SS',
      '1B',
      'LF',
      '3B',
      'RF',
      'C',
      '2B',
      'P',
    ])
  })

  it('sorts by a rating either way, ties in batting order', () => {
    const l = lineup()
    expect(positions(sortLineup(l, { key: 'power', dir: 'desc' })).slice(0, 3)).toEqual([
      '1B',
      'LF',
      '3B',
    ])
    expect(positions(sortLineup(l, { key: 'power', dir: 'asc' })).slice(0, 2)).toEqual(['P', '2B'])
    // a tie: CF and RF both bat 50, so batting order decides (after P 22, C 44)
    l[0]!.player.ratings.batting = 50
    expect(positions(sortLineup(l, { key: 'batting', dir: 'asc' })).slice(0, 4)).toEqual([
      'P',
      'C',
      'CF',
      'RF',
    ])
  })

  it('puts a rating the player lacks last, both ways', () => {
    // only the pitcher has no fielding rating
    expect(positions(sortLineup(lineup(), { key: 'fielding', dir: 'desc' })).at(-1)).toBe('P')
    expect(positions(sortLineup(lineup(), { key: 'fielding', dir: 'asc' })).at(-1)).toBe('P')
  })

  it('flips the same column; starts another best first', () => {
    expect(nextSort(BATTING_ORDER, 'power')).toEqual({ key: 'power', dir: 'desc' })
    expect(nextSort({ key: 'power', dir: 'desc' }, 'power')).toEqual({ key: 'power', dir: 'asc' })
    expect(nextSort({ key: 'power', dir: 'asc' }, 'slot')).toEqual(BATTING_ORDER)
  })
})
