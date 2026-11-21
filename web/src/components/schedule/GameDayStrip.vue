<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import type { SeasonStatus } from '@/types/api'
import { dayState, type DayState } from './scheduleSummary'

defineOptions({ name: 'GameDayStrip' })

// The Schedule page's game-day picker (redesign): Previous and Next around
// a row of game-day buttons, as many as fit in one row (never a sideways
// scroller), kept around the chosen day. Each shows whether the day is
// played, current or upcoming; the legend says which is which. A "Go to"
// select reaches any day of a long season in one step.
const props = defineProps<{
  gameDays: number
  current: number
  status?: SeasonStatus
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

const days = computed(() => {
  const n = Math.min(fit.value, props.gameDays)
  const first = Math.min(
    Math.max(1, model.value - Math.floor((n - 1) / 2)),
    Math.max(1, props.gameDays - n + 1),
  )
  return Array.from({ length: n }, (_, i) => {
    const d = first + i
    return { n: d, state: dayState(d, props.current, props.status) }
  })
})

const words: Record<DayState, string> = {
  played: 'played',
  current: 'current',
  upcoming: 'upcoming',
}
const frame = (d: { n: number; state: DayState }) =>
  d.n === model.value ? 'bg-accent' : d.state === 'current' ? 'bg-accent-2' : 'bg-line'
const fill = (d: { n: number; state: DayState }) =>
  d.n === model.value
    ? 'bg-accent text-on-accent'
    : d.state === 'played'
      ? 'bg-raised text-text'
      : 'bg-bg text-muted'

const arrow =
  'focus-ring w-12 shrink-0 border-2 border-line bg-surface font-display text-[22px] text-text disabled:cursor-not-allowed disabled:opacity-40'
</script>

<template>
  <section aria-label="Game-days" class="flex flex-col gap-3">
    <div class="flex items-stretch gap-2">
      <button
        type="button"
        aria-label="Previous game-day"
        :class="arrow"
        :disabled="model <= 1"
        data-test="prev-day"
        @click="model = model - 1"
      >
        ‹
      </button>
      <!-- no overflow clip: the count fits, and a clip would cut focus rings -->
      <ol ref="row" class="m-0 flex min-w-0 flex-1 list-none gap-2 p-0">
        <li v-for="d in days" :key="d.n" class="focus-ring-wrap flex shrink-0">
          <button
            type="button"
            :aria-label="`Game-day ${d.n}, ${words[d.state]}`"
            :aria-current="d.n === model ? 'true' : undefined"
            :data-day="d.n"
            :data-state="d.state"
            :class="['h-[58px] w-[54px] cut-sm p-0.5', frame(d)]"
            @click="model = d.n"
          >
            <span
              :class="[
                'flex size-full cut-sm-in flex-col items-center justify-center gap-[3px]',
                fill(d),
              ]"
            >
              <span class="font-mono text-[10px] font-bold tracking-widest">GD</span>
              <span class="font-display text-[19px] leading-none">{{ d.n }}</span>
            </span>
          </button>
        </li>
      </ol>
      <button
        type="button"
        aria-label="Next game-day"
        :class="arrow"
        :disabled="model >= gameDays"
        data-test="next-day"
        @click="model = model + 1"
      >
        ›
      </button>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-x-5 gap-y-3">
      <ul
        class="m-0 flex list-none flex-wrap gap-x-5 gap-y-2 p-0 text-sm font-semibold text-muted"
        aria-label="Key"
      >
        <li class="flex items-center gap-2">
          <span aria-hidden="true" class="size-3.5 border-2 border-line bg-raised" />Played
        </li>
        <li class="flex items-center gap-2">
          <span aria-hidden="true" class="size-3.5 bg-accent" />Selected
        </li>
        <li class="flex items-center gap-2">
          <span aria-hidden="true" class="size-3.5 border-2 border-accent-2 bg-bg" />Current
        </li>
        <li class="flex items-center gap-2">
          <span aria-hidden="true" class="size-3.5 border-2 border-line bg-bg" />Upcoming
        </li>
      </ul>
      <label
        class="flex items-center gap-2.5 font-mono text-xs font-bold tracking-widest text-muted uppercase"
      >
        Go to
        <select
          :value="model"
          class="focus-ring h-11 border-2 border-line bg-raised px-3 font-body text-[15px] font-semibold tracking-normal text-text normal-case"
          data-test="day-picker"
          @change="model = Number(($event.target as HTMLSelectElement).value)"
        >
          <option v-for="d in gameDays" :key="d" :value="d">
            Game-day {{ d }} of {{ gameDays }}
          </option>
        </select>
      </label>
    </div>
  </section>
</template>
