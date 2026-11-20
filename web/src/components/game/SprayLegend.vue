<script setup lang="ts">
import {
  HIT_TYPE_LABEL,
  HIT_TYPE_SHAPE,
  OUTCOME_COLOR,
  OUTCOME_LABEL,
  markerPath,
  type SprayOutcome,
} from '@/game/sprayModel'
import type { HitType } from '@/types/events'

// The spray chart's key (E12.5): colour is the outcome, shape is the kind of
// hit, and a hollow marker means the distance is a guess. Both are named in
// text, so the meaning never rests on colour alone.
defineOptions({ name: 'SprayLegend' })

const outcomes: SprayOutcome[] = ['out', 'single', 'double', 'triple', 'home_run', 'error']
const hitTypes: HitType[] = ['ground_ball', 'line_drive', 'fly_ball', 'pop_up']
</script>

<template>
  <div class="space-y-1 text-xs text-slate-600 dark:text-slate-400" data-test="spray-legend">
    <ul class="flex flex-wrap gap-x-3 gap-y-1" aria-label="Outcome colours">
      <li v-for="o in outcomes" :key="o" class="flex items-center gap-1">
        <svg viewBox="-6 -6 12 12" width="12" height="12" aria-hidden="true">
          <circle r="5" :fill="OUTCOME_COLOR[o]" />
        </svg>
        {{ OUTCOME_LABEL[o] }}
      </li>
    </ul>
    <ul class="flex flex-wrap gap-x-3 gap-y-1" aria-label="Hit shapes">
      <li v-for="t in hitTypes" :key="t" class="flex items-center gap-1">
        <svg viewBox="-7 -7 14 14" width="12" height="12" aria-hidden="true">
          <path :d="markerPath(HIT_TYPE_SHAPE[t], 0, 0, 5)" fill="currentColor" />
        </svg>
        {{ HIT_TYPE_LABEL[t] }}
      </li>
      <li class="flex items-center gap-1">
        <svg viewBox="-7 -7 14 14" width="12" height="12" aria-hidden="true">
          <circle r="4" fill="none" stroke="currentColor" stroke-width="1.6" />
        </svg>
        Hollow: distance is estimated
      </li>
    </ul>
  </div>
</template>
