import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { getTeams } from '@/api/league'
import { qk } from '@/api/queryClient'

/**
 * useTeamNames maps team ids to full names ("OmniDyne Ironclads") from the
 * team list (GET /teams, cached for five minutes and shared with the other
 * pages that read it). The Live stream only carries abbreviations, so the
 * Live page looks names up here; `name(id, fallback)` returns the fallback
 * (the abbreviation) until the list arrives or for an unknown id.
 */
export function useTeamNames() {
  const teams = useQuery({ queryKey: qk.teams(), queryFn: getTeams, staleTime: 5 * 60_000 })
  const byId = computed(
    () => new Map((teams.data.value?.teams ?? []).map((t) => [t.id, `${t.city} ${t.name}`])),
  )
  return {
    name: (id: string | undefined, fallback: string) => (id && byId.value.get(id)) || fallback,
  }
}
