import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createSseConnection, withParams } from '../sse'
import { FakeEventSource } from '@/test/fakeEventSource'

interface Msgs {
  ping: { n: number }
  other: string
}

const quiet = { warn: vi.fn<(...args: unknown[]) => void>() }

function connect(handlers = {}, opts = {}) {
  return createSseConnection<Msgs>('/api/v1/stream/x', handlers, {
    EventSource: FakeEventSource,
    logger: quiet,
    ...opts,
  })
}

beforeEach(() => {
  FakeEventSource.reset()
  quiet.warn.mockReset()
})
afterEach(() => {
  vi.useRealTimers()
})

describe('createSseConnection', () => {
  it('parses JSON and passes the SSE id', () => {
    const ping = vi.fn<(data: Msgs['ping'], id: string) => void>()
    connect({ ping })
    FakeEventSource.latest().emit('ping', { n: 7 }, '42')
    expect(ping).toHaveBeenCalledWith({ n: 7 }, '42')
  })

  it('skips and counts data that is not JSON', () => {
    const ping = vi.fn<(data: Msgs['ping'], id: string) => void>()
    const c = connect({ ping })
    expect(() => FakeEventSource.latest().emit('ping', '{not json')).not.toThrow()
    expect(ping).not.toHaveBeenCalled()
    expect(c.parseErrors.value).toBe(1)
    expect(quiet.warn).toHaveBeenCalledOnce()
  })

  it('maps connecting → open → reconnecting → open', () => {
    const c = connect()
    const es = FakeEventSource.latest()
    expect(c.status.value).toBe('connecting')
    es.open()
    expect(c.status.value).toBe('open')
    es.fail(FakeEventSource.CONNECTING) // the browser retries by itself
    expect(c.status.value).toBe('reconnecting')
    es.open()
    expect(c.status.value).toBe('open')
    expect(FakeEventSource.instances).toHaveLength(1)
  })

  it('retries with backoff when the browser gives up', () => {
    vi.useFakeTimers()
    const c = connect({}, { backoffMs: [1000, 2000, 5000] })
    const waits: number[] = []
    for (let i = 0; i < 4; i++) {
      const before = FakeEventSource.instances.length
      FakeEventSource.latest().fail(FakeEventSource.CLOSED)
      expect(c.status.value).toBe('reconnecting')
      let waited = 0
      while (FakeEventSource.instances.length === before) {
        vi.advanceTimersByTime(100)
        waited += 100
      }
      waits.push(waited)
    }
    expect(waits).toEqual([1000, 2000, 5000, 5000])
    // A successful open resets the backoff.
    FakeEventSource.latest().open()
    FakeEventSource.latest().fail(FakeEventSource.CLOSED)
    vi.advanceTimersByTime(1000)
    expect(FakeEventSource.instances).toHaveLength(6)
  })

  it('close stops everything, including a pending retry', () => {
    vi.useFakeTimers()
    const ping = vi.fn<(data: Msgs['ping'], id: string) => void>()
    const c = connect({ ping })
    const es = FakeEventSource.latest()
    es.fail(FakeEventSource.CLOSED)
    c.close()
    expect(c.status.value).toBe('closed')
    vi.advanceTimersByTime(60_000)
    expect(FakeEventSource.instances).toHaveLength(1)
    c.reopen()
    expect(FakeEventSource.instances).toHaveLength(1)
    expect(es.closed).toBe(true)
  })

  it('reopen replaces the connection with the given params', () => {
    const ping = vi.fn<(data: Msgs['ping'], id: string) => void>()
    const c = connect({ ping }, { params: () => ({ lastEventId: 3 }) })
    expect(FakeEventSource.latest().url).toBe('/api/v1/stream/x?lastEventId=3')
    const first = FakeEventSource.latest()
    c.reopen({ lastEventId: 9 })
    expect(first.closed).toBe(true)
    expect(FakeEventSource.latest().url).toBe('/api/v1/stream/x?lastEventId=9')
    expect(c.status.value).toBe('connecting')
    c.reopen({})
    expect(FakeEventSource.latest().url).toBe('/api/v1/stream/x')
  })

  it('ignores a replaced connection', () => {
    const ping = vi.fn<(data: Msgs['ping'], id: string) => void>()
    const c = connect({ ping })
    const old = FakeEventSource.latest()
    c.reopen()
    old.readyState = FakeEventSource.OPEN
    old.closed = false // pretend a late message slipped through
    old.emit('ping', { n: 1 })
    old.open()
    expect(ping).not.toHaveBeenCalled()
    expect(c.status.value).toBe('connecting')
  })
})

describe('withParams', () => {
  it('appends to URLs with and without a query', () => {
    expect(withParams('/a', {})).toBe('/a')
    expect(withParams('/a', { x: 1 })).toBe('/a?x=1')
    expect(withParams('/a?y=2', { x: 'b c' })).toBe('/a?y=2&x=b+c')
  })
})
