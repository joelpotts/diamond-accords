<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import GameDayButton from '@/components/schedule/GameDayButton.vue'

defineOptions({ name: 'InningPager' })

// The play-by-play's inning picker (the Schedule's game-day strip, for
// innings): Previous and Next around a row of inning buttons, as many as
// fit in one row (never a sideways scroller), kept around the chosen one.
// The inning being played (live) is framed in accent-2; the chosen one
// fills with accent.
const props = defineProps<{
  /** innings with plays, 1..innings */
  innings: number
  /** the inning being played, while live */
  live?: number
}>()
const model = defineModel<number>({ required: true })

/** a button is 54px wide with 8px between */
const STEP = 62
const row = useTemplateRef<HTMLElement>('row')
const fit = ref(12) // until measured (and in jsdom, which has no layout)
let observer: ResizeObserver | undefined
onMounted(() => {
  if (!row.value || typeof ResizeObserver === 'undefined') return
  const measure = () => {
    const w = row.value?.clientWidth ?? 0
    if (w > 0) fit.value = Math.max(1, Math.floor((w + 8) / STEP))
  }
  observer = new ResizeObserver(measure)
  observer.observe(row.value)
  measure()
})
onBeforeUnmount(() => observer?.disconnect())

const shown = computed(() => {
  const n = Math.min(fit.value, props.innings)
  const first = Math.min(
    Math.max(1, model.value - Math.floor((n - 1) / 2)),
    Math.max(1, props.innings - n + 1),
  )
  return Array.from({ length: n }, (_, i) => first + i)
})

const arrow =
  'focus-ring w-12 shrink-0 border-2 border-line bg-surface font-display text-[22px] text-text disabled:cursor-not-allowed disabled:opacity-40'
</script>

<template>
  <nav aria-label="Innings" class="flex items-stretch gap-2" data-test="inning-pager">
    <button
      type="button"
      aria-label="Previous inning"
      :class="arrow"
      :disabled="model <= 1"
      data-test="prev-inning"
      @click="model = model - 1"
    >
      ‹
    </button>
    <!-- no overflow clip: the count fits, and a clip would cut focus rings -->
    <ol ref="row" class="m-0 flex min-w-0 flex-1 list-none gap-2 p-0">
      <li v-for="i in shown" :key="i" class="focus-ring-wrap flex shrink-0">
        <GameDayButton
          :day="i"
          :state="i === live ? 'current' : 'played'"
          :selected="i === model"
          label="INN"
          name="Inning"
          @click="model = i"
        />
      </li>
    </ol>
    <button
      type="button"
      aria-label="Next inning"
      :class="arrow"
      :disabled="model >= innings"
      data-test="next-inning"
      @click="model = model + 1"
    >
      ›
    </button>
  </nav>
</template>
