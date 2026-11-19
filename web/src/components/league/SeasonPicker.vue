<script setup lang="ts">
import { useSeasonParam } from '@/composables/useSeason'

defineOptions({ name: 'SeasonPicker' })

// The season the league pages show (E12.3), kept in ?season=.
const { seasons, selected, select } = useSeasonParam()
</script>

<template>
  <label
    v-if="(seasons.data.value?.seasons.length ?? 0) > 1"
    class="inline-flex items-center gap-2 text-sm"
  >
    <span class="font-medium">Season</span>
    <select
      :value="selected"
      class="rounded border border-slate-300 bg-white px-2 py-1 text-sm dark:border-slate-700 dark:bg-slate-950"
      data-test="season-picker"
      @change="select(($event.target as HTMLSelectElement).value)"
    >
      <option v-for="s in seasons.data.value?.seasons ?? []" :key="s.id" :value="s.id">
        {{ s.name }} ({{ s.id }})
      </option>
    </select>
  </label>
</template>
