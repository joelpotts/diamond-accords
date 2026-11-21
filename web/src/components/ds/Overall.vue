<script setup lang="ts">
defineOptions({ name: 'DsOverall' })

// A player's Overall rating: the number in display type over a mono "OVR".
// Sizes follow the design: lg 30px (the pitcher's card), md 26px (lineup
// cards), sm 20px (phone rows).
withDefaults(defineProps<{ value: number; size?: 'lg' | 'md' | 'sm' }>(), { size: 'md' })
</script>

<template>
  <span class="flex shrink-0 flex-col items-center" :aria-label="`Overall ${value}`" role="img">
    <span
      :class="[
        'font-display leading-none',
        size === 'lg' ? 'text-[30px]' : size === 'md' ? 'text-[26px]' : 'text-xl',
      ]"
      >{{ value }}</span
    >
    <span
      :class="[
        'font-mono font-bold tracking-[0.1em] text-muted',
        size === 'sm' ? 'text-[9px]' : 'text-[10px]',
      ]"
      >OVR</span
    >
  </span>
</template>
