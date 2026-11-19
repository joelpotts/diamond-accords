<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getStandings } from '@/api/league'
import { qk } from '@/api/queryClient'
import { useLiveBoardStore } from '@/stores/liveBoard'

defineOptions({ name: 'StandingsSnippet' })

// The Live Board's standings (E12.2): one compact table per division, as
// the server orders them. On small screens tabs show one division at a
// time. A team playing now gets a "live" dot.
const props = defineProps<{ season: string }>()

const standings = useQuery({
  queryKey: computed(() => qk.standings(props.season)),
  queryFn: () => getStandings(props.season),
  staleTime: STALE.standings,
})
const divisions = computed(() =>
  (standings.data.value?.leagues ?? []).flatMap((l) =>
    l.divisions.map((d) => ({ key: `${l.name} / ${d.name}`, league: l.name, ...d })),
  ),
)
const picked = ref('')
const shown = computed(() =>
  divisions.value.some((d) => d.key === picked.value) ? picked.value : divisions.value[0]?.key,
)

// The teams in a live game. It reads only each tile's status and teams, so
// it changes on game_start and game_end, never on a play.
const store = useLiveBoardStore()
const liveTeams = computed(() => {
  const out = new Set<string>()
  for (const id of store.order) {
    const t = store.tiles.get(id)
    if (t && t.status === 'live') {
      if (t.away) out.add(t.away.id)
      if (t.home) out.add(t.home.id)
    }
  }
  return out
})

const gb = (s: string) => (s === '-' ? '–' : s)
</script>

<template>
  <section
    class="space-y-2"
    aria-labelledby="standings-snippet-heading"
    data-test="standings-snippet"
  >
    <div class="flex items-baseline justify-between">
      <h2 id="standings-snippet-heading" class="font-semibold">Standings</h2>
      <RouterLink
        :to="{ name: 'standings', query: { season } }"
        class="text-sm font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
        >Full standings</RouterLink
      >
    </div>

    <p v-if="standings.isLoading.value" class="text-sm text-slate-500" data-test="loading">
      Loading standings…
    </p>
    <p v-else-if="standings.isError.value" class="text-sm text-slate-500" data-test="error">
      Standings unavailable.
      <button
        type="button"
        class="underline underline-offset-2"
        data-test="retry"
        @click="standings.refetch()"
      >
        Retry
      </button>
    </p>
    <template v-else>
      <div
        v-if="divisions.length > 1"
        class="flex flex-wrap gap-1 xl:hidden"
        role="tablist"
        aria-label="Divisions"
      >
        <button
          v-for="d in divisions"
          :key="d.key"
          type="button"
          role="tab"
          :aria-selected="d.key === shown"
          :class="[
            'rounded px-2 py-1 text-xs font-medium',
            d.key === shown
              ? 'bg-sky-700 text-white'
              : 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-200',
          ]"
          :data-test="`tab-${d.name}`"
          @click="picked = d.key"
        >
          {{ d.name }}
        </button>
      </div>
      <table
        v-for="d in divisions"
        :key="d.key"
        :class="['w-full text-sm', d.key === shown ? '' : 'hidden xl:table']"
        :data-division="d.name"
      >
        <caption class="pt-2 text-left text-xs font-semibold text-slate-500">
          {{
            d.league
          }}
          ·
          {{
            d.name
          }}
        </caption>
        <thead class="text-xs text-slate-500">
          <tr>
            <th scope="col" class="py-1 text-left font-medium">Team</th>
            <th scope="col" class="py-1 text-right font-medium">W-L</th>
            <th scope="col" class="py-1 text-right font-medium">GB</th>
            <th scope="col" class="hidden py-1 text-right font-medium sm:table-cell">STRK</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in d.teams"
            :key="r.team.id"
            class="border-t border-slate-200 dark:border-slate-800"
            :data-team="r.team.id"
          >
            <th scope="row" class="py-1 text-left font-medium">
              <RouterLink
                :to="{ name: 'team', params: { id: r.team.id } }"
                class="text-sky-700 underline underline-offset-2 dark:text-sky-400"
              >
                {{ r.team.abbrev }}
              </RouterLink>
              <span
                v-if="liveTeams.has(r.team.id)"
                class="ml-1 inline-block h-2 w-2 rounded-full bg-rose-600"
                role="img"
                aria-label="playing now"
                data-test="live-dot"
              ></span>
            </th>
            <td class="py-1 text-right tabular-nums">{{ r.w }}-{{ r.l }}</td>
            <td class="py-1 text-right tabular-nums">{{ gb(r.gb) }}</td>
            <td class="hidden py-1 text-right tabular-nums sm:table-cell">{{ r.streak || '–' }}</td>
          </tr>
        </tbody>
      </table>
    </template>
  </section>
</template>
