<script setup lang="ts">
import { computed } from 'vue'
import type { DayState } from './scheduleSummary'

defineOptions({ name: 'GameDayButton' })

// One game-day in the Schedule page's day picker (FigCraft: Game-day
// button): "GD" over the number, in two cut layers so the 2px frame follows
// the corners. Selected fills with accent; the current day is framed in
// accent-2; played days sit on raised and upcoming ones on the ground. Its
// parent draws the focus ring (focus-ring-wrap). `label` and `name` reuse it
// for other numbered steps: the Game page's innings ("INN", "Inning").
const props = withDefaults(
  defineProps<{ day: number; state: DayState; selected: boolean; label?: string; name?: string }>(),
  { label: 'GD', name: 'Game-day' },
)

const words: Record<DayState, string> = {
  played: 'played',
  current: 'current',
  upcoming: 'upcoming',
}
const frame = computed(() =>
  props.selected ? 'bg-accent' : props.state === 'current' ? 'bg-accent-2' : 'bg-line',
)
const fill = computed(() =>
  props.selected
    ? 'bg-accent text-on-accent'
    : props.state === 'played'
      ? 'bg-raised text-text'
      : 'bg-bg text-muted',
)
</script>

<template>
  <button
    type="button"
    :aria-label="`${name} ${day}, ${words[state]}`"
    :aria-current="selected ? 'true' : undefined"
    :data-day="day"
    :data-state="state"
    :class="['h-[58px] w-[54px] cut-sm p-0.5', frame]"
  >
    <span
      :class="['flex size-full cut-sm-in flex-col items-center justify-center gap-[3px]', fill]"
    >
      <span class="font-mono text-[10px] font-bold tracking-widest">{{ label }}</span>
      <span class="font-display text-[19px] leading-none">{{ day }}</span>
    </span>
  </button>
</template>
