import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import type { ComponentPublicInstance } from 'vue'
import LiveBoardSidePanel from '../LiveBoardSidePanel.vue'
import LiveBoardView from '@/views/LiveBoardView.vue'
import { createAppRouter } from '@/router'
import { useLiveBoardStore } from '@/stores/liveBoard'
import { boardSeason } from '@/composables/useSeason'
import { FakeEventSource } from '@/test/fakeEventSource'
import { leagueFetch } from '@/test/leagueFixtures'
import { gameView, play } from '@/test/liveTiles'
import { queryPlugin } from '@/test/queryPlugin'
import type { SeasonDTO } from '@/types/api'

let pinia: Pinia
let calls: string[]
beforeEach(() => {
  pinia = createPinia()
  setActivePinia(pinia)
  calls = []
  vi.stubGlobal('fetch', leagueFetch(calls))
  try {
    localStorage.clear()
  } catch {
    // no storage in this environment
  }
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const settle = async () => {
  for (let i = 0; i < 4; i++) await flushPromises()
}
const fetches = (path: string) => calls.filter((c) => c.startsWith(path)).length

// Two live games: t_1 @ t_4 and t_2 @ t_5.
function liveGames() {
  const store = useLiveBoardStore()
  store.apply({
    kind: 'snapshot',
    data: {
      games: [
        gameView('G1', {
          away: { id: 't_1', abbrev: 'BCN', colors: ['#000', '#fff'] },
          home: { id: 't_4', abbrev: 'OSL', colors: ['#000', '#fff'] },
        }),
        gameView('G2', {
          away: { id: 't_2', abbrev: 'POR', colors: ['#000', '#fff'] },
          home: { id: 't_5', abbrev: 'ROM', colors: ['#000', '#fff'] },
        }),
      ],
      slot: null,
    },
  })
  return store
}

async function mountPanel(throttleMs = 10_000) {
  // Count re-renders of the panel and everything inside it.
  let updates = 0
  const inPanel = (c: ComponentPublicInstance | null): boolean =>
    !!c && ((c.$options.name ?? c.$options.__name) === 'LiveBoardSidePanel' || inPanel(c.$parent))
  const counter = {
    updated(this: ComponentPublicInstance) {
      if (inPanel(this)) updates++
    },
  }
  const w = mount(LiveBoardSidePanel, {
    props: { season: 'S1', throttleMs },
    global: {
      plugins: [pinia, createAppRouter(createMemoryHistory()), queryPlugin()],
      mixins: [counter],
    },
  })
  await settle()
  return { w, updates: () => updates }
}

describe('boardSeason', () => {
  const s = (id: string, status: SeasonDTO['status'], startsAt?: string): SeasonDTO => ({
    id,
    name: id,
    status,
    startsAt,
  })
  it('is the current season, never a draft, or null', () => {
    expect(boardSeason([s('exhibition', 'draft')])).toBeNull()
    expect(boardSeason([])).toBeNull()
    expect(boardSeason([s('exhibition', 'draft'), s('2026-S1', 'running')])).toBe('2026-S1')
    expect(
      boardSeason([
        s('2026-S1', 'completed', '2026-01-05T00:00:00Z'),
        s('2026-S2', 'scheduled', '2026-02-02T00:00:00Z'),
      ]),
    ).toBe('2026-S2')
  })
})

describe('LiveBoardSidePanel', () => {
  it('shows a division table and the top 5, with links', async () => {
    liveGames()
    const { w } = await mountPanel()
    const tables = w.findAll('table')
    expect(tables).toHaveLength(2)
    const t = tables[0]!
    expect(t.get('caption').text()).toBe('League 1 · Division 1')
    expect(t.findAll('thead th').every((th) => th.attributes('scope') === 'col')).toBe(true)
    expect(t.findAll('tbody th').every((th) => th.attributes('scope') === 'row')).toBe(true)
    const first = t.get('tbody tr')
    expect(first.text()).toMatch(/BCN\s*2-0\s*–\s*W2/)
    expect(first.get('a').attributes('href')).toBe('/teams/t_1')
    // live dots for the teams playing now: t_1 and t_2 here, t_4 and t_5 in the other division
    expect(w.findAll('[data-test="live-dot"]')).toHaveLength(4)
    expect(t.find('[data-team="t_3"] [data-test="live-dot"]').exists()).toBe(false)

    const leaders = w.get('[data-test="leaders-snippet"]')
    expect(leaders.findAll('li')).toHaveLength(5)
    expect(leaders.get('li a').attributes('href')).toBe('/players/p_hr_0')
    expect(calls).toContain('/api/v1/seasons/S1/leaders?stat=hr&limit=5')
    expect(w.get('a[href="/standings?season=S1"]').text()).toBe('Full standings')
    expect(w.get('a[href="/leaders?season=S1"]').text()).toBe('All leaders')

    await leaders.get('select').setValue('era')
    await settle()
    expect(calls).toContain('/api/v1/seasons/S1/leaders?stat=era&limit=5')
    expect(leaders.get('[data-test="value"]').text()).toBe('0.40')
  })

  it('refetches standings on game_end, at most twice for a burst', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
    const store = liveGames()
    await mountPanel()
    const before = fetches('/api/v1/seasons/S1/standings')
    store.apply({ kind: 'game_end', data: play('G1', 11) })
    await settle()
    expect(fetches('/api/v1/seasons/S1/standings')).toBe(before + 1)

    // Five more within 10 s: one more refetch at the end of the window.
    for (let i = 0; i < 5; i++) {
      vi.advanceTimersByTime(1000)
      store.apply({ kind: 'game_end', data: play('G2', 20 + i) })
      await settle()
    }
    expect(fetches('/api/v1/seasons/S1/standings')).toBe(before + 1)
    vi.advanceTimersByTime(10_000)
    await settle()
    expect(fetches('/api/v1/seasons/S1/standings')).toBe(before + 2)
  })

  it('refetches leaders when the round ends', async () => {
    const store = liveGames()
    await mountPanel()
    const before = fetches('/api/v1/seasons/S1/leaders')
    store.apply({ kind: 'game_end', data: play('G1', 11) })
    store.apply({ kind: 'game_end', data: play('G2', 11) })
    store.apply({ kind: 'slot', data: { gameDay: 2, startsAt: '2026-01-05T01:00:00Z', games: [] } })
    await settle()
    expect(store.phase).toBe('between_rounds')
    expect(fetches('/api/v1/seasons/S1/leaders')).toBe(before + 1)
  })

  it('does not re-render on plays', async () => {
    const store = liveGames()
    const { updates } = await mountPanel()
    const before = updates()
    const standings = fetches('/api/v1/seasons/S1/standings')
    for (let seq = 11; seq < 21; seq++) store.apply({ kind: 'play', data: play('G1', seq) })
    await settle()
    expect(updates()).toBe(before)
    expect(fetches('/api/v1/seasons/S1/standings')).toBe(standings)
  })

  it('collapses below xl, remembering the choice', async () => {
    const { w } = await mountPanel()
    const toggle = w.get('[data-test="side-panel-toggle"]')
    const body = () => w.get('[data-test="side-panel-body"]').classes()
    // jsdom has no matchMedia: the phone default, closed
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(body()).toContain('hidden')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(body()).not.toContain('hidden')
    expect(localStorage.getItem('liveBoard.sidePanel.open')).toBe('1')
  })

  it('says when standings are unavailable, with a retry', async () => {
    vi.stubGlobal('fetch', async (u: string) => {
      calls.push(u)
      return u.includes('/standings')
        ? new Response(JSON.stringify({ error: { code: 'internal', message: 'boom' } }), {
            status: 500,
          })
        : leagueFetch()(u)
    })
    const { w } = await mountPanel()
    expect(w.get('[data-test="standings-snippet"] [data-test="error"]').text()).toContain(
      'Standings unavailable',
    )
    const n = calls.filter((c) => c.includes('/standings')).length
    await w.get('[data-test="retry"]').trigger('click')
    await settle()
    expect(calls.filter((c) => c.includes('/standings')).length).toBe(n + 1)
  })
})

describe('LiveBoardView with the side panel', () => {
  async function mountView(seasons: SeasonDTO[]) {
    FakeEventSource.reset()
    vi.stubGlobal('EventSource', FakeEventSource)
    const fixture = leagueFetch(calls)
    vi.stubGlobal('fetch', async (u: string) =>
      u.endsWith('/api/v1/seasons') ? new Response(JSON.stringify({ seasons })) : fixture(u),
    )
    const w = mount(LiveBoardView, {
      global: { plugins: [pinia, createAppRouter(createMemoryHistory()), queryPlugin()] },
    })
    await settle()
    return w
  }

  it('renders the panel beside the grid when there is a season', async () => {
    const w = await mountView([{ id: 'S1', name: 'S', status: 'running' }])
    expect(w.find('[data-test="side-panel"]').exists()).toBe(true)
    expect(w.get('div').classes()).toContain('xl:grid-cols-[minmax(0,1fr)_20rem]')
    w.unmount()
  })

  it('leaves it out (and the grid full width) with no season', async () => {
    const w = await mountView([{ id: 'exhibition', name: 'Exhibition', status: 'draft' }])
    expect(w.find('[data-test="side-panel"]').exists()).toBe(false)
    expect(w.get('div').classes().join(' ')).not.toContain('grid-cols')
    w.unmount()
  })
})
