<script setup lang="ts">
import { computed } from 'vue'

defineOptions({ name: 'DsBasesDiamond' })

// The bases as three diamonds, second at the top: occupied in accent-2,
// empty in raised, each with a line border.
const props = defineProps<{ first: boolean; second: boolean; third: boolean }>()

const label = computed(() => {
  const on = (
    [
      ['1st', props.first],
      ['2nd', props.second],
      ['3rd', props.third],
    ] as const
  )
    .filter(([, o]) => o)
    .map(([b]) => b)
  if (on.length === 0) return 'Bases empty'
  if (on.length === 3) return 'Bases loaded'
  if (on.length === 1) return `Runner on ${on[0]}`
  return `Runners on ${on[0]} and ${on[1]}`
})

const bases = computed(() => [
  { key: 'second', pos: 'left-5 top-1', on: props.second },
  { key: 'third', pos: 'left-1.5 top-[18px]', on: props.third },
  { key: 'first', pos: 'left-[34px] top-[18px]', on: props.first },
])
</script>

<template>
  <div role="img" :aria-label="label" class="relative h-[42px] w-[58px]">
    <span
      v-for="b in bases"
      :key="b.key"
      :data-base="b.key"
      :data-on="b.on"
      :class="[
        'absolute size-[18px] rotate-45 border-3 border-line',
        b.pos,
        b.on ? 'bg-accent-2' : 'bg-raised',
      ]"
    />
  </div>
</template>
