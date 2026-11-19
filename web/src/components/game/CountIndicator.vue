<script setup lang="ts">
import { computed } from 'vue'

// Balls, strikes and outs as lights (E7.2 builds on this; the Live Board
// tile uses size sm). Purely presentational: primitive props only.
const props = withDefaults(
  defineProps<{
    balls: number
    strikes: number
    outs: number
    size?: 'sm' | 'md'
  }>(),
  { size: 'md' },
)

const clamp = (n: number, max: number) => Math.min(Math.max(Math.trunc(n) || 0, 0), max)

const rows = computed(() => [
  { label: 'B', on: clamp(props.balls, 3), of: 3, color: 'bg-emerald-500' },
  { label: 'S', on: clamp(props.strikes, 2), of: 2, color: 'bg-amber-500' },
  { label: 'O', on: clamp(props.outs, 2), of: 2, color: 'bg-red-500' },
])

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
const label = computed(
  () =>
    `${plural(clamp(props.balls, 3), 'ball')}, ${plural(clamp(props.strikes, 2), 'strike')}, ${plural(clamp(props.outs, 2), 'out')}`,
)
</script>

<template>
  <div
    role="img"
    :aria-label="label"
    :class="['grid gap-0.5', size === 'sm' ? 'text-[10px]' : 'text-xs']"
  >
    <div v-for="row in rows" :key="row.label" class="flex items-center gap-1" aria-hidden="true">
      <span class="w-2.5 font-semibold text-slate-500 dark:text-slate-400">{{ row.label }}</span>
      <span
        v-for="i in row.of"
        :key="i"
        :data-on="i <= row.on"
        :class="[
          'rounded-full transition-[background-color,transform] duration-200 motion-reduce:transition-none',
          size === 'sm' ? 'size-2' : 'size-3',
          i <= row.on ? [row.color, 'scale-110'] : 'bg-slate-300 dark:bg-slate-700',
        ]"
      />
    </div>
  </div>
</template>
