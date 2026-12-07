<script setup lang="ts">
import { computed } from 'vue'

defineOptions({ name: 'DsCrownBadge' })

// A team's crowns (E23.3): one small static crown per crown in accent-2,
// with "2 crowns" for screen readers. Nothing for 0. It never says what
// crowns lead to (no tooltip).
const props = withDefaults(defineProps<{ crowns: number; size?: 'sm' | 'md' }>(), { size: 'sm' })
const n = computed(() => Math.max(0, Math.floor(props.crowns)))
const label = computed(() => (n.value === 1 ? '1 crown' : `${n.value} crowns`))
</script>

<template>
  <span
    v-if="n > 0"
    class="inline-flex shrink-0 items-center gap-0.5 align-middle"
    :data-crowns="n"
    data-test="crown-badge"
  >
    <svg
      v-for="i in n"
      :key="i"
      viewBox="0 0 16 12"
      :class="size === 'md' ? 'h-[18px] w-6' : 'h-3 w-4'"
      aria-hidden="true"
    >
      <path
        d="M1 3 L4.5 6.5 L8 1 L11.5 6.5 L15 3 L13.5 11 L2.5 11 Z"
        class="fill-accent-2 stroke-line"
        stroke-width="1"
      />
    </svg>
    <span class="sr-only">{{ label }}</span>
  </span>
</template>
