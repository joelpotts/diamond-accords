// Data wiring for the game page (E7.5, E7.6, E7.9).

import { computed, onScopeDispose, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { qk } from '@/api/queryClient'
import type { EngineEvent } from '@/types/events'
import type { BoxScoreDTO } from '@/types/api'
import { tallyGame, type BatterToday, type PitcherToday, type Tally } from '@/game/tally'

export const BOX_REFRESH_MS = 10_000

/**
 * refreshOnHalfEnd invalidates the box score after each inning_end, and
 * the box score and game after game_end, never more often than every 10 s
 * (a later one waits and runs then).
 */
export function refreshOnHalfEnd(gameId: () => string, latest: () => EngineEvent | null): void {
  const client = useQueryClient()
  let lastAt = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  const run = (withGame: boolean) => {
    lastAt = Date.now()
    void client.invalidateQueries({ queryKey: qk.boxscore(gameId()) })
    if (withGame) void client.invalidateQueries({ queryKey: qk.game(gameId()), exact: true })
  }
  watch(
    () => latest()?.seq,
    () => {
      const ev = latest()
      if (!ev || (ev.type !== 'inning_end' && ev.type !== 'game_end')) return
      const end = ev.type === 'game_end'
      const wait = lastAt + BOX_REFRESH_MS - Date.now()
      clearTimeout(timer)
      if (wait <= 0) run(end)
      else timer = setTimeout(() => run(end), wait)
    },
  )
  onScopeDispose(() => clearTimeout(timer))
}

/**
 * useTodayLines gives today's lines for the cards: tallied from the events
 * when the store holds the whole game (from seq 1), else from the REST box
 * score (a viewer who joined late has only the last 50 events).
 */
export function useTodayLines(
  events: () => readonly EngineEvent[],
  box: () => BoxScoreDTO | undefined,
) {
  const tally = computed<Tally | null>(() => {
    const evs = events()
    if (evs[0]?.seq === 1) return tallyGame(evs)
    const b = box()
    if (!b) return null
    const t: Tally = { batters: new Map(), pitchers: new Map(), errors: new Map() }
    for (const team of [b.teams.away, b.teams.home]) {
      for (const l of team.batting) {
        t.batters.set(l.player.id, {
          pa: l.pa,
          ab: l.ab,
          r: l.r,
          h: l.h,
          d2b: l.d2b,
          d3b: l.d3b,
          hr: l.hr,
          rbi: l.rbi,
          bb: l.bb,
          so: l.so,
          hbp: l.hbp,
          sb: l.sb,
        } satisfies BatterToday)
      }
      for (const p of team.pitching) {
        t.pitchers.set(p.player.id, {
          outs: p.outs,
          h: p.h,
          r: p.r,
          er: p.er,
          bb: p.bb,
          so: p.so,
          hr: p.hr,
          pitches: p.pitches,
        } satisfies PitcherToday)
      }
      for (const f of team.fielding) if (f.e) t.errors.set(f.player.id, f.e)
    }
    return t
  })
  return {
    source: computed(() => (events()[0]?.seq === 1 ? 'events' : 'boxscore')),
    batter: (id: string | undefined) => (id ? tally.value?.batters.get(id) : undefined),
    pitcher: (id: string | undefined) => (id ? tally.value?.pitchers.get(id) : undefined),
  }
}
