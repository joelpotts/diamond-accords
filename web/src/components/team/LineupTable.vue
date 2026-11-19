<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import AbilityBadge from '@/components/abilities/AbilityBadge.vue'
import RatingBar from '@/components/player/RatingBar.vue'
import type { LineupEntryDTO } from '@/types/api'
import {
  BATTING_ORDER,
  nextSort,
  sortLineup,
  type LineupSort,
  type LineupSortKey,
} from './lineupSort'

defineOptions({ name: 'LineupTable' })

// A team's 9 players (E12.4): batting order by default, sortable by any
// rating column. Visible ratings only, plus the abilities as small badges.
const props = defineProps<{ lineup: readonly LineupEntryDTO[] }>()

const sort = ref<LineupSort>(BATTING_ORDER)
const rows = computed(() => sortLineup(props.lineup, sort.value))

const ratingCols = [
  { key: 'batting', label: 'Batting' },
  { key: 'power', label: 'Power' },
  { key: 'running', label: 'Running' },
  { key: 'fielding', label: 'Fielding' },
] as const

const columns: { key: LineupSortKey; label: string }[] = [
  { key: 'slot', label: '#' },
  { key: 'overall', label: 'Overall' },
  ...ratingCols,
]

const sortLabel = computed(() =>
  sort.value.key === 'slot'
    ? 'batting order'
    : columns.find((c) => c.key === sort.value.key)!.label.toLowerCase(),
)

function ariaSort(key: LineupSortKey): 'ascending' | 'descending' | undefined {
  if (sort.value.key !== key) return undefined
  return sort.value.dir === 'asc' ? 'ascending' : 'descending'
}
const arrow = (key: LineupSortKey) =>
  sort.value.key === key ? (sort.value.dir === 'asc' ? '▲' : '▼') : ''

const th = 'px-2 py-1.5 font-medium whitespace-nowrap'
const sortButton =
  'inline-flex items-center gap-1 rounded hover:underline focus-visible:outline-2 focus-visible:outline-sky-500'
</script>

<template>
  <div class="overflow-x-auto rounded-lg border border-slate-200 dark:border-slate-800">
    <table class="w-full min-w-[56rem] text-sm" data-test="lineup">
      <caption class="sr-only">
        Lineup, sorted by
        {{
          sortLabel
        }}
      </caption>
      <thead class="bg-slate-50 text-xs text-slate-600 dark:bg-slate-800/60 dark:text-slate-300">
        <tr>
          <th scope="col" :class="[th, 'text-left']" :aria-sort="ariaSort('slot')">
            <button
              type="button"
              :class="sortButton"
              data-sort="slot"
              @click="sort = nextSort(sort, 'slot')"
            >
              <span aria-hidden="true">#</span><span class="sr-only">Batting order</span>
              <span aria-hidden="true">{{ arrow('slot') }}</span>
            </button>
          </th>
          <th scope="col" :class="[th, 'text-left']">Pos</th>
          <th scope="col" :class="[th, 'text-left']">Player</th>
          <th scope="col" :class="[th, 'text-left']"><abbr title="Bats / throws">B/T</abbr></th>
          <th
            v-for="c in columns.slice(1)"
            :key="c.key"
            scope="col"
            :class="[th, 'text-left']"
            :aria-sort="ariaSort(c.key)"
          >
            <button
              type="button"
              :class="sortButton"
              :data-sort="c.key"
              @click="sort = nextSort(sort, c.key)"
            >
              {{ c.label }} <span aria-hidden="true">{{ arrow(c.key) }}</span>
            </button>
          </th>
          <th scope="col" :class="[th, 'text-left']">Abilities</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
        <tr v-for="e in rows" :key="e.player.id" :data-player="e.player.id" data-test="lineup-row">
          <td class="px-2 py-1.5 tabular-nums" data-test="slot">{{ e.slot }}</td>
          <td class="px-2 py-1.5 font-mono text-xs" data-test="position">{{ e.position }}</td>
          <th scope="row" class="px-2 py-1.5 text-left font-medium whitespace-nowrap">
            <RouterLink
              :to="{ name: 'player', params: { id: e.player.id } }"
              class="text-sky-700 underline-offset-2 hover:underline dark:text-sky-400"
              >{{ e.player.displayName }}</RouterLink
            >
          </th>
          <td class="px-2 py-1.5 font-mono text-xs">{{ e.player.bats }}/{{ e.player.throws }}</td>
          <td class="px-2 py-1.5 font-semibold tabular-nums" data-test="overall">
            {{ e.player.ratings.overall }}
          </td>
          <td v-for="c in ratingCols" :key="c.key" class="w-28 px-2 py-1.5" :data-rating="c.key">
            <RatingBar
              v-if="(e.player.ratings[c.key] ?? 0) > 0"
              label=""
              :value="e.player.ratings[c.key]!"
              compact
            />
            <span v-else class="text-slate-400">—</span>
          </td>
          <td class="px-2 py-1.5">
            <span class="flex flex-wrap gap-1">
              <AbilityBadge v-for="a in e.abilities" :key="a.id" :ability="a" size="sm" />
            </span>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
