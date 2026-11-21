<script setup lang="ts">
import { useSeasonParam } from '@/composables/useSeason'

defineOptions({ name: 'SeasonPicker' })

// The season the league pages show (E12.3), kept in ?season=. `themed`
// draws it as the redesign's field (mono caps label, a select on raised);
// pages not yet redesigned keep the plain look.
withDefaults(defineProps<{ themed?: boolean }>(), { themed: false })
const { seasons, selected, select } = useSeasonParam()
</script>

<template>
  <label
    v-if="(seasons.data.value?.seasons.length ?? 0) > 1"
    :class="
      themed
        ? 'flex items-center gap-2.5 font-mono text-xs font-bold tracking-widest text-muted uppercase'
        : 'inline-flex items-center gap-2 text-sm'
    "
  >
    <span :class="themed ? '' : 'font-medium'">Season</span>
    <select
      :value="selected"
      :class="
        themed
          ? 'focus-ring h-11 max-w-[60vw] border-2 border-line bg-raised px-3 font-body text-[15px] font-semibold tracking-normal text-text normal-case'
          : 'rounded border border-slate-300 bg-white px-2 py-1 text-sm dark:border-slate-700 dark:bg-slate-950'
      "
      data-test="season-picker"
      @change="select(($event.target as HTMLSelectElement).value)"
    >
      <option v-for="s in seasons.data.value?.seasons ?? []" :key="s.id" :value="s.id">
        {{ s.name }} ({{ s.id }})
      </option>
    </select>
  </label>
</template>
