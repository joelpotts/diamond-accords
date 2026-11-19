<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { RouterLink } from 'vue-router'
import { apiGet } from '@/api/client'
import { qk } from '@/api/queryClient'
import type { LiveGamesResponse } from '@/types/api'
import { inningLabel } from '@/utils/format'

// The games running now (E7.7), from GET /games/live, every 5 s.
const props = withDefaults(defineProps<{ refreshMs?: number }>(), { refreshMs: 5000 })

const live = useQuery({
  queryKey: qk.liveGames(),
  queryFn: () => apiGet<LiveGamesResponse>('/games/live'),
  refetchInterval: props.refreshMs,
  refetchIntervalInBackground: false,
})
</script>

<template>
  <div data-test="live-runners">
    <p v-if="live.isLoading.value" class="text-sm text-slate-500">Loading…</p>
    <p v-else-if="live.isError.value" class="text-sm text-rose-700">
      Couldn't load the live games.
    </p>
    <p v-else-if="!live.data.value?.games.length" class="text-sm text-slate-500" data-test="none">
      No games running.
    </p>
    <ul
      v-else
      class="divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900"
    >
      <li
        v-for="g in live.data.value.games"
        :key="g.id"
        class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-sm"
        :data-game="g.id"
      >
        <span>
          <span class="font-semibold">{{ g.away.abbrev }} @ {{ g.home.abbrev }}</span>
          <template v-if="g.score"> · {{ g.score.away }}–{{ g.score.home }}</template>
          <template v-if="g.inning && g.half"> · {{ inningLabel(g.inning, g.half) }}</template>
          <span class="block font-mono text-xs text-slate-500">{{ g.id }} · {{ g.status }}</span>
        </span>
        <RouterLink
          :to="{ name: 'game', params: { id: g.id } }"
          class="font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
          >Watch</RouterLink
        >
      </li>
    </ul>
  </div>
</template>
