<script setup lang="ts">
import { computed } from 'vue'
import { readableTextColor } from '@/utils/color'

defineOptions({ name: 'DsTeamBadge' })

// A team's code on its colour (TeamRef.colors[0], generated per team), in
// display type with the small cut: a solid block, no border (the design).
// Without a colour it falls back to raised.
// Sizes: xl for a team header (96×64), md for game cards (68×42), row for
// table rows (60×36), sm for compact lists (52×30).
const props = withDefaults(
  defineProps<{ abbrev: string; color?: string; size?: 'xl' | 'md' | 'row' | 'sm' }>(),
  { size: 'md' },
)

const style = computed(() =>
  props.color ? { backgroundColor: props.color, color: readableTextColor(props.color) } : undefined,
)
</script>

<template>
  <span
    :class="[
      'inline-flex shrink-0 cut-sm items-center justify-center font-display',
      size === 'sm'
        ? 'h-[30px] w-[52px] text-[13px]'
        : size === 'row'
          ? 'h-9 w-[60px] text-[15px]'
          : size === 'xl'
            ? 'h-16 w-24 text-[26px]'
            : 'h-[42px] w-[68px] text-[17px]',
      { 'bg-raised text-text': !color },
    ]"
    :style="style"
    data-test="team-badge"
    >{{ abbrev }}</span
  >
</template>
