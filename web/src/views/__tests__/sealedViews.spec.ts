import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '@/router'
import TeamView from '../TeamView.vue'
import PlayerView from '../PlayerView.vue'
import StandingsView from '../StandingsView.vue'
import LeadersView from '../LeadersView.vue'
import { queryPlugin } from '@/test/queryPlugin'
import { teamFetch } from '@/test/teamFixtures'
import { leagueFetch } from '@/test/leagueFixtures'
import { sealedFetch } from '@/test/sealedFixtures'

// E17.1 seals a season's cumulative stats in the API; E17.3 shows it: the
// sealed notice where the numbers would be, no RS/RA/DIFF on the Standings
// page, and no /leaders requests at all.

type Fetch = (u: string) => Promise<Response>

afterEach(() => vi.unstubAllGlobals())

/** stub fetch with a sealed fixture, recording every URL */
function stub(base: (calls: string[]) => unknown): string[] {
  const calls: string[] = []
  vi.stubGlobal('fetch', sealedFetch(base(calls) as Fetch))
  return calls
}

async function render(component: object, path: string, props: Record<string, unknown> = {}) {
  const errors: unknown[] = []
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  await router.isReady()
  const w = mount(component, {
    props,
    global: {
      plugins: [router, queryPlugin()],
      config: { errorHandler: (err) => void errors.push(err) },
    },
    attachTo: document.body,
  })
  for (let i = 0; i < 6; i++) await flushPromises()
  return { w, errors, router }
}

describe('pages with sealed stats (E17.3)', () => {
  it('Team: the run differential reads "Sealed", the pitcher card says so', async () => {
    const calls = stub(teamFetch)
    const { w, errors } = await render(TeamView, '/teams/t_1', { id: 't_1' })
    expect(errors).toEqual([])
    expect(w.get('[data-test="team-diff"] dd').text()).toBe('Sealed')
    expect(w.get('[data-test="team-record"] dd').text()).toBe('7-3')
    expect(w.get('[data-test="pitcher-season"]').text()).toBe('Sealed until the Audit.')
    expect(calls.some((u) => u.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('Team stats tab: notices instead of the batting table and pitching tiles', async () => {
    stub(teamFetch)
    const { w, errors } = await render(TeamView, '/teams/t_1?tab=stats', { id: 't_1' })
    expect(errors).toEqual([])
    const notes = w.findAll('[data-test="sealed"]')
    expect(notes.map((n) => n.text())).toEqual([
      "THE LEDGER IS SEALED.This season's numbers are sealed until the Audit. It opens Saturday at 00:00 UTC.",
      "THE LEDGER IS SEALED.This season's pitching numbers are sealed until the Audit. It opens Saturday at 00:00 UTC.",
    ])
    expect(w.find('[data-test="team-batting"]').exists()).toBe(false)
    expect(w.find('[data-test="team-pitching"]').exists()).toBe(false)
    expect(w.find('[data-test="bat-meta"]').exists()).toBe(false)
    // the section titles stay
    expect(w.get('#bat-stats').text()).toContain('Batting')
    expect(w.get('#pit-stats').text()).toContain('Pitching')
    w.unmount()
  })

  it('Player: notices for the season and the game log, the career stays', async () => {
    const calls = stub(teamFetch)
    const { w, errors } = await render(PlayerView, '/players/p_ss', { id: 'p_ss' })
    expect(errors).toEqual([])
    expect(w.get('[data-test="player-sealed"]').text()).toBe('This seasonSealed')
    expect(w.find('[data-test="season-batting"]').exists()).toBe(false)
    expect(w.get('[data-test="season-sealed"] [data-test="sealed"]').text()).toContain(
      "This season's numbers are sealed until the Audit.",
    )
    expect(w.get('[data-test="log-sealed"] [data-test="sealed"]').text()).toContain(
      "This season's game log is sealed until the Audit.",
    )
    expect(w.find('[data-test="no-season"]').exists()).toBe(false)
    expect(w.find('[data-test="game-log"]').exists()).toBe(false)
    expect(w.find('[data-test="load-more"]').exists()).toBe(false)
    expect(w.findAll('[data-test="career-batting"] [data-test="career-row"]')).toHaveLength(2)
    expect(calls.filter((u) => u.includes('/players/'))).toEqual([
      '/api/v1/players/p_ss?gameLogLimit=20&gameLogOffset=0',
      // the offseason History section's own read (E23.3)
      '/api/v1/players/p_ss/history',
    ])
    expect(calls.some((u) => u.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('Standings: wins and losses only, and the notice', async () => {
    const calls = stub(leagueFetch)
    const { w, errors } = await render(StandingsView, '/standings')
    expect(errors).toEqual([])
    expect(w.get('[data-test="sealed"]').text()).toContain(
      'Everything but wins and losses is sealed until the Audit.',
    )
    const table = w.get('table[data-division]')
    expect(table.findAll('[data-sort]').map((b) => b.attributes('data-sort'))).toEqual([
      'team',
      'w',
      'l',
    ])
    for (const k of ['pct', 'gb', 'rs', 'ra', 'diff', 'streak', 'last10']) {
      expect(w.findAll(`[data-col="${k}"]`)).toHaveLength(0)
    }
    expect(w.findAll('[data-col="w"]').length).toBeGreaterThan(0)
    expect(w.find('[data-test="division-summary"]').exists()).toBe(false)
    // the phone rows: W-L and a link to the team, nothing to open
    const row = w.get('[data-team-row] [data-test="sealed-row"]')
    expect(row.attributes('href')).toMatch(/^\/teams\//)
    expect(row.text()).not.toMatch(/back|leader/i)
    expect(w.find('[data-team-row] button').exists()).toBe(false)
    expect(w.find('[data-test="row-details"]').exists()).toBe(false)
    // the head-to-head matrix stays: wins and losses
    expect(w.find('[data-test="h2h-panel"]').exists()).toBe(true)
    const glossary = w.text().slice(w.text().indexOf('Reading the standings'))
    expect(glossary).toContain('Wins and losses')
    for (const t of [
      'Win %',
      'Games back',
      'Runs scored',
      'Run differential',
      'Streak',
      'Last 10',
    ]) {
      expect(glossary).not.toContain(t)
    }
    expect(calls.some((u) => u.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('Leaders: the notice and no /leaders request; an open season shows them', async () => {
    const calls = stub(leagueFetch)
    const { w, errors, router } = await render(LeadersView, '/leaders')
    expect(errors).toEqual([])
    expect(w.get('[data-test="sealed"]').text()).toContain(
      "This season's leaders are sealed until the Audit.",
    )
    expect(w.find('[data-test="cards"]').exists()).toBe(false)
    expect(w.find('[data-test="chips"]').exists()).toBe(false)
    expect(calls.filter((u) => u.includes('/leaders'))).toEqual([])

    await router.push('/leaders?season=S0')
    for (let i = 0; i < 6; i++) await flushPromises()
    expect(w.find('[data-test="sealed"]').exists()).toBe(false)
    expect(w.find('[data-test="cards"]').exists()).toBe(true)
    expect(calls.filter((u) => u.includes('/leaders')).every((u) => u.includes('/S0/'))).toBe(true)
    expect(calls.some((u) => u.includes('/S0/leaders'))).toBe(true)
    expect(calls.some((u) => u.includes('/admin/'))).toBe(false)
    w.unmount()
  })
})
