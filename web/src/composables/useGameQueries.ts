// REST data for a game page (E6.7): its details (teams, lineups, line
// score) and its box score, cached by TanStack Query.

import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { apiGet } from '@/api/client'
import { qk } from '@/api/queryClient'
import type { BoxScoreDTO, GameDTO } from '@/types/api'

export function useGameQuery(gameId: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: computed(() => qk.game(toValue(gameId))),
    queryFn: () => apiGet<GameDTO>(`/games/${encodeURIComponent(toValue(gameId))}`),
    enabled: computed(() => toValue(gameId) !== ''),
  })
}

export function useBoxScoreQuery(
  gameId: MaybeRefOrGetter<string>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  return useQuery({
    queryKey: computed(() => qk.boxscore(toValue(gameId))),
    queryFn: () => apiGet<BoxScoreDTO>(`/games/${encodeURIComponent(toValue(gameId))}/boxscore`),
    enabled: computed(() => toValue(gameId) !== '' && toValue(enabled)),
  })
}
