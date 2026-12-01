<script setup lang="ts">
import MonoTag from './MonoTag.vue'

defineOptions({ name: 'DsGlossaryCard' })

// One "Reading this page" entry (FigCraft: Glossary card): the term, its
// code as a Mono tag, and the explanation, in a line-bordered rectangle.
// `current` marks the entry for what the page is showing (accent-2 frame on
// raised). A dt/dd pair, so it goes inside DsGlossary's dl.
withDefaults(defineProps<{ term: string; abbr: string; current?: boolean }>(), {
  current: false,
})
</script>

<template>
  <div
    :class="[
      'flex flex-col gap-1.5 border-2 px-4 py-3.5',
      current ? 'border-accent-2 bg-raised' : 'border-line bg-surface',
    ]"
  >
    <dt class="flex flex-wrap items-center gap-2 text-base font-bold">
      {{ term }}
      <MonoTag>{{ abbr }}</MonoTag>
    </dt>
    <dd class="m-0 text-[15px] leading-[1.45] font-medium text-muted"><slot /></dd>
  </div>
</template>
