<script setup lang="ts">
defineOptions({ name: 'DsCategoryTab', inheritAttrs: false })

// A small cut toggle for a stat category (FigCraft: Category tab): the
// category's code in mono caps, filled with accent when chosen. Several sit
// in a wrapping role="group". The unclipped wrapper draws the focus ring
// the cut would clip. Attributes (aria-label, title, data-*) go to the
// button.
defineProps<{ pressed: boolean }>()
</script>

<template>
  <span class="focus-ring-wrap flex">
    <button
      v-bind="$attrs"
      type="button"
      :aria-pressed="pressed"
      :class="[
        'min-h-11 min-w-14 cut-sm px-3.5 font-mono text-xs font-bold tracking-[0.06em]',
        pressed ? 'bg-accent text-on-accent' : 'bg-raised text-text',
      ]"
    >
      <slot />
    </button>
  </span>
</template>
