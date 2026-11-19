import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, type Router } from 'vue-router'
import ReplayView from '../ReplayView.vue'
import { createAppRouter } from '@/router'
import { useGameStore } from '@/stores/game'
import { seedFromEvents } from '@/game/lineScore'
import raw from '@/test/fixtures/game.ndjson?raw'
import type { EngineEvent } from '@/types/events'

const events: EngineEvent[] = raw
  .trim()
  .split('\n')
  .map((l: string) => JSON.parse(l))
const last = events[events.length - 1]!
const team = (id: string, abbrev: string) => ({
  id,
  abbrev,
  city: 'City',
  name: abbrev,
  colors: ['#002D72', '#fff'],
})
const gameDTO = {
  id: 'FIXTURE-1',
  kind: 'exhibition',
  seasonId: null,
  gameDay: null,
  status: 'final',
  scheduledAt: null,
  startedAt: null,
  endedAt: null,
  engineVersion: 'x',
  schemaVersion: 1,
  hooks: [],
  away: team('t_1', 'AWY'),
  home: team('t_2', 'HOM'),
  score: last.state.score,
  innings: 9,
  lineScore: { away: [], home: [] },
  rhe: null,
  decisions: null,
  state: last.state,
  partial: false,
  asOfSeq: events.length,
  lineups: null,
}

let pinia: Pinia
let router: Router

beforeEach(() => {
  pinia = createPinia()
  setActivePinia(pinia)
  vi.stubGlobal('fetch', async (u: string) => {
    const url = new URL(u, 'http://x')
    if (url.pathname.endsWith('/events')) {
      const after = Number(url.searchParams.get('after'))
      const limit = Number(url.searchParams.get('limit'))
      const page = events.slice(after, after + limit)
      return new Response(
        JSON.stringify({
          gameId: 'FIXTURE-1',
          events: page,
          nextAfter: page.at(-1)?.seq ?? null,
          hasMore: after + limit < events.length,
          gameStatus: 'final',
        }),
      )
    }
    if (url.pathname.endsWith('/games/FIXTURE-1')) return new Response(JSON.stringify(gameDTO))
    return new Response(JSON.stringify({ error: { code: 'not_found', message: 'x' } }), {
      status: 404,
    })
  })
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

async function open(query = '') {
  router = createAppRouter(createMemoryHistory())
  await router.push(`/games/FIXTURE-1/replay${query}`)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const w = mount(ReplayView, {
    props: { id: 'FIXTURE-1' },
    global: { plugins: [pinia, router, [VueQueryPlugin, { queryClient: client }]] },
    attachTo: document.body,
  })
  await vi.waitFor(() => expect(w.find('[data-test=replay-controls]').exists()).toBe(true))
  await vi.waitFor(() =>
    expect(w.get('[data-test=progress]').text()).toMatch(new RegExp(`/ ${events.length}$`)),
  )
  return { w, store: useGameStore('FIXTURE-1') }
}

describe('ReplayView', () => {
  it('starts paused at the first event and plays at the chosen speed', async () => {
    const { w, store } = await open()
    expect(store.lastSeq).toBe(1)
    expect(w.get('[data-test=play]').text()).toBe('Play')
    vi.useFakeTimers()
    await w.get('[data-speed="10"]').trigger('click')
    await w.get('[data-test=play]').trigger('click')
    vi.advanceTimersByTime(events[0]!.displayMs! / 10)
    await flushPromises()
    expect(store.lastSeq).toBe(2)
    await w.get('[data-test=play]').trigger('click') // pause
    vi.advanceTimersByTime(60_000)
    expect(store.lastSeq).toBe(2)
    w.unmount()
  })

  it('jumps to the top of the 6th: state, feed and line score as they were', async () => {
    const { w, store } = await open()
    await w.get('[data-test=jump]').setValue('6-top')
    await flushPromises()
    const i = events.findIndex((e) => e.simTime.inning === 6 && e.simTime.half === 'top')
    expect(store.lastSeq).toBe(events[i]!.seq)
    expect(store.state).toEqual(events[i]!.state)
    expect(w.get('[data-test=scorebug]').attributes('aria-label')).toContain('Top of the 6th')
    const line = seedFromEvents(events.slice(0, i + 1))
    expect(w.findAll('[data-test=row-away] [data-test=r]').map((c) => Number(c.text()))).toEqual([
      line.totals.away.r,
    ])
    w.unmount()
  })

  it('ends with the final score', async () => {
    const { w, store } = await open()
    await w.get('[data-test=jump]').setValue('end')
    await flushPromises()
    expect(store.state?.score).toEqual(gameDTO.score)
    expect(store.status).toBe('final')
    expect(w.find('[data-test=final]').exists()).toBe(true)
    w.unmount()
  })

  it('restores ?seq= and ?speed=, paused', async () => {
    const { w, store } = await open('?seq=300&speed=5')
    expect(store.lastSeq).toBe(300)
    expect(w.get('[data-speed="5"]').attributes('aria-pressed')).toBe('true')
    expect(w.get('[data-test=play]').text()).toBe('Play')
    w.unmount()
  })

  it('keyboard: space plays and pauses, arrows step and jump half-innings', async () => {
    const { w, store } = await open('?seq=100')
    const key = (key: string, shiftKey = false) =>
      window.dispatchEvent(new KeyboardEvent('keydown', { key, shiftKey }))
    key('ArrowRight')
    await flushPromises()
    expect(store.lastSeq).toBe(101)
    key('ArrowLeft')
    key('ArrowLeft')
    await flushPromises()
    expect(store.lastSeq).toBe(99)
    key('ArrowRight', true)
    await flushPromises()
    const next = events.find(
      (e) =>
        e.seq > 99 &&
        `${e.simTime.inning}-${e.simTime.half}` !==
          `${events[98]!.simTime.inning}-${events[98]!.simTime.half}`,
    )!
    expect(store.lastSeq).toBe(next.seq)
    key(' ')
    await flushPromises()
    expect(w.get('[data-test=play]').text()).toBe('Pause')
    key(' ')
    await flushPromises()
    expect(w.get('[data-test=play]').text()).toBe('Play')
    w.unmount()
  })
})
