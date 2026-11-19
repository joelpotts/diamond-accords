<script setup lang="ts">
import { computed } from 'vue'

// The bases at a glance: three small squares, filled when occupied. No
// animation (the full diamond is E7.3).
const props = withDefaults(
  defineProps<{ first: boolean; second: boolean; third: boolean; size?: 'sm' | 'lg' }>(),
  {
    size: 'sm',
  },
)

const label = computed(() => {
  const on = (['first', 'second', 'third'] as const).filter((b) => props[b])
  if (on.length === 0) return 'Bases empty'
  if (on.length === 3) return 'Bases loaded'
  if (on.length === 1) return `Runner on ${on[0]}`
  return `Runners on ${on[0]} and ${on[1]}`
})

// Base centres on a 40×40 box, diamond pointing up: second at the top.
const bases = computed(() => [
  { key: 'second', x: 20, y: 9, on: props.second },
  { key: 'third', x: 9, y: 20, on: props.third },
  { key: 'first', x: 31, y: 20, on: props.first },
])
</script>

<template>
  <svg
    viewBox="0 0 40 32"
    :class="size === 'lg' ? 'h-20 w-24' : 'h-8 w-10'"
    role="img"
    :aria-label="label"
  >
    <rect
      v-for="b in bases"
      :key="b.key"
      :data-base="b.key"
      :data-on="b.on"
      :x="b.x - 5"
      :y="b.y - 5"
      width="10"
      height="10"
      :transform="`rotate(45 ${b.x} ${b.y})`"
      stroke-width="1.5"
      :class="
        b.on
          ? 'fill-amber-400 stroke-amber-600 dark:fill-amber-300'
          : 'fill-transparent stroke-slate-400 dark:stroke-slate-500'
      "
    />
  </svg>
</template>
