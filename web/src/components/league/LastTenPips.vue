<script setup lang="ts">
import { computed } from 'vue'
import type { StandingsRowDTO } from '@/types/api'
import { lastTen } from './standingsSummary'

defineOptions({ name: 'LastTenPips' })

// A team's last results as squares, oldest on the left: filled (accent-2)
// for a win, hollow for a loss. One image with a text label.
const props = withDefaults(defineProps<{ row: StandingsRowDTO; size?: 'sm' | 'lg' }>(), {
  size: 'sm',
})
const ten = computed(() => lastTen(props.row))
</script>

<template>
  <span role="img" :aria-label="ten.label" :class="['flex', size === 'lg' ? 'gap-1' : 'gap-[3px]']">
    <span
      v-for="(win, i) in ten.results"
      :key="i"
      :data-win="win"
      :class="[
        'border-2 border-line',
        size === 'lg' ? 'size-[22px]' : 'size-[11px]',
        win ? 'bg-accent-2' : 'bg-raised',
      ]"
    />
  </span>
</template>
