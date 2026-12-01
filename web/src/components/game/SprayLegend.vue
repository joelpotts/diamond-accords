<script setup lang="ts">
import { HIT_TYPE_LABEL, HIT_TYPE_SHAPE, markerPath } from '@/game/sprayModel'
import type { HitType } from '@/types/events'

// The spray chart's key (E12.5; restyled with the Game redesign): colour is
// the result, shape is the kind of contact, and a faded mark's distance is
// estimated. All named in text, so the meaning never rests on colour alone.
defineOptions({ name: 'SprayLegend' })

const results = [
  { label: 'Out', color: 'var(--muted)' },
  { label: 'Hit', color: 'var(--accent-2)' },
  { label: 'Home run', color: 'var(--accent)' },
  { label: 'Error', color: 'var(--text)' },
]
const hitTypes: HitType[] = ['ground_ball', 'line_drive', 'fly_ball', 'pop_up']
</script>

<template>
  <div class="flex flex-col gap-2 text-sm font-semibold text-muted" data-test="spray-legend">
    <ul
      class="m-0 flex list-none flex-wrap items-center gap-x-4 gap-y-1.5 p-0"
      aria-label="Result colours"
    >
      <li class="label-mono" aria-hidden="true">Colour = result</li>
      <li v-for="r in results" :key="r.label" class="flex items-center gap-1.5">
        <span class="block size-2.5" :style="{ background: r.color }" aria-hidden="true" />
        {{ r.label }}
      </li>
    </ul>
    <ul
      class="m-0 flex list-none flex-wrap items-center gap-x-4 gap-y-1.5 p-0"
      aria-label="Contact shapes"
    >
      <li class="label-mono" aria-hidden="true">Shape = contact</li>
      <li v-for="t in hitTypes" :key="t" class="flex items-center gap-1.5">
        <svg viewBox="-7 -7 14 14" width="12" height="12" aria-hidden="true">
          <path :d="markerPath(HIT_TYPE_SHAPE[t], 0, 0, 5)" fill="var(--text)" />
        </svg>
        {{ HIT_TYPE_LABEL[t] }}
      </li>
      <li class="flex items-center gap-1.5">
        <svg viewBox="-7 -7 14 14" width="12" height="12" aria-hidden="true">
          <circle r="5" fill="var(--text)" opacity="0.4" />
        </svg>
        Faded: distance estimated
      </li>
    </ul>
  </div>
</template>
