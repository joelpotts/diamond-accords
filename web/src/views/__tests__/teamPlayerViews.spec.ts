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
  it('shows the header: code on the team colour, record, place, streak and run differential', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const header = w.get('[data-test="team-header"]')
    expect(header.get('h1').text()).toBe('Barcelona Comets')
    const slab = header.get('[data-test="team-slab"]')
    expect(slab.attributes('style')).toContain('background-color: rgb(0, 45, 114)')
    expect(slab.attributes('style')).toContain('color: rgb(255, 255, 255)') // dark navy: white text
    const where = header.get('[data-test="team-where"]')
    expect(where.text()).toBe('Atlantic League · North')
    expect(where.attributes('href')).toBe('/standings?league=Atlantic+League&season=S1')
    expect(header.get('[data-test="team-park"]').text()).toBe('Home park: Harbour Field')
    const tile = (k: string) => header.get(`[data-test="team-${k}"]`)
    expect(tile('record').get('dd').text()).toBe('7-3')
    expect(tile('rank').get('dd').text()).toBe('2nd')
    expect(tile('rank').get('dt').text()).toBe('In North')
    expect(tile('streak').get('dd').text()).toBe('W2') // from the standings
    expect(tile('diff').get('dd').text()).toBe('+22')
    expect(calls).toContain('/api/v1/teams/t_1')
    expect(calls).toContain('/api/v1/seasons/S1/standings')
    w.unmount()
  })

  it('puts the pitcher on the mound, then the nine as cards and phone rows', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const card = w.get('[data-test="team-pitcher"]')
    expect(card.get('a').attributes('href')).toBe(`/players/${playerId('P')}`)
    expect(card.get('[data-test="pitcher-meta"]').text()).toMatch(/9th in the batting order$/)
    expect(card.findAll('[data-test="rating-value"]').map((v) => v.text())).toEqual(['81', '22'])
    expect(card.get('[data-test="repertoire"]').text()).toMatch(/Four-seam fastball\s*75/)
    const season = card.get('[data-test="pitcher-season"]').text()
    for (const v of ['7-3', '2.74', '88.2', '95']) expect(season).toContain(v)

    // the pitcher is also in the batting order, 9th, in both layouts
    const cards = w.findAll('[data-test="lineup-cards"] > li article')
    expect(cards).toHaveLength(9)
    expect(cards[8]!.attributes('data-player')).toBe(playerId('P'))
    expect(w.findAll('[data-player-row]')).toHaveLength(9)
    w.unmount()
  })

  it('opens a phone row to the ratings, the abilities and the player page', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const row = w.get(`[data-player-row="${playerId('SS')}"]`)
    expect(row.text()).toContain('1 ability')
    await row.get('button').trigger('click')
    expect(row.get('button').attributes('aria-expanded')).toBe('true')
    const details = row.get('[data-test="lineup-details"]')
    expect(details.findAll('[data-test="rating"]')).toHaveLength(4)
    expect(details.get('[data-test="ability"]').text()).toContain('+12 Contact')
    expect(details.get('a').attributes('href')).toBe(`/players/${playerId('SS')}`)
    w.unmount()
  })

  it("shows an ability's description from its tag", async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const tag = w.get(`article[data-player="${playerId('SS')}"] [data-test="ability-tag"]`)
    await tag.trigger('focus')
    expect(document.body.querySelector('[role=tooltip]')?.textContent).toContain('+12 Contact')
    w.unmount()
  })

  it('sorts the lineup by a rating in ?sort=', async () => {
    const { w, router } = await mountAt(TeamView, '/teams/t_1', 't_1')
    await w.get('[data-test="lineup-sort"]').setValue('power')
    await settle()
    expect(router.currentRoute.value.query.sort).toBe('power')
    const first = w.get('[data-test="lineup-cards"] > li article')
    expect(first.attributes('data-player')).toBe(playerId('1B')) // the most power
    w.unmount()
  })

  it('switches to the Stats tab in ?tab=: batting with the totals, then the pitching', async () => {
    const { w, router } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const tab = (v: string) => w.get(`[role="group"][aria-label="View"] [data-value="${v}"]`)
    expect(tab('lineup').attributes('aria-pressed')).toBe('true')
    await tab('stats').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.tab).toBe('stats')
    expect(w.findAll('[data-test="team-batting-row"]')).toHaveLength(9)
    const totals = w.get('[data-test="team-totals"]')
    expect(totals.text()).toContain('Team totals')
    expect(totals.get('[data-col="avg"]').text()).toBe('.268')
    expect(w.get('[data-test="bat-meta"]').text()).toBe('In batting order · 10 games')
    const pitching = w.get('[data-test="team-pitching"]').text()
    expect(pitching).toMatch(/Earned run avg\. ERA\s*2\.74/) // label, then the value
    expect(w.text()).toContain('Sam Novak')
    expect(w.findAll('[data-stat-row]')).toHaveLength(10) // phones: nine and the totals

    await tab('lineup').trigger('click')
    await settle()
    expect(router.currentRoute.value.query.tab).toBeUndefined()
    expect(w.find('[data-test="lineup"]').exists()).toBe(true)
    w.unmount()
  })

  it('has a glossary for each tab, folded away on phones', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const gloss = () => w.get('[data-test="glossary"]')
    expect(gloss().text()).toContain('Repertoire')
    expect(gloss().text()).not.toMatch(/drawback/i)
    expect(gloss().classes()).toContain('hidden')
    await w.get('[data-test="glossary-toggle"]').trigger('click')
    expect(gloss().classes()).not.toContain('hidden')
    w.unmount()
  })

  it('asks for the season in ?season=', async () => {
    await mountAt(TeamView, '/teams/t_1?season=S1', 't_1')
    expect(calls).toContain('/api/v1/teams/t_1?season=S1')
  })

  it('says when the team is not found, in the themed empty state', async () => {
    const { w } = await mountAt(TeamView, '/teams/nope', 'nope')
    expect(w.get('h1').text()).toBe('Team not found')
    expect(w.get('[data-test="not-found"] a').attributes('href')).toBe('/standings')
    w.unmount()
  })

  it('never asks /admin/ and renders no hidden attribute or lore', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    expect(w.html()).not.toMatch(/Iron Arm|every inning/i)
    await w.get('[data-value="stats"]').trigger('click')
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
