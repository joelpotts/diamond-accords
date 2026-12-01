<script setup lang="ts">
import { computed } from 'vue'

defineOptions({ name: 'DsStatBar' })

// A thin bar for a number shown beside it as text (FigCraft: Rating bar),
// so it is decorative (aria-hidden). `value` runs 0 to 1 (-1 to 1 when
// diverging). Give the width with a class.
//   plain: raised with a 1px line, filled from the left in accent (win %,
//     a leader against the leader).
//   diverging: plain, but growing from a centre tick: accent-2 up, muted
//     down (run differential).
//   rating: a 1-100 rating against the league average: a 2px line round
//     the track and the fill, accent-2 from 50 up and muted below, and a
//     text-coloured tick at 50. `size` md is 8px tall, lg 10px, xl 12px; `track`
//     surface sits it on a raised panel.
//   grade: a pitch grade, 6px on the ground, accent-2 from 50 up.
const props = withDefaults(
  defineProps<{
    value: number
    diverging?: boolean
    kind?: 'plain' | 'rating' | 'grade'
    size?: 'md' | 'lg' | 'xl'
    track?: 'raised' | 'surface'
  }>(),
  { diverging: false, kind: 'plain', size: 'md', track: 'raised' },
)

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v || 0))
const fill = computed(() => {
  if (!props.diverging) return { left: '0', width: `${clamp(props.value, 0, 1) * 100}%` }
  const half = `${Math.abs(clamp(props.value, -1, 1)) * 50}%`
  return props.value >= 0 ? { left: '50%', width: half } : { right: '50%', width: half }
})
const high = computed(() => props.value >= 0.5)
</script>

<template>
  <span
    aria-hidden="true"
    :class="[
      'relative block',
      kind === 'plain'
        ? 'h-1.5 border border-line bg-raised'
        : kind === 'grade'
          ? 'h-1.5 bg-bg'
          : [
              size === 'xl' ? 'h-3' : size === 'lg' ? 'h-2.5' : 'h-2',
              track === 'surface' ? 'bg-surface' : 'bg-raised',
              'shadow-[inset_0_0_0_2px_var(--line)]',
            ],
    ]"
  >
    <span
      v-if="diverging"
      class="absolute -top-1 left-1/2 h-3 w-0.5 -translate-x-1/2 bg-line"
      data-test="bar-tick"
    />
    <span
      :class="[
        'absolute inset-y-0 block',
        kind === 'plain'
          ? diverging && value < 0
            ? 'bg-muted'
            : diverging
              ? 'bg-accent-2'
              : 'bg-accent'
          : high
            ? 'bg-accent-2'
            : 'bg-muted',
        kind === 'rating' ? 'shadow-[inset_0_0_0_2px_var(--line)]' : '',
      ]"
      :style="fill"
      data-test="bar-fill"
    />
    <span
      v-if="kind === 'rating'"
      :class="[
        'absolute left-1/2 w-0.5 -translate-x-1/2 bg-text',
        size === 'xl' ? '-top-1 h-5' : size === 'lg' ? '-top-[3px] h-4' : '-top-[3px] h-3.5',
      ]"
      data-test="bar-tick"
    />
  </span>
</template>
