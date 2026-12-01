<script setup lang="ts">
defineOptions({ name: 'DsPill', inheritAttrs: false })

// A short code in mono caps with the small cut (FigCraft: Pill): a streak
// (accent-2 for a win; muted and outlined for a loss) or a stat category
// (accent). The outlined tone is two layers, a line-coloured shape and the
// fill cut 1.17px less, so the outline follows the cut corners (a border
// would be clipped there). Attributes go to the element holding the text.
withDefaults(defineProps<{ tone?: 'accent' | 'accent-2' | 'muted' }>(), { tone: 'accent-2' })
</script>

<template>
  <span v-if="tone === 'muted'" class="inline-block cut-sm bg-line p-0.5" data-test="pill-outline">
    <span
      v-bind="$attrs"
      class="block cut-sm-in bg-raised px-1.5 py-0.5 font-mono text-[13px] font-bold tracking-[0.06em] text-muted"
      ><slot
    /></span>
  </span>
  <span
    v-else
    v-bind="$attrs"
    :class="[
      'inline-block cut-sm px-2 py-1 font-mono text-[13px] font-bold tracking-[0.06em]',
      tone === 'accent' ? 'bg-accent text-on-accent' : 'bg-accent-2 text-on-accent-2',
    ]"
    ><slot
  /></span>
</template>
