import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory } from 'vue-router'
import AdminView from '@/views/AdminView.vue'
import LiveRunnersList from '../LiveRunnersList.vue'
import { createAppRouter } from '@/router'
import { clearAdminToken, getAdminToken, setAdminToken } from '@/api/adminToken'
import { resetAdminTokenState } from '@/composables/useAdminToken'

type Handler = (url: URL, init: RequestInit) => Response | Promise<Response>
let handlers: Record<string, Handler>
const calls: { url: string; init: RequestInit }[] = []
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status })
const team = (id: string, abbrev: string) => ({
  id,
  abbrev,
  city: 'City',
  name: abbrev,
  colors: ['#000', '#fff'],
  league: 'L1',
  division: 'D1',
})

beforeEach(() => {
  calls.length = 0
  clearAdminToken()
  resetAdminTokenState()
  handlers = {
    'GET /api/v1/teams': () => json(200, { teams: [team('t_1', 'BCN'), team('t_2', 'POR')] }),
    'GET /api/v1/games/live': () => json(200, { games: [] }),
    'GET /api/v1/admin/ping': () => json(200, { ok: true }),
    'POST /api/v1/admin/exhibition': () =>
      json(201, {
        gameId: 'EX-1',
        status: 'in_progress',
        mode: 'live',
        seed: '42',
        streamUrl: '',
        gameUrl: '',
      }),
  }
  vi.stubGlobal('fetch', async (u: string, init: RequestInit = {}) => {
    const url = new URL(u, 'http://x')
    calls.push({ url: u, init })
    const h = handlers[`${init.method ?? 'GET'} ${url.pathname}`]
    return h ? h(url, init) : json(404, { error: { code: 'not_found', message: 'no route' } })
  })
})
afterEach(() => vi.unstubAllGlobals())

function mountAdmin() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return mount(AdminView, {
    global: {
      plugins: [createAppRouter(createMemoryHistory()), [VueQueryPlugin, { queryClient: client }]],
    },
  })
}

async function signIn(w: ReturnType<typeof mountAdmin>, value = 's3cret') {
  await w.get('[data-test=token-gate] input[type=password]').setValue(value)
  await w.get('[data-test=token-gate]').trigger('submit')
  await flushPromises()
}

const posts = () => calls.filter((c) => c.init.method === 'POST')
const header = (c: { init: RequestInit }, name: string) =>
  (c.init.headers as Record<string, string>)[name]

describe('AdminView', () => {
  it('asks for the token, checks it, then shows the form', async () => {
    const w = mountAdmin()
    expect(w.find('[data-test=token-gate]').exists()).toBe(true)
    expect(w.find('[data-test=exhibition-form]').exists()).toBe(false)
    await signIn(w)
    expect(w.find('[data-test=exhibition-form]').exists()).toBe(true)
    expect(getAdminToken()).toBe('s3cret')
    expect(localStorage.getItem('baseball-sim.adminToken')).toBeNull()
    await w.get('[data-test=forget-token]').trigger('click')
    expect(w.find('[data-test=token-gate]').exists()).toBe(true)
    expect(getAdminToken()).toBeNull()
  })

  it('says when the token is rejected', async () => {
    handlers['GET /api/v1/admin/ping'] = () =>
      json(401, { error: { code: 'unauthorized', message: 'bad token' } })
    const w = mountAdmin()
    await signIn(w, 'wrong')
    expect(w.get('[data-test=token-rejected]').text()).toContain('Token rejected')
    expect(getAdminToken()).toBeNull()
  })

  it('starts an exhibition with the token and links to it', async () => {
    setAdminToken('s3cret')
    resetAdminTokenState()
    const w = mountAdmin()
    await flushPromises()
    await w.get('[data-test=away-select]').setValue('t_1')
    await w.get('[data-test=home-select]').setValue('t_2')
    await w.get('[data-test=seed]').setValue('18446744073709551615')
    await w.get('[data-test=mode-fast]').setValue(true)
    await w.get('[data-test=exhibition-form]').trigger('submit')
    await flushPromises()
    expect(posts()).toHaveLength(1)
    expect(header(posts()[0]!, 'Authorization')).toBe('Bearer s3cret')
    expect(JSON.parse(posts()[0]!.init.body as string)).toEqual({
      awayTeamId: 't_1',
      homeTeamId: 't_2',
      mode: 'fast',
      seed: '18446744073709551615',
    })
    expect(w.get('[data-test=watch-live]').attributes('href')).toBe('/games/EX-1')
    // Only admin calls carry the token.
    for (const c of calls.filter((c) => !c.url.includes('/admin/')))
      expect(header(c, 'Authorization')).toBeUndefined()
  })

  it('blocks the same team twice, with the message linked to the fields', async () => {
    setAdminToken('s3cret')
    resetAdminTokenState()
    const w = mountAdmin()
    await flushPromises()
    await w.get('[data-test=away-select]').setValue('t_1')
    await w.get('[data-test=home-select]').setValue('t_1')
    await w.get('[data-test=exhibition-form]').trigger('submit')
    expect(w.get('[data-test=validation]').text()).toBe('Choose two different teams.')
    expect(w.get('[data-test=away-select]').attributes('aria-describedby')).toBe(
      'exhibition-problem',
    )
    expect(w.find('#exhibition-problem').exists()).toBe(true)
    expect(posts()).toHaveLength(0)
  })

  it('shows the server error as it is, and a 401 brings the gate back', async () => {
    setAdminToken('s3cret')
    resetAdminTokenState()
    handlers['POST /api/v1/admin/exhibition'] = () =>
      json(503, {
        error: {
          code: 'at_capacity',
          message: 'the server is running as many games as it can; try again later',
        },
      })
    const w = mountAdmin()
    await flushPromises()
    await w.get('[data-test=away-select]').setValue('t_1')
    await w.get('[data-test=home-select]').setValue('t_2')
    await w.get('[data-test=exhibition-form]').trigger('submit')
    await flushPromises()
    expect(w.get('[data-test=api-error]').text()).toBe(
      'the server is running as many games as it can; try again later',
    )

    handlers['POST /api/v1/admin/exhibition'] = () =>
      json(401, { error: { code: 'unauthorized', message: 'nope' } })
    await w.get('[data-test=exhibition-form]').trigger('submit')
    await flushPromises()
    expect(w.find('[data-test=token-rejected]').exists()).toBe(true)
    expect(getAdminToken()).toBeNull()
  })

  it('falls back to typed team ids when the team list is unavailable', async () => {
    setAdminToken('s3cret')
    resetAdminTokenState()
    handlers['GET /api/v1/teams'] = () => json(404, { error: { code: 'not_found', message: 'x' } })
    const w = mountAdmin()
    await flushPromises()
    expect(w.find('[data-test=teams-unavailable]').exists()).toBe(true)
    await w.get('[data-test=away-input]').setValue('t_1')
    await w.get('[data-test=home-input]').setValue('t_2')
    await w.get('[data-test=exhibition-form]').trigger('submit')
    await flushPromises()
    expect(JSON.parse(posts()[0]!.init.body as string)).toMatchObject({
      awayTeamId: 't_1',
      homeTeamId: 't_2',
    })
  })
})

describe('LiveRunnersList', () => {
  it('lists the live games with links, refreshing on its interval', async () => {
    let n = 0
    handlers['GET /api/v1/games/live'] = () =>
      json(200, {
        games: Array.from({ length: ++n }, (_, i) => ({
          id: `EX-${i}`,
          away: { abbrev: 'BCN' },
          home: { abbrev: 'POR' },
          score: { away: 1, home: 0 },
          inning: 3,
          half: 'top',
          status: 'in_progress',
        })),
      })
    const client = new QueryClient()
    const w = mount(LiveRunnersList, {
      props: { refreshMs: 50 },
      global: {
        plugins: [
          createAppRouter(createMemoryHistory()),
          [VueQueryPlugin, { queryClient: client }],
        ],
      },
    })
    await vi.waitFor(() => expect(w.findAll('[data-game]')).toHaveLength(1))
    expect(w.text()).toContain('BCN @ POR · 1–0 · Top 3rd')
    expect(w.get('[data-game] a').attributes('href')).toBe('/games/EX-0')
    await vi.waitFor(() => expect(w.findAll('[data-game]').length).toBeGreaterThan(1))
    w.unmount()
  })
})
