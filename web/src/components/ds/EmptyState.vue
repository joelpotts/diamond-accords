<script setup lang="ts">
import Frame from './Frame.vue'

defineOptions({ name: 'DsEmptyState' })

// A framed panel for "nothing here": the diamond icon, a heading, copy and
// actions. The heading's id labels the section.
defineProps<{ id: string; title: string }>()
</script>

<template>
  <Frame
    as="section"
    shadow="panel"
    :aria-labelledby="id"
    fill-class="flex flex-col items-center gap-[18px] px-6 py-14 text-center"
  >
    <svg viewBox="0 0 72 72" class="size-[72px]" fill="none" aria-hidden="true">
      <path d="M36 4 L68 36 L36 68 L4 36 Z" class="fill-raised stroke-line" stroke-width="3" />
      <path d="M36 22 L50 36 L36 50 L22 36 Z" class="stroke-muted" stroke-width="3" />
      <path d="M24 24 L48 48" class="stroke-accent" stroke-width="5" stroke-linecap="square" />
    </svg>
    <h2 :id="id" class="m-0 font-display text-[30px] leading-tight font-normal">{{ title }}</h2>
    <div class="max-w-[480px] text-lg leading-normal font-medium text-muted">
      <slot />
    </div>
    <div v-if="$slots.actions" class="mt-1.5 flex flex-wrap justify-center gap-3">
      <slot name="actions" />
    </div>
  </Frame>
</template>
