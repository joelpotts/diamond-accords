import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, type Router } from 'vue-router'
import LiveGameView from '../LiveGameView.vue'
import { createAppRouter } from '@/router'
import { FakeEventSource } from '@/test/fakeEventSource'
import { envelope } from '@/test/envelopes'
import type { BoxScoreDTO, GameDTO, LineupPlayerDTO, TeamBoxDTO } from '@/types/api'
import type { EngineEvent, Half } from '@/types/events'

// The redesigned Game page: the header panel, the play-by-play beside the
// box score or spray chart, choices in the URL, the matchup while live.

const team = (abbrev: string, city: string, name: string) => ({
  id: `t_${abbrev}`,
  abbrev,
  city,
  name,
  colors: ['#E8341C', '#ffffff'] as [string, string],
})
const ref = (id: string, last: string) => ({
  id,
  firstName: 'Ann',
  lastName: last,
  displayName: `Ann ${last}`,
})
const lp = (id: string, last: string, pos: string, order: number): LineupPlayerDTO => ({
  player: ref(id, last),
  order,
  pos,
  bats: 'R',
  throws: 'L',
  ratings: {
    batting: 60,
    power: 50,
    running: 40,
    pitching: pos === 'P' ? 70 : undefined,
    overall: 55,
  },
})
function gameDTO(status: GameDTO['status'], innings = 9): GameDTO {
  return {
    id: 'G1',
    kind: 'season',
    seasonId: 'S1',
    gameDay: 2,
    status,
    scheduledAt: null,
    startedAt: null,
    endedAt: null,
    engineVersion: 'x',
    schemaVersion: 1,
    hooks: [],
    away: team('SNK', 'Gulp City', 'Snackhawks'),
    home: team('NCK', 'Nacho Nation', 'Kings'),
    score: { away: 2, home: 1 },
    innings,
    lineScore: { away: [2], home: [1] },
    rhe: { away: { r: 2, h: 3, e: 0 }, home: { r: 1, h: 2, e: 1 } },
    decisions: null,
    state: null,
    partial: status !== 'final',
    asOfSeq: 5,
    lineups: {
      away: [lp('b1', 'Waffle', 'SS', 1), lp('p_a', 'Moth', 'P', 9)],
      home: [lp('b2', 'Tusk', 'CF', 1), lp('p_h', 'Brisket', 'P', 9)],
    },
  }
}

function ev(
  seq: number,
  type: EngineEvent['type'],
  imp: number,
  narration: string,
  half: Half,
  score: [number, number],
): EngineEvent {
  const e = envelope(seq, 'G1', type)
  return {
    ...e,
    type,
    importance: imp,
    narration,
    source: 'engine',
    simTime: { ...e.simTime, inning: 1, half },
    state: {
      ...e.state,
      inning: 1,
      half,
      balls: 2,
      strikes: 1,
      outs: 1,
      bases: ['b2', null, null],
      batterId: 'b2',
      pitcherId: 'p_a',
      pitchCount: 12,
      score: { away: score[0], home: score[1] },
    },
  } as EngineEvent
}
const EVENTS = [
  ev(1, 'inning_start', 1, 'Top of the 1st.', 'top', [0, 0]),
  ev(2, 'pitch', 0, 'Ball one.', 'top', [0, 0]),
  ev(3, 'home_run', 3, 'Waffle hits it out!', 'top', [2, 0]),
  ev(4, 'inning_start', 1, 'Bottom of the 1st.', 'bottom', [2, 0]),
  ev(5, 'hit', 1, 'Tusk singles, and a run scores.', 'bottom', [2, 1]),
]

const zero = {
  pa: 4,
  ab: 4,
  r: 0,
  h: 1,
  d2b: 0,
  d3b: 0,
  hr: 0,
  rbi: 0,
  bb: 0,
  so: 0,
  hbp: 0,
  sb: 0,
  cs: 0,
  sf: 0,
  sh: 0,
  lob: 0,
}
const box = (t: ReturnType<typeof team>, batter: string, pitcher: string): TeamBoxDTO => ({
  team: t,
  batting: [
    { player: ref(batter, batter), order: 1, pos: 'SS', ...zero, hr: batter === 'Waffle' ? 1 : 0 },
  ],
  pitching: [
    {
      player: ref(pitcher, pitcher),
      ip: '9.0',
      outs: 27,
      bf: 30,
      h: 5,
      r: 1,
      er: 1,
      bb: 1,
      so: 8,
      hbp: 0,
      hr: 0,
      pitches: 100,
      strikes: 70,
    },
  ],
  fielding: [],
  totals: { ...zero, e: 0 } as TeamBoxDTO['totals'],
})
const BOX: BoxScoreDTO = {
  gameId: 'G1',
  status: 'final',
  partial: false,
  asOfSeq: 5,
  teams: {
    away: box(team('SNK', 'Gulp City', 'Snackhawks'), 'Waffle', 'Moth'),
    home: box(team('NCK', 'Nacho Nation', 'Kings'), 'Tusk', 'Brisket'),
  },
  decisions: { w: ref('Moth', 'Moth'), l: ref('Brisket', 'Brisket') },
}

let router: Router
let calls: string[]
beforeEach(async () => {
  setActivePinia(createPinia())
  router = createAppRouter(createMemoryHistory())
  calls = []
  FakeEventSource.reset()
  vi.stubGlobal('EventSource', FakeEventSource)
})
afterEach(() => vi.unstubAllGlobals())

async function mountAt(path: string, status: GameDTO['status'], innings = 9) {
  vi.stubGlobal('fetch', async (u: string | URL | Request) => {
    const url = String(u)
    calls.push(url)
    if (url.endsWith('/games/G1')) return new Response(JSON.stringify(gameDTO(status, innings)))
    if (url.includes('/games/G1/boxscore')) return new Response(JSON.stringify(BOX))
    return new Response(JSON.stringify({ error: { code: 'not_found', message: 'x' } }), {
      status: 404,
    })
  })
  await router.push(path)
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const w = mount(LiveGameView, {
    props: { id: 'G1' },
    global: { plugins: [router, [VueQueryPlugin, { queryClient: client }]] },
    attachTo: document.body,
  })
  await flushPromises()
  FakeEventSource.latest().emit(
    'snapshot',
    { state: EVENTS[4]!.state, events: EVENTS, status: status === 'final' ? 'final' : 'live' },
    '5',
  )
  for (let i = 0; i < 5; i++) await flushPromises()
  return w
}

describe('LiveGameView (redesign)', () => {
  it('a final game: the matchup heading, status, decisions, replay link and line score', async () => {
    const w = await mountAt('/games/G1', 'final', 10)
    expect(w.get('h1').text()).toBe(
      'Gulp City Snackhawks at Nacho Nation Kings, final, 2 to 1 in 10 innings',
    )
    expect(w.get('[data-test=status]').text()).toBe('Final · 10 innings')
    expect(w.get('[data-test=game-day]').text()).toBe('Game-day 2')
    expect(w.get('[data-test=replay-link]').attributes('href')).toBe('/games/G1/replay')
    expect(w.get('[data-side=away]').attributes('data-leading')).toBe('true')
    expect(w.get('[data-side=home]').attributes('data-leading')).toBe('false')
    expect(w.get('[data-test=decisions]').text()).toMatch(
      /W\s*Ann Moth \(SNK\) · 9\.0 innings, 8 strikeouts\s*L\s*Ann Brisket \(NCK\)[\s\S]*HR\s*Waffle \(SNK\)/,
    )
    expect(w.get('[data-test=line-score]').text()).toMatch(
      /SNK\s*2\s*2\s*3\s*0\s*NCK\s*1\s*1\s*2\s*1/,
    )
    expect(w.find('[data-test=situation]').exists()).toBe(false)
    expect(w.find('[data-test=matchup]').exists()).toBe(false)
    expect(w.get('[data-test=back]').attributes('href')).toBe('/schedule')
    expect(w.text()).not.toMatch(/Iron Arm|Clause/)
    expect(calls.some((c) => c.includes('/admin/'))).toBe(false)
    w.unmount()
  })

  it('the play-by-play: key plays by default, all pitches in ?plays=all', async () => {
    const w = await mountAt('/games/G1', 'final')
    const kinds = () =>
      w.findAll('[data-test=feed-list] [data-seq]').map((li) => li.attributes('data-kind'))
    expect(kinds()).toEqual(['run', 'big'])
    expect(w.get('[data-half="1-top"] h3').text()).toBe('Top 1st · SNK')
    expect(w.get('[data-half="1-bottom"] [data-test=half-runs]').text()).toBe('1 run')
    await w.get('[data-test=feed] [data-value=all]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.plays).toBe('all')
    expect(kinds()).toEqual(['run', 'pitch', 'big', 'pitch', 'pitch'])
    w.unmount()
  })

  it('the box score and spray chart: ?tab=, and the team in ?box=', async () => {
    const w = await mountAt('/games/G1?tab=box', 'final')
    expect(w.get('[data-test=box-score]').text()).toContain('Ann Waffle')
    expect(w.get('[data-test=box-pitcher] [data-test=decision]').text()).toBe('W')
    await w.get('[data-test=box-score] [data-value=home]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.box).toBe('home')
    expect(w.get('[data-test=box-score]').text()).toContain('Ann Tusk')
    expect(w.get('[data-test=box-pitcher] [data-test=decision]').text()).toBe('L')

    await w.get('[aria-label=Section] [data-value=spray]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.tab).toBe('spray')
    expect(w.find('[data-test=spray-chart]').exists()).toBe(true)
    expect(w.find('[data-test=box-score]').exists()).toBe(false)
    w.unmount()
  })

  it('a live game: the situation, the batter and the pitcher', async () => {
    const w = await mountAt('/games/G1', 'in_progress')
    expect(w.get('[data-test=status]').text()).toBe('Live · Bot 1st')
    expect(w.find('[data-test=replay-link]').exists()).toBe(false)
    expect(w.get('[data-test=count]').text()).toBe('2-1')
    expect(w.get('[data-test=situation] [role=img]').attributes('aria-label')).toBe('1 out')
    expect(w.get('[data-test=card-batter] [data-test=name]').text()).toBe('Ann Tusk')
    expect(w.get('[data-test=card-batter] [data-test=meta]').text()).toBe(
      'Center field · Bats right · 1st in the order',
    )
    expect(w.get('[data-test=card-pitcher] [data-test=meta]').text()).toBe(
      'Pitcher · Throws left · 12 pitches',
    )
    expect(w.get('[data-current=true]').text()).toBe('1')
    w.unmount()
  })
})

describe('LiveGameView play-by-play: every inning, one at a time', () => {
  // Three innings; the stream's snapshot holds only the 3rd, so the page
  // loads the rest from GET /games/{id}/events.
  const at = (seq: number, inning: number, half: Half, text: string): EngineEvent => {
    const e = ev(seq, 'out', 1, text, half, [0, 0])
    return {
      ...e,
      simTime: { ...e.simTime, inning },
      state: { ...e.state, inning },
    } as EngineEvent
  }
  const ALL = [1, 2, 3].flatMap((inning, i) => [
    at(i * 2 + 1, inning, 'top', `Top ${inning} out.`),
    at(i * 2 + 2, inning, 'bottom', `Bottom ${inning} out.`),
  ])

  async function mountFull(path: string) {
    vi.stubGlobal('fetch', async (u: string | URL | Request) => {
      const url = String(u)
      if (url.endsWith('/games/G1')) return new Response(JSON.stringify(gameDTO('final', 3)))
      if (url.includes('/games/G1/events'))
        return new Response(
          JSON.stringify({
            gameId: 'G1',
            events: ALL,
            nextAfter: null,
            hasMore: false,
            gameStatus: 'final',
          }),
        )
      if (url.includes('/games/G1/boxscore')) return new Response(JSON.stringify(BOX))
      return new Response('{}', { status: 404 })
    })
    await router.push(path)
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const w = mount(LiveGameView, {
      props: { id: 'G1' },
      global: { plugins: [router, [VueQueryPlugin, { queryClient: client }]] },
      attachTo: document.body,
    })
    await flushPromises()
    FakeEventSource.latest().emit(
      'snapshot',
      { state: ALL[5]!.state, events: ALL.slice(4), status: 'final' },
      '6',
    )
    for (let i = 0; i < 8; i++) await flushPromises()
    return w
  }
  const halves = (w: Awaited<ReturnType<typeof mountFull>>) =>
    w.findAll('[data-test=feed-list] h3').map((h) => h.text())

  it('loads the earlier innings and opens on the latest', async () => {
    const w = await mountFull('/games/G1')
    expect(
      w.findAll('[data-test=inning-pager] [data-day]').map((b) => b.attributes('data-day')),
    ).toEqual(['1', '2', '3'])
    expect(w.get('[data-test=inning-pager] [aria-current=true]').attributes('data-day')).toBe('3')
    expect(halves(w)).toEqual(['Bottom 3rd · NCK', 'Top 3rd · SNK'])
    w.unmount()
  })

  it('picks an inning in ?inning=, steps with the arrows, and the latest clears it', async () => {
    const w = await mountFull('/games/G1')
    await w.get('[data-test=inning-pager] [data-day="1"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.inning).toBe('1')
    expect(halves(w)).toEqual(['Bottom 1st · NCK', 'Top 1st · SNK'])
    expect(w.get('[data-test=prev-inning]').attributes('disabled')).toBeDefined()
    await w.get('[data-test=next-inning]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.inning).toBe('2')
    await w.get('[data-test=next-inning]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.inning).toBeUndefined()
    expect(halves(w)).toEqual(['Bottom 3rd · NCK', 'Top 3rd · SNK'])
    w.unmount()
  })

  it('opens on the inning in the URL', async () => {
    const w = await mountFull('/games/G1?inning=2')
    expect(halves(w)).toEqual(['Bottom 2nd · NCK', 'Top 2nd · SNK'])
    w.unmount()
  })
})

describe('LiveGameView stream', () => {
  function mountView(id: string) {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    return mount(LiveGameView, {
      props: { id },
      global: { plugins: [router, [VueQueryPlugin, { queryClient: client }]] },
    })
  }

  it('an unknown game says so, and opens no stream', async () => {
    vi.stubGlobal(
      'fetch',
      async () =>
        new Response(JSON.stringify({ error: { code: 'not_found', message: 'x' } }), {
          status: 404,
        }),
    )
    await router.push('/games/nope')
    const w = mountView('nope')
    await vi.waitFor(() => expect(w.find('[data-test=not-found]').exists()).toBe(true))
    expect(w.get('h1').text()).toBe('Game not found')
    expect(FakeEventSource.instances.every((es) => es.closed)).toBe(true)
    w.unmount()
  })

  it('opens the game stream, titles the tab, and closes the stream on leaving', async () => {
    vi.stubGlobal('fetch', async (u: string | URL | Request) =>
      String(u).endsWith('/games/G1')
        ? new Response(JSON.stringify(gameDTO('in_progress')))
        : new Response('{}', { status: 404 }),
    )
    await router.push('/games/G1')
    const w = mountView('G1')
    await flushPromises()
    expect(FakeEventSource.latest().url).toBe('/api/v1/stream/games/G1')
    FakeEventSource.latest().emit(
      'snapshot',
      { state: EVENTS[4]!.state, events: EVENTS, status: 'live' },
      '5',
    )
    await vi.waitFor(() => expect(document.title).toBe('SNK 2 – NCK 1 · Bot 1st'))
    w.unmount()
    expect(FakeEventSource.latest().closed).toBe(true)
  })
})
