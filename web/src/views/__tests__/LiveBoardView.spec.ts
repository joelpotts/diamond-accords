import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import LiveBoardView from '../LiveBoardView.vue'
import { createAppRouter } from '@/router'
import { FakeEventSource } from '@/test/fakeEventSource'
import { noSeasons, queryPlugin } from '@/test/queryPlugin'
import { gameView } from '@/test/liveTiles'

let pinia: Pinia

beforeEach(() => {
  vi.stubGlobal('fetch', noSeasons) // GET /teams finds nothing: cards show abbreviations
  FakeEventSource.reset()
  vi.stubGlobal('EventSource', FakeEventSource)
  pinia = createPinia()
  setActivePinia(pinia)
  return () => vi.unstubAllGlobals()
})

function mountView() {
  return mount(LiveBoardView, {
    global: { plugins: [pinia, createAppRouter(createMemoryHistory()), queryPlugin()] },
  })
}

describe('LiveBoardView', () => {
  it('opens the Live stream once and closes it on leaving', () => {
    const w = mountView()
    expect(FakeEventSource.urls()).toEqual(['/api/v1/stream/live'])
    w.unmount()
    expect(FakeEventSource.latest().closed).toBe(true)
  })

  it('shows loading, then the board', async () => {
    const w = mountView()
    expect(w.find('[data-test=loading]').exists()).toBe(true)
    FakeEventSource.latest().emit('snapshot', {
      games: [gameView('G1'), gameView('G2')],
      slot: null,
    })
    await flushPromises()
    expect(w.findAll('[data-game]')).toHaveLength(2)
    w.unmount()
  })

  it('summarises the games under the H1 and offers three sorts', async () => {
    const w = mountView()
    expect(w.get('[data-test=subtitle]').text()).toBe('Connecting to the live feed…')
    FakeEventSource.latest().emit('snapshot', {
      games: [gameView('G1'), gameView('G2'), gameView('G3', { status: 'final' })],
      slot: null,
    })
    await flushPromises()
    expect(w.get('h1').text()).toBe('Live')
    expect(w.get('[data-test=subtitle]').text()).toBe('3 games · 2 in progress · 1 final')
    expect(w.findAll('[data-test=sort] option').map((o) => o.text())).toEqual([
      'Schedule order',
      'Closest games first',
      'Latest inning first',
    ])
    w.unmount()
  })

  it('shows the empty state with links', async () => {
    const w = mountView()
    FakeEventSource.latest().emit('snapshot', { games: [], slot: null })
    await flushPromises()
    const empty = w.get('[data-test=empty]')
    expect(empty.text()).toContain('No games right now')
    expect(empty.findAll('a').map((a) => a.attributes('href'))).toEqual(['/admin', '/schedule'])
    w.unmount()
  })

  it('rebuilds from a new snapshot after a reconnect', async () => {
    const w = mountView()
    const es = FakeEventSource.latest()
    es.emit('snapshot', { games: [gameView('G1'), gameView('G2')], slot: null })
    es.fail(FakeEventSource.CONNECTING)
    es.open()
    es.emit('snapshot', { games: [gameView('G2'), gameView('G3')], slot: null })
    await flushPromises()
    expect(w.findAll('[data-game]').map((a) => a.attributes('data-game'))).toEqual(['G2', 'G3'])
    w.unmount()
  })
})
