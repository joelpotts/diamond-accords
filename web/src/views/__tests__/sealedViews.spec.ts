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

// E17.1: while a season's stats are sealed the API leaves out leaders,
// season lines, RS/RA and game logs. Until E17.3 designs the sealed UI,
// the pages must still render, with "—" where a number is missing.

type Fetch = (u: string) => Promise<Response>
const UNSEALS = '2026-12-19T00:00:00Z'

/** sealed answers like the base fixtures, then removes what the server seals. */
function sealed(base: Fetch): Fetch {
  return async (u) => {
    const res = await base(u)
    if (!res.ok) return res
    const path = new URL(u, 'http://x').pathname.replace(/^\/api\/v1/, '')
    const body = await res.json()
    if (/^\/teams\/[^/]+$/.test(path)) {
      delete body.stats
      for (const e of body.lineup) {
        delete e.batting
        delete e.pitching
      }
      Object.assign(body, { sealed: true, unsealsAt: UNSEALS })
    } else if (/^\/players\/[^/]+$/.test(path)) {
      body.season = { id: body.season.id, sealed: true, unsealsAt: UNSEALS }
      body.gameLog = { ...body.gameLog, items: [], total: 0 }
    } else if (path.endsWith('/standings')) {
      for (const l of body.leagues)
        for (const d of l.divisions)
          for (const r of d.teams) {
            delete r.rs
            delete r.ra
            delete r.diff
          }
      Object.assign(body, { sealed: true, unsealsAt: UNSEALS })
    } else if (path.endsWith('/leaders')) {
      Object.assign(body, { rows: [], sealed: true, unsealsAt: UNSEALS })
    }
    return new Response(JSON.stringify(body), { status: 200 })
  }
}

afterEach(() => vi.unstubAllGlobals())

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
  return { w, errors }
}

describe('pages with sealed stats (E17.1)', () => {
  it('Team: no run differential, no totals, no error', async () => {
    vi.stubGlobal('fetch', sealed(teamFetch([]) as Fetch))
    const { w, errors } = await render(TeamView, '/teams/t_1', { id: 't_1' })
    expect(errors).toEqual([])
    expect(w.get('[data-test="team-diff"] dd').text()).toBe('—')
    expect(w.get('[data-test="team-record"] dd').text()).toBe('7-3')
    w.unmount()
  })

  it('Team stats tab: renders without the season lines', async () => {
    vi.stubGlobal('fetch', sealed(teamFetch([]) as Fetch))
    const { w, errors } = await render(TeamView, '/teams/t_1?tab=stats', { id: 't_1' })
    expect(errors).toEqual([])
    expect(w.text()).toContain('0 games')
    w.unmount()
  })

  it('Player: no season line or game log, no error', async () => {
    vi.stubGlobal('fetch', sealed(teamFetch([]) as Fetch))
    const { w, errors } = await render(PlayerView, '/players/p_ss', { id: 'p_ss' })
    expect(errors).toEqual([])
    expect(w.find('h1').exists()).toBe(true)
    w.unmount()
  })

  it('Standings: "—" for runs, no error', async () => {
    vi.stubGlobal('fetch', sealed(leagueFetch([]) as Fetch))
    const { w, errors } = await render(StandingsView, '/standings')
    expect(errors).toEqual([])
    const rs = w.findAll('[data-col="rs"]')
    expect(rs.length).toBeGreaterThan(0)
    expect(rs.every((c) => c.text() === '—')).toBe(true)
    expect(w.findAll('[data-col="diff"]').every((c) => c.text() === '—')).toBe(true)
    w.unmount()
  })

  it('Leaders: no rows, no error', async () => {
    vi.stubGlobal('fetch', sealed(leagueFetch([]) as Fetch))
    const { w, errors } = await render(LeadersView, '/leaders')
    expect(errors).toEqual([])
    expect(w.find('h1').exists()).toBe(true)
    w.unmount()
  })
})
