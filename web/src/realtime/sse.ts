// A thin wrapper around EventSource (plan §15.2): typed handlers per SSE
// event name, JSON parsing, a connection status, and a retry with backoff
// when the browser gives up.

import { readonly, shallowRef, type Ref } from 'vue'

export type SseStatus = 'connecting' | 'open' | 'reconnecting' | 'closed'

/** The part of EventSource the wrapper uses (FakeEventSource in tests). */
export interface EventSourceLike {
  readonly readyState: number
  onopen: ((e: Event) => void) | null
  onerror: ((e: Event) => void) | null
  addEventListener(type: string, fn: (e: MessageEvent<string>) => void): void
  close(): void
}

export type EventSourceCtor = new (url: string) => EventSourceLike

const CLOSED = 2 // EventSource.CLOSED

/** Handlers by event name; each gets the parsed data and the SSE id. */
export type SseHandlers<M> = { [K in keyof M]?: (data: M[K], lastEventId: string) => void }

export type SseParams = Record<string, string | number>

export interface SseOptions {
  /** default: the browser's EventSource */
  EventSource?: EventSourceCtor
  /**
   * Query parameters for each new connection the wrapper makes (the first,
   * and its retries), e.g. a resume point.
   */
  params?: () => SseParams
  /** waits before the wrapper's own retries; the last repeats */
  backoffMs?: readonly number[]
  logger?: Pick<Console, 'warn'>
}

export interface SseConnection {
  readonly status: Readonly<Ref<SseStatus>>
  /** messages skipped because their data wasn't JSON */
  readonly parseErrors: Readonly<Ref<number>>
  /** Stops for good: no more messages or reconnects. */
  close(): void
  /**
   * Replaces the connection with a new one now. params, when given, are
   * this connection's query parameters instead of opts.params().
   */
  reopen(params?: SseParams): void
}

export const DEFAULT_BACKOFF_MS = [1000, 2000, 5000, 10_000, 30_000] as const

/**
 * createSseConnection opens url and calls handlers[event] for each message.
 *
 * Status: `connecting` until the first open; `open`; `reconnecting` while
 * the browser retries by itself (an error with readyState CONNECTING) or
 * while the wrapper waits to retry after the browser gave up (readyState
 * CLOSED: 1 s, 2 s, 5 s, 10 s, then every 30 s); `closed` after close().
 */
export function createSseConnection<M>(
  url: string,
  handlers: SseHandlers<M>,
  opts: SseOptions = {},
): SseConnection {
  const Ctor = opts.EventSource ?? (globalThis.EventSource as unknown as EventSourceCtor)
  const backoff = opts.backoffMs ?? DEFAULT_BACKOFF_MS
  const log = opts.logger ?? console
  const status = shallowRef<SseStatus>('connecting')
  const parseErrors = shallowRef(0)

  let es: EventSourceLike | null = null
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let failures = 0
  let stopped = false

  function connect(params: SseParams): void {
    const source = new Ctor(withParams(url, params))
    es = source
    source.onopen = () => {
      if (es !== source) return
      failures = 0
      status.value = 'open'
    }
    source.onerror = () => {
      if (es !== source || stopped) return
      if (source.readyState === CLOSED) {
        // The browser won't retry (HTTP error, wrong content type): we do.
        source.close()
        es = null
        scheduleRetry()
      } else {
        status.value = 'reconnecting' // the browser retries by itself
      }
    }
    for (const name of Object.keys(handlers) as (keyof M & string)[]) {
      source.addEventListener(name, (e) => {
        if (es !== source) return
        let data: M[typeof name]
        try {
          data = JSON.parse(e.data) as M[typeof name]
        } catch {
          parseErrors.value++
          log.warn(`sse: ${url}: ${name} message is not JSON; skipped`, e.data)
          return
        }
        handlers[name]?.(data, e.lastEventId)
      })
    }
  }

  function scheduleRetry(): void {
    status.value = 'reconnecting'
    const wait = backoff[Math.min(failures, backoff.length - 1)] ?? 1000
    failures++
    retryTimer = setTimeout(() => connect(opts.params?.() ?? {}), wait)
  }

  function drop(): void {
    clearTimeout(retryTimer)
    es?.close()
    es = null
  }

  connect(opts.params?.() ?? {})

  return {
    status: readonly(status),
    parseErrors: readonly(parseErrors),
    close() {
      stopped = true
      drop()
      status.value = 'closed'
    },
    reopen(params) {
      if (stopped) return
      drop()
      failures = 0
      status.value = 'connecting'
      connect(params ?? opts.params?.() ?? {})
    },
  }
}

/** withParams appends query parameters to a (possibly relative) URL. */
export function withParams(url: string, params: SseParams): string {
  const qs = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) qs.set(k, String(v))
  const query = qs.toString()
  if (!query) return url
  return url + (url.includes('?') ? '&' : '?') + query
}
