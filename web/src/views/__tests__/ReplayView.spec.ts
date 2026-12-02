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
// the recorded game's lineups, as GET /games/{id} has them
const lu = events[1]!.payload as unknown as Record<
  'away' | 'home',
  { entries: { playerId: string; displayName: string; shortName: string; position: string }[] }
>
const lineup = (side: 'away' | 'home') =>
  lu[side].entries.map((e, i) => ({
    player: { id: e.playerId, firstName: 'A', lastName: e.shortName, displayName: e.displayName },
    order: i + 1,
    pos: e.position,
    bats: 'R',
    throws: 'R',
    ratings: null,
  }))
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
  lineups: { away: lineup('away'), home: lineup('home') },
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
    expect(w.get('[data-test=progress]').text()).toMatch(new RegExp(`of ${events.length} ·`)),
  )
  return { w, store: useGameStore('FIXTURE-1') }
}

describe('ReplayView', () => {
  it('starts paused at the first event and plays at the chosen speed', async () => {
    const { w, store } = await open()
    expect(store.lastSeq).toBe(1)
    expect(w.get('[data-test=play]').text()).toBe('Play')
    vi.useFakeTimers()
    await w.get('[data-test=speed] [data-value="10"]').trigger('click')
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
    expect(w.get('[data-test=situation]').text()).toMatch(/Top\s*6th/)
    expect(w.get('[data-test=progress]').text()).toContain('Top 6th')
    const line = seedFromEvents(events.slice(0, i + 1))
    expect(Number(w.get('[data-test=line-score] [data-side=away] [data-test=runs]').text())).toBe(
      line.totals.away.r,
    )
    w.unmount()
  })

  it('ends with the final score', async () => {
    const { w, store } = await open()
    await w.get('[data-test=jump]').setValue('end')
    await flushPromises()
    expect(store.state?.score).toEqual(gameDTO.score)
    expect(store.status).toBe('final')
    // the box score is the whole game now, no longer "so far"
    await w.get('[aria-label=Section] [data-value=box]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test=box-totals]').text()).toMatch(/^Totals/)
    expect(w.find('[data-test=box-partial]').exists()).toBe(false)
    w.unmount()
  })

  it('restores ?seq= and ?speed=, paused', async () => {
    const { w, store } = await open('?seq=300&speed=5')
    expect(store.lastSeq).toBe(300)
    expect(w.get('[data-test=speed] [data-value="5"]').attributes('aria-pressed')).toBe('true')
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

  it('shows the game as of the replay position: the current play, the box score so far, the blocks', async () => {
    const { w } = await open('?seq=300&tab=box')
    const at = events.find((e) => e.seq === 300)!
    expect(w.get('[data-test=now]').text()).toContain('Play 300')
    expect(w.get('[data-test=box-partial]').text()).toBe('So far: up to the replay position.')
    expect(w.get('[data-test=box-totals]').text()).toMatch(/^So far/)
    expect(Number(w.findAll('[data-test=box-totals] td')[1]!.text())).toBe(at.state.score.away)
    const blocks = w.findAll('[data-test=halves] > span')
    expect(blocks.filter((b) => b.attributes('data-state') === 'current')).toHaveLength(1)
    const scored = new Set<string>()
    let prev = 0
    for (const e of events.filter((e) => e.seq <= 300)) {
      const t = e.state.score.away + e.state.score.home
      if (t > prev) scored.add(`${e.simTime.inning}-${e.simTime.half}`)
      prev = t
    }
    expect(w.findAll('[data-test=run-marker]')).toHaveLength(scored.size)
    w.unmount()
  })
})

describe("ReplayView: the cards' last season (E17.3)", () => {
  it("a replay of an old game shows the season before that game's", async () => {
    const base = fetch
    const row = (id: string, h: number, hr: number) => ({
      season: { id, name: `Season ${id.slice(1)}` },
      team: team('t_1', 'AWY'),
      batting: {
        g: 1,
        pa: 4,
        ab: 4,
        r: 0,
        h,
        d2b: 0,
        d3b: 0,
        hr,
        rbi: 0,
        bb: 0,
        so: 0,
        hbp: 0,
        sb: 0,
        cs: 0,
        avg: h / 4,
      },
    })
    vi.stubGlobal('fetch', async (u: string) => {
      const url = new URL(u, 'http://x')
      if (url.pathname.endsWith('/games/FIXTURE-1'))
        return new Response(JSON.stringify({ ...gameDTO, kind: 'season', seasonId: 'S2' }))
      if (url.pathname.includes('/players/'))
        return new Response(
          JSON.stringify({
            abilities: [],
            career: { seasons: [row('S1', 1, 1), row('S2', 2, 2), row('S3', 3, 3)] },
          }),
        )
      return base(u)
    })
    const { w } = await open()
    const card = w.get('[data-test=card-batter]')
    await vi.waitFor(() => expect(card.get('[data-test=season]').text()).toBe('.250 AVG · 1 HR'))
    expect(card.get('[data-test=last-label]').text()).toBe('Last season')
    expect(card.get('[data-test=last-label]').attributes('title')).toBe('Season 1')
    w.unmount()
  })
})
