<script setup lang="ts">
import SectionTitle from '@/components/ds/SectionTitle.vue'
import { skyLine } from '@/offseason/copy'
import type { RevealDTO } from '@/types/api'
import OffseasonHopper from './OffseasonHopper.vue'
import RevealTeamCard from './RevealTeamCard.vue'

defineOptions({ name: 'OffseasonReveal' })

// Sunday's Reveal (E23.1), all at once: next season's sky, every team in
// the API's order (last place first, the champion last), then the Hopper.
defineProps<{ reveal: RevealDTO }>()
</script>

<template>
  <div class="flex flex-col gap-10" data-test="reveal">
    <section aria-labelledby="reveal-heading" class="flex flex-col gap-4">
      <SectionTitle id="reveal-heading">The Reveal</SectionTitle>
      <p
        v-if="reveal.sky"
        class="m-0 flex items-center gap-3 text-lg font-semibold"
        data-test="sky"
      >
        <span
          aria-hidden="true"
          class="inline-block size-6 border-2 border-line"
          :style="{ backgroundColor: reveal.sky.color }"
        />
        {{ skyLine(reveal.sky.name) }}
      </p>
      <div class="grid gap-4 md:grid-cols-2">
        <RevealTeamCard v-for="t in reveal.teams" :key="t.team.id" :entry="t" />
      </div>
    </section>
    <OffseasonHopper v-if="reveal.hopper" :hopper="reveal.hopper" />
  </div>
</template>
