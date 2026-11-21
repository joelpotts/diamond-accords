<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from 'vue-router'

defineOptions({ name: 'DsActionLink' })

// A call-to-action link drawn as the design's cut button: accent fill
// (primary) or accent-2 (secondary); `sm` is the 44px in-card size. The
// cut would clip a focus ring, so the ring is drawn by the unclipped
// wrapper (focus-ring-wrap).
withDefaults(
  defineProps<{
    to: RouteLocationRaw
    variant?: 'primary' | 'secondary'
    size?: 'md' | 'sm'
  }>(),
  { variant: 'primary', size: 'md' },
)
</script>

<template>
  <span class="focus-ring-wrap inline-flex">
    <RouterLink
      :to="to"
      :class="[
        'flex items-center cut-md font-bold tracking-[0.06em] uppercase no-underline',
        size === 'sm' ? 'min-h-11 px-4 text-[15px]' : 'min-h-12 px-6 text-base',
        variant === 'primary' ? 'bg-accent text-on-accent' : 'bg-accent-2 text-on-accent-2',
      ]"
      ><slot
    /></RouterLink>
  </span>
</template>
