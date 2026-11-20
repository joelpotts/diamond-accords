import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import type { ComponentPublicInstance } from 'vue'
import LiveBoard from '../LiveBoard.vue'
import { closeGamesOrder, latestInningOrder, loadSort, saveSort } from '../tileSort'
import { createAppRouter } from '@/router'
import { useLiveBoardStore } from '@/stores/liveBoard'
import { gameView, play, summaryState } from '@/test/liveTiles'
import { queryPlugin } from '@/test/queryPlugin'

let pinia: Pinia

beforeEach(() => {
  pinia = createPinia()
  setActivePinia(pinia)
  // GET /teams never answers: names stay abbreviations, nothing re-renders
  vi.stubGlobal('fetch', () => new Promise(() => {}))
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const ids = ['A', 'B', 'C', 'D', 'E']

function mountBoard(sort: 'schedule' | 'close' = 'schedule') {
  const store = useLiveBoardStore()
  store.apply({
    kind: 'snapshot',
    data: {
      games: ids.map((g, i) => gameView(g, { scheduledAt: `2026-04-01T19:0${i}:00Z` })),
      slot: null,
    },
  })
  // Count re-renders by the tile they belong to: any component inside a
  // GameTile (its RouterLink renders the tile's content, so that's where
  // most updates land) counts for that tile; the board counts for itself.
  const updates: Record<string, number> = {}
  const tileOf = (c: ComponentPublicInstance | null): string | undefined => {
    if (!c) return undefined
    const name = c.$options.name ?? c.$options.__name
    if (name === 'GameTile') return (c.$props as { gameId: string }).gameId
    if (name === 'LiveBoard') return 'LiveBoard'
    return tileOf(c.$parent)
  }
  const counter = {
    updated(this: ComponentPublicInstance) {
      const key = tileOf(this)
      if (key) updates[key] = (updates[key] ?? 0) + 1
    },
  }
  const wrapper = mount(LiveBoard, {
    props: { sort },
    global: {
      plugins: [pinia, createAppRouter(createMemoryHistory()), queryPlugin()],
      mixins: [counter],
    },
  })
  return { store, wrapper, updates }
}

const shown = (w: ReturnType<typeof mountBoard>['wrapper']) =>
  w.findAll('[data-game]').map((a) => a.attributes('data-game'))

describe('LiveBoard', () => {
  it('renders the tiles in schedule order', () => {
    const { wrapper } = mountBoard()
    expect(shown(wrapper)).toEqual(ids)
  })

  it('re-renders only the tile that changed', async () => {
    const { store, updates } = mountBoard()
    store.apply({ kind: 'play', data: play('C', 11) })
    await flushPromises()
    expect(updates.C).toBeGreaterThan(0)
    for (const id of ['A', 'B', 'D', 'E']) expect(updates[id] ?? 0).toBe(0)
    expect(updates.LiveBoard ?? 0).toBe(0)
  })

  it('a big play highlights its tile for 3 s, re-rendering no other', async () => {
    vi.useFakeTimers()
    const { store, wrapper, updates } = mountBoard()
    const lit = () => wrapper.findAll('[data-highlight=true]').map((a) => a.attributes('data-game'))
    store.apply({ kind: 'play', data: play('C', 11, { imp: 3, t: 'home_run' }) })
    await flushPromises()
    expect(lit()).toEqual(['C'])
    for (const id of ['A', 'B', 'D', 'E']) expect(updates[id] ?? 0).toBe(0)
    vi.advanceTimersByTime(2900)
    await flushPromises()
    expect(lit()).toEqual(['C'])
    vi.advanceTimersByTime(200)
    await flushPromises()
    expect(lit()).toEqual([])
    // A reconnect snapshot lights nothing.
    store.apply({
      kind: 'snapshot',
      data: { games: ids.map((g) => gameView(g, { lastSeq: 20 })), slot: null },
    })
    await flushPromises()
    expect(lit()).toEqual([])
    wrapper.unmount()
  })

  it('keeps the order through interleaved plays', async () => {
    const { store, wrapper } = mountBoard()
    for (let seq = 11; seq < 31; seq++) {
      for (const g of ids)
        store.apply({
          kind: 'play',
          data: play(g, seq, { s: summaryState({ score: [seq % 7, 0] }) }),
        })
    }
    await flushPromises()
    expect(shown(wrapper)).toEqual(ids)
  })

  it('close games first: re-sorted on a timer, not on every play', async () => {
    vi.useFakeTimers()
    const store = useLiveBoardStore()
    store.apply({
      kind: 'snapshot',
      data: {
        games: [
          gameView('A', { s: summaryState({ score: [5, 0] }) }),
          gameView('B', { s: summaryState({ score: [1, 1], inn: 3 }) }),
          gameView('C', { s: summaryState({ score: [2, 2], inn: 8 }) }),
        ],
        slot: null,
      },
    })
    const wrapper = mount(LiveBoard, {
      props: { sort: 'close', resortMs: 10_000 },
      global: { plugins: [pinia, createAppRouter(createMemoryHistory()), queryPlugin()] },
    })
    await flushPromises()
    expect(shown(wrapper)).toEqual(['C', 'B', 'A']) // tied games, later inning first
    store.apply({
      kind: 'play',
      data: play('A', 11, { s: summaryState({ score: [2, 2], inn: 9 }) }),
    })
    await flushPromises()
    expect(shown(wrapper)).toEqual(['C', 'B', 'A']) // not yet
    vi.advanceTimersByTime(10_000)
    await flushPromises()
    expect(shown(wrapper)).toEqual(['A', 'C', 'B'])
    wrapper.unmount()
  })
})

describe('tile sorting', () => {
  it('puts finals last and keeps schedule order for ties', () => {
    const store = useLiveBoardStore()
    store.apply({
      kind: 'snapshot',
      data: {
        games: [
          gameView('A', { status: 'final', s: summaryState({ score: [1, 1] }) }),
          gameView('B', { s: summaryState({ score: [3, 0], inn: 2 }) }),
          gameView('C', { s: summaryState({ score: [3, 0], inn: 2 }) }),
        ],
        slot: null,
      },
    })
    expect(closeGamesOrder(store.order, store.tiles)).toEqual(['B', 'C', 'A'])
  })

  it('latest inning first: the furthest-along live game first, bottom before top', () => {
    const store = useLiveBoardStore()
    store.apply({
      kind: 'snapshot',
      data: {
        games: [
          gameView('A', { status: 'final', s: summaryState({ inn: 9 }) }),
          gameView('B', { s: summaryState({ inn: 3, half: 'T' }) }),
          gameView('C', { s: summaryState({ inn: 7, half: 'T' }) }),
          gameView('D', { s: summaryState({ inn: 3, half: 'B' }) }),
          gameView('E', { s: summaryState({ inn: 7, half: 'T' }) }),
        ],
        slot: null,
      },
    })
    expect(latestInningOrder(store.order, store.tiles)).toEqual(['C', 'E', 'D', 'B', 'A'])
  })

  it('remembers the choice, and survives storage that throws', () => {
    saveSort('latest')
    expect(loadSort()).toBe('latest')
    localStorage.setItem('baseball-sim.liveBoard.sort', 'bogus')
    expect(loadSort()).toBe('schedule')
    saveSort('close')
    expect(loadSort()).toBe('close')
    saveSort('schedule')
    expect(loadSort()).toBe('schedule')
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('SecurityError')
    })
    expect(loadSort()).toBe('schedule')
    vi.restoreAllMocks()
  })
})
