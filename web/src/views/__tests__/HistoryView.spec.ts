import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import { queryPlugin } from '@/test/queryPlugin'
import { emptyHistory, historyFetch } from '@/test/historyFixtures'
import HistoryView from '../HistoryView.vue'

afterEach(() => vi.unstubAllGlobals())

async function mountHistory(empty = false) {
  const calls: string[] = []
  vi.stubGlobal('fetch', historyFetch(calls, empty ? emptyHistory() : undefined))
  const router = createAppRouter(createMemoryHistory())
  await router.push('/history')
  await router.isReady()
  const w = mount(HistoryView, {
    global: { plugins: [router, queryPlugin()] },
    attachTo: document.body,
  })
  for (let i = 0; i < 5; i++) await flushPromises()
  return { w, calls }
}

describe('HistoryView (E23.2)', () => {
  it('reads GET /history once, and never /admin/', async () => {
    const { w, calls } = await mountHistory()
    expect(calls).toEqual(['/api/v1/history'])
    expect(w.get('h1').text()).toBe('History')
    expect(w.text()).toContain('6 seasons · 1 Hopper reset')
    w.unmount()
  })

  it('lists every season newest first: places, crowns, sky and the Hopper tag', async () => {
    const { w } = await mountHistory()
    const table = w.get('[data-test="champions-table"]')
    const rows = table.findAll('tbody tr')
    expect(rows.map((r) => r.attributes('data-season'))).toEqual([
      'S6',
      'S5',
      'S4',
      'S3',
      'S2',
      'S1',
    ])
    const s3 = table.get('tr[data-season="S3"]')
    expect(s3.get('th').text()).toBe('Season 3')
    const champ = s3.get('[data-col="champion"]')
    expect(champ.text()).toContain('Barcelona Comets')
    expect(champ.text()).toContain('69-45')
    expect(champ.get('[data-test="crown-badge"]').attributes('data-crowns')).toBe('3')
    expect(champ.get('[data-test="hopper-tag"]').text()).toBe('Hopper: Barcelona Comets')
    expect(champ.get('a').attributes('href')).toBe('/teams/t_1?season=S3')
    expect(s3.get('[data-col="runner-up"]').text()).toContain('Gulp City Snackhawks')
    expect(s3.get('[data-col="last"]').text()).toContain('45-69')
    expect(s3.get('[data-col="sky"]').text()).toBe('Comet Gold')
    // Season 6's Reveal isn't out: no sky, no Hopper tag
    const s6 = table.get('tr[data-season="S6"]')
    expect(s6.get('[data-col="sky"]').text()).toBe('–')
    expect(s6.find('[data-test="hopper-tag"]').exists()).toBe(false)
    // phones: a card per season, the same tag
    expect(w.findAll('[data-season-card]')).toHaveLength(6)
    expect(w.get('[data-season-card="S3"]').text()).toContain('Sky: Comet Gold')
    w.unmount()
  })

  it('sorts the teams by titles by default, and by any column with aria-sort', async () => {
    const { w } = await mountHistory()
    const table = w.get('[data-test="teams-table"]')
    const order = () => table.findAll('tbody tr').map((r) => r.attributes('data-team'))
    const th = (k: string) => table.get(`[data-sort="${k}"]`).element.closest('th')!
    expect(order()).toEqual(['t_1', 't_2', 't_3', 't_4', 't_5', 't_6'])
    expect(th('titles').getAttribute('aria-sort')).toBe('descending')
    expect(th('crowns').getAttribute('aria-sort')).toBe('none')

    await table.get('[data-sort="lastPlaces"]').trigger('click')
    expect(th('lastPlaces').getAttribute('aria-sort')).toBe('ascending')
    expect(th('titles').getAttribute('aria-sort')).toBe('none')
    await table.get('[data-sort="lastPlaces"]').trigger('click')
    expect(th('lastPlaces').getAttribute('aria-sort')).toBe('descending')
    expect(order()[0]).toBe('t_6')

    const bcn = table.get('tr[data-team="t_1"]')
    expect(bcn.get('[data-col="pct"]').text()).toBe('380-304 (.556)')
    expect(bcn.get('[data-col="hopper"]').text()).toBe('Season 3')
    expect(
      table
        .get('tr[data-team="t_2"] [data-col="crowns"] [data-test="crown-badge"]')
        .attributes('data-crowns'),
    ).toBe('2')
    w.unmount()
  })

  it('opens one team row at a time on phones', async () => {
    const { w } = await mountHistory()
    const row = (id: string) => w.get(`[data-team-row="${id}"]`)
    await row('t_1').get('button').trigger('click')
    expect(row('t_1').get('button').attributes('aria-expanded')).toBe('true')
    expect(row('t_1').get('[data-test="team-details"]').text()).toContain('Season 3')
    await row('t_2').get('button').trigger('click')
    expect(w.findAll('[data-test="team-details"]')).toHaveLength(1)
    w.unmount()
  })

  it('shows the seven records, with their teams and seasons', async () => {
    const { w } = await mountHistory()
    const recs = w.findAll('[data-record]')
    expect(recs.map((r) => r.attributes('data-record'))).toEqual([
      'best_season',
      'worst_season',
      'most_titles',
      'most_last_places',
      'most_runs',
      'fewest_runs_allowed',
      'biggest_margin',
    ])
    const best = w.get('[data-record="best_season"]').text()
    expect(best).toContain('Best record')
    expect(best).toContain('70-44')
    expect(best).toContain('Barcelona Comets')
    expect(best).toContain('Season 1') // the tie goes to the earlier season
    expect(w.get('[data-record="most_titles"]').text()).not.toContain('Season')
    w.unmount()
  })

  it("lists the Hopper's resets and the pool, without explaining it", async () => {
    const { w } = await mountHistory()
    const resets = w.findAll('[data-test="hopper-reset"]')
    expect(resets.map((r) => r.text().replace(/\s+/g, ' '))).toEqual([
      'Season 3: Barcelona Comets · 2 returns',
    ])
    expect(resets[0]!.get('a').attributes('href')).toBe('/teams/t_1?tab=history')
    expect(w.get('[data-test="pool-count"]').text()).toBe('In the Hopper: 17')
    // no glossary, no tooltips, no lore data, no animation
    expect(w.find('[data-test="glossary"]').exists()).toBe(false)
    expect(w.find('[role="tooltip"]').exists()).toBe(false)
    expect(w.html()).not.toMatch(/faction|origin|animate-|transition/i)
    w.unmount()
  })

  it('says when no season has completed', async () => {
    const { w } = await mountHistory(true)
    expect(w.get('[data-test="empty"]').text()).toContain('No seasons completed yet')
    expect(w.find('[data-test="champions-table"]').exists()).toBe(false)
    w.unmount()
  })
})
