<script setup lang="ts">
import { ref } from 'vue'
import SectionTitle from './SectionTitle.vue'
import Button from './Button.vue'
import Glossary from './Glossary.vue'

defineOptions({ name: 'DsGlossarySection' })

// A page's "Reading this page" section (FigCraft: the Team page's
// glossary): the section title with a Show all / Hide toggle, and the
// glossary under it. Folded away by default on every screen; the toggle
// opens it. `title` is the heading ("Reading this page", "Reading the
// standings"); `current` highlights an entry, as Glossary does. Give the
// section a :key to fold it again when the page's content changes (a tab).
withDefaults(
  defineProps<{
    title?: string
    items: readonly { term: string; abbr: string; text: string }[]
    current?: string
  }>(),
  { title: 'Reading this page', current: undefined },
)
const open = ref(false)
</script>

<template>
  <section aria-labelledby="glossary-heading" class="flex flex-col gap-4">
    <SectionTitle id="glossary-heading" alt>
      {{ title }}
      <template #aside>
        <Button
          variant="ghost"
          :aria-expanded="open"
          aria-controls="glossary-list"
          data-test="glossary-toggle"
          @click="open = !open"
        >
          {{ open ? 'Hide' : `Show all ${items.length}` }}
        </Button>
      </template>
    </SectionTitle>
    <Glossary
      id="glossary-list"
      :items="items"
      :current="current"
      :collapsed="!open"
      data-test="glossary"
    />
  </section>
</template>
