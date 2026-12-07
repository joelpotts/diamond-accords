<script setup lang="ts">
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import type { GrievanceDTO } from '@/types/api'
import { filedSeries, fullName, namedSeries } from './grievanceText'

defineOptions({ name: 'TeamGrievances' })

// The team page's Grievances (E21.1): the one the team filed and the one
// filed against it, each with its stakes and series, team names as links.
// Static text.
defineProps<{ filed: GrievanceDTO | null; named: GrievanceDTO | null }>()
</script>

<template>
  <Frame as="section" shadow="card" aria-labelledby="grievances" fill-class="px-4 py-3.5 md:px-6">
    <h2 id="grievances" class="m-0 mb-2 text-sm font-bold tracking-[0.08em] text-muted uppercase">
      Grievances
    </h2>
    <ul class="m-0 flex list-none flex-col gap-1.5 p-0 text-base leading-snug">
      <li v-if="filed" data-test="grievance-filed">
        Grievance vs. the
        <RouterLink
          :to="{ name: 'team', params: { id: filed.defendant.id } }"
          class="focus-ring cursor-pointer font-bold text-text"
          >{{ fullName(filed.defendant) }}</RouterLink
        >: {{ filed.stakes }}. {{ filedSeries(filed) }}
      </li>
      <li v-if="named" data-test="grievance-named">
        Named by the
        <RouterLink
          :to="{ name: 'team', params: { id: named.plaintiff.id } }"
          class="focus-ring cursor-pointer font-bold text-text"
          >{{ fullName(named.plaintiff) }}</RouterLink
        >: {{ named.stakes }}. {{ namedSeries(named) }}
      </li>
    </ul>
  </Frame>
</template>
