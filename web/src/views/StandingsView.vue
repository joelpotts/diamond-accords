<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getStandings } from '@/api/league'
import { qk } from '@/api/queryClient'
import PageTitle from '@/components/ds/PageTitle.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import StandingsTable from '@/components/league/StandingsTable.vue'
import { maxAbsDiff, pageSummary } from '@/components/league/standingsSummary'
import { useQueryParams, useSeasonParam } from '@/composables/useSeason'

// Route /standings (E12.3, redesigned): one league at a time (tabs, kept in
// ?league=), each division as a panel, then the glossary. The rows and
// their order are the server's, never derived here.
const { seasons, selected: season } = useSeasonParam()
const standings = useQuery({
  queryKey: computed(() => qk.standings(season.value)),
  queryFn: () => getStandings(season.value),
  enabled: computed(() => season.value !== ''),
  staleTime: STALE.standings,
})
const notFound = computed(
  () => standings.error.value instanceof ApiError && standings.error.value.status === 404,
)

const leagues = computed(() => standings.data.value?.leagues ?? [])
const { set, param } = useQueryParams()
const leagueParam = param('league')
/** the league shown: ?league= when it names one, else the first */
const league = computed({
  get: () =>
    leagues.value.find((l) => l.name === leagueParam.value)?.name ?? leagues.value[0]?.name ?? '',
  set: (name: string) => set({ league: name === leagues.value[0]?.name ? undefined : name }),
})
const shown = computed(() => leagues.value.find((l) => l.name === league.value))
const tabs = computed(() => leagues.value.map((l) => ({ value: l.name, label: l.name })))

const subtitle = computed(() => (standings.data.value ? pageSummary(standings.data.value) : ''))
const maxDiff = computed(() => (standings.data.value ? maxAbsDiff(standings.data.value) : 1))

const glossary = [
  {
    term: 'Wins and losses',
    abbr: 'W · L',
    text: 'Games won and lost this season. Every game has a winner: no ties.',
  },
  {
    term: 'Win %',
    abbr: 'PCT',
    text: 'Wins divided by games played. .500 means as many wins as losses; higher is better.',
  },
  {
    term: 'Games back',
    abbr: 'GB',
    text: 'How far a team trails its division leader. One game back means one win and one loss behind. The leader shows a dash.',
  },
  { term: 'Runs scored', abbr: 'RS', text: 'Total runs the team has scored this season.' },
  { term: 'Runs allowed', abbr: 'RA', text: 'Total runs opponents have scored against the team.' },
  {
    term: 'Run differential',
    abbr: 'DIFF',
    text: 'Runs scored minus runs allowed. A quick read on how strong a team really is, beyond its record.',
  },
  {
    term: 'Streak',
    abbr: 'STRK',
    text: 'The current run of straight wins (W) or losses (L). W4 means four wins in a row.',
  },
  {
    term: 'Last 10',
    abbr: 'L10',
    text: 'Record over the last ten games, oldest on the left. Filled squares are wins, hollow squares are losses.',
  },
]
</script>

<template>
  <section aria-labelledby="standings-heading" class="flex flex-col gap-6 md:gap-8">
    <PageTitle id="standings-heading" :subtitle="subtitle">
      Standings
      <template #actions><SeasonPicker themed /></template>
    </PageTitle>

    <EmptyState v-if="notFound" id="no-season" title="Season not found" data-test="not-found">
      <p class="m-0">There's no season at this address.</p>
      <template #actions>
        <RouterLink
          to="/standings"
          class="focus-ring flex min-h-12 items-center cut-md bg-accent px-6 text-base font-bold tracking-[0.06em] text-on-accent uppercase no-underline"
          >Current standings</RouterLink
        >
      </template>
    </EmptyState>
    <p
      v-else-if="seasons.isError.value && !season"
      role="alert"
      class="m-0 font-semibold text-text"
      data-test="seasons-error"
    >
      Couldn't load the seasons: {{ seasons.error.value?.message }}
    </p>
    <p v-else-if="seasons.isSuccess.value && !season" class="m-0 text-muted" data-test="no-season">
      No season yet.
    </p>
    <p v-else-if="standings.isLoading.value" class="m-0 text-muted" data-test="loading">
      Loading the standings…
    </p>
    <p
      v-else-if="standings.isError.value"
      role="alert"
      class="m-0 font-semibold text-text"
      data-test="error"
    >
      Couldn't load the standings: {{ standings.error.value?.message }}
    </p>
    <p v-else-if="!leagues.length" class="m-0 text-muted" data-test="empty">No standings yet.</p>
    <template v-else>
      <ToggleGroup v-if="tabs.length > 1" v-model="league" label="League" :options="tabs" />
      <div v-if="shown" class="flex flex-col gap-6 md:gap-8" :data-league="shown.name">
        <StandingsTable
          v-for="d in shown.divisions"
          :key="d.name"
          :league="shown.name"
          :division="d.name"
          :rows="d.teams"
          :max-diff="maxDiff"
        />
      </div>

      <section aria-labelledby="glossary-heading" class="flex flex-col gap-4">
        <SectionTitle id="glossary-heading" alt>Reading the standings</SectionTitle>
        <dl class="m-0 grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-4">
          <div
            v-for="g in glossary"
            :key="g.abbr"
            class="flex flex-col gap-1.5 border-2 border-line bg-surface px-4 py-3.5"
          >
            <dt class="flex items-center gap-2 text-base font-bold">
              {{ g.term }}
              <span
                class="bg-raised px-1.5 py-0.5 font-mono text-[11px] font-bold tracking-[0.08em] text-muted"
                >{{ g.abbr }}</span
              >
            </dt>
            <dd class="m-0 text-[15px] leading-[1.45] font-medium text-muted">{{ g.text }}</dd>
          </div>
        </dl>
      </section>
    </template>
  </section>
</template>
