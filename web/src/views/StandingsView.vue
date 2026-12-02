<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getHeadToHead, getStandings } from '@/api/league'
import { qk } from '@/api/queryClient'
import PageTitle from '@/components/ds/PageTitle.vue'
import GlossarySection from '@/components/ds/GlossarySection.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import Button from '@/components/ds/Button.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import StandingsTable from '@/components/league/StandingsTable.vue'
import SealedNotice from '@/components/league/SealedNotice.vue'
import HeadToHeadMatrix from '@/components/league/HeadToHeadMatrix.vue'
import Frame from '@/components/ds/Frame.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import { maxAbsDiff, pageSummary } from '@/components/league/standingsSummary'
import { useQueryParams, useSeasonParam } from '@/composables/useSeason'

// Route /standings (E12.3, redesigned): one league at a time (tabs, kept in
// ?league=), each division as a panel, the league's head-to-head matrix
// (E17.2), then the glossary. The rows and their order are the server's,
// never derived here.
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

// One head-to-head request per season; the matrix is the shown league's
// teams in standings order, with the other leagues totalled.
const headToHead = useQuery({
  queryKey: computed(() => qk.headToHead(season.value)),
  queryFn: () => getHeadToHead(season.value),
  enabled: computed(() => season.value !== ''),
  staleTime: STALE.standings,
})
const h2hRows = computed(() => shown.value?.divisions.flatMap((d) => d.teams) ?? [])
const h2hOthers = computed(() =>
  leagues.value
    .filter((l) => l.name !== league.value)
    .flatMap((l) => l.divisions.flatMap((d) => d.teams)),
)
const tabs = computed(() => leagues.value.map((l) => ({ value: l.name, label: l.name })))

const subtitle = computed(() => (standings.data.value ? pageSummary(standings.data.value) : ''))
/** a sealed season (E17.3): wins and losses only (and head-to-head) */
const sealed = computed(() => standings.data.value?.sealed === true)
const maxDiff = computed(() =>
  standings.data.value && !sealed.value ? maxAbsDiff(standings.data.value) : 1,
)

/** the glossary while sealed: wins and losses, and head-to-head */
const SEALED_TERMS = ['W · L', 'H2H']
const glossary = computed(() =>
  sealed.value ? GLOSSARY.filter((g) => SEALED_TERMS.includes(g.abbr)) : GLOSSARY,
)

const GLOSSARY = [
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
    term: 'Head-to-head',
    abbr: 'H2H',
    text: 'Wins and losses against one team this season.',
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
        <Button to="/standings" size="lg">Current standings</Button>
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
      <SealedNotice
        v-if="sealed"
        what="Everything but wins and losses"
        singular
        :unseals-at="standings.data.value?.unsealsAt"
      />
      <ToggleGroup v-if="tabs.length > 1" v-model="league" label="League" :options="tabs" />
      <div v-if="shown" class="flex flex-col gap-6 md:gap-8" :data-league="shown.name">
        <StandingsTable
          v-for="d in shown.divisions"
          :key="d.name"
          :league="shown.name"
          :division="d.name"
          :rows="d.teams"
          :max-diff="maxDiff"
          :sealed="sealed"
        />
      </div>

      <Frame
        v-if="shown"
        as="section"
        shadow="panel"
        aria-labelledby="h2h-heading"
        fill-class="flex flex-col gap-4 px-3.5 py-4 lg:px-6"
        data-test="h2h-panel"
      >
        <SectionTitle id="h2h-heading" :eyebrow="shown.name" size="lg">Head-to-head</SectionTitle>
        <p v-if="headToHead.isLoading.value" class="m-0 text-muted" data-test="h2h-loading">
          Loading the head-to-head records…
        </p>
        <p
          v-else-if="headToHead.isError.value"
          role="alert"
          class="m-0 font-semibold text-text"
          data-test="h2h-error"
        >
          Couldn't load the head-to-head records: {{ headToHead.error.value?.message }}
        </p>
        <HeadToHeadMatrix
          v-else-if="headToHead.data.value"
          :rows="h2hRows"
          :others="h2hOthers"
          :records="headToHead.data.value.records"
        />
      </Frame>

      <GlossarySection title="Reading the standings" :items="glossary" />
    </template>
  </section>
</template>
