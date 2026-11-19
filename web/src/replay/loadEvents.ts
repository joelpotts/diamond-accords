// The stored event log for replay (E7.8): paged from GET /games/{id}/events
// until exhausted. The first page is there quickly; the rest follow in the
// background.

import { ref, shallowRef } from 'vue'
import { apiGet } from '@/api/client'
import type { EngineEvent } from '@/types/events'
import type { GameStatus } from '@/types/api'

export interface EventsPage {
  gameId: string
  events: EngineEvent[]
  nextAfter: number | null
  hasMore: boolean
  gameStatus: GameStatus
}

export const PAGE_SIZE = 500

export function loadEvents(gameId: string, opts: { pageSize?: number; onPage?: () => void } = {}) {
  const events = shallowRef<EngineEvent[]>([])
  const done = ref(false)
  const error = ref<unknown>(null)
  const status = ref<GameStatus | null>(null)
  let stopped = false

  async function run(): Promise<void> {
    let after = 0
    try {
      for (;;) {
        const page = await apiGet<EventsPage>(`/games/${encodeURIComponent(gameId)}/events`, {
          after,
          limit: opts.pageSize ?? PAGE_SIZE,
        })
        if (stopped) return
        status.value = page.gameStatus
        if (page.events.length) events.value = [...events.value, ...page.events]
        opts.onPage?.()
        if (!page.hasMore || page.nextAfter === null) break
        after = page.nextAfter
      }
      done.value = true
      opts.onPage?.()
    } catch (err) {
      if (!stopped) error.value = err
    }
  }
  const finished = run()

  return {
    events,
    done,
    error,
    status,
    finished,
    stop: () => {
      stopped = true
    },
  }
}
