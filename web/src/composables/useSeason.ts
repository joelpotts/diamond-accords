// Which season the league pages show (E12.3). The default is the current
// season, chosen as the server does (store.DefaultSeason): the one running,
// else paused, else scheduled, else the newest. The choice lives in the
// ?season= query parameter, so a page can be shared and the back button
// works.

import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { useRoute, useRouter } from 'vue-router'
import { STALE, getSeasons } from '@/api/league'
import { qk } from '@/api/queryClient'
import type { SeasonDTO } from '@/types/api'

// A draft season (the seed command's exhibition one) comes last.
const rank: Record<string, number> = { running: 0, paused: 1, scheduled: 2, completed: 3, draft: 4 }

/** pickCurrentSeason is the season to show when none is asked for, or ''. */
export function pickCurrentSeason(seasons: readonly SeasonDTO[]): string {
  const sorted = [...seasons].sort(
    (a, b) =>
      (rank[a.status] ?? 4) - (rank[b.status] ?? 4) ||
      (b.startsAt ?? '').localeCompare(a.startsAt ?? '') ||
      b.id.localeCompare(a.id),
  )
  return sorted[0]?.id ?? ''
}

/** useCurrentSeason lists the seasons and picks the current one. */
export function useCurrentSeason() {
  const seasons = useQuery({
    queryKey: qk.seasons(),
    queryFn: getSeasons,
    staleTime: STALE.seasons,
  })
  const current = computed(() => pickCurrentSeason(seasons.data.value?.seasons ?? []))
  return { seasons, current }
}

/** useSeasonParam is the selected season (?season=, else the current one). */
export function useSeasonParam() {
  const route = useRoute()
  const router = useRouter()
  const { seasons, current } = useCurrentSeason()
  const selected = computed(() => {
    const q = route.query.season
    return typeof q === 'string' && q !== '' ? q : current.value
  })
  /** select switches season, keeping the page's other filters but the game-day (another season's). */
  function select(id: string): void {
    const { gameDay: _gameDay, ...rest } = route.query
    void router.replace({ query: { ...rest, season: id } })
  }
  return { seasons, selected, select }
}

/** setQuery replaces some query parameters (undefined removes one). */
export function useQueryParams() {
  const route = useRoute()
  const router = useRouter()
  function set(changes: Record<string, string | number | undefined>): void {
    const query: Record<string, string> = {}
    for (const [k, v] of Object.entries({ ...route.query, ...changes })) {
      if (v !== undefined && v !== null && v !== '') query[k] = String(v)
    }
    void router.replace({ query })
  }
  const param = (name: string) =>
    computed(() => {
      const v = route.query[name]
      return typeof v === 'string' ? v : ''
    })
  return { set, param }
}

/**
 * boardSeason is the season the Live Board's side panel shows (E12.2): the
 * current one, but never a draft (the seed command's exhibition season, all
 * there is before any season exists): null then, and the panel hides.
 */
export function boardSeason(seasons: readonly SeasonDTO[]): string | null {
  return pickCurrentSeason(seasons.filter((s) => s.status !== 'draft')) || null
}

/** useBoardSeason is boardSeason over the season list (null while loading). */
export function useBoardSeason() {
  const { seasons } = useCurrentSeason()
  return computed(() => boardSeason(seasons.data.value?.seasons ?? []))
}
