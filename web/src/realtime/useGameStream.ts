// useGameStream(gameId): one game's SSE stream (GET /api/v1/stream/games/{id},
// E5.4) feeding its game store, in order, with no duplicates, resuming
// after any gap.

import {
  computed,
  getCurrentInstance,
  onScopeDispose,
  shallowRef,
  toValue,
  watch,
  type MaybeRefOrGetter,
} from 'vue'
import { getActivePinia, type Pinia } from 'pinia'
import { createSseConnection, type SseConnection, type SseOptions, type SseParams } from './sse'
import { API_BASE } from '@/api/client'
import { disposeGameStore, useGameStore, type GameStore } from '@/stores/game'
import type { EngineEvent } from '@/types/events'
import type { GameStreamSnapshot } from '@/types/api'

/** The game stream's messages, by SSE event name. */
export interface GameStreamMessages {
  snapshot: GameStreamSnapshot
  play: EngineEvent
  game_start: EngineEvent
  game_end: EngineEvent
}

export interface GameStreamOptions extends Pick<
  SseOptions,
  'EventSource' | 'backoffMs' | 'logger'
> {
  /** Free the store when the stream stops (default true; replay keeps it). */
  disposeStore?: boolean
}

export function gameStreamUrl(gameId: string): string {
  return `${API_BASE}/stream/games/${encodeURIComponent(gameId)}`
}

/**
 * useGameStream opens the game's stream and applies its messages to the
 * game's store. Call it in a component's setup (or an effect scope); it
 * closes when that scope ends and switches streams when gameId changes.
 *
 * Resuming: a newly constructed EventSource can't set Last-Event-ID, so
 * resumes ask with ?lastEventId=<lastSeq>, which the server also accepts.
 * On a gap it reopens from lastSeq; if the same gap comes back twice in a
 * row it reopens without one, for a fresh snapshot.
 */
export function useGameStream(gameId: MaybeRefOrGetter<string>, opts: GameStreamOptions = {}) {
  const pinia =
    getActivePinia() ?? (getCurrentInstance()?.appContext.config.globalProperties.$pinia as Pinia)
  if (!pinia) throw new Error('useGameStream: no active Pinia')
  const log = opts.logger ?? console

  const store = shallowRef<GameStore>()
  const conn = shallowRef<SseConnection>()

  function start(id: string): void {
    const s = useGameStore(id, pinia)
    s.mode = 'live'
    let lastGapAt = -1

    const onEvent = (env: EngineEvent) => {
      if (s.applyEvent(env) !== 'gap') return
      if (s.lastSeq === lastGapAt) {
        log.warn(
          `game stream ${id}: the same gap after seq ${s.lastSeq} twice; reopening for a snapshot`,
        )
        lastGapAt = -1
        c.reopen({})
        return
      }
      lastGapAt = s.lastSeq
      c.reopen({ lastEventId: s.lastSeq })
    }

    const c = createSseConnection<GameStreamMessages>(
      gameStreamUrl(id),
      {
        snapshot: (snap, lastEventId) =>
          s.applySnapshot(snap, lastEventId === '' ? undefined : Number(lastEventId)),
        play: onEvent,
        game_start: onEvent,
        game_end: onEvent,
      },
      {
        ...opts,
        // The first connection, and the wrapper's retries, resume from what
        // the store has; with nothing yet the server sends a snapshot.
        params: (): SseParams => (s.lastSeq > 0 ? { lastEventId: s.lastSeq } : {}),
      },
    )
    store.value = s
    conn.value = c
  }

  function stop(): void {
    conn.value?.close()
    if (store.value && opts.disposeStore !== false) disposeGameStore(store.value, pinia)
    conn.value = undefined
    store.value = undefined
  }

  watch(
    () => toValue(gameId),
    (id) => {
      stop()
      if (id) start(id)
    },
    { immediate: true },
  )
  onScopeDispose(stop)

  return {
    store,
    status: computed(() => conn.value?.status.value ?? 'closed'),
  }
}
