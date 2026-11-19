<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getLeaders } from '@/api/league'
import { qk } from '@/api/queryClient'
import { findCategory } from '@/components/league/leaderStats'

defineOptions({ name: 'LeadersSnippet' })

// The Live Board's leaders (E12.2): the top 5 in one category, chosen with
// a select, in the server's order (ties included).
const props = defineProps<{ season: string }>()

const CHOICES = ['hr', 'avg', 'k', 'era'] as const
const stat = ref<(typeof CHOICES)[number]>('hr')
const category = computed(() => findCategory(stat.value)!.category)
const label = (s: string) => (s === 'k' ? 'Strikeouts (pitchers)' : findCategory(s)!.category.label)

const leaders = useQuery({
  queryKey: computed(() => qk.leaders(props.season, stat.value, 5)),
  queryFn: () => getLeaders(props.season, stat.value, 5),
  staleTime: STALE.leaders,
})
</script>

<template>
  <section class="space-y-2" aria-labelledby="leaders-snippet-heading" data-test="leaders-snippet">
    <div class="flex items-baseline justify-between">
      <h2 id="leaders-snippet-heading" class="font-semibold">Leaders</h2>
      <RouterLink
        :to="{ name: 'leaders', query: { season } }"
        class="text-sm font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
        >All leaders</RouterLink
      >
    </div>
    <label class="block text-sm">
      <span class="sr-only">Category</span>
      <select
        v-model="stat"
        class="w-full rounded border border-slate-300 bg-white px-2 py-1 text-sm dark:border-slate-700 dark:bg-slate-950"
        data-test="leader-stat"
      >
        <option v-for="s in CHOICES" :key="s" :value="s">{{ label(s) }}</option>
      </select>
    </label>
    <p v-if="leaders.isLoading.value" class="text-sm text-slate-500" data-test="loading">
      Loading leaders…
    </p>
    <p v-else-if="leaders.isError.value" class="text-sm text-slate-500" data-test="error">
      Leaders unavailable.
      <button type="button" class="underline underline-offset-2" @click="leaders.refetch()">
        Retry
      </button>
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
        <span class="w-4 shrink-0 text-right tabular-nums text-slate-500">{{ r.rank }}</span>
        <RouterLink
          :to="{ name: 'player', params: { id: r.playerId } }"
          class="min-w-0 flex-1 truncate text-sky-700 underline underline-offset-2 dark:text-sky-400"
          >{{ r.name }}</RouterLink
        >
        <span class="text-xs text-slate-500">{{ r.teamAbbrev }}</span>
        <span class="w-12 text-right font-medium tabular-nums" data-test="value">{{
          category.format(r.value)
        }}</span>
      </li>
    </ol>
  </section>
</template>
