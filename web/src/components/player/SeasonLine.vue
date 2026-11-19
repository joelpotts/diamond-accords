<script setup lang="ts" generic="T extends SeasonBattingDTO | SeasonPitchingDTO">
import type { SeasonBattingDTO, SeasonPitchingDTO } from '@/types/api'
import type { StatColumn } from './statColumns'

defineOptions({ name: 'SeasonLine' })

// One season line as a one-row table (E12.4): batting or pitching, with
// the columns from statColumns.ts. It scrolls inside its box on a phone.
defineProps<{
  caption: string
  columns: readonly StatColumn<T>[]
  line: T
}>()
</script>

<template>
  <div class="overflow-x-auto rounded-lg border border-slate-200 dark:border-slate-800">
    <table class="w-full text-sm tabular-nums">
      <caption class="px-3 py-2 text-left font-semibold">
        {{
          caption
        }}
      </caption>
      <thead class="bg-slate-50 text-xs text-slate-600 dark:bg-slate-800/60 dark:text-slate-300">
        <tr>
          <th
            v-for="c in columns"
            :key="c.key"
            scope="col"
            :title="c.title"
            class="px-2 py-1.5 text-right whitespace-nowrap font-medium"
          >
            <abbr :title="c.title" class="no-underline">{{ c.label }}</abbr>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr>
          <td
            v-for="c in columns"
            :key="c.key"
            class="px-2 py-1.5 text-right whitespace-nowrap"
            :data-stat="c.key"
          >
            {{ c.value(line) }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
