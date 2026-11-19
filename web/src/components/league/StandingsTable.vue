<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import type { StandingsRowDTO } from '@/types/api'
import { sortStandings, type SortDir, type StandingsKey } from './standingsSort'

defineOptions({ name: 'StandingsTable' })

// One division's standings (E12.3): the server's rows and order. A column
// header sorts the division on the client; clicking again flips it.
const props = defineProps<{ division: string; rows: StandingsRowDTO[] }>()

const columns: { key: StandingsKey; label: string; title: string; wide?: boolean }[] = [
  { key: 'w', label: 'W', title: 'Wins' },
  { key: 'l', label: 'L', title: 'Losses' },
  { key: 'pct', label: 'PCT', title: 'Winning percentage' },
  { key: 'gb', label: 'GB', title: 'Games behind the division leader' },
  { key: 'rs', label: 'RS', title: 'Runs scored', wide: true },
  { key: 'ra', label: 'RA', title: 'Runs allowed', wide: true },
  { key: 'diff', label: 'DIFF', title: 'Run differential' },
  { key: 'streak', label: 'STRK', title: 'Streak' },
  { key: 'last10', label: 'L10', title: 'Last ten games', wide: true },
]

const sortKey = ref<StandingsKey | null>(null)
const sortDir = ref<SortDir>('desc')
const sorted = computed(() => sortStandings(props.rows, sortKey.value, sortDir.value))

function sortBy(key: StandingsKey): void {
  if (sortKey.value === key) sortDir.value = sortDir.value === 'desc' ? 'asc' : 'desc'
  else {
    sortKey.value = key
    sortDir.value = key === 'team' || key === 'l' || key === 'gb' || key === 'ra' ? 'asc' : 'desc'
  }
}
function ariaSort(key: StandingsKey): 'ascending' | 'descending' | 'none' {
  if (sortKey.value !== key) return 'none'
  return sortDir.value === 'asc' ? 'ascending' : 'descending'
}
const last10 = (r: StandingsRowDTO) => {
  const w = r.last10.filter((x) => x === 'W').length
  return `${w}-${r.last10.length - w}`
}
const diff = (n: number) => (n > 0 ? `+${n}` : String(n))
</script>

<template>
  <div class="overflow-x-auto rounded-lg border border-slate-200 dark:border-slate-800">
    <table
      class="w-full border-collapse bg-white text-sm dark:bg-slate-900"
      :data-division="division"
    >
      <caption class="px-3 py-2 text-left font-semibold">
        {{
          division
        }}
      </caption>
      <thead class="bg-slate-50 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
        <tr>
          <th
            scope="col"
            :aria-sort="ariaSort('team')"
            class="sticky left-0 bg-slate-50 px-3 py-2 text-left dark:bg-slate-800"
          >
            <button type="button" class="font-semibold" data-sort="team" @click="sortBy('team')">
              Team
            </button>
          </th>
          <th
            v-for="c in columns"
            :key="c.key"
            scope="col"
            :aria-sort="ariaSort(c.key)"
            :class="['px-2 py-2 text-right', c.wide ? 'hidden sm:table-cell' : '']"
          >
            <button
              type="button"
              class="font-semibold"
              :title="c.title"
              :data-sort="c.key"
              @click="sortBy(c.key)"
            >
              {{ c.label }}
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="r in sorted"
          :key="r.team.id"
          class="border-t border-slate-200 dark:border-slate-800"
          :data-team="r.team.id"
        >
          <th
            scope="row"
            class="sticky left-0 bg-white px-3 py-2 text-left font-medium dark:bg-slate-900"
          >
            <RouterLink
              :to="{ name: 'team', params: { id: r.team.id } }"
              class="text-sky-700 underline underline-offset-2 dark:text-sky-400"
            >
              {{ r.team.abbrev }}
            </RouterLink>
            <span class="ml-1 hidden text-slate-500 md:inline"
              >{{ r.team.city }} {{ r.team.name }}</span
            >
          </th>
          <td class="px-2 py-2 text-right tabular-nums">{{ r.w }}</td>
          <td class="px-2 py-2 text-right tabular-nums">{{ r.l }}</td>
          <td class="px-2 py-2 text-right tabular-nums" data-col="pct">{{ r.pct }}</td>
          <td class="px-2 py-2 text-right tabular-nums" data-col="gb">
            {{ r.gb === '-' ? '–' : r.gb }}
          </td>
          <td class="hidden px-2 py-2 text-right tabular-nums sm:table-cell">{{ r.rs }}</td>
          <td class="hidden px-2 py-2 text-right tabular-nums sm:table-cell">{{ r.ra }}</td>
          <td class="px-2 py-2 text-right tabular-nums">{{ diff(r.diff) }}</td>
          <td class="px-2 py-2 text-right tabular-nums" data-col="streak">{{ r.streak || '–' }}</td>
          <td class="hidden px-2 py-2 text-right tabular-nums sm:table-cell" data-col="last10">
            {{ last10(r) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
