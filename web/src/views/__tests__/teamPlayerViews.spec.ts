import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, type Router } from 'vue-router'
import { createAppRouter } from '@/router'
import TeamView from '../TeamView.vue'
import PlayerView from '../PlayerView.vue'
import playerViewSource from '../PlayerView.vue?raw'
import { queryPlugin } from '@/test/queryPlugin'
import { playerId, teamFetch } from '@/test/teamFixtures'

let calls: string[]
beforeEach(() => {
  calls = []
  vi.stubGlobal('fetch', teamFetch(calls))
})
afterEach(() => vi.unstubAllGlobals())

const settle = async () => {
  for (let i = 0; i < 6; i++) await flushPromises()
}

async function mountAt(component: object, path: string, id: string) {
  const router: Router = createAppRouter(createMemoryHistory())
  await router.push(path)
  await router.isReady()
  const w = mount(component, {
    props: { id },
    global: { plugins: [router, queryPlugin()] },
    attachTo: document.body,
  })
  await settle()
  return { w, router }
}

// The visible rating keys, and words a hidden attribute or lore would bring.
const HIDDEN = /stamina|discipline|velocity|faction|origin|fieldingByPos/i

describe('TeamView', () => {
  it('shows the header in team colours, the pitcher card and the lineup', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const header = w.get('[data-test="team-header"]')
    expect(header.get('h1').text()).toBe('Barcelona Comets')
    expect(header.attributes('style')).toContain('background-color: rgb(0, 45, 114)')
    expect(header.attributes('style')).toContain('color: rgb(255, 255, 255)') // dark navy: white text
    expect(header.get('[data-test="team-where"]').text()).toBe('Atlantic League · North')
    expect(header.get('[data-test="team-record"]').text()).toMatch(/^7-3\s*· 2nd in division$/)
    expect(header.get('[data-test="team-park"]').text()).toBe('Harbour Field')

    const card = w.get('[data-test="team-pitcher"]')
    expect(card.text()).toContain('Pitches every game')
    expect(card.get('a').attributes('href')).toBe(`/players/${playerId('P')}`)
    expect(card.get('[data-test="repertoire"]').text()).toMatch(/Four-seam fastball\s*75/)
    expect(card.get('[data-test="pitcher-season"]').text()).toMatch(
      /7-3, 2\.74 ERA, 88\.2 IP, 95 SO/,
    )
    expect(card.findAll('[data-test="value"]').map((v) => v.text())).toEqual(['81', '22'])

    // the pitcher is also in the batting order, 9th
    const rows = w.findAll('[data-test="lineup-row"]')
    expect(rows).toHaveLength(9)
    expect(rows[8]!.attributes('data-player')).toBe(playerId('P'))
    expect(calls).toContain('/api/v1/teams/t_1')
  })

  it('has keyboard tabs in ?tab=, and the Stats tab totals', async () => {
    const { w, router } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const tabs = w.findAll('[role="tab"]')
    expect(w.find('[role="tablist"]').exists()).toBe(true)
    expect(tabs.map((t) => t.attributes('aria-selected'))).toEqual(['true', 'false'])
    expect(tabs.map((t) => t.attributes('tabindex'))).toEqual(['0', '-1'])

    await tabs[0]!.trigger('keydown', { key: 'ArrowRight' })
    await settle()
    expect(router.currentRoute.value.query.tab).toBe('stats')
    expect(document.activeElement?.id).toBe('team-tab-stats')
    const panel = w.get('[role="tabpanel"]')
    expect(panel.attributes('aria-labelledby')).toBe('team-tab-stats')
    const totals = w.get('[data-test="team-totals"]').text()
    expect(totals).toMatch(/Record\s*7-3/)
    expect(totals).toMatch(/Runs scored \/ allowed\s*52 \/ 30/)
    expect(totals).toMatch(/Team AVG\s*\.268/)
    expect(totals).toMatch(/Team ERA\s*2\.74/)
    expect(w.findAll('[data-test="team-batting-row"]')).toHaveLength(9)
    expect(w.text()).toContain('Pitching · Sam Novak')

    await w.get('[role="tab"]').trigger('keydown', { key: 'Home' })
    await settle()
    expect(router.currentRoute.value.query.tab).toBeUndefined()
    expect(w.find('[data-test="lineup"]').exists()).toBe(true)
    w.unmount()
  })

  it('asks for the season in ?season=', async () => {
    await mountAt(TeamView, '/teams/t_1?season=S1', 't_1')
    expect(calls).toContain('/api/v1/teams/t_1?season=S1')
  })

  it('says when the team is not found', async () => {
    const { w } = await mountAt(TeamView, '/teams/nope', 'nope')
    expect(w.get('h1').text()).toBe('Team not found')
  })

  it('never asks /admin/ and renders no hidden attribute', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    await w.get('#team-tab-stats').trigger('click')
    await settle()
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
    expect(w.html()).not.toMatch(HIDDEN)
    w.unmount()
  })
})

describe('PlayerView', () => {
  const ratingKeys = (w: {
    findAll: (s: string) => { attributes: (a: string) => string | undefined }[]
  }) => w.findAll('[data-test="ratings"] [data-rating]').map((li) => li.attributes('data-rating'))

  it('a shortstop: bio, position-player ratings, abilities, batting line', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_ss', 'p_ss')
    const bio = w.get('[data-test="player-bio"]')
    expect(bio.get('h1').text()).toMatch(/^Sam Rivera\s*“Flash”$/)
    expect(bio.get('[data-test="team-link"]').attributes('href')).toBe('/teams/t_1')
    expect(bio.get('[data-test="positions"]').text()).toBe('SS')
    expect(bio.get('[data-test="bats-throws"]').text()).toBe('Bats R · Throws R')

    expect(ratingKeys(w)).toEqual(['overall', 'batting', 'power', 'running', 'fielding'])
    const ratingsText = w.get('[data-test="ratings"]').text()
    expect(ratingsText).not.toMatch(/Catching|Pitching|Stamina/)
    // the radar has loaded (its own chunk) and is decorative
    await vi.waitFor(() => expect(w.find('[data-test="ratings-radar"]').exists()).toBe(true))
    const radar = w.get('[data-test="ratings-radar"]')
    expect(radar.attributes('aria-hidden')).toBe('true')
    expect(radar.findAll('text').map((t) => t.text())).toEqual([
      'Overall',
      'Batting',
      'Power',
      'Running',
      'Fielding',
    ])

    const abilities = w.get('[data-test="ability-list"]')
    expect(abilities.get('[data-test="ability-badge"]').text()).toBe('Clutch Gene')
    expect(abilities.get('[data-test="ability-description"]').text()).toContain('+12 Contact')

    expect(w.find('[data-test="repertoire"]').exists()).toBe(false)
    expect(w.get('[data-test="season-batting"] [data-stat="avg"]').text()).toBe('.355')
    expect(w.find('[data-test="season-pitching"]').exists()).toBe(false)
  })

  it('a pitcher who bats: Pitching and Batting, both season lines, the repertoire', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_p', 'p_p')
    expect(ratingKeys(w)).toEqual(['overall', 'batting', 'power', 'running', 'pitching'])
    expect(w.get('[data-test="repertoire"]').text()).toMatch(
      /Four-seam fastball\s*75\s*Slider\s*68\s*Changeup\s*55/,
    )
    expect(w.get('[data-test="season-batting"] [data-stat="g"]').text()).toBe('10')
    const pitching = w.get('[data-test="season-pitching"]')
    expect(pitching.get('[data-stat="ip"]').text()).toBe('88.2')
    expect(pitching.get('[data-stat="wl"]').text()).toBe('7-3')
    expect(pitching.get('[data-stat="era"]').text()).toBe('2.74')
    expect(pitching.get('[data-stat="whip"]').text()).toBe('1.02')
  })

  it('a catcher: Catching, no Pitching; no abilities says so', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_c', 'p_c')
    expect(ratingKeys(w)).toEqual([
      'overall',
      'batting',
      'power',
      'running',
      'fielding',
      'catching',
    ])
    expect(w.get('[data-test="ability-empty"]').text()).toBe('No special abilities')
  })

  it('links each game, and Load more fetches the next page of the log', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_ss', 'p_ss')
    const rows = () => w.findAll('[data-test="game-log-row"]')
    expect(rows()).toHaveLength(20)
    expect(rows()[0]!.get('a').attributes('href')).toBe('/games/S1-G0100')
    expect(rows()[0]!.text()).toMatch(/Day 25.*vs POR\s*W 5-2\s*1-3/)
    expect(calls).toContain('/api/v1/players/p_ss?gameLogLimit=20&gameLogOffset=0')

    await w.get('[data-test="load-more"]').trigger('click')
    await settle()
    expect(calls).toContain('/api/v1/players/p_ss?gameLogLimit=20&gameLogOffset=20')
    expect(rows()).toHaveLength(25)
    expect(rows()[24]!.get('a').attributes('href')).toBe('/games/S1-G0076')
    expect(w.find('[data-test="load-more"]').exists()).toBe(false)
  })

  it('loads the radar in its own chunk (a dynamic import only)', () => {
    expect(playerViewSource).toContain("import('@/components/player/RatingsRadar.vue')")
    expect(playerViewSource).not.toMatch(/import\s+\w+\s+from\s+['"][^'"]*RatingsRadar/)
  })

  it('says when the player is not found', async () => {
    const { w } = await mountAt(PlayerView, '/players/nope', 'nope')
    expect(w.get('h1').text()).toBe('Player not found')
  })

  it('never asks /admin/ and renders no hidden attribute', async () => {
    for (const id of ['p_ss', 'p_p', 'p_c']) {
      const { w } = await mountAt(PlayerView, `/players/${id}`, id)
      expect(w.html()).not.toMatch(HIDDEN)
      w.unmount()
    }
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
  })
})
