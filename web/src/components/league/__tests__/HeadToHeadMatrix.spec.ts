import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import HeadToHeadMatrix from '../HeadToHeadMatrix.vue'
import { HEAD_TO_HEAD, STANDINGS } from '@/test/leagueFixtures'

const league1 = STANDINGS.leagues[0]!.divisions.flatMap((d) => d.teams)
const league2 = STANDINGS.leagues[1]!.divisions.flatMap((d) => d.teams)

function mountMatrix(others = league2) {
  return mount(HeadToHeadMatrix, {
    props: { rows: league1, others, records: HEAD_TO_HEAD.records },
    global: { plugins: [createAppRouter(createMemoryHistory())] },
  })
}

describe('HeadToHeadMatrix', () => {
  it('shows W-L cells, a dash for the team itself, and the other league', () => {
    const w = mountMatrix()
    expect(w.get('caption').text()).toBe(
      "Head-to-head: the row team's wins and losses against the column team",
    )
    const cols = w.findAll('thead th[scope=col]')
    expect(cols.map((c) => c.text())).toEqual(['Team', 'BCN', 'POR', 'LIS', 'Other league'])
    const abbr = w.get('[data-col=t_1] abbr')
    expect(abbr.attributes('title')).toBe('City 1 BCN')
    const cell = (a: string, b: string) => w.get(`[data-cell="${a}:${b}"]`)
    expect(cell('t_1', 't_2').text()).toBe('1-0')
    expect(cell('t_2', 't_1').text()).toBe('0-1')
    expect(cell('t_1', 't_1').text()).toContain('—')
    expect(cell('t_1', 'other').text()).toBe('2-0')
    expect(cell('t_3', 'other').text()).toBe('has not played')
    expect(cell('t_3', 'other').get('span').classes()).toContain('sr-only')
    // winning records in bold, the others not
    expect(cell('t_1', 't_2').get('span').classes()).toContain('font-bold')
    expect(cell('t_2', 't_1').get('span').classes()).not.toContain('font-bold')
  })

  it('links each row to its team, with a pointer cursor', () => {
    const w = mountMatrix()
    const links = w.findAll('tbody th[scope=row] a')
    expect(links.map((a) => a.attributes('href'))).toEqual([
      '/teams/t_1',
      '/teams/t_2',
      '/teams/t_3',
    ])
    expect(links.map((a) => a.attributes('aria-label'))).toEqual([
      'City 1 BCN',
      'City 2 POR',
      'City 3 LIS',
    ])
    expect(links.every((a) => a.classes().includes('cursor-pointer'))).toBe(true)
  })

  it('scrolls in its own wrapper with the team column pinned, and never animates', () => {
    const w = mountMatrix()
    expect(w.get('[data-test=head-to-head]').classes()).toContain('overflow-x-auto')
    expect(w.get('tbody th[scope=row]').classes()).toContain('sticky')
    expect(w.html()).not.toMatch(/transition|animate-/)
  })

  it('has no other-league column with one league', () => {
    const w = mountMatrix([])
    expect(w.text()).not.toContain('Other league')
    expect(w.find('[data-cell="t_1:other"]').exists()).toBe(false)
  })
})
