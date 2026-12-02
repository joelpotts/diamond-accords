import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import SeasonControls from '../SeasonControls.vue'
import { seasonActions, validateSeasonForm, type SeasonForm } from '../seasonActions'
import { clearAdminToken, setAdminToken } from '@/api/adminToken'
import { resetAdminTokenState } from '@/composables/useAdminToken'
import type { SeasonStatus, SeasonStatusDTO } from '@/types/api'

describe('seasonActions', () => {
  it('enables only the controls a status allows', () => {
    expect(seasonActions('scheduled')).toEqual({
      start: true,
      pause: false,
      resume: false,
      speed: true,
      fastForward: true,
    })
    expect(seasonActions('running')).toMatchObject({ start: false, pause: true, resume: false })
    expect(seasonActions('paused')).toMatchObject({ start: false, pause: false, resume: true })
    for (const s of ['completed', 'draft', undefined] as const) {
      expect(Object.values(seasonActions(s)).every((v) => !v)).toBe(true)
    }
  })
})

describe('validateSeasonForm', () => {
  const ok: SeasonForm = {
    name: '',
    teams: '20',
    gamesPerTeam: '114',
    slotMinutes: '60',
    startsAt: '2026-11-23T00:00',
    seed: '',
    restDays: ['saturday', 'sunday'],
  }
  it('accepts the defaults', () => expect(validateSeasonForm(ok)).toBe(''))
  it.each([
    [{ teams: '1' }, 'Teams'],
    [{ teams: 'x' }, 'Teams'],
    [{ gamesPerTeam: '0' }, 'Games per team'],
    [{ slotMinutes: '1.5' }, 'slot length'],
    [{ startsAt: '' }, 'start time'],
    [{ seed: '-3' }, 'seed'],
    [
      {
        restDays: ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday'],
      },
      'at least one day',
    ],
  ])('refuses %o', (change, says) => {
    expect(validateSeasonForm({ ...ok, ...change })).toContain(says)
  })
})

type Handler = (url: URL, init: RequestInit) => Response
let handlers: Record<string, Handler>
let posted: { path: string; body: unknown }[]
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status })

function statusOf(s: SeasonStatus): SeasonStatusDTO {
  return {
    id: '2026-S1',
    name: 'Season',
    status: s,
    startsAt: '2026-01-05T00:00:00Z',
    endsAt: '2026-01-12T00:00:00Z',
    gameDays: 114,
    totalGames: 1140,
    currentGameDay: 3,
    nextSlotAt: '2026-01-05T03:00:00Z',
    live: 10,
    fast: 0,
    queued: 0,
    behind: 0,
    scheduled: 1110,
    final: 20,
    failed: 1,
    paceMultiplier: 1,
  }
}

beforeEach(() => {
  clearAdminToken()
  resetAdminTokenState()
  setAdminToken('t')
  posted = []
  handlers = {
    'GET /api/v1/seasons': () =>
      json(200, { seasons: [{ id: '2026-S1', name: 'Season', status: 'running' }] }),
    'GET /api/v1/admin/seasons/2026-S1/status': () => json(200, statusOf('running')),
    'GET /api/v1/admin/games': () =>
      json(200, {
        games: [
          {
            id: '2026-S1-G0007',
            seasonId: '2026-S1',
            gameDay: 1,
            away: { id: 't_1', abbrev: 'BCN' },
            home: { id: 't_2', abbrev: 'POR' },
            failureReason: 'determinism_mismatch at seq 7',
            endedAt: '2026-01-05T00:40:00Z',
          },
        ],
      }),
  }
  vi.stubGlobal('fetch', async (u: string, init: RequestInit = {}) => {
    const url = new URL(u, 'http://x')
    const method = init.method ?? 'GET'
    if (method === 'POST')
      posted.push({
        path: url.pathname,
        body: init.body ? JSON.parse(String(init.body)) : undefined,
      })
    const h = handlers[`${method} ${url.pathname}`]
    return h ? h(url, init) : json(404, { error: { code: 'not_found', message: 'no route' } })
  })
})
afterEach(() => vi.unstubAllGlobals())

async function mountPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const w = mount(SeasonControls, {
    props: { refreshMs: 0 },
    global: { plugins: [[VueQueryPlugin, { queryClient: client }]] },
  })
  await flushPromises()
  await flushPromises()
  return w
}

const disabled = (w: Awaited<ReturnType<typeof mountPanel>>, sel: string) =>
  w.get(`[data-test="${sel}"]`).attributes('disabled') !== undefined

describe('SeasonControls', () => {
  it.each([
    ['scheduled', { start: false, pause: true, resume: true }],
    ['running', { start: true, pause: false, resume: true }],
    ['paused', { start: true, pause: true, resume: false }],
    ['completed', { start: true, pause: true, resume: true }],
  ] as const)('a %s season: buttons disabled %o', async (status, want) => {
    handlers['GET /api/v1/admin/seasons/2026-S1/status'] = () => json(200, statusOf(status))
    const w = await mountPanel()
    expect(w.get('[data-test="status"]').text()).toBe(status)
    expect(disabled(w, 'season-start')).toBe(want.start)
    expect(disabled(w, 'season-pause')).toBe(want.pause)
    expect(disabled(w, 'season-resume')).toBe(want.resume)
    expect(disabled(w, 'season-fast-forward')).toBe(status === 'completed')
  })

  it('pauses the season', async () => {
    handlers['POST /api/v1/admin/seasons/2026-S1/pause'] = () =>
      json(200, { id: '2026-S1', status: 'paused' })
    const w = await mountPanel()
    await w.get('[data-test="season-pause"]').trigger('click')
    await flushPromises()
    expect(posted.map((p) => p.path)).toEqual(['/api/v1/admin/seasons/2026-S1/pause'])
  })

  it('fast-forwards only after confirming', async () => {
    handlers['POST /api/v1/admin/seasons/2026-S1/fast-forward'] = () =>
      json(202, { id: '2026-S1', throughGameDay: 5, games: 30 })
    const confirm = vi.fn<() => boolean>(() => false)
    vi.stubGlobal('confirm', confirm)
    const w = await mountPanel()
    await w.get('[data-test="through"]').setValue('5')
    await w.get('[data-test="season-fast-forward"]').trigger('click')
    expect(confirm).toHaveBeenCalledOnce()
    expect(posted).toEqual([])
    confirm.mockReturnValue(true)
    await w.get('[data-test="season-fast-forward"]').trigger('click')
    await flushPromises()
    expect(posted).toEqual([
      { path: '/api/v1/admin/seasons/2026-S1/fast-forward', body: { throughGameDay: 5 } },
    ])
    expect(w.get('[data-test="forwarded"]').text()).toContain('30 games')
  })

  it('lists failed games and replays one after confirming', async () => {
    handlers['POST /api/v1/admin/games/2026-S1-G0007/replay'] = () =>
      json(202, { gameId: '2026-S1-G0007', status: 'in_progress', mode: 'live' })
    vi.stubGlobal('confirm', () => true)
    const w = await mountPanel()
    expect(w.get('[data-test="failed-games"]').text()).toContain('determinism_mismatch at seq 7')
    await w.get('[data-test="replay"]').trigger('click')
    await flushPromises()
    expect(posted.map((p) => p.path)).toEqual(['/api/v1/admin/games/2026-S1-G0007/replay'])
  })

  describe('the dev seal toggle', () => {
    const SEAL = '/api/v1/admin/seasons/2026-S1/seal'
    let sealed: boolean
    let puts: unknown[]
    beforeEach(() => {
      sealed = true
      puts = []
      handlers[`GET ${SEAL}`] = () =>
        json(200, {
          season: '2026-S1',
          statsSealed: sealed,
          unsealsAt: '2026-01-10T00:00:00Z',
          canToggle: true,
        })
      handlers[`PUT ${SEAL}`] = (_u, init) => {
        const body = JSON.parse(String(init.body)) as { sealed: boolean }
        puts.push(body)
        sealed = body.sealed
        return json(200, { season: '2026-S1', statsSealed: sealed, canToggle: true })
      }
    })

    it('unseals after confirming, then shows the new state', async () => {
      const confirm = vi.fn<() => boolean>(() => false)
      vi.stubGlobal('confirm', confirm)
      const w = await mountPanel()
      expect(w.get('[data-test="seal-state"]').text()).toBe('sealed')
      expect(w.get('[data-test="season-seal"]').text()).toContain('Audit 2026-01-10 00:00:00 UTC')
      const toggle = w.get('[data-test="seal-toggle"]')
      expect(toggle.text()).toBe('Unseal stats')
      await toggle.trigger('click')
      expect(confirm).toHaveBeenCalledOnce()
      expect(puts).toEqual([])
      confirm.mockReturnValue(true)
      await toggle.trigger('click')
      for (let i = 0; i < 4; i++) await flushPromises()
      expect(puts).toEqual([{ sealed: false }])
      expect(w.get('[data-test="seal-state"]').text()).toBe('open')
      expect(w.get('[data-test="seal-toggle"]').text()).toBe('Seal stats')
    })

    it('seals an open season', async () => {
      sealed = false
      vi.stubGlobal('confirm', () => true)
      const w = await mountPanel()
      await w.get('[data-test="seal-toggle"]').trigger('click')
      for (let i = 0; i < 4; i++) await flushPromises()
      expect(puts).toEqual([{ sealed: true }])
      expect(w.get('[data-test="seal-state"]').text()).toBe('sealed')
    })

    it('outside dev: the state, no button', async () => {
      handlers[`GET ${SEAL}`] = () =>
        json(200, { season: '2026-S1', statsSealed: true, canToggle: false })
      const w = await mountPanel()
      expect(w.get('[data-test="seal-state"]').text()).toBe('sealed')
      expect(w.find('[data-test="seal-toggle"]').exists()).toBe(false)
      expect(w.get('[data-test="seal-dev-only"]').text()).toContain('APP_ENV=dev')
    })
  })

  it('validates the form, then creates a season', async () => {
    handlers['POST /api/v1/admin/seasons'] = () =>
      json(201, {
        id: '2026-S2',
        status: 'scheduled',
        gameDays: 114,
        totalGames: 1140,
        startsAt: '2026-11-23T00:00:00Z',
        endsAt: '2026-11-30T00:00:00Z',
        scheduleReport: '',
      })
    const w = await mountPanel()
    await w.get('[data-test="season-form"]').trigger('submit')
    expect(w.get('[data-test="form-problem"]').text()).toContain('start time')
    expect(posted).toEqual([])
    await w.get('[data-test="starts"]').setValue('2026-11-23T00:00')
    await w.get('[data-test="season-form"]').trigger('submit')
    await flushPromises()
    expect(posted).toEqual([
      {
        path: '/api/v1/admin/seasons',
        body: {
          teams: 20,
          leagues: 2,
          divisionsPerLeague: 2,
          gamesPerTeam: 114,
          slotLength: '60m',
          startsAt: '2026-11-23T00:00:00Z',
          restDays: ['saturday', 'sunday'],
        },
      },
    ])
    expect(w.get('[data-test="created"]').text()).toContain('1140 games')
  })

  it('shows the server refusing a config', async () => {
    handlers['POST /api/v1/admin/seasons'] = () =>
      json(422, {
        error: {
          code: 'invalid_config',
          message: 'teams (21) not divisible by leagues×divisions (4)',
        },
      })
    const w = await mountPanel()
    await w.get('[data-test="teams"]').setValue('21')
    await w.get('[data-test="starts"]').setValue('2026-11-23T00:00')
    await w.get('[data-test="season-form"]').trigger('submit')
    await flushPromises()
    expect(w.get('[data-test="create-error"]').text()).toContain('not divisible')
  })
})
