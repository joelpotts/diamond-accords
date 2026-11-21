import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, type Router } from 'vue-router'
import { createAppRouter } from '@/router'
import ScheduleView from '../ScheduleView.vue'
import StandingsView from '../StandingsView.vue'
import LeadersView from '../LeadersView.vue'
import { leagueFetch } from '@/test/leagueFixtures'

let calls: string[]
beforeEach(() => {
  calls = []
  vi.stubGlobal('fetch', leagueFetch(calls))
})
afterEach(() => vi.unstubAllGlobals())

async function mountAt(component: object, path: string) {
  const router: Router = createAppRouter(createMemoryHistory())
  await router.push(path)
  await router.isReady()
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const w = mount(component, {
    global: { plugins: [router, [VueQueryPlugin, { queryClient: client }]] },
  })
  for (let i = 0; i < 4; i++) await flushPromises()
  return { w, router }
}

const settle = async () => {
  for (let i = 0; i < 4; i++) await flushPromises()
}

describe('ScheduleView', () => {
  it('opens on the current game-day with final, live and failed rows', async () => {
    const { w } = await mountAt(ScheduleView, '/schedule')
    const rows = w.findAll('[data-game]')
    expect(rows).toHaveLength(3)
    expect((w.get('[data-test="day-picker"]').element as HTMLSelectElement).value).toBe('3')
    // final in extras: the score, F/10, and links to the game and its replay
    expect(rows[0]!.get('[data-test="matchup"]').text()).toMatch(/3\s*@\s*\w+\s*2/)
    expect(rows[0]!.text()).toContain('F/10')
    const links = rows[0]!.findAll('a').map((a) => a.attributes('href'))
    expect(links).toEqual(['/games/S1-G0007', '/games/S1-G0007/replay'])
    // live: a Live badge to the game; failed: "Not played", no score
    expect(rows[1]!.get('[data-test="live"]').attributes('href')).toBe('/games/S1-G0008')
    expect(rows[2]!.get('[data-test="not-played"]').text()).toBe('Not played')
    expect(rows[2]!.get('[data-test="matchup"]').text()).not.toMatch(/\d/)
  })

  it('lists exactly a game-day and steps through the days in the URL', async () => {
    const { w, router } = await mountAt(ScheduleView, '/schedule?view=day&gameDay=5')
    expect(w.findAll('[data-game]').map((r) => r.attributes('data-game'))).toEqual([
      'S1-G0013',
      'S1-G0014',
      'S1-G0015',
    ])
    expect(calls).toContain('/api/v1/seasons/S1/schedule?gameDay=5&limit=200')
    await w.get('[data-test="next-day"]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.gameDay).toBe('6')
    expect(w.findAll('[data-game]')[0]!.attributes('data-game')).toBe('S1-G0016')
    await w.get('[data-test="prev-day"]').trigger('click')
    await settle()
    await w.get('[data-test="prev-day"]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.gameDay).toBe('4')
    // Day 20 is the last: Next is disabled there.
    await router.replace({ query: { gameDay: '20' } })
    await settle()
    expect(w.get('[data-test="next-day"]').attributes('disabled')).toBeDefined()
  })

  it("lists a team's games in order, 50 at a time", async () => {
    vi.stubGlobal('fetch', leagueFetch(calls, 60)) // 60 game-days: 60 games a team
    const { w, router } = await mountAt(ScheduleView, '/schedule?view=team')
    expect(w.find('[data-test="choose-team"]').exists()).toBe(true)
    await w.get('[data-test="team-picker"]').setValue('t_1')
    await settle()
    expect(router.currentRoute.value.query.team).toBe('t_1')
    const days = () => w.findAll('[data-game]').map((r) => Number(r.text().match(/Day (\d+)/)?.[1]))
    expect(days()).toEqual(Array.from({ length: 50 }, (_, i) => i + 1))
    expect(calls).toContain('/api/v1/seasons/S1/schedule?team=t_1&limit=50&offset=0')
    await w.get('[data-test="load-more"]').trigger('click')
    await settle()
    expect(days()).toEqual(Array.from({ length: 60 }, (_, i) => i + 1))
    expect(calls).toContain('/api/v1/seasons/S1/schedule?team=t_1&limit=50&offset=50')
    expect(w.find('[data-test="load-more"]').exists()).toBe(false)
  })

  it('shows the 404 page for an unknown season', async () => {
    const { w } = await mountAt(ScheduleView, '/schedule?season=nope')
    expect(w.text()).toContain('Page not found')
  })

  it('shows an empty game-day', async () => {
    vi.stubGlobal('fetch', async (u: string) => {
      const p = new URL(u, 'http://x').pathname
      if (p === '/api/v1/seasons')
        return new Response(
          JSON.stringify({ seasons: [{ id: 'S1', name: 'S', status: 'scheduled' }] }),
        )
      if (p === '/api/v1/seasons/S1')
        return new Response(
          JSON.stringify({
            id: 'S1',
            name: 'S',
            status: 'scheduled',
            gameDays: 2,
            currentGameDay: 1,
          }),
        )
      return new Response(JSON.stringify({ items: [], limit: 200, offset: 0, total: 0 }))
    })
    const { w } = await mountAt(ScheduleView, '/schedule')
    expect(w.get('[data-test="empty"]').text()).toBe('No games scheduled.')
  })
})

describe('StandingsView', () => {
  it('shows one league at a time, with the server values, and sorts a column', async () => {
    const { w, router } = await mountAt(StandingsView, '/standings')
    expect(w.get('h1').text()).toBe('Standings')
    expect(w.get('[data-test=subtitle]').text()).toBe(
      '2 leagues · 2 divisions · 6 teams · 3 games played',
    )
    // League tabs: the first league shows; the other is a click away (?league=).
    const tabs = w.findAll('[role=group][aria-label=League] button')
    expect(tabs.map((b) => [b.text(), b.attributes('aria-pressed')])).toEqual([
      ['League 1', 'true'],
      ['League 2', 'false'],
    ])
    expect(w.findAll('table').map((t) => t.attributes('data-division'))).toEqual(['Division 1'])
    await tabs[1]!.trigger('click')
    await settle()
    expect(router.currentRoute.value.query.league).toBe('League 2')
    expect(w.findAll('table').map((t) => t.attributes('data-division'))).toEqual(['Division 2'])

    const div2 = w.get('table')
    const order = () => div2.findAll('tbody tr').map((r) => r.attributes('data-team'))
    expect(order()).toEqual(['t_4', 't_5', 't_6'])
    const first = div2.get('tbody tr')
    expect(first.get('[data-col="pct"]').text()).toBe('.667')
    expect(first.get('[data-col="gb"]').text()).toBe('—')
    expect(first.get('[data-col="streak"]').text()).toBe('W1')
    expect(first.get('[data-col="last10"]').text()).toBe('2-1')
    expect(first.get('[data-col="diff"]').text()).toBe('+1')
    expect(first.findAll('[data-win]').map((p) => p.attributes('data-win'))).toEqual([
      'false',
      'true',
      'true',
    ]) // oldest first
    expect(w.get('[data-test=division-summary]').text()).toBe('City 4 OSL lead by .5 games')
    // the whole row is the team link
    expect(first.get('a').attributes('href')).toBe('/teams/t_4')

    const gb = div2.get('[data-sort="gb"]')
    const th = () => div2.get('[data-sort="gb"]').element.closest('th')!
    expect(th().getAttribute('aria-sort')).toBe('none')
    await gb.trigger('click')
    expect(th().getAttribute('aria-sort')).toBe('ascending')
    expect(order()).toEqual(['t_4', 't_5', 't_6'])
    await gb.trigger('click')
    expect(th().getAttribute('aria-sort')).toBe('descending')
    expect(order()).toEqual(['t_6', 't_5', 't_4'])
    // rank stays the server's standing
    expect(div2.findAll('[data-col="rank"]').map((r) => r.text())).toEqual(['3', '2', '1'])
  })

  it('opens one row at a time on phones, with the rest of the line and the team link', async () => {
    const { w } = await mountAt(StandingsView, '/standings')
    const row = (id: string) => w.get(`[data-team-row="${id}"]`)
    expect(row('t_1').text()).toContain('Division leader')
    expect(row('t_2').text()).toContain('1 game back')
    await row('t_2').get('button').trigger('click')
    expect(row('t_2').get('button').attributes('aria-expanded')).toBe('true')
    const details = row('t_2').get('[data-test=row-details]')
    expect(details.text()).toContain('Win %.500')
    expect(details.text()).toContain('Last 10 games · 1-1')
    expect(details.get('a').attributes('href')).toBe('/teams/t_2')
    await row('t_1').get('button').trigger('click')
    expect(w.findAll('[data-test=row-details]')).toHaveLength(1)
    expect(row('t_2').find('[data-test=row-details]').exists()).toBe(false)
  })

  it('explains every column', async () => {
    const { w } = await mountAt(StandingsView, '/standings')
    expect(w.findAll('[aria-labelledby=glossary-heading] dt').map((d) => d.text())).toHaveLength(8)
    expect(w.text()).toContain('oldest on the left')
  })
})

describe('LeadersView', () => {
  it('shows the top 10 per category, the qualified note on rate stats', async () => {
    const { w } = await mountAt(LeadersView, '/leaders')
    const cards = w.findAll('[data-stat]')
    expect(cards.map((c) => c.attributes('data-stat'))).toEqual([
      'avg',
      'obp',
      'slg',
      'ops',
      'hr',
      'rbi',
      'r',
      'h',
      'sb',
      'bb',
    ])
    expect(cards[0]!.findAll('li')).toHaveLength(10)
    expect(cards[0]!.find('[data-test="qualified"]').exists()).toBe(true)
    expect(cards[0]!.get('[data-test="value"]').text()).toBe('.400')
    expect(cards[4]!.find('[data-test="qualified"]').exists()).toBe(false)
  })

  it('keeps the tab and the expanded stat in the URL', async () => {
    const { w, router } = await mountAt(LeadersView, '/leaders')
    await w.get('[data-test="tab-pitching"]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.tab).toBe('pitching')
    expect(w.findAll('[data-stat]').map((c) => c.attributes('data-stat'))).toEqual([
      'era',
      'whip',
      'k',
      'w',
      'k9',
      'pitches',
    ])
    expect(w.get('[data-stat="era"] [data-test="value"]').text()).toBe('0.40')

    await router.push('/leaders?stat=era')
    await settle()
    expect(w.findAll('[data-stat]')).toHaveLength(1)
    expect(w.get('[data-test="tab-pitching"]').attributes('aria-selected')).toBe('true')
    expect(calls).toContain('/api/v1/seasons/S1/leaders?stat=era&limit=50')
    expect(w.findAll('[data-stat="era"] li')).toHaveLength(12) // the fixture's whole list
  })

  it('reloads for the season the picker selects', async () => {
    const { w, router } = await mountAt(LeadersView, '/leaders')
    await w.get('[data-test="season-picker"]').setValue('S0')
    await settle()
    expect(router.currentRoute.value.query.season).toBe('S0')
    expect(calls).toContain('/api/v1/seasons/S0/leaders?stat=avg&limit=10')
  })
})
