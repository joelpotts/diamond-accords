<script setup lang="ts">
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import { teamName } from '@/offseason/copy'
import type { HistoryDTO } from '@/types/api'

defineOptions({ name: 'HopperHistory' })

// The History page's Hopper (E23.2): one line per reset, newest first, and
// how many wait in the pool. It never says what the Hopper is.
defineProps<{ hopper: HistoryDTO['hopper'] }>()

const returnsLine = (n: number) => (n === 1 ? '1 return' : `${n} returns`)
</script>

<template>
  <Frame as="div" fill-class="flex flex-col gap-3 p-4 md:p-5" data-test="hopper-history">
    <ul v-if="hopper.resets.length" class="m-0 flex list-none flex-col gap-2 p-0">
      <li v-for="r in hopper.resets" :key="r.seasonId + r.team.id" data-test="hopper-reset">
        <span class="font-semibold">Season {{ r.seasonNumber }}:</span>
        {{ ' ' }}
        <RouterLink
          :to="{ name: 'team', params: { id: r.team.id }, query: { tab: 'history' } }"
          class="focus-ring font-bold text-text no-underline hover:underline"
          >{{ teamName(r.team) }}</RouterLink
        >
        <span v-if="r.returns" class="text-muted"> · {{ returnsLine(r.returns) }}</span>
      </li>
    </ul>
    <p v-else class="m-0 text-muted">No resets yet.</p>
    <p class="m-0 font-semibold" data-test="pool-count">In the Hopper: {{ hopper.poolCount }}</p>
  </Frame>
</template>
