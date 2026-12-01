<script setup lang="ts">
import { computed } from 'vue'
import { useSeasonParam } from '@/composables/useSeason'
import SelectField from '@/components/ds/SelectField.vue'

defineOptions({ name: 'SeasonPicker' })

// The season the league pages show (E12.3), kept in ?season=. `themed`
// draws it as the redesign's Select field; pages not yet redesigned keep
// the plain look.
withDefaults(defineProps<{ themed?: boolean }>(), { themed: false })
const { seasons, selected, select } = useSeasonParam()
const model = computed({ get: () => selected.value, set: (id: string) => select(id) })
</script>

<template>
  <template v-if="(seasons.data.value?.seasons.length ?? 0) > 1">
    <SelectField
      v-if="themed"
      v-model="model"
      label="Season"
      select-class="max-w-[60vw]"
      data-test="season-picker"
    >
      <option v-for="s in seasons.data.value?.seasons ?? []" :key="s.id" :value="s.id">
        {{ s.name }} ({{ s.id }})
      </option>
    </SelectField>
    <label v-else class="inline-flex items-center gap-2 text-sm">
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
</template>
