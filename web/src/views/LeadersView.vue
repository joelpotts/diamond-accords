<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { RouterLink } from 'vue-router'
import { ApiError } from '@/api/client'
import { STALE, getSeason } from '@/api/league'
import { qk } from '@/api/queryClient'
import LeaderCard from '@/components/league/LeaderCard.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import { CATEGORIES, findCategory, type LeaderTab } from '@/components/league/leaderStats'
import { useQueryParams, useSeasonParam } from '@/composables/useSeason'
import NotFoundView from './NotFoundView.vue'

// Route /leaders (E12.3): batting and pitching tabs (?tab=), each a grid of
// top-10 cards; ?stat= expands one category to 50.
const { seasons, selected: season } = useSeasonParam()
const { set, param } = useQueryParams()
const expanded = computed(() => findCategory(param('stat').value))
const tab = computed<LeaderTab>(
  () => expanded.value?.tab ?? (param('tab').value === 'pitching' ? 'pitching' : 'batting'),
)

// Only to tell an unknown season (404) from an empty one.
const detail = useQuery({
  queryKey: computed(() => qk.season(season.value)),
  queryFn: () => getSeason(season.value),
  enabled: computed(() => season.value !== ''),
  staleTime: STALE.seasons,
})
const notFound = computed(
  () => detail.error.value instanceof ApiError && detail.error.value.status === 404,
)

const tabClass = (active: boolean) =>
  `rounded px-3 py-1.5 text-sm font-medium ${active ? 'bg-sky-700 text-white' : 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-200'}`
</script>

<template>
  <NotFoundView v-if="notFound" />
  <section v-else class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-semibold tracking-tight">Leaders</h1>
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
    <template v-else>
      <div class="flex gap-2" role="tablist" aria-label="Leaders">
        <button
          v-for="t in ['batting', 'pitching'] as const"
          :key="t"
          type="button"
          role="tab"
          :aria-selected="tab === t"
          :class="tabClass(tab === t)"
          :data-test="`tab-${t}`"
          @click="set({ tab: t, stat: undefined })"
        >
          {{ t === 'batting' ? 'Batting' : 'Pitching' }}
        </button>
      </div>

      <div v-if="expanded" class="max-w-xl space-y-2">
        <RouterLink
          :to="{ query: { ...$route.query, stat: undefined, tab } }"
          replace
          class="text-sm font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
          data-test="back"
          >‹ All {{ tab }} leaders</RouterLink
        >
        <LeaderCard :season="season" :category="expanded.category" :limit="50" expanded />
      </div>
      <div v-else class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" data-test="cards">
        <LeaderCard v-for="c in CATEGORIES[tab]" :key="c.stat" :season="season" :category="c" />
      </div>
    </template>
  </section>
</template>
