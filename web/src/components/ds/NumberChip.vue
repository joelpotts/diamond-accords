<script setup lang="ts">
defineOptions({ name: 'DsNumberChip' })

// A rank or batting-order number in display type (FigCraft: Number chip).
// `highlight` (the division leader, say) fills it with accent-2 and cuts
// it; otherwise it is the bare number in muted. md is 32px, sm 26px.
withDefaults(defineProps<{ size?: 'md' | 'sm'; highlight?: boolean }>(), {
  size: 'md',
  highlight: false,
})
</script>

<template>
  <span
    :class="[
      'inline-flex shrink-0 items-center justify-center font-display',
      size === 'sm' ? 'size-[26px] text-sm' : 'size-8 text-base',
      highlight ? 'cut-sm bg-accent-2 text-on-accent-2' : 'text-muted',
    ]"
    ><slot
  /></span>
</template>
