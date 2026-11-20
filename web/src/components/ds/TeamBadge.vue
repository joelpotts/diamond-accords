<script setup lang="ts">
import { computed } from 'vue'
import { readableTextColor } from '@/utils/color'

defineOptions({ name: 'DsTeamBadge' })

// A team's code on its colour (TeamRef.colors[0], generated per team), in
// display type with the small cut. A faint inner edge keeps near-white
// colours visible on light themes. Without a colour it falls back to raised.
const props = withDefaults(defineProps<{ abbrev: string; color?: string; size?: 'md' | 'sm' }>(), {
  size: 'md',
})

const style = computed(() =>
  props.color ? { backgroundColor: props.color, color: readableTextColor(props.color) } : undefined,
)
</script>

<template>
  <span
    :class="[
      'inline-flex shrink-0 cut-sm items-center justify-center font-display shadow-[inset_0_0_0_2px_rgb(0_0_0/0.18)]',
      size === 'sm' ? 'h-[30px] w-[52px] text-[13px]' : 'h-[42px] w-[68px] text-[17px]',
      { 'bg-raised text-text': !color },
    ]"
    :style="style"
    data-test="team-badge"
    >{{ abbrev }}</span
  >
</template>
