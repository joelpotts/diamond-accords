// useLiveStream: the one Live stream (GET /api/v1/stream/live, E5.3) per
// tab, feeding the Live Board store. Browsers allow about six connections
// per host over HTTP/1.1, so every component shares this one: it opens with
// the first user and closes when the last one goes.

import { computed, effectScope, onScopeDispose, watch, type EffectScope } from 'vue'
import { createSseConnection, type SseConnection, type SseOptions } from './sse'
import { API_BASE } from '@/api/client'
import { useLiveBoardStore } from '@/stores/liveBoard'
import type { LiveStreamMessages } from '@/types/liveSummary'

export const LIVE_STREAM_URL = `${API_BASE}/stream/live`

/** how often old exhibition finals are checked for removal */
export const EXPIRE_EVERY_MS = 5000

let users = 0
let conn: SseConnection | null = null
let scope: EffectScope | null = null

/**
 * useLiveStream opens (or joins) the Live stream; call it in a component's
 * setup. Options only count for the call that opens it. The stream has no
 * resume: each reconnect starts with a snapshot, which rebuilds the board.
 */
export function useLiveStream(opts: Pick<SseOptions, 'EventSource' | 'backoffMs' | 'logger'> = {}) {
  const store = useLiveBoardStore()
  if (users++ === 0) {
    conn = createSseConnection<LiveStreamMessages>(
      LIVE_STREAM_URL,
      {
        snapshot: (data) => store.apply({ kind: 'snapshot', data }),
        play: (data) => store.apply({ kind: 'play', data }),
        game_start: (data) => store.apply({ kind: 'game_start', data }),
        game_end: (data) => store.apply({ kind: 'game_end', data }),
        slot: (data) => store.apply({ kind: 'slot', data }),
      },
      opts,
    )
    // Detached: it must outlive the component that happened to open it.
    scope = effectScope(true)
    const c = conn
    scope.run(() => {
      watch(c.status, (s) => (store.connection = s), { immediate: true, flush: 'sync' })
      // Exhibitions' finals never get cleared by a new round: age them out.
      const expiry = setInterval(() => store.expireFinals(), EXPIRE_EVERY_MS)
      onScopeDispose(() => clearInterval(expiry))
    })
  }
  onScopeDispose(() => {
    if (--users > 0) return
    conn?.close()
    scope?.stop()
    conn = scope = null
    store.connection = 'closed'
  })
  return { store, status: computed(() => store.connection) }
}

/** liveStreamUsers is how many components use the stream (tests). */
export function liveStreamUsers(): number {
  return users
}
