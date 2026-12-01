import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import type { ComponentPublicInstance } from 'vue'
import LiveBoardView from '../LiveBoardView.vue'
import { createAppRouter } from '@/router'
import { AD_HOC_FINAL_TTL_MS } from '@/stores/liveBoardReducer'
import { EXPIRE_EVERY_MS } from '@/realtime/useLiveStream'
import { FakeEventSource } from '@/test/fakeEventSource'
import { noSeasons, queryPlugin } from '@/test/queryPlugin'
import { gameView, play, team } from '@/test/liveTiles'

let pinia: Pinia

beforeEach(() => {
  vi.stubGlobal('fetch', noSeasons) // GET /teams finds nothing: cards show abbreviations
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-04-01T19:50:00Z'))
  FakeEventSource.reset()
  vi.stubGlobal('EventSource', FakeEventSource)
  pinia = createPinia()
  setActivePinia(pinia)
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function mountView() {
  const tileUpdates: string[] = []
  // Any update inside a tile (its RouterLink renders the content) counts.
  const inTile = (c: ComponentPublicInstance | null): boolean =>
    !!c && ((c.$options.name ?? c.$options.__name) === 'GameTile' || inTile(c.$parent))
  const counter = {
    updated(this: ComponentPublicInstance) {
      if (inTile(this)) tileUpdates.push(this.$options.name ?? this.$options.__name ?? '?')
    },
  }
  const w = mount(LiveBoardView, {
    global: {
      plugins: [pinia, createAppRouter(createMemoryHistory()), queryPlugin()],
      mixins: [counter],
    },
  })
  return { w, es: FakeEventSource.latest(), tileUpdates }
}

const scheduled = (g: string) => gameView(g, { scheduledAt: '2026-04-01T19:00:00Z' })
const slot = {
  gameDay: 2,
  startsAt: '2026-04-01T20:00:00Z',
  games: [{ g: 'R2', away: team('BCN'), home: team('NYH') }],
}

describe('Live Board phases', () => {
  it('a finished round shows the finals and the countdown; the next round clears them', async () => {
    const { w, es, tileUpdates } = mountView()
    es.emit('snapshot', { games: [scheduled('R1a'), scheduled('R1b')], slot: null })
    es.emit('game_end', play('R1a', 11, { t: 'game_end' }))
    await flushPromises()
    expect(w.find('[data-test=finals-heading]').exists()).toBe(false) // R1b is live
    es.emit('game_end', play('R1b', 11, { t: 'game_end' }))
    await flushPromises()
    expect(w.get('#finals-heading').text()).toBe('Final scores')
    expect(w.findAll('[data-status=final]')).toHaveLength(2)
    expect(w.findAll('[data-test=box-score]')).toHaveLength(2)
    expect(w.find('[data-test=countdown]').exists()).toBe(false) // no slot yet

    es.emit('slot', slot)
    await flushPromises()
    expect(w.get('#next-up').text()).toBe('Game-day 2 starts in')
    expect(w.get('[data-test=remaining]').text()).toBe('10:00')
    // The countdown ticks; the tiles don't re-render.
    tileUpdates.length = 0
    vi.advanceTimersByTime(3000)
    await flushPromises()
    expect(w.get('[data-test=remaining]').text()).toBe('9:57')
    expect(tileUpdates).toEqual([])

    es.emit('game_start', play('R2', 1, { t: 'game_start' }))
    await flushPromises()
    expect(w.findAll('[data-game]').map((a) => a.attributes('data-game'))).toEqual(['R2'])
    expect(w.find('[data-test=countdown]').exists()).toBe(false)
    expect(w.find('[data-test=finals-heading]').exists()).toBe(false)
    w.unmount()
  })

  it('exhibition finals stay without a countdown, then age out to the empty state', async () => {
    const { w, es } = mountView()
    es.emit('snapshot', { games: [gameView('X1')], slot: null })
    es.emit('game_end', play('X1', 11, { t: 'game_end' }))
    await flushPromises()
    expect(w.find('[data-test=finals-heading]').exists()).toBe(true)
    expect(w.find('[data-test=countdown]').exists()).toBe(false)
    vi.advanceTimersByTime(AD_HOC_FINAL_TTL_MS + EXPIRE_EVERY_MS)
    await flushPromises()
    expect(w.find('[data-game]').exists()).toBe(false)
    expect(w.get('[data-test=empty]').text()).toContain('No games right now')
    w.unmount()
  })

  it('a slot with no finals shows only the countdown', async () => {
    const { w, es } = mountView()
    es.emit('snapshot', { games: [], slot })
    await flushPromises()
    expect(w.find('[data-test=countdown]').exists()).toBe(true)
    expect(w.find('[data-test=empty]').exists()).toBe(false)
    expect(w.find('[data-test=finals-heading]').exists()).toBe(false)
    w.unmount()
  })
})
