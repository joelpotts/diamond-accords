<script setup lang="ts">
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import { teamName } from '@/offseason/copy'
import type { HistoryRecordDTO } from '@/types/api'

defineOptions({ name: 'RecordsGrid' })

// The History page's all-time records (E23.2): one tile per record, its
// label, value, team and season (single-season records only).
defineProps<{ records: HistoryRecordDTO[] }>()
</script>

<template>
  <ul
    class="m-0 grid list-none grid-cols-1 gap-3 p-0 sm:grid-cols-2 lg:grid-cols-[repeat(auto-fill,minmax(260px,1fr))]"
    data-test="records"
  >
    <li v-for="r in records" :key="r.id" class="min-w-0" :data-record="r.id">
      <Frame as="article" fill-class="flex flex-col gap-2 p-4">
        <span class="text-[13px] leading-tight font-semibold text-muted">{{ r.label }}</span>
        <span class="font-display text-[30px] leading-none text-link">{{ r.value }}</span>
        <span class="flex flex-wrap items-center gap-x-2 gap-y-1 text-[15px]">
          <TeamBadge :abbrev="r.team.abbrev" :color="r.team.colors[0]" size="sm" />
          <RouterLink
            :to="{ name: 'team', params: { id: r.team.id } }"
            class="focus-ring font-bold text-text no-underline hover:underline"
            >{{ teamName(r.team) }}</RouterLink
          >
          <span v-if="r.seasonNumber" class="text-muted">Season {{ r.seasonNumber }}</span>
        </span>
      </Frame>
    </li>
  </ul>
</template>
