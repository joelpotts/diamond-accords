<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from 'vue-router'

defineOptions({ name: 'DsActionLink' })

// A call-to-action link drawn as the design's cut button: accent fill
// (primary) or accent-2 (secondary). The cut would clip a focus ring, so
// the ring is drawn by the unclipped wrapper (focus-ring-wrap).
withDefaults(defineProps<{ to: RouteLocationRaw; variant?: 'primary' | 'secondary' }>(), {
  variant: 'primary',
})
</script>

<template>
  <span class="focus-ring-wrap inline-flex">
    <RouterLink
      :to="to"
      :class="[
        'flex min-h-12 items-center cut-md px-6 text-base font-bold tracking-[0.06em] uppercase no-underline',
        variant === 'primary' ? 'bg-accent text-on-accent' : 'bg-accent-2 text-on-accent-2',
      ]"
      ><slot
    /></RouterLink>
  </span>
</template>
