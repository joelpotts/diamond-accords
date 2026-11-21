<script setup lang="ts">
import GlossaryCard from './GlossaryCard.vue'

defineOptions({ name: 'DsGlossary' })

// A page's glossary: Glossary cards in a grid, one column on phones, two
// from md and four from lg. `current` highlights the entry with that code.
// `collapsed` hides the list on phones only (a Show all button opens it);
// larger screens always show it. Attributes (id, data-test) go to the dl.
withDefaults(
  defineProps<{
    items: readonly { term: string; abbr: string; text: string }[]
    current?: string
    collapsed?: boolean
  }>(),
  { current: undefined, collapsed: false },
)
</script>

<template>
  <dl
    :class="[
      'm-0 grid-cols-1 gap-3 md:grid md:grid-cols-2 lg:grid-cols-4',
      collapsed ? 'hidden' : 'grid',
    ]"
  >
    <GlossaryCard
      v-for="g in items"
      :key="g.abbr"
      :term="g.term"
      :abbr="g.abbr"
      :current="g.abbr === current"
      >{{ g.text }}</GlossaryCard
    >
  </dl>
</template>
