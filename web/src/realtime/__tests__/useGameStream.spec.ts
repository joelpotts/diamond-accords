import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia, type Pinia } from 'pinia'
import { useGameStream } from '../useGameStream'
import { FakeEventSource } from '@/test/fakeEventSource'
import { envelope } from '@/test/envelopes'

const logger = { warn: vi.fn<(...args: unknown[]) => void>() }
let pinia: Pinia

function mountStream(gameId: string | ReturnType<typeof ref<string>>) {
  let api!: ReturnType<typeof useGameStream>
  const Comp = defineComponent({
    setup() {
      api = useGameStream(gameId as string, { EventSource: FakeEventSource, logger })
      return () => h('div')
    },
  })
  const wrapper = mount(Comp, { global: { plugins: [pinia] } })
  return { wrapper, api, store: () => api.store.value! }
}

function send(...seqs: number[]) {
  const es = FakeEventSource.latest()
  for (const seq of seqs) es.emit('play', envelope(seq), String(seq))
}

beforeEach(() => {
  FakeEventSource.reset()
  logger.warn.mockReset()
  pinia = createPinia()
  setActivePinia(pinia)
})

describe('useGameStream', () => {
  it('opens the game stream and applies a snapshot, then events', () => {
    const { store } = mountStream('EX-1')
    expect(FakeEventSource.urls()).toEqual(['/api/v1/stream/games/EX-1'])
    const evs = [envelope(9, 'EX-1'), envelope(10, 'EX-1')]
    FakeEventSource.latest().emit(
      'snapshot',
      { state: evs[1]!.state, events: evs, status: 'live' },
      '10',
    )
    expect(store().lastSeq).toBe(10)
    send(11, 12)
    FakeEventSource.latest().emit('game_end', envelope(13, 'EX-1', 'game_end'), '13')
    expect(store().lastSeq).toBe(13)
    expect(store().status).toBe('final')
  })

  it('ignores duplicates', () => {
    const { store } = mountStream('G1')
    send(1, 2, 3, 2, 3, 4)
    expect(store().events.map((e) => e.seq)).toEqual([1, 2, 3, 4])
    expect(store().duplicatesIgnored).toBe(2)
  })

  it('reopens once from lastSeq on a gap, then catches up', () => {
    const { store } = mountStream('G1')
    send(1, 2, 5)
    expect(store().lastSeq).toBe(2)
    expect(FakeEventSource.urls()).toEqual([
      '/api/v1/stream/games/G1',
      '/api/v1/stream/games/G1?lastEventId=2',
    ])
    expect(FakeEventSource.instances[0]!.closed).toBe(true)
    send(3, 4, 5)
    expect(store().lastSeq).toBe(5)
    expect(store().events.map((e) => e.seq)).toEqual([1, 2, 3, 4, 5])
    expect(store().duplicatesIgnored).toBe(0)
  })

  it('falls back to a snapshot when the same gap repeats', () => {
    mountStream('G1')
    send(1, 2, 5) // reopen ?lastEventId=2
    send(6) // the same gap again
    expect(FakeEventSource.latest().url).toBe('/api/v1/stream/games/G1')
    expect(logger.warn).toHaveBeenCalledOnce()
  })

  it('a snapshot after events replaces the state', () => {
    const { store } = mountStream('G1')
    send(1, 2, 3)
    FakeEventSource.latest().emit(
      'snapshot',
      { state: null, events: [envelope(50)], status: 'live' },
      '50',
    )
    expect(store().lastSeq).toBe(50)
    expect(store().events).toHaveLength(1)
  })

  it("malformed data doesn't throw or change the store", () => {
    const { store } = mountStream('G1')
    send(1)
    expect(() => FakeEventSource.latest().emit('play', '{"seq": 2,')).not.toThrow()
    expect(store().lastSeq).toBe(1)
    expect(store().events).toHaveLength(1)
  })

  it('resumes from the store after the browser gives up', () => {
    vi.useFakeTimers()
    try {
      mountStream('G1')
      send(1, 2, 3)
      FakeEventSource.latest().fail(FakeEventSource.CLOSED)
      vi.advanceTimersByTime(1000)
      expect(FakeEventSource.latest().url).toBe('/api/v1/stream/games/G1?lastEventId=3')
    } finally {
      vi.useRealTimers()
    }
  })

  it('reflects the connection status', () => {
    const { api } = mountStream('G1')
    expect(api.status.value).toBe('connecting')
    FakeEventSource.latest().open()
    expect(api.status.value).toBe('open')
  })

  it('unmounting closes the stream and frees the store', () => {
    const { wrapper, api } = mountStream('G1')
    send(1, 2)
    wrapper.unmount()
    expect(FakeEventSource.latest().closed).toBe(true)
    expect(api.status.value).toBe('closed')
    expect(pinia.state.value['game:G1']).toBeUndefined()
  })

  it('switches streams when the id changes', async () => {
    const id = ref('A')
    const { store } = mountStream(id)
    send(1)
    id.value = 'B'
    await nextTick()
    expect(FakeEventSource.instances[0]!.closed).toBe(true)
    expect(FakeEventSource.latest().url).toBe('/api/v1/stream/games/B')
    expect(store().gameId).toBe('B')
    expect(store().lastSeq).toBe(0)
  })
})
