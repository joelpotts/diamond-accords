// useLineScore (E7.6): the REST line score as of its asOfSeq, plus the
// store's events after it. If the store doesn't continue right after the
// REST response (it lags, or a snapshot skipped ahead), the REST game is
// refetched (at most every 5 s) to close the gap.

import { computed, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import type { EngineEvent } from '@/types/events'
import type { GameDTO } from '@/types/api'
import { qk } from '@/api/queryClient'
import {
  applyEvent,
  cloneLineScore,
  emptyLineScore,
  fromApi,
  seedFromEvents,
  type LineScoreModel,
} from '@/game/lineScore'

export const LINE_SCORE_REFETCH_MS = 5000

export function useLineScore(
  game: () => GameDTO | undefined,
  events: () => readonly EngineEvent[],
): { model: () => LineScoreModel; needsRefetch: () => boolean } {
  const merged = computed(() => {
    const g = game()
    const evs = events()
    if (!g) {
      // No REST data yet: a whole game in the store is enough on its own.
      return { model: evs[0]?.seq === 1 ? seedFromEvents(evs) : emptyLineScore(), gap: false }
    }
    const m = cloneLineScore(fromApi(g))
    let prev = g.state
    let last = g.asOfSeq
    let gap = false
    for (const ev of evs) {
      if (ev.seq <= last) {
        prev = ev.state
        continue
      }
      if (ev.seq !== last + 1) {
        gap = true // the store doesn't continue where REST left off
        break
      }
      applyEvent(m, ev, prev)
      prev = ev.state
      last = ev.seq
    }
    return { model: m, gap }
  })
  return { model: () => merged.value.model, needsRefetch: () => merged.value.gap }
}

/** refetchGameOnGap refetches the REST game when useLineScore sees a gap, throttled. */
export function refetchGameOnGap(gameId: () => string, needsRefetch: () => boolean): void {
  const client = useQueryClient()
  let lastAt = 0
  watch(needsRefetch, (gap) => {
    const now = Date.now()
    if (!gap || now - lastAt < LINE_SCORE_REFETCH_MS) return
    lastAt = now
    void client.invalidateQueries({ queryKey: qk.game(gameId()) })
  })
}
