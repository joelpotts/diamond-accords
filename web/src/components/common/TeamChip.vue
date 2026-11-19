<script setup lang="ts">
import { computed } from 'vue'
import { readableTextColor, relativeLuminance } from '@/utils/color'

// A team's abbreviation on its primary colour.
const props = defineProps<{
  abbrev: string
  /** background, e.g. "#002D72"; neutral when absent */
  color?: string
}>()

// A near-white colour would vanish on a light card: outline it.
const light = computed(() => !!props.color && relativeLuminance(props.color) > 0.8)

const style = computed(() =>
  props.color ? { backgroundColor: props.color, color: readableTextColor(props.color) } : undefined,
)
</script>

<template>
  <span
    class="inline-flex min-w-11 justify-center rounded px-1.5 py-0.5 font-mono text-xs font-bold tracking-wide"
    :class="{
      'bg-slate-200 text-slate-700 dark:bg-slate-700 dark:text-slate-200': !color,
      'ring-1 ring-slate-300 ring-inset': light,
    }"
    :style="style"
    >{{ abbrev }}</span
  >
</template>
