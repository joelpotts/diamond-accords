<script setup lang="ts">
import { computed } from 'vue'
import type { LineScoreModel } from '@/game/lineScore'
import type { Half } from '@/types/events'

// The line score table (E7.6): innings 1..max(9, played), then R, H, E.
const props = defineProps<{
  model: LineScoreModel
  awayAbbrev: string
  homeAbbrev: string
  /** the half being played, highlighted; none when final */
  current?: { inning: number; half: Half }
  final?: boolean
}>()

const columns = computed(() =>
  Math.max(
    9,
    props.model.innings.away.length,
    props.model.innings.home.length,
    props.current?.inning ?? 0,
  ),
)
const rows = computed(() => [
  { side: 'away' as const, abbrev: props.awayAbbrev, half: 'top' as Half },
  { side: 'home' as const, abbrev: props.homeAbbrev, half: 'bottom' as Half },
])

/** A cell: runs, blank when unplayed, X when a final's home half wasn't needed. */
function cell(side: 'away' | 'home', i: number): string {
  const runs = props.model.innings[side][i]
  if (runs !== undefined) return String(runs)
  const last = props.model.innings.away.length
  const homeLeads = props.model.totals.home.r > props.model.totals.away.r
  if (side === 'home' && props.final && homeLeads && i === last - 1) return 'X'
  return ''
}

const isCurrent = (half: Half, i: number) =>
  !props.final && props.current?.half === half && props.current.inning === i + 1
</script>

<template>
  <div class="overflow-x-auto" data-test="line-score">
    <table class="w-full border-collapse text-sm tabular-nums">
      <caption class="sr-only">
        Line score
      </caption>
      <thead>
        <tr class="text-xs text-slate-500">
          <th scope="col" class="sticky left-0 bg-white px-2 py-1 text-left dark:bg-slate-900">
            <span class="sr-only">Team</span>
          </th>
          <th v-for="i in columns" :key="i" scope="col" class="px-1.5 py-1 text-right font-medium">
            {{ i }}
          </th>
          <th
            scope="col"
            class="border-l border-slate-200 px-2 py-1 text-right font-semibold dark:border-slate-700"
          >
            R
          </th>
          <th scope="col" class="px-2 py-1 text-right font-semibold">H</th>
          <th scope="col" class="px-2 py-1 text-right font-semibold">E</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.side" :data-test="`row-${row.side}`">
          <th
            scope="row"
            class="sticky left-0 bg-white px-2 py-1 text-left font-semibold dark:bg-slate-900"
          >
            {{ row.abbrev }}
          </th>
          <td
            v-for="(_, i) in columns"
            :key="i"
            :data-current="isCurrent(row.half, i) || undefined"
            :class="[
              'px-1.5 py-1 text-right',
              isCurrent(row.half, i)
                ? 'rounded bg-amber-100 font-semibold dark:bg-amber-900/50'
                : '',
            ]"
          >
            {{ cell(row.side, i) }}
          </td>
          <td
            class="border-l border-slate-200 px-2 py-1 text-right font-bold dark:border-slate-700"
            data-test="r"
          >
            {{ model.totals[row.side].r }}
          </td>
          <td class="px-2 py-1 text-right" data-test="h">{{ model.totals[row.side].h }}</td>
          <td class="px-2 py-1 text-right" data-test="e">{{ model.totals[row.side].e }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
