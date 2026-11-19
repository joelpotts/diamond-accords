<script setup lang="ts">
import { computed } from 'vue'
import type { RatingRow } from '@/game/ratings'

defineOptions({ name: 'RatingsRadar' })

// The applicable ratings as a radar (E12.4): a static SVG polygon on 1-100
// axes with a ring at 50 (league average). Decorative only (aria-hidden):
// the RatingBar list beside it gives the same values as text. The player
// page lazy-loads it and hides it with fewer than 3 axes.
const props = defineProps<{ ratings: readonly RatingRow[] }>()

const SIZE = 240
const C = SIZE / 2
const R = 80 // radius of 100

function point(i: number, value: number): [number, number] {
  const angle = -Math.PI / 2 + (2 * Math.PI * i) / props.ratings.length
  const r = (R * Math.min(Math.max(value, 0), 100)) / 100
  return [C + r * Math.cos(angle), C + r * Math.sin(angle)]
}
const poly = (values: number[]) =>
  values
    .map((v, i) =>
      point(i, v)
        .map((n) => n.toFixed(1))
        .join(','),
    )
    .join(' ')

const shape = computed(() => poly(props.ratings.map((r) => r.value)))
const rings = computed(() => [25, 50, 75, 100].map((v) => poly(props.ratings.map(() => v))))
const axes = computed(() =>
  props.ratings.map((r, i) => {
    const [x, y] = point(i, 100)
    const [lx, ly] = point(i, 122)
    const anchor = Math.abs(lx - C) < 4 ? 'middle' : lx > C ? 'start' : 'end'
    return { key: r.key, label: r.label, x, y, lx, ly, anchor }
  }),
)
</script>

<template>
  <svg
    :viewBox="`0 0 ${SIZE} ${SIZE}`"
    class="h-auto w-full max-w-60 text-slate-400 dark:text-slate-500"
    aria-hidden="true"
    focusable="false"
    data-test="ratings-radar"
  >
    <polygon
      v-for="(ring, i) in rings"
      :key="i"
      :points="ring"
      fill="none"
      stroke="currentColor"
      :stroke-width="i === 1 ? 1.2 : 0.5"
      :stroke-dasharray="i === 1 ? '3 2' : undefined"
    />
    <line
      v-for="a in axes"
      :key="a.key"
      :x1="C"
      :y1="C"
      :x2="a.x"
      :y2="a.y"
      stroke="currentColor"
      stroke-width="0.5"
    />
    <polygon
      :points="shape"
      class="fill-sky-500/30 stroke-sky-600 dark:stroke-sky-400"
      stroke-width="2"
      data-test="radar-shape"
    />
    <text
      v-for="a in axes"
      :key="`l-${a.key}`"
      :x="a.lx"
      :y="a.ly"
      :text-anchor="a.anchor"
      dominant-baseline="middle"
      class="fill-slate-600 text-[10px] dark:fill-slate-300"
    >
      {{ a.label }}
    </text>
  </svg>
</template>
