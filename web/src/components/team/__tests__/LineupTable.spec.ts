import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import LineupTable from '../LineupTable.vue'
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

describe('LineupTable', () => {
  function mountTable() {
    return mount(LineupTable, {
      props: { lineup: lineup() },
      global: { plugins: [createAppRouter(createMemoryHistory())] },
    })
  }
  const order = (w: ReturnType<typeof mountTable>) =>
    w.findAll('[data-test="position"]').map((td) => td.text())

  it('shows the 9 in batting order with links, ratings and badges', () => {
    const w = mountTable()
    const rows = w.findAll('[data-test="lineup-row"]')
    expect(rows).toHaveLength(9)
    expect(order(w)).toEqual(['CF', 'SS', '1B', 'LF', '3B', 'RF', 'C', '2B', 'P'])
    const ss = rows[1]!
    expect(ss.get('a').attributes('href')).toBe('/players/p_ss')
    expect(ss.get('[data-test="overall"]').text()).toBe('68')
    expect(ss.get('[data-rating="fielding"] [data-test="value"]').text()).toBe('74')
    expect(ss.get('[data-test="ability-badge"]').text()).toBe('Clutch Gene')
    // the pitcher has no fielding rating: a dash, no bar
    expect(rows[8]!.get('[data-rating="fielding"]').text()).toBe('—')
    expect(w.get('th[aria-sort="ascending"]').text()).toContain('Batting order')
  })

  it('sorts by a rating column and back', async () => {
    const w = mountTable()
    await w.get('[data-sort="power"]').trigger('click')
    expect(order(w).slice(0, 2)).toEqual(['1B', 'LF'])
    expect(w.get('th[aria-sort="descending"]').text()).toContain('Power')
    await w.get('[data-sort="power"]').trigger('click')
    expect(order(w)[0]).toBe('P')
    await w.get('[data-sort="slot"]').trigger('click')
    expect(order(w)[0]).toBe('CF')
  })
})
