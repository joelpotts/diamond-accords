<script setup lang="ts">
defineOptions({ name: 'DsNumberChip' })

// A rank or batting-order number in display type (FigCraft: Number chip),
// at the design's sizes (26 to 40px square). `accent-2` fills it with the
// small cut (a division leader, a batting-order slot); `inverse` is text on
// surface (the Σ of a totals row); `plain` is the bare number in muted.
withDefaults(
  defineProps<{ size?: 26 | 28 | 30 | 32 | 40; tone?: 'plain' | 'accent-2' | 'inverse' }>(),
  { size: 32, tone: 'plain' },
)

const SIZES = {
  26: 'size-[26px] text-sm',
  28: 'size-7 text-[13px]',
  30: 'size-[30px] text-[15px]',
  32: 'size-8 text-base',
  40: 'size-10 text-xl',
} as const
</script>

<template>
  <span
    :class="[
      'inline-flex shrink-0 items-center justify-center font-display',
      SIZES[size],
      tone === 'accent-2'
        ? 'cut-sm bg-accent-2 text-on-accent-2'
        : tone === 'inverse'
          ? 'cut-sm bg-text text-surface'
          : 'text-muted',
    ]"
    ><slot
  /></span>
</template>
