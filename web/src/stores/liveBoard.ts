// The Live Board's state (plan §15.2–15.3): every game's tile, the big-plays
// ticker and the next slot, fed by the one Live stream (useLiveStream).

import { computed, reactive, ref, toRefs, toValue, type MaybeRefOrGetter } from 'vue'
import { defineStore } from 'pinia'
import {
  boardPhase,
  expireFinals as expire,
  newBoardState,
  reduce,
  type LiveBoardState,
  type LiveMessage,
} from './liveBoardReducer'
import type { SseStatus } from '@/realtime/sse'

export const useLiveBoardStore = defineStore('liveBoard', () => {
  const board = reactive(newBoardState()) as LiveBoardState
  const connection = ref<SseStatus>('closed')
  /**
   * when the latest game_end arrived (ms since the epoch), or null: the
   * side panel refetches standings on it (E12.2) instead of polling
   */
  const lastGameEndAt = ref<number | null>(null)

  /** apply runs one Live stream message through the reducer. */
  function apply(msg: LiveMessage): void {
    if (msg.kind === 'play' || msg.kind === 'game_end') {
      if (!board.tiles.has(msg.data.g))
        console.warn(`live board: ${msg.kind} for unknown game ${msg.data.g}; held`)
    }
    reduce(board, msg)
    if (msg.kind === 'game_end') lastGameEndAt.value = Date.now()
  }

  /** expireFinals drops old exhibition finals (useLiveStream calls it on a timer). */
  function expireFinals(now: number = Date.now()): void {
    expire(board, now)
  }

  /** live, between_rounds or idle; changes only when statuses or the slot do */
  const phase = computed(() => boardPhase(board))

  function reset(): void {
    Object.assign(board, newBoardState())
  }

  const { tiles, order, bigPlays, nextSlot, snapshotAt, staleIgnored } = toRefs(board)
  return {
    tiles,
    order,
    bigPlays,
    nextSlot,
    snapshotAt,
    staleIgnored,
    connection,
    lastGameEndAt,
    phase,
    apply,
    expireFinals,
    reset,
  }
})

/**
 * useTile reads one tile. A tile component should use this rather than the
 * whole map, so an event re-renders only its own tile.
 */
export function useTile(gameId: MaybeRefOrGetter<string>) {
  const store = useLiveBoardStore()
  return computed(() => store.tiles.get(toValue(gameId)))
}
