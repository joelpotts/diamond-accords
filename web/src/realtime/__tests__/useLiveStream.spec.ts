import { beforeEach, describe, expect, it } from 'vitest'
import { defineComponent, h, isReactive } from 'vue'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { LIVE_STREAM_URL, liveStreamUsers, useLiveStream } from '../useLiveStream'
import { useLiveBoardStore, useTile } from '@/stores/liveBoard'
import { FakeEventSource } from '@/test/fakeEventSource'
import type { LiveGameView, LiveSummary } from '@/types/liveSummary'

let pinia: Pinia

const User = defineComponent({
  setup() {
    useLiveStream({ EventSource: FakeEventSource })
    return () => h('div')
  },
})

function view(g: string, lastSeq: number): LiveGameView {
  return {
    g,
    status: 'live',
    away: { id: 'a', abbrev: 'A', colors: ['#000', '#fff'] },
    home: { id: 'h', abbrev: 'H', colors: ['#000', '#fff'] },
    s: { inn: 1, half: 'T', b: 0, st: 0, o: 0, bases: [0, 0, 0], score: [0, 0], bat: '', pit: '' },
    lastSeq,
    lines: [],
  }
}

const play = (g: string, seq: number, imp = 0): LiveSummary => ({
  ...view(g, 0),
  g,
  seq,
  t: 'pitch',
  imp,
  txt: `${seq}`,
})

beforeEach(() => {
  FakeEventSource.reset()
  pinia = createPinia()
  setActivePinia(pinia)
})

describe('useLiveStream', () => {
  it('shares one EventSource between components and closes it after the last', () => {
    const a = mount(User, { global: { plugins: [pinia] } })
    const b = mount(User, { global: { plugins: [pinia] } })
    expect(FakeEventSource.urls()).toEqual([LIVE_STREAM_URL])
    expect(liveStreamUsers()).toBe(2)
    a.unmount()
    expect(FakeEventSource.latest().closed).toBe(false)
    expect(useLiveBoardStore().connection).toBe('connecting')
    b.unmount()
    expect(FakeEventSource.latest().closed).toBe(true)
    expect(liveStreamUsers()).toBe(0)
    expect(useLiveBoardStore().connection).toBe('closed')
    // A new user opens a new stream.
    mount(User, { global: { plugins: [pinia] } }).unmount()
    expect(FakeEventSource.instances).toHaveLength(2)
  })

  it('feeds the store and its connection status', () => {
    const w = mount(User, { global: { plugins: [pinia] } })
    const store = useLiveBoardStore()
    const es = FakeEventSource.latest()
    es.open()
    expect(store.connection).toBe('open')
    es.emit('snapshot', { games: [view('G1', 0), view('G2', 0)], slot: null })
    es.emit('play', play('G1', 1, 2))
    es.emit('game_start', { ...play('G3', 1), t: 'game_start' })
    es.emit('game_end', { ...play('G2', 1), t: 'game_end' })
    es.emit('slot', { startsAt: '2026-04-01T20:00:00Z', games: [] })
    expect(store.order).toEqual(['G1', 'G2', 'G3'])
    expect(store.tiles.get('G1')!.lastSeq).toBe(1)
    expect(store.tiles.get('G2')!.status).toBe('final')
    expect(store.bigPlays).toHaveLength(1)
    expect(store.nextSlot?.startsAt).toBe('2026-04-01T20:00:00Z')
    es.fail(FakeEventSource.CONNECTING)
    expect(store.connection).toBe('reconnecting')
    w.unmount()
  })

  it('useTile follows one tile, reactively and by identity', () => {
    let tile!: ReturnType<typeof useTile>
    const Tile = defineComponent({
      setup() {
        useLiveStream({ EventSource: FakeEventSource })
        tile = useTile('G1')
        return () => h('span', tile.value ? `${tile.value.lastSeq}` : '-')
      },
    })
    const w = mount(Tile, { global: { plugins: [pinia] } })
    const es = FakeEventSource.latest()
    es.emit('snapshot', { games: [view('G1', 0)], slot: null })
    const first = tile.value
    expect(isReactive(first)).toBe(true)
    es.emit('play', play('G1', 1))
    expect(tile.value).toBe(first)
    expect(tile.value!.lastSeq).toBe(1)
    w.unmount()
  })
})
