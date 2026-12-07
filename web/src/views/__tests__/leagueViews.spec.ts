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
  it('opens on the current game-day with final, live and failed cards', async () => {
    const { w } = await mountAt(ScheduleView, '/schedule')
    expect(w.get('h1').text()).toBe('Schedule')
    expect(w.get('[data-test=subtitle]').text()).toBe('20 game-days · 3 games each · 2 played')
    expect((w.get('[data-test="day-picker"]').element as HTMLSelectElement).value).toBe('3')
    // the strip: played before today, today current and chosen, then upcoming
    const state = (d: number) => w.get(`[data-day="${d}"]`)
    expect(state(2).attributes('data-state')).toBe('played')
    expect(state(3).attributes('data-state')).toBe('current')
    expect(state(3).attributes('aria-current')).toBe('true')
    expect(state(3).attributes('aria-label')).toBe('Game-day 3, current')
    expect(state(4).attributes('data-state')).toBe('upcoming')
    expect(w.get('#gd-title').text()).toBe('Game-day 3 of 20')
    expect(w.get('[data-test=day-meta]').text()).toMatch(/· 3 games · 1 live$/)

    const cards = w.findAll('article[data-game]')
    expect(cards).toHaveLength(3)
    // final in extras: the tag, full names, scores, the box score and replay
    expect(cards[0]!.text()).toContain('Final · 10')
    expect(cards[0]!.findAll('[data-test=team-name]').map((n) => n.text())).toEqual([
      'City 4 OSL',
      'City 1 BCN',
    ])
    expect(cards[0]!.findAll('[data-test=score]').map((n) => n.text())).toEqual(['3', '2'])
    expect(cards[0]!.attributes('aria-label')).toBe(
      'City 4 OSL 3 at City 1 BCN 2, final in 10 innings',
    )
    const links = cards[0]!.findAll('a').map((a) => a.attributes('href'))
    expect(links).toEqual(['/games/S1-G0007', '/games/S1-G0007/replay'])
    // live: a link to the game; failed: "Not played", no score
    expect(cards[1]!.get('[data-test="live"]').attributes('href')).toBe('/games/S1-G0008')
    expect(cards[2]!.get('[data-test="not-played"]').text()).toBe('Not played')
    expect(cards[2]!.find('[data-test=score]').exists()).toBe(false)
    // team badges take the API colour
    expect(cards[0]!.get('[data-test=team-badge]').attributes('style')).toContain(
      'background-color: rgb(0, 0, 0)',
    )
  })

  it('lists exactly a game-day and steps through the days in the URL', async () => {
    const { w, router } = await mountAt(ScheduleView, '/schedule?view=day&gameDay=5')
    expect(w.findAll('article[data-game]').map((r) => r.attributes('data-game'))).toEqual([
      'S1-G0013',
      'S1-G0014',
      'S1-G0015',
    ])
    expect(calls).toContain('/api/v1/seasons/S1/schedule?gameDay=5&limit=200')
    // an upcoming game: the first pitch and the matchup
    expect(w.findAll('article')[0]!.text()).toContain('Scheduled')
    expect(w.findAll('article')[0]!.text()).toContain('First pitch')
    expect(w.findAll('article')[0]!.get('a').attributes('href')).toBe('/games/S1-G0013')
    await w.get('[data-test="next-day"]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.gameDay).toBe('6')
    expect(w.findAll('article[data-game]')[0]!.attributes('data-game')).toBe('S1-G0016')
    await w.get('[data-test="prev-day"]').trigger('click')
    await settle()
    await w.get('[data-test="prev-day"]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.gameDay).toBe('4')
    // a day in the strip, then the select
    await w.get('[data-day="2"]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.gameDay).toBe('2')
    expect(w.get('[data-test=day-meta]').text()).toMatch(/· 3 games, all final$/)
    await w.get('[data-test="day-picker"]').setValue('9')
    await settle()
    expect(router.currentRoute.value.query.gameDay).toBe('9')
    // Day 20 is the last: Next is disabled there.
    await router.replace({ query: { gameDay: '20' } })
    await settle()
    expect(w.get('[data-test="next-day"]').attributes('disabled')).toBeDefined()
  })

  it("shows a team's whole season under its record", async () => {
    vi.stubGlobal('fetch', leagueFetch(calls, 60)) // 60 game-days: 60 games a team
    const { w, router } = await mountAt(ScheduleView, '/schedule?view=team')
    expect(w.find('[data-test="choose-team"]').exists()).toBe(true)
    const pick = w.get('[data-team="t_1"]')
    expect(pick.attributes('aria-label')).toBe('City 1 BCN')
    await pick.trigger('click')
    await settle()
    expect(router.currentRoute.value.query.team).toBe('t_1')
    expect(w.get('[data-team="t_1"]').attributes('aria-pressed')).toBe('true')
    expect(w.get('#team-name').text()).toBe('City 1 BCN')
    // one request for the season; no Load more
    expect(calls).toContain('/api/v1/seasons/S1/schedule?team=t_1&limit=200&offset=0')
    expect(w.find('[data-test="load-more"]').exists()).toBe(false)
    const cells = w.findAll('li[data-game]')
    expect(cells).toHaveLength(60)
    // t_1 is at home and loses days 1-3 (day 3 in ten); day 4 is next, away
    expect(w.findAll('[data-test=team-stats] dd').map((d) => d.text())).toEqual([
      '0-3',
      '0-3',
      '0-0',
      'L3',
    ])
    expect(cells[0]!.get('[data-test=result]').text()).toBe('L 2-5')
    expect(cells[0]!.text()).toContain('vs')
    expect(cells[2]!.get('[data-test=flag]').text()).toBe('F/10')
    expect(cells[3]!.get('[data-test=flag]').text()).toBe('NEXT')
    expect(cells[3]!.text()).toContain('@')
    expect(cells[3]!.get('a').attributes('aria-label')).toMatch(/^Game-day 4, away at City 4 OSL, /)
    expect(w.get('[data-test=next-line]').text()).toMatch(/^Next: game-day 4, at OSL · /)
  })

  it('shows a themed empty state for an unknown season', async () => {
    const { w } = await mountAt(ScheduleView, '/schedule?season=nope')
    expect(w.get('[data-test=not-found]').text()).toContain('Season not found')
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
    expect(w.findAll('table[data-division]').map((t) => t.attributes('data-division'))).toEqual([
      'Division 1',
    ])
    await tabs[1]!.trigger('click')
    await settle()
    expect(router.currentRoute.value.query.league).toBe('League 2')
    expect(w.findAll('table[data-division]').map((t) => t.attributes('data-division'))).toEqual([
      'Division 2',
    ])

    const div2 = w.get('table[data-division]')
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

  it('E23.3: crowns and the team ability beside the name, in the accessible name, sorting unchanged', async () => {
    const { w } = await mountAt(StandingsView, '/standings')
    const table = w.get('table[data-division]')
    const row = (id: string) => table.get(`tbody tr[data-team="${id}"]`)
    const bcn = row('t_1')
    expect(bcn.get('[data-test="crown-badge"]').attributes('data-crowns')).toBe('2')
    expect(bcn.get('[data-test="crown-badge"]').findAll('svg')).toHaveLength(2)
    expect(bcn.get('[data-test="team-ability"]').text()).toContain('Underdog')
    expect(bcn.get('a').attributes('aria-label')).toMatch(/, 2 crowns, Underdog, /)
    // none for 0 crowns, and no ability tag
    expect(row('t_2').find('[data-test="crown-badge"]').exists()).toBe(false)
    expect(row('t_2').find('[data-test="team-ability"]').exists()).toBe(false)
    expect(row('t_2').get('a').attributes('aria-label')).not.toMatch(/crown/)
    // not a column: the headers are the same
    expect(table.findAll('thead th').map((th) => th.text())).not.toContain('Crowns')

    // phones: in the name line, and the ability's description in the details
    const phone = w.get('[data-team-row="t_1"]')
    expect(phone.get('[data-test="crown-badge"]').text()).toBe('2 crowns')
    expect(phone.text()).toContain('Underdog')
    await phone.get('button').trigger('click')
    expect(phone.get('[data-test=row-details]').text()).toContain('Team ability')
    // the glossary says nothing about crowns or team abilities
    expect(w.get('[data-test="glossary"]').text()).not.toMatch(/crown|underdog|grudge/i)
    expect(w.html()).not.toMatch(/faction|origin|animate-/i)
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

  it("shows the shown league's head-to-head, one request per season", async () => {
    const { w } = await mountAt(StandingsView, '/standings')
    const panel = () => w.get('[data-test=h2h-panel]')
    expect(panel().get('h2').text()).toBe('Head-to-head')
    const rows = () =>
      panel()
        .findAll('tbody tr')
        .map((r) => r.attributes('data-row'))
    expect(rows()).toEqual(['t_1', 't_2', 't_3']) // standings order
    expect(panel().get('[data-cell="t_1:t_2"]').text()).toBe('1-0')
    expect(panel().get('[data-cell="t_1:other"]').text()).toBe('2-0')
    // The other league: its teams, the same request.
    await w.findAll('[role=group][aria-label=League] button')[1]!.trigger('click')
    await settle()
    expect(rows()).toEqual(['t_4', 't_5', 't_6'])
    expect(panel().get('[data-cell="t_5:t_6"]').text()).toBe('has not played')
    expect(panel().get('[data-cell="t_4:other"]').text()).toBe('0-2')
    expect(calls.filter((c) => c.includes('/head-to-head'))).toEqual([
      '/api/v1/seasons/S1/head-to-head',
    ])
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
  })

  it('says when the head-to-head records fail to load', async () => {
    const ok = leagueFetch(calls)
    vi.stubGlobal('fetch', async (u: string) =>
      u.includes('/head-to-head')
        ? new Response(JSON.stringify({ error: { code: 'internal', message: 'boom' } }), {
            status: 500,
          })
        : ok(u),
    )
    const { w } = await mountAt(StandingsView, '/standings')
    expect(w.get('[data-test=h2h-error]').text()).toContain("Couldn't load the head-to-head")
    // the standings still show
    expect(w.findAll('table[data-division]')).toHaveLength(1)
  })

  it('explains every column', async () => {
    const { w } = await mountAt(StandingsView, '/standings')
    expect(w.findAll('[aria-labelledby=glossary-heading] dt').map((d) => d.text())).toHaveLength(9)
    // folded away until asked, like every page's glossary
    expect(w.get('[data-test=glossary]').classes()).toContain('hidden')
    expect(w.get('[data-test=glossary-toggle]').text()).toBe('Show all 9')
    expect(w.text()).toContain('Wins and losses against one team this season.')
    expect(w.text()).toContain('oldest on the left')
  })
})

describe('LeadersView', () => {
  const stats = (w: Awaited<ReturnType<typeof mountAt>>['w']) =>
    w.findAll('[data-stat]').map((c) => c.attributes('data-stat'))

  it('features home runs, with a card per batting category and the glossary', async () => {
    const { w } = await mountAt(LeadersView, '/leaders')
    expect(w.get('h1').text()).toBe('Leaders')
    expect(w.get('[data-test=subtitle]').text()).toBe(
      'The top 10 in every category · 3 games played',
    )
    const feat = w.get('[data-feature]')
    expect(feat.attributes('data-feature')).toBe('hr')
    expect(feat.get('#feat-title').text()).toBe('Home runs')
    expect(feat.find('[data-test=qualified]').exists()).toBe(false)
    const spot = feat.get('[data-test=spotlight]')
    expect(spot.text()).toContain('No. 1 · Leader')
    expect(spot.get('[data-test=value]').text()).toBe('20')
    expect(spot.text()).toContain('City 1 BCN') // the team's full name, by abbreviation
    expect(spot.get('[data-test=note]').text()).toBe('Ahead of Player 1 (19)')
    expect(spot.get('a').attributes('href')).toBe('/players/p_hr_0')
    expect(feat.findAll('ol li').map((l) => l.get('[data-test=rank]').text())).toEqual([
      '2',
      '3',
      '4',
      '5',
      '6',
      '7',
      '8',
      '9',
      '10',
    ])
    expect(calls).toContain('/api/v1/seasons/S1/leaders?stat=hr&limit=10')

    expect(stats(w)).toEqual(['avg', 'obp', 'slg', 'ops', 'hr', 'rbi', 'r', 'h', 'sb', 'bb'])
    const avgCard = w.get('[data-stat=avg]')
    expect(avgCard.get('[data-test=value]').text()).toBe('.400')
    expect(avgCard.findAll('li')).toHaveLength(2) // the next two
    const hrPick = w.get('[data-stat=hr] [data-test=pick]')
    expect(hrPick.attributes('aria-pressed')).toBe('true')
    expect(hrPick.text()).toBe('Showing above')
    expect(w.findAll('[data-test=glossary] dt')).toHaveLength(12)
  })

  it('keeps the tab, the featured stat and the full board in the URL', async () => {
    const { w, router } = await mountAt(LeadersView, '/leaders')
    await w.get('[data-stat=avg] [data-test=pick]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.stat).toBe('avg')
    expect(w.get('[data-feature]').attributes('data-feature')).toBe('avg')
    expect(w.find('[data-feature] [data-test=qualified]').exists()).toBe(true)

    // the phone chips pick too
    await w.get('[data-chip=sb]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.stat).toBe('sb')
    expect(w.get('[data-chip=sb]').attributes('aria-pressed')).toBe('true')

    // the full leaderboard: the top 50 (the fixture has 12)
    await w.get('[data-test=full]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.full).toBe('1')
    expect(calls).toContain('/api/v1/seasons/S1/leaders?stat=sb&limit=50')
    expect(w.findAll('[data-feature] ol li')).toHaveLength(11)

    // Pitching resets the stat: ERA is featured, lowest first
    await w.get('[role=group][aria-label="Stat type"] [data-value=pitching]').trigger('click')
    await settle()
    expect(router.currentRoute.value.query).toMatchObject({ tab: 'pitching' })
    expect(router.currentRoute.value.query.stat).toBeUndefined()
    expect(router.currentRoute.value.query.full).toBeUndefined()
    expect(stats(w)).toEqual(['era', 'whip', 'k', 'w', 'k9', 'pitches'])
    expect(w.get('[data-feature]').attributes('data-feature')).toBe('era')
    expect(w.get('[data-feature] [data-test=lower]').text()).toBe('Lower is better')
    expect(w.get('[data-test=spotlight] [data-test=value]').text()).toBe('0.40')
    // The Wins entry says what a win is, nothing more.
    expect(w.get('[data-test=glossary]').text()).toContain(
      'Games won with this pitcher on the mound.',
    )
    expect(w.get('[data-test=glossary]').text()).not.toContain('Iron Arm')

    // ?stat= alone picks its tab
    await router.push('/leaders?stat=whip')
    await settle()
    expect(w.get('[data-value=pitching]').attributes('aria-pressed')).toBe('true')
    expect(w.get('[data-feature]').attributes('data-feature')).toBe('whip')
  })

  it('folds the glossary away until asked', async () => {
    const { w } = await mountAt(LeadersView, '/leaders')
    const toggle = w.get('[data-test=glossary-toggle]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(toggle.text()).toBe('Show all 12')
    expect(w.get('[data-test=glossary]').classes()).toContain('hidden')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(toggle.text()).toBe('Hide')
    expect(w.get('[data-test=glossary]').classes()).not.toContain('hidden')
  })

  it('reloads for the season the picker selects', async () => {
    const { w, router } = await mountAt(LeadersView, '/leaders')
    await w.get('[data-test="season-picker"]').setValue('S0')
    await settle()
    expect(router.currentRoute.value.query.season).toBe('S0')
    expect(calls).toContain('/api/v1/seasons/S0/leaders?stat=avg&limit=10')
  })

  it('shows a themed empty state for an unknown season', async () => {
    const { w } = await mountAt(LeadersView, '/leaders?season=nope')
    expect(w.get('[data-test=not-found]').text()).toContain('Season not found')
  })
})
