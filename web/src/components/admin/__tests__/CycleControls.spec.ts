import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import CycleControls from '../CycleControls.vue'
import CycleControlsSource from '../CycleControls.vue?raw'
import { clearAdminToken, setAdminToken } from '@/api/adminToken'
import { resetAdminTokenState } from '@/composables/useAdminToken'
import type { CycleStatusDTO } from '@/types/api'

// E16.5: the League cycle section of /admin.

type Handler = () => Response
let handlers: Record<string, Handler>
let calls: { method: string; path: string; auth: string | null }[]
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status })

function cycle(patch: Partial<CycleStatusDTO> = {}): CycleStatusDTO {
  return {
    enabled: true,
    season: { id: 'S3', number: 3, status: 'running' },
    state: 'running',
    times: {
      startsAt: '2026-12-14T00:00:00Z',
      closeAt: '2026-12-18T18:00:00Z',
      auditAt: '2026-12-19T00:00:00Z',
      revealAt: '2026-12-20T12:00:00Z',
      nextSeasonAt: '2026-12-21T00:00:00Z',
    },
    next: { step: 'close', dueAt: null, waitingFor: 'games' },
    failed: null,
    history: Array.from({ length: 20 }, (_, i) => ({
      seasonId: `S${i}`,
      step: 'audit' as const,
      status: 'done' as const,
      attempts: 1,
      dueAt: '2026-12-12T00:00:00Z',
      doneAt: '2026-12-12T00:00:00Z',
      error: null,
    })),
    canAdvance: true,
    ...patch,
  }
}

const failing = cycle({
  state: 'closed',
  next: { step: 'audit', dueAt: '2026-12-19T00:00:00Z', waitingFor: 'nothing' },
  failed: {
    step: 'audit',
    attempts: 2,
    error: 'content/audit.yaml: line 3: bad category',
    lastAttemptAt: '2026-12-19T00:01:00Z',
    retryAt: '2026-12-19T00:03:00Z',
  },
})

beforeEach(() => {
  clearAdminToken()
  resetAdminTokenState()
  setAdminToken('t')
  calls = []
  handlers = { 'GET /api/v1/admin/cycle': () => json(200, cycle()) }
  vi.stubGlobal('fetch', async (u: string, init: RequestInit = {}) => {
    const url = new URL(u, 'http://x')
    const method = init.method ?? 'GET'
    calls.push({ method, path: url.pathname, auth: new Headers(init.headers).get('Authorization') })
    const h = handlers[`${method} ${url.pathname}`]
    return h ? h() : json(404, { error: { code: 'not_found', message: 'no route' } })
  })
})
afterEach(() => vi.unstubAllGlobals())

async function mountPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const w = mount(CycleControls, {
    props: { refreshMs: 0 },
    global: { plugins: [[VueQueryPlugin, { queryClient: client }]] },
  })
  await flushPromises()
  await flushPromises()
  return w
}

describe('CycleControls', () => {
  it('shows where the cycle is, with the token', async () => {
    const w = await mountPanel()
    expect(w.get('[data-test="cycle-season"]').text()).toBe('Season 3')
    expect(w.get('[data-test="cycle-state"]').text()).toBe('Playing')
    expect(w.get('[data-test="cycle-waiting"]').text()).toBe('Waiting for the games to finish')
    expect(w.get('[data-test="cycle-times"]').text()).toContain('Sat 19 Dec 00:00 UTC')
    expect(w.find('[data-test="cycle-failed"]').exists()).toBe(false)
    expect(calls).toEqual([{ method: 'GET', path: '/api/v1/admin/cycle', auth: 'Bearer t' }])
    expect(calls.every((c) => c.path.startsWith('/api/v1/admin/cycle'))).toBe(true)
  })

  it('is absent on a random league', async () => {
    handlers['GET /api/v1/admin/cycle'] = () => json(200, { enabled: false })
    const w = await mountPanel()
    expect(w.find('[data-test="cycle-controls"]').exists()).toBe(false)
    expect(w.text()).toBe('')
  })

  it('caps the history box at a fixed height with its own scroll', async () => {
    const w = await mountPanel()
    const box = w.get('[data-test="cycle-history"]')
    expect(box.classes()).toEqual(expect.arrayContaining(['max-h-64', 'overflow-y-auto']))
    expect(box.findAll('tbody tr')).toHaveLength(20)
  })

  it('shows a failing step and retries it after confirming', async () => {
    handlers['GET /api/v1/admin/cycle'] = () => json(200, failing)
    handlers['POST /api/v1/admin/cycle/retry'] = () =>
      json(200, { step: 'audit', state: 'audited' })
    const confirm = vi.fn<() => boolean>(() => false)
    vi.stubGlobal('confirm', confirm)
    const w = await mountPanel()
    const box = w.get('[data-test="cycle-failed"]')
    expect(box.attributes('role')).toBe('alert')
    expect(box.text()).toContain('bad category')
    expect(box.text()).toContain('Sat 19 Dec 00:03 UTC')
    expect(w.get('[data-test="cycle-advance"]').attributes('disabled')).toBeDefined()

    await w.get('[data-test="cycle-retry"]').trigger('click')
    expect(confirm).toHaveBeenCalledOnce()
    expect(calls.filter((c) => c.method === 'POST')).toEqual([])
    confirm.mockReturnValue(true)
    await w.get('[data-test="cycle-retry"]').trigger('click')
    await flushPromises()
    expect(calls.filter((c) => c.method === 'POST')).toEqual([
      { method: 'POST', path: '/api/v1/admin/cycle/retry', auth: 'Bearer t' },
    ])
  })

  it("shows the server's message when a retry fails again", async () => {
    handlers['GET /api/v1/admin/cycle'] = () => json(200, failing)
    handlers['POST /api/v1/admin/cycle/retry'] = () =>
      json(500, {
        error: { code: 'step_failed', message: 'cycle step failed: audit: still broken' },
      })
    vi.stubGlobal('confirm', () => true)
    const w = await mountPanel()
    await w.get('[data-test="cycle-retry"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="cycle-action-error"]').text()).toContain('still broken')
  })

  it('advances after confirming, with a label saying what it does', async () => {
    handlers['POST /api/v1/admin/cycle/advance'] = () =>
      json(202, { action: 'fast_forward', games: 24 })
    const confirm = vi.fn<() => boolean>(() => false)
    vi.stubGlobal('confirm', confirm)
    const w = await mountPanel()
    const btn = w.get('[data-test="cycle-advance"]')
    expect(btn.text()).toBe('Fast-forward the remaining games')
    await btn.trigger('click')
    expect(calls.filter((c) => c.method === 'POST')).toEqual([])
    confirm.mockReturnValue(true)
    await btn.trigger('click')
    await flushPromises()
    expect(calls.filter((c) => c.method === 'POST').map((c) => c.path)).toEqual([
      '/api/v1/admin/cycle/advance',
    ])
    expect(w.get('[data-test="cycle-advanced"]').text()).toBe('Running 24 games in fast mode.')
  })

  it('hides Advance outside dev', async () => {
    handlers['GET /api/v1/admin/cycle'] = () => json(200, cycle({ canAdvance: false }))
    const w = await mountPanel()
    expect(w.find('[data-test="cycle-advance"]').exists()).toBe(false)
  })

  it('is static: no animations or transitions, a pointer on its buttons', () => {
    expect(CycleControlsSource).not.toMatch(/animate-|transition|<Transition/)
    expect(CycleControlsSource).toContain('cursor-pointer')
  })
})
