<script setup lang="ts">
import { computed } from 'vue'

// A visible rating (1-100) as a bar, with a mark at 50 (league average).
// The number is always shown: the colour is never the only cue. An empty
// label leaves the label out (a table column's header names the rating).
const props = withDefaults(defineProps<{ label: string; value: number; compact?: boolean }>(), {
  compact: false,
})

const v = computed(() => Math.min(Math.max(Math.round(props.value), 1), 100))
const band = computed(() => (v.value < 40 ? 'low' : v.value > 60 ? 'high' : 'mid'))
const fill = { low: 'bg-rose-400', mid: 'bg-slate-400', high: 'bg-emerald-500' }
</script>

<template>
  <div
    class="grid items-center gap-2"
    :class="[
      label ? 'grid-cols-[5rem_minmax(0,1fr)_2rem]' : 'grid-cols-[minmax(2.5rem,1fr)_2rem]',
      compact ? 'text-xs' : 'text-sm',
    ]"
    :data-band="band"
  >
    <span v-if="label" class="text-slate-600 dark:text-slate-400">{{ label }}</span>
    <span class="relative h-2 rounded bg-slate-200 dark:bg-slate-700" aria-hidden="true">
      <span
        :class="['absolute inset-y-0 left-0 rounded', fill[band]]"
        :style="{ width: `${v}%` }"
        data-test="fill"
      />
      <span class="absolute inset-y-[-2px] left-1/2 w-px bg-slate-500" data-test="average" />
    </span>
    <span class="text-right font-semibold tabular-nums" data-test="value">{{ v }}</span>
  </div>
</template>
