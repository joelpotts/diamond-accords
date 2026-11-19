<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getLeaders } from '@/api/league'
import { qk } from '@/api/queryClient'
import type { LeaderCategory } from './leaderStats'

defineOptions({ name: 'LeaderCard' })

// One stat's leaderboard (E12.3): the top players, with a "More" link that
// expands it to 50 (?stat=) unless it is already expanded.
const props = withDefaults(
  defineProps<{ season: string; category: LeaderCategory; limit?: number; expanded?: boolean }>(),
  { limit: 10, expanded: false },
)

const leaders = useQuery({
  queryKey: computed(() => qk.leaders(props.season, props.category.stat, props.limit)),
  queryFn: () => getLeaders(props.season, props.category.stat, props.limit),
  enabled: computed(() => props.season !== ''),
  staleTime: STALE.leaders,
})
</script>

<template>
  <article
    class="space-y-2 rounded-lg border border-slate-200 bg-white p-3 dark:border-slate-800 dark:bg-slate-900"
    :data-stat="category.stat"
  >
    <header class="flex items-baseline justify-between gap-2">
      <h3 class="font-semibold">{{ category.label }}</h3>
      <RouterLink
        v-if="!expanded"
        :to="{ query: { ...$route.query, stat: category.stat } }"
        replace
        class="text-sm font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
        data-test="more"
        >More</RouterLink
      >
    </header>
    <p v-if="leaders.data.value?.qualified" class="text-xs text-slate-500" data-test="qualified">
      Qualified players only
    </p>
    <p v-if="leaders.isLoading.value" class="text-sm text-slate-500" data-test="loading">
      Loading…
    </p>
    <p
      v-else-if="leaders.isError.value"
      role="alert"
      class="text-sm text-rose-700"
      data-test="error"
    >
      Couldn't load: {{ leaders.error.value?.message }}
    </p>
    <p
      v-else-if="!leaders.data.value?.rows.length"
      class="text-sm text-slate-500"
      data-test="empty"
    >
      No one yet.
    </p>
    <ol v-else class="space-y-1 text-sm">
      <li
        v-for="r in leaders.data.value.rows"
        :key="r.playerId"
        class="flex items-baseline gap-2"
        :data-player="r.playerId"
      >
        <span class="w-6 shrink-0 text-right tabular-nums text-slate-500">{{ r.rank }}</span>
        <RouterLink
          :to="{ name: 'player', params: { id: r.playerId } }"
          class="min-w-0 flex-1 truncate text-sky-700 underline underline-offset-2 dark:text-sky-400"
        >
          {{ r.name }}
        </RouterLink>
        <span class="text-xs text-slate-500">{{ r.teamAbbrev }}</span>
        <span class="w-14 text-right font-medium tabular-nums" data-test="value">{{
          category.format(r.value)
        }}</span>
      </li>
    </ol>
  </article>
</template>
