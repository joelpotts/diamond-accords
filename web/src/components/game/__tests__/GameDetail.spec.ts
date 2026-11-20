import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, type Router } from 'vue-router'
import GameDetail from '../GameDetail.vue'
import LiveGameView from '@/views/LiveGameView.vue'
import { createAppRouter } from '@/router'
import { useGameStore } from '@/stores/game'
import { FakeEventSource } from '@/test/fakeEventSource'
import { envelope } from '@/test/envelopes'
import type { GameDTO, LineupPlayerDTO } from '@/types/api'
import type { EngineEvent } from '@/types/events'

const team = (abbrev: string) => ({
  id: `t_${abbrev}`,
  abbrev,
  city: 'City',
  name: abbrev,
  colors: ['#002D72', '#fff'] as [string, string],
})
const lineupPlayer = (id: string, last: string, pos: string, order: number): LineupPlayerDTO => ({
  player: { id, firstName: 'A', lastName: last, displayName: `A ${last}` },
  order,
  pos,
  bats: 'L',
  throws: 'R',
  ratings: {
    batting: 55,
    power: 50,
    running: 60,
    pitching: pos === 'P' ? 70 : undefined,
    overall: 55,
  },
})

function gameDTO(over: Partial<GameDTO> = {}): GameDTO {
  return {
    id: 'G1',
    kind: 'exhibition',
    seasonId: null,
    gameDay: null,
    status: 'in_progress',
    scheduledAt: '2026-04-01T19:00:00Z',
    startedAt: null,
    endedAt: null,
    engineVersion: 'x',
    schemaVersion: 1,
    hooks: [],
    away: team('BCN'),
    home: team('POR'),
    score: { away: 0, home: 0 },
    innings: 1,
    lineScore: { away: [], home: [] },
    rhe: { away: { r: 0, h: 0, e: 0 }, home: { r: 0, h: 0, e: 0 } },
    decisions: null,
    state: null,
    partial: true,
    asOfSeq: 0,
    lineups: {
      away: [lineupPlayer('b1', 'Rivera', 'CF', 1)],
      home: [lineupPlayer('p1', 'Okafor', 'P', 9)],
    },
    ...over,
  }
}

// Events of a game in progress: batter b1 against pitcher p1.
function liveEvents(): EngineEvent[] {
  return [1, 2, 3].map((seq) => {
    const e = envelope(seq)
    return {
      ...e,
      narration: `Play ${seq}.`,
      simTime: { inning: 1, half: 'top', pitchOfPA: 0 },
      state: {
        ...e.state,
        inning: 1,
        half: 'top',
        batterId: 'b1',
        pitcherId: 'p1',
        bases: ['b1', null, null],
        score: { away: 0, home: 0 },
        pitchCount: 7,
      },
    } as EngineEvent
  })
}

let pinia: Pinia
let router: Router
const fetchMock = vi.fn<typeof fetch>()

beforeEach(async () => {
  pinia = createPinia()
  setActivePinia(pinia)
  router = createAppRouter(createMemoryHistory())
  await router.push('/games/G1')
  fetchMock.mockReset()
  fetchMock.mockImplementation(
    async () =>
      new Response(JSON.stringify({ error: { code: 'not_found', message: 'x' } }), { status: 404 }),
  )
  vi.stubGlobal('fetch', fetchMock)
  FakeEventSource.reset()
  vi.stubGlobal('EventSource', FakeEventSource)
})
afterEach(() => vi.unstubAllGlobals())

function mountDetail(
  game: GameDTO,
  events: EngineEvent[],
  status: 'live' | 'scheduled' | 'final' = 'live',
) {
  const store = useGameStore('G1')
  store.applySnapshot(
    { state: events[events.length - 1]?.state ?? null, events, status },
    events.length,
  )
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const w = mount(GameDetail, {
    props: { store, game, mode: 'live' },
    global: { plugins: [pinia, router, [VueQueryPlugin, { queryClient: client }]] },
  })
  return { w, store }
}

describe('GameDetail', () => {
  it('shows a live game: scorebug, bases, cards, feed and line score', async () => {
    const { w } = mountDetail(gameDTO(), liveEvents())
    await flushPromises()
    expect(w.get('[data-test=scorebug]').attributes('aria-label')).toMatch(
      /^City BCN 0, City POR 0\. Top of the 1st/,
    )
    expect(w.get('[data-test=bases]').text()).toContain('1B Rivera')
    expect(w.get('[data-test=card-batter]').text()).toContain('A Rivera · CF · Bats L')
    expect(w.get('[data-test=card-pitcher] [data-test=pitches]').text()).toBe('Pitches 7')
    expect(w.findAll('[data-test=feed-list] [data-seq]')).toHaveLength(3)
    expect(w.find('[data-test=line-score]').exists()).toBe(true)
    // Never an admin request.
    expect(
      fetchMock.mock.calls.map(([u]) => String(u)).filter((u) => u.includes('/admin/')),
    ).toEqual([])
  })

  it('switches to the box score through ?tab=box, by click or arrow key', async () => {
    const { w } = mountDetail(gameDTO(), liveEvents())
    await w.get('[role=tab][aria-selected=false]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.tab).toBe('box')
    expect(w.find('#panel-box').exists()).toBe(true)
    await w.get('[role=tablist]').trigger('keydown', { key: 'ArrowLeft' })
    await flushPromises()
    expect(router.currentRoute.value.query.tab).toBe('line')
  })

  it('pregame shows the lineups', async () => {
    const { w } = mountDetail(gameDTO({ status: 'scheduled' }), [], 'scheduled')
    expect(w.get('[data-test=scorebug]').text()).toContain('Pregame')
    expect(w.get('[data-test=lineups]').text()).toContain('1. A Rivera · CF')
    expect(w.find('[data-test=feed]').exists()).toBe(false)
  })

  it('a final game opens on the box score, without bases or cards', async () => {
    const { w } = mountDetail(gameDTO({ status: 'final' }), liveEvents(), 'final')
    await flushPromises()
    expect(w.find('[data-test=final]').exists()).toBe(true)
    expect(w.find('#panel-box').exists()).toBe(true)
    expect(w.find('[data-test=bases]').exists()).toBe(false)
    expect(w.find('[data-test=card-batter]').exists()).toBe(false)
  })
})

describe('LiveGameView', () => {
  function mountView(id: string) {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return mount(LiveGameView, {
      props: { id },
      global: { plugins: [pinia, router, [VueQueryPlugin, { queryClient: client }]] },
    })
  }

  it('an unknown game says so, and opens no stream', async () => {
    const w = mountView('nope')
    await vi.waitFor(() => expect(w.find('[data-test=not-found]').exists()).toBe(true))
    expect(FakeEventSource.instances.every((es) => es.closed)).toBe(true)
    w.unmount()
  })

  it('opens the game stream, and closes it on leaving', async () => {
    fetchMock.mockImplementation(async (u) =>
      String(u).endsWith('/games/G1')
        ? new Response(JSON.stringify(gameDTO()))
        : new Response('{}', { status: 404 }),
    )
    const w = mountView('G1')
    await flushPromises()
    expect(FakeEventSource.latest().url).toBe('/api/v1/stream/games/G1')
    FakeEventSource.latest().emit(
      'snapshot',
      { state: liveEvents()[2]!.state, events: liveEvents(), status: 'live' },
      '3',
    )
    await vi.waitFor(() => expect(document.title).toBe('BCN 0 – POR 0 · Top 1st'))
    w.unmount()
    expect(FakeEventSource.latest().closed).toBe(true)
  })
})

describe('GameDetail spray chart (E12.5)', () => {
  // A ball in play with its outcome, as events seq..seq+2.
  const play = (seq: number, outcome: 'out' | 'hit'): EngineEvent[] => {
    const at = (n: number, type: EngineEvent['type'], payload: object) =>
      ({
        ...envelope(n),
        type,
        payload,
        simTime: { inning: 1, half: 'top', pitchOfPA: 0 },
      }) as unknown as EngineEvent
    return [
      at(seq, 'plate_appearance_start', { batterId: 'b1', pitcherId: 'p1', lineupSlot: 1 }),
      at(seq + 1, 'ball_in_play', {
        batterId: 'b1',
        pitcherId: 'p1',
        exitVelo: 90,
        launchAngle: 15,
        spray: -30,
        hitType: 'line_drive',
        quality: 'solid',
        zone: 'left_field',
        fielderId: 'p1',
      }),
      at(
        seq + 2,
        outcome === 'out' ? 'out' : 'hit',
        outcome === 'out' ? { kind: 'flyout' } : { kind: 'single' },
      ),
    ]
  }

  it('pages in the earlier log when the store holds only the tail, and keeps live events', async () => {
    const earlier = play(1, 'out')
    const tail = play(4, 'hit')
    const calls: string[] = []
    fetchMock.mockImplementation(async (u) => {
      calls.push(String(u))
      return String(u).includes('/games/G1/events')
        ? new Response(
            JSON.stringify({
              gameId: 'G1',
              events: [...earlier, ...tail],
              nextAfter: null,
              hasMore: false,
              gameStatus: 'in_progress',
            }),
          )
        : new Response('{}', { status: 404 })
    })
    const { w, store } = mountDetail(gameDTO(), tail)
    await vi.waitFor(() =>
      expect(w.findAll('[data-test=spray-point]').map((p) => p.attributes('data-outcome'))).toEqual(
        ['out', 'single'],
      ),
    )
    expect(calls.some((u) => u.includes('/games/G1/events'))).toBe(true)
    expect(calls.some((u) => u.includes('/admin/'))).toBe(false)
    // A new ball appears once its outcome arrives.
    store.applySnapshot({ state: tail[2]!.state, events: tail, status: 'live' }) // lastSeq 6
    for (const e of play(7, 'out')) expect(store.applyEvent(e)).toBe('applied')
    await flushPromises()
    expect(w.findAll('[data-test=spray-point]')).toHaveLength(3)
  })

  it('does not fetch when the store holds the game from the start', async () => {
    const { w } = mountDetail(gameDTO(), play(1, 'out'))
    await flushPromises()
    expect(w.findAll('[data-test=spray-point]')).toHaveLength(1)
    expect(fetchMock.mock.calls.some(([u]) => String(u).includes('/events'))).toBe(false)
  })

  it('in replay shows only what has been played', async () => {
    const store = useGameStore('G1')
    store.reset()
    store.mode = 'replay'
    for (const e of [...play(1, 'out'), ...play(4, 'hit')].slice(0, 5)) store.applyEvent(e)
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const w = mount(GameDetail, {
      props: { store, game: gameDTO(), mode: 'replay' },
      global: { plugins: [pinia, router, [VueQueryPlugin, { queryClient: client }]] },
    })
    await flushPromises()
    expect(w.findAll('[data-test=spray-point]').map((p) => p.attributes('data-outcome'))).toEqual([
      'out',
      'pending',
    ])
    expect(fetchMock.mock.calls.some(([u]) => String(u).includes('/events'))).toBe(false)
  })
})
