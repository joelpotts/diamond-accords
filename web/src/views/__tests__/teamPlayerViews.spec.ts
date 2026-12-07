import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, type Router } from 'vue-router'
import { createAppRouter } from '@/router'
import TeamView from '../TeamView.vue'
import PlayerView from '../PlayerView.vue'
import { queryPlugin } from '@/test/queryPlugin'
import { POOL_ID, playerId, teamFetch } from '@/test/teamFixtures'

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

  it('has a glossary for each tab, folded away until asked', async () => {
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

  it('E23.3: the header has the crowns, the team ability, Titles and All-time', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    const header = w.get('[data-test="team-header"]')
    const badge = header.get('[data-test="crown-badge"]')
    expect(badge.attributes('data-crowns')).toBe('2')
    expect(badge.findAll('svg')).toHaveLength(2)
    expect(badge.text()).toBe('2 crowns') // the visually hidden name
    expect(header.get('h1').text()).toBe('Barcelona Comets') // the badge sits beside it
    expect(header.get('[data-test="team-abilities"]').text()).toContain('Grudge')
    const tile = (k: string) => header.get(`[data-test="team-${k}"]`)
    expect(tile('titles').get('dd').text()).toBe('3')
    expect(tile('all-time').get('dd').text()).toBe('412-386')
    w.unmount()
  })

  it("E23.3: the History tab reads the team's Reveals on demand, newest first", async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1', 't_1')
    expect(calls.some((c) => c.endsWith('/history'))).toBe(false)
    await w.get('[data-value="history"]').trigger('click')
    await settle()
    expect(calls).toContain('/api/v1/teams/t_1/history')
    const cards = w.findAll('[data-history]')
    expect(cards.map((c) => c.attributes('data-history'))).toEqual(['S3', 'S2'])

    const [s3, s2] = cards
    expect(s3!.get('h3').text()).toMatch(/^Season 3 · 1st · 68-46\s*Champion$/)
    const hopper = s3!.get('[data-test="history-hopper"]').text()
    expect(hopper).toContain('Third crown. The Hopper calls.')
    expect(hopper).toContain(
      'Nine new faces for the Barcelona Comets. Two of them are back from the Hopper.',
    )
    // the third-crown line says it once: no second "The Hopper calls."
    expect(s3!.find('[data-test="hopper-skips"]').exists()).toBe(false)
    expect(s3!.text().match(/The Hopper calls\./g)).toHaveLength(1)

    expect(s2!.get('h3').text()).toBe('Season 2 · 3rd · 60-54')
    expect(s2!.find('[data-test="champion"]').exists()).toBe(false)
    expect(s2!.get('[data-test="item"]').text()).toContain('Remedial Batting Clinic')
    expect(s2!.findAll('[data-test="item"] [data-test="change"]').map((c) => c.text())).toEqual([
      'Sam Rivera: Contact +5',
      'Ada Abe learns Moonshot',
      'Ada Abe forgets Night Owl.',
    ])
    expect(s2!.get('[data-test="settlement"]').text()).toContain(
      'Seized Property against the Porto Pilots',
    )
    expect(s2!.get('[data-test="rare-gear"]').text()).toContain(
      "A CUSTOM PIECE: the Barcelona Comets' Sam Rivera steals Piston Bat from the Pilots.",
    )
    expect(s2!.get('[data-test="gear"] a').attributes('href')).toBe('/gear/kit-0007')
    expect(s2!.get('[data-test="team-ability"]').text()).toContain('Grudge')
    // no glossary on the History tab: nothing explains the lore
    expect(w.find('[data-test="glossary"]').exists()).toBe(false)
    expect(w.html()).not.toMatch(HIDDEN)
    expect(w.html()).not.toMatch(/animate-|transition/)
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('E23.3: opens the History tab from ?tab=history', async () => {
    const { w } = await mountAt(TeamView, '/teams/t_1?tab=history', 't_1')
    expect(w.get('[data-value="history"]').attributes('aria-pressed')).toBe('true')
    expect(w.findAll('[data-history]')).toHaveLength(2)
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

  it('a shortstop: the header, position-player ratings, abilities, batting line', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_ss', 'p_ss')
    const bio = w.get('[data-test="player-bio"]')
    expect(bio.get('h1').text()).toBe('Sam "Flash" Rivera')
    expect(bio.get('[data-test="player-slab"]').text()).toContain('SS')
    expect(bio.get('[data-test="team-link"]').attributes('href')).toBe('/teams/t_1')
    expect(bio.get('[data-test="positions"]').text()).toBe('Shortstop')
    expect(bio.get('[data-test="bats-throws"]').text()).toBe('Bats right · Throws right')
    expect(bio.get('[data-test="player-key"]').text()).toContain('.355')

    expect(ratingKeys(w)).toEqual(['overall', 'batting', 'power', 'running', 'fielding'])
    expect(w.get('[data-test="ratings"]').text()).not.toMatch(/Pitching|Stamina/)
    // each rating explained against the league average
    expect(w.findAll('[data-test="ratings"] [data-test="verdict"]')).toHaveLength(5)

    const abilities = w.get('[data-test="abilities"]')
    expect(abilities.get('h3').text()).toBe('Clutch Gene')
    expect(abilities.text()).toContain('+12 Contact')
    expect(w.get('[data-test="ability-count"]').text()).toBe('1')

    expect(w.find('[data-test="repertoire"]').exists()).toBe(false)
    expect(w.get('[data-test="season-batting"] [data-stat="avg"]').text()).toContain('.355')
    expect(w.find('[data-test="season-pitching"]').exists()).toBe(false)
  })

  it('a pitcher who bats: Pitching second, the repertoire, pitching then batting', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_p', 'p_p')
    expect(ratingKeys(w)).toEqual(['overall', 'pitching', 'batting', 'power', 'running'])
    expect(w.get('[data-test="repertoire"]').text()).toMatch(
      /Four-seam fastball[\s\S]*75[\s\S]*Slider[\s\S]*68[\s\S]*Changeup[\s\S]*55/,
    )
    const seasons = w.findAll('[data-test^="season-"]').map((s) => s.attributes('data-test'))
    expect(seasons).toEqual(['season-pitching', 'season-batting'])
    expect(w.get('[data-test="season-batting"] [data-stat="g"]').text()).toContain('10')
    const pitching = w.get('[data-test="season-pitching"]')
    expect(pitching.get('[data-stat="ip"]').text()).toContain('88.2')
    expect(pitching.get('[data-stat="w-l"]').text()).toContain('7-3')
    expect(pitching.get('[data-stat="era"]').text()).toContain('2.74')
    expect(pitching.get('[data-stat="whip"]').text()).toContain('1.02')
  })

  it("shows a pitcher's log as pitching, and their batting in ?log=", async () => {
    const { w, router } = await mountAt(PlayerView, '/players/p_p', 'p_p')
    const first = () => w.findAll('[data-test="game-log-row"]')[0]!
    expect(first().get('[data-test="line"]').text()).toMatch(/9\.0 IP/)
    const batting = w.findAll('button').find((b) => b.text() === 'Batting')!
    await batting.trigger('click')
    await settle()
    expect(router.currentRoute.value.query.log).toBe('batting')
    expect(first().get('[data-test="line"]').text()).toMatch(/^1-3/)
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
    expect(w.find('[data-test="ability-count"]').exists()).toBe(false)
  })

  it('links each game as a card, and Load more fetches the next page of the log', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_ss', 'p_ss')
    const rows = () => w.findAll('[data-test="game-log-row"]')
    expect(rows()).toHaveLength(20)
    expect(rows()[0]!.get('a').attributes('href')).toBe('/games/S1-G0100')
    expect(rows()[0]!.text()).toMatch(/GD 25[\s\S]*W 5-2[\s\S]*vs[\s\S]*POR[\s\S]*1-3/)
    expect(w.get('[data-test="form"]').text()).toMatch(/^Last \d+: \d+ for \d+/)
    expect(calls).toContain('/api/v1/players/p_ss?gameLogLimit=20&gameLogOffset=0')

    await w.get('[data-test="load-more"]').trigger('click')
    await settle()
    expect(calls).toContain('/api/v1/players/p_ss?gameLogLimit=20&gameLogOffset=20')
    expect(rows()).toHaveLength(25)
    expect(rows()[24]!.get('a').attributes('href')).toBe('/games/S1-G0076')
    expect(w.find('[data-test="load-more"]').exists()).toBe(false)
  })

  it('has a glossary, folded away until asked', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_ss', 'p_ss')
    const toggle = w.get('[data-test="glossary-toggle"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(w.get('[data-test="glossary"]').text()).toContain('OPS')
  })

  it('the career (E17.3): a row per season and team, a Career row, links', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_ss', 'p_ss')
    const table = w.get('[data-test="career-batting"]')
    const rows = table.findAll('[data-test="career-row"]')
    expect(rows).toHaveLength(2)
    expect(rows.map((r) => r.get('[data-test="career-team"]').text())).toEqual([
      'BCN Barcelona Comets',
      'POR Porto Pilots',
    ])
    expect(rows[0]!.get('[data-test="career-season"]').attributes('href')).toBe(
      '/players/p_ss?season=S0',
    )
    expect(rows[1]!.get('[data-test="career-team"]').attributes('href')).toBe(
      '/teams/t_2?season=S0',
    )
    expect(table.get('[data-test="career-total"]').text()).toMatch(/^Career25/)
    expect(table.findAll('th[scope="col"]').map((h) => h.text())).toEqual([
      'Season',
      'Team',
      'G',
      'PA',
      'AVG',
      'OBP',
      'SLG',
      'OPS',
      'H',
      'HR',
      'RBI',
      'BB',
      'SO',
      'SB',
    ])
    expect(w.find('[data-test="career-pitching"]').exists()).toBe(false)
  })

  it("a pitcher's career has both tables, one row each and no Career row", async () => {
    const { w } = await mountAt(PlayerView, '/players/p_p', 'p_p')
    for (const kind of ['batting', 'pitching']) {
      const t = w.get(`[data-test="career-${kind}"]`)
      expect(t.findAll('[data-test="career-row"]')).toHaveLength(1)
      expect(t.find('[data-test="career-total"]').exists()).toBe(false)
    }
    expect(w.get('[data-test="career-pitching"] [data-col="wl"]').text()).toBe('11-9')
  })

  it('E23.3: the History section merges upgrades, abilities, gear and the Hopper by season', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_ss', 'p_ss')
    expect(calls).toContain('/api/v1/players/p_ss/history')
    const lines = w.findAll('[data-test="player-history"] [data-test="history-line"]')
    expect(lines.map((l) => l.text())).toEqual([
      'Season 1: entered the Hopper from the Porto Pilots',
      'Season 2: Remedial Batting Clinic, Contact +5',
      'Season 2: Capsule Gift, forgets Night Owl',
      "Season 2: A CUSTOM PIECE: the Barcelona Comets' Sam Rivera steals Piston Bat from the Pilots.",
      'Season 2: back from the Hopper with the Barcelona Comets',
    ])
    expect(lines[3]!.get('a').attributes('href')).toBe('/gear/piston-bat-0042')
    w.unmount()
  })

  it('E23.3: no History section without history', async () => {
    const { w } = await mountAt(PlayerView, '/players/p_c', 'p_c')
    expect(w.find('[data-test="player-history"]').exists()).toBe(false)
    w.unmount()
  })

  it('E23.3: a player in the pool shows "In the Hopper" instead of a team link', async () => {
    const { w } = await mountAt(PlayerView, `/players/${POOL_ID}`, POOL_ID)
    const bio = w.get('[data-test="player-bio"]')
    expect(bio.find('[data-test="team-link"]').exists()).toBe(false)
    expect(bio.get('[data-test="in-hopper"]').text()).toBe('In the Hopper')
    expect(w.get('[data-test="player-history"]').text()).toContain(
      'Season 3: entered the Hopper from the Barcelona Comets',
    )
    w.unmount()
  })

  it('says when the player is not found', async () => {
    const { w } = await mountAt(PlayerView, '/players/nope', 'nope')
    expect(w.get('h1').text()).toBe('Player not found')
  })

  it('never asks /admin/ and renders no hidden attribute or lore', async () => {
    for (const id of ['p_ss', 'p_p', 'p_c']) {
      const { w } = await mountAt(PlayerView, `/players/${id}`, id)
      expect(w.html()).not.toMatch(HIDDEN)
      w.unmount()
    }
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
  })
})
