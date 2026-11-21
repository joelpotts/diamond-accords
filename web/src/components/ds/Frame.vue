<script setup lang="ts">
import type { Component } from 'vue'

defineOptions({ name: 'DsFrame', inheritAttrs: false })

// The design system's framed shape: an unclipped wrapper carrying the hard
// shadow, a line-coloured frame padded 3px with the theme's corner cut, and
// the fill cut 1.76px less so the frame stays an even 3px on the diagonal.
// `as` is the frame's element (e.g. RouterLink for a card that is one link);
// attributes go to it. A focusable frame gets its focus ring from the
// unclipped wrapper (focus-ring-wrap): the cut would clip its own.
withDefaults(
  defineProps<{
    as?: string | Component
    shadow?: 'card' | 'panel' | 'none'
    /** a big moment: the frame in accent-2 instead of line */
    highlight?: boolean
    /** classes for the fill (padding, layout) */
    fillClass?: string
  }>(),
  { as: 'div', shadow: 'card', highlight: false, fillClass: '' },
)
</script>

<template>
  <div
    :class="[
      'focus-ring-wrap h-full min-w-0',
      shadow === 'card' ? 'drop-card' : shadow === 'panel' ? 'drop-panel' : '',
    ]"
  >
    <component
      :is="as"
      v-bind="$attrs"
      :class="[
        'block h-full cut p-[3px] text-text no-underline',
        highlight ? 'bg-accent-2' : 'bg-line',
      ]"
    >
      <div :class="['h-full cut-in bg-surface', fillClass]">
        <slot />
      </div>
    </component>
  </div>
</template>
