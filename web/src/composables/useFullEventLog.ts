// The whole event log of a live game (E12.5). After a snapshot the store
// holds only the last 50 events, so a chart that wants the whole game pages
// the rest in from GET /games/{id}/events (loadEvents, E7.8) and puts the
// store's newer events after it.

import { computed, shallowRef, watch } from 'vue'
import { loadEvents } from '@/replay/loadEvents'
import type { EngineEvent } from '@/types/events'

/**
 * useFullEventLog returns the loaded log followed by the store's events
 * newer than it. It loads when the store's first event isn't seq 1 and the
 * loaded log doesn't reach it (so a game watched from the start never
 * fetches), and again if the store later jumps ahead (a reconnect
 * snapshot). With `enabled` false (replay: the store holds what has been
 * played) it is just the store's events.
 */
export function useFullEventLog(
  gameId: () => string,
  storeEvents: () => readonly EngineEvent[],
  enabled: () => boolean,
) {
  const loaded = shallowRef<readonly EngineEvent[]>([])
  let loadedFor = ''
  let current: ReturnType<typeof loadEvents> | undefined

  watch(
    () => [gameId(), enabled(), storeEvents()[0]?.seq] as const,
    ([id, on, first]) => {
      if (id !== loadedFor) {
        current?.stop()
        current = undefined
        loaded.value = []
        loadedFor = id
      }
      if (!on || !id || first === undefined || first <= 1) return
      const reach = loaded.value[loaded.value.length - 1]?.seq ?? 0
      if (reach >= first - 1) return
      current?.stop()
      const log = loadEvents(id)
      current = log
      void log.finished.then(() => {
        if (current === log && log.done.value) loaded.value = log.events.value
      })
    },
    { immediate: true },
  )

  return computed<readonly EngineEvent[]>(() => {
    const live = storeEvents()
    const old = loaded.value
    if (!enabled() || old.length === 0) return live
    const reach = old[old.length - 1]!.seq
    return [...old, ...live.filter((e) => e.seq > reach)]
  })
}
