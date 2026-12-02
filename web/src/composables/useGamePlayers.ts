// The players of a game page (E7.5): its lineups from GET /games/{id}, by
// id, and a player's season line once the player endpoint exists (E12.6).

import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { apiGet } from '@/api/client'
import type { CareerDTO, GameDTO, LineupPlayerDTO } from '@/types/api'
import type { AbilitySummary } from '@/types/abilities'

export interface PlayerMeta extends LineupPlayerDTO {
  side: 'away' | 'home'
}

/** gamePlayers indexes a game's lineups by player id. */
export function gamePlayers(game: GameDTO | undefined): Map<string, PlayerMeta> {
  const out = new Map<string, PlayerMeta>()
  for (const side of ['away', 'home'] as const) {
    for (const p of game?.lineups?.[side] ?? []) out.set(p.player.id, { ...p, side })
  }
  return out
}

/** A player's season so far (E12.6 defines the full shape). */
export interface SeasonLine {
  avg?: number
  hr?: number
  era?: number
}

/**
 * SEASON_STATS_ENABLED switches on the season line from GET /players/{id}
 * (E12.6): its `season` object has `avg`, `hr` and `era` at the top (each
 * absent when the player has no line of that kind).
 */
export const SEASON_STATS_ENABLED = true

/**
 * What GET /players/{id} gives a game page's card: the season line, the
 * abilities, and the career the "Last season" box reads (E17.3,
 * game/lastSeason.ts).
 */
export interface PlayerDetailLite {
  season?: SeasonLine
  abilities?: AbilitySummary[]
  career?: CareerDTO
}

/**
 * usePlayerDetail asks GET /players/{id} (no retries) for the season line and
 * the abilities, one request for both. Undefined while switched off, or on
 * any error: the card simply leaves them out.
 */
export function usePlayerDetail(playerId: MaybeRefOrGetter<string | undefined>) {
  const q = useQuery({
    queryKey: computed(() => ['players', toValue(playerId) ?? '', 'season'] as const),
    queryFn: () =>
      apiGet<PlayerDetailLite>(`/players/${encodeURIComponent(toValue(playerId) ?? '')}`),
    enabled: computed(() => SEASON_STATS_ENABLED && !!toValue(playerId)),
    retry: false,
    staleTime: 5 * 60_000,
  })
  return computed(() => (q.isError.value ? undefined : q.data.value))
}
