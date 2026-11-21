<script setup lang="ts">
import { computed } from 'vue'
import { readableTextColor } from '@/utils/color'

defineOptions({ name: 'DsTeamBadge' })

// A team's code on its colour (TeamRef.colors[0], generated per team), in
// display type with the small cut: a solid block, no border (the design).
// Without a colour it falls back to raised.
// Sizes: xl for a team header (96×64), md for game cards (68×42), row for
// table rows (60×36), sm for compact lists (52×30), xs for game-log cards
// (44×26). `ring` outlines it with a 2px line that follows the cut (two
// layers: a clipped border would break at the corners).
const props = withDefaults(
  defineProps<{
    abbrev: string
    color?: string
    size?: 'xl' | 'md' | 'row' | 'sm' | 'xs'
    ring?: boolean
  }>(),
  { size: 'md', ring: false },
)

const style = computed(() =>
  props.color ? { backgroundColor: props.color, color: readableTextColor(props.color) } : undefined,
)
const SIZES = {
  xl: 'h-16 w-24 text-[26px]',
  md: 'h-[42px] w-[68px] text-[17px]',
  row: 'h-9 w-[60px] text-[15px]',
  sm: 'h-[30px] w-[52px] text-[13px]',
  xs: 'h-[26px] w-11 text-[11px]',
} as const
</script>

<template>
  <span v-if="ring" class="inline-flex shrink-0 cut-sm bg-line p-0.5" data-test="team-badge-ring">
    <span
      :class="[
        'inline-flex cut-sm-in items-center justify-center font-display',
        SIZES[size],
        { 'bg-raised text-text': !color },
      ]"
      :style="style"
      data-test="team-badge"
      >{{ abbrev }}</span
    >
  </span>
  <span
    v-else
    :class="[
      'inline-flex shrink-0 cut-sm items-center justify-center font-display',
      SIZES[size],
      { 'bg-raised text-text': !color },
    ]"
    :style="style"
    data-test="team-badge"
    >{{ abbrev }}</span
  >
</template>
