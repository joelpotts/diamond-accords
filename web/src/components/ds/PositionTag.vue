<script setup lang="ts">
defineOptions({ name: 'DsPositionTag' })

// A fielding position (CF, 2B, P) in display type on raised, outlined with
// a 2px line: an uncut rectangle, so the outline is a plain border. lg is
// 40px tall (cards), sm 30px (phone rows).
withDefaults(defineProps<{ size?: 'lg' | 'sm' }>(), { size: 'lg' })
</script>

<template>
  <span
    :class="[
      'inline-flex shrink-0 items-center justify-center border-2 border-line bg-raised font-display text-text',
      size === 'lg' ? 'h-10 min-w-10 px-1.5 text-[15px]' : 'h-[30px] min-w-[34px] px-1 text-xs',
    ]"
    ><slot
  /></span>
</template>
