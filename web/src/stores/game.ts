// One game's events and state (plan §15.2). The same store serves the
// live page (fed by useGameStream) and replay (fed by a client-side pacer,
// E7.8).

import { computed, ref, shallowReactive, shallowRef, type Ref } from 'vue'
import { defineStore, type Pinia } from 'pinia'
import type { EngineEvent, Half, StateSnapshot } from '@/types/events'
import type { GameStreamSnapshot, GameStreamStatus } from '@/types/api'

/** Events kept in memory; older ones are dropped (views keep aggregates). */
export const MAX_EVENTS = 1000

export type GameStatus = 'pregame' | 'live' | 'final' | 'failed' | 'aborted'
export type GameMode = 'live' | 'replay'
export type ApplyResult = 'applied' | 'duplicate' | 'gap'

const fromStreamStatus: Record<GameStreamStatus, GameStatus> = {
  scheduled: 'pregame',
  live: 'live',
  final: 'final',
  failed: 'failed',
  aborted: 'aborted',
}

function setupGameStore(gameId: string) {
  return () => {
    const lastSeq = ref(0)
    const state = shallowRef<StateSnapshot | null>(null)
    // Shallow: the array is reactive, the envelopes aren't (they never change).
    const events = shallowReactive<EngineEvent[]>([])
    const status = ref<GameStatus>('pregame')
    const mode = ref<GameMode>('live')
    const gapsDetected = ref(0)
    const duplicatesIgnored = ref(0)
    /** snapshots applied: views rebuild (and don't announce) when it changes */
    const snapshots = ref(0)

    function push(env: EngineEvent): void {
      events.push(env)
      if (events.length > MAX_EVENTS) events.splice(0, events.length - MAX_EVENTS)
    }

    /**
     * applySnapshot replaces everything: a snapshot is authoritative.
     * lastSeq is the snapshot's SSE id when given, else its latest event.
     */
    function applySnapshot(snap: GameStreamSnapshot, seq?: number): void {
      events.splice(0, events.length)
      for (const env of snap.events.slice(-MAX_EVENTS)) events.push(env)
      state.value = snap.state
      status.value = fromStreamStatus[snap.status] ?? 'live'
      const latest = snap.events.reduce((m, e) => Math.max(m, e.seq), 0)
      lastSeq.value = seq !== undefined && Number.isFinite(seq) ? seq : latest
      snapshots.value++
    }

    /**
     * applyEvent applies the next event in order. An event already seen is
     * a duplicate; one past the next means events were missed (a gap), and
     * it isn't applied: the caller resumes from lastSeq.
     */
    function applyEvent(env: EngineEvent): ApplyResult {
      if (env.seq <= lastSeq.value) {
        duplicatesIgnored.value++
        return 'duplicate'
      }
      if (env.seq > lastSeq.value + 1) {
        gapsDetected.value++
        return 'gap'
      }
      push(env)
      lastSeq.value = env.seq
      state.value = env.state
      if (env.type === 'game_end') status.value = 'final'
      else if (status.value === 'pregame') status.value = 'live'
      return 'applied'
    }

    function markFinal(): void {
      status.value = 'final'
    }

    function reset(): void {
      events.splice(0, events.length)
      lastSeq.value = 0
      state.value = null
      status.value = 'pregame'
      gapsDetected.value = 0
      duplicatesIgnored.value = 0
      snapshots.value++
    }

    const latest = computed(() => events[events.length - 1] ?? null)
    /** events grouped by half-inning, keyed "6-top", in order */
    const byInning = computed(() => {
      const out = new Map<string, EngineEvent[]>()
      for (const e of events) {
        const key = inningKey(e.simTime.inning, e.simTime.half)
        let list = out.get(key)
        if (!list) out.set(key, (list = []))
        list.push(e)
      }
      return out
    })
    const currentBatterId = computed(() => state.value?.batterId ?? null)
    const currentPitcherId = computed(() => state.value?.pitcherId ?? null)

    return {
      gameId: ref(gameId) as Readonly<Ref<string>>,
      lastSeq,
      state,
      events,
      status,
      mode,
      gapsDetected,
      duplicatesIgnored,
      snapshots,
      applySnapshot,
      applyEvent,
      markFinal,
      reset,
      latest,
      byInning,
      currentBatterId,
      currentPitcherId,
    }
  }
}

export function inningKey(inning: number, half: Half): string {
  return `${inning}-${half}`
}

const definitions = new Map<string, ReturnType<typeof defineGameStore>>()

function defineGameStore(gameId: string) {
  return defineStore(`game:${gameId}`, setupGameStore(gameId))
}

/** useGameStore returns the store of one game (Pinia id `game:<id>`). */
export function useGameStore(gameId: string, pinia?: Pinia) {
  let use = definitions.get(gameId)
  if (!use) definitions.set(gameId, (use = defineGameStore(gameId)))
  return use(pinia)
}

export type GameStore = ReturnType<typeof useGameStore>

/** disposeGameStore frees a game's store and its events. */
export function disposeGameStore(store: GameStore, pinia: Pinia): void {
  const id = store.$id
  store.$dispose()
  delete pinia.state.value[id]
  definitions.delete(id.slice('game:'.length))
}
