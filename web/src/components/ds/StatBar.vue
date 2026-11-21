<script setup lang="ts">
import { computed } from 'vue'

defineOptions({ name: 'DsStatBar' })

// A thin bar for a number shown beside it as text (FigCraft: Rating bar),
// so it is decorative (aria-hidden). Plain: `value` from 0 to 1 fills from
// the left in accent (win %, a leader against the leader). Diverging:
// `value` from -1 to 1 grows from the centre tick, accent-2 up and muted
// down (run differential). The track is raised with a 1px line; give the
// width with a class.
const props = withDefaults(defineProps<{ value: number; diverging?: boolean }>(), {
  diverging: false,
})

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v || 0))
const fill = computed(() => {
  if (!props.diverging) return { left: '0', width: `${clamp(props.value, 0, 1) * 100}%` }
  const half = `${Math.abs(clamp(props.value, -1, 1)) * 50}%`
  return props.value >= 0 ? { left: '50%', width: half } : { right: '50%', width: half }
})
</script>

<template>
  <span aria-hidden="true" class="relative block h-1.5 border border-line bg-raised">
    <span
      v-if="diverging"
      class="absolute -top-1 left-1/2 h-3 w-0.5 -translate-x-1/2 bg-line"
      data-test="bar-tick"
    />
    <span
      :class="[
        'absolute inset-y-0 block',
        diverging && value < 0 ? 'bg-muted' : diverging ? 'bg-accent-2' : 'bg-accent',
      ]"
      :style="fill"
      data-test="bar-fill"
    />
  </span>
</template>
