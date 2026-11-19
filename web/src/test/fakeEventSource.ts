// A stand-in for the browser's EventSource in tests: the test drives it
// (open, emit, fail) and inspects what was constructed.

import type { EventSourceLike } from '@/realtime/sse'

type Listener = (e: MessageEvent<string>) => void

export class FakeEventSource implements EventSourceLike {
  static readonly CONNECTING = 0
  static readonly OPEN = 1
  static readonly CLOSED = 2

  /** every instance constructed since the last reset, oldest first */
  static instances: FakeEventSource[] = []

  static reset(): void {
    FakeEventSource.instances = []
  }

  /** the newest instance */
  static latest(): FakeEventSource {
    const es = FakeEventSource.instances[FakeEventSource.instances.length - 1]
    if (!es) throw new Error('no EventSource was constructed')
    return es
  }

  /** the URLs constructed, oldest first */
  static urls(): string[] {
    return FakeEventSource.instances.map((es) => es.url)
  }

  readonly url: string
  readyState = FakeEventSource.CONNECTING
  closed = false
  onopen: ((e: Event) => void) | null = null
  onerror: ((e: Event) => void) | null = null
  private listeners = new Map<string, Set<Listener>>()

  constructor(url: string | URL) {
    this.url = String(url)
    FakeEventSource.instances.push(this)
  }

  addEventListener(type: string, fn: Listener): void {
    let set = this.listeners.get(type)
    if (!set) this.listeners.set(type, (set = new Set()))
    set.add(fn)
  }

  removeEventListener(type: string, fn: Listener): void {
    this.listeners.get(type)?.delete(fn)
  }

  close(): void {
    this.readyState = FakeEventSource.CLOSED
    this.closed = true
  }

  /** The connection opens. */
  open(): void {
    this.readyState = FakeEventSource.OPEN
    this.onopen?.(new Event('open'))
  }

  /**
   * A message arrives. Objects are sent as JSON; a string is sent as is
   * (to send malformed data). Ignored once closed, like the real thing.
   */
  emit(event: string, data: unknown, id = ''): void {
    if (this.closed) return
    const text = typeof data === 'string' ? data : JSON.stringify(data)
    const e = new MessageEvent<string>(event, { data: text, lastEventId: id })
    this.listeners.get(event)?.forEach((fn) => fn(e))
  }

  /**
   * The connection fails. CONNECTING: the browser will retry by itself;
   * CLOSED: it gave up (an HTTP error or the wrong content type).
   */
  fail(readyState: number = FakeEventSource.CONNECTING): void {
    this.readyState = readyState
    this.onerror?.(new Event('error'))
  }
}
