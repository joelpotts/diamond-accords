<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getStandings } from '@/api/league'
import { qk } from '@/api/queryClient'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import StandingsTable from '@/components/league/StandingsTable.vue'
import { useSeasonParam } from '@/composables/useSeason'
import NotFoundView from './NotFoundView.vue'

// Route /standings (E12.3): one table per division, grouped by league, as
// the server computes and orders them (never derived here).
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
</script>

<template>
  <NotFoundView v-if="notFound" />
  <section v-else class="space-y-6">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-semibold tracking-tight">Standings</h1>
      <SeasonPicker />
    </div>
    <p
      v-if="seasons.isError.value && !season"
      role="alert"
      class="text-sm text-rose-700"
      data-test="seasons-error"
    >
      Couldn't load the seasons: {{ seasons.error.value?.message }}
    </p>
    <p v-else-if="seasons.isSuccess.value && !season" class="text-slate-500" data-test="no-season">
      No season yet.
    </p>
    <p v-else-if="standings.isLoading.value" class="text-sm text-slate-500" data-test="loading">
      Loading the standings…
    </p>
    <p
      v-else-if="standings.isError.value"
      role="alert"
      class="text-sm text-rose-700"
      data-test="error"
    >
      Couldn't load the standings: {{ standings.error.value?.message }}
    </p>
    <p v-else-if="!standings.data.value?.leagues.length" class="text-slate-500" data-test="empty">
      No standings yet.
    </p>
    <template v-else>
      <div
        v-for="league in standings.data.value.leagues"
        :key="league.name"
        class="space-y-3"
        :data-league="league.name"
      >
        <h2 class="text-lg font-semibold">{{ league.name }}</h2>
        <div class="grid gap-4 lg:grid-cols-2">
          <StandingsTable
            v-for="d in league.divisions"
            :key="d.name"
            :division="d.name"
            :rows="d.teams"
          />
        </div>
      </div>
    </template>
  </section>
</template>
