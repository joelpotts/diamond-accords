<script setup lang="ts">
import Frame from '@/components/ds/Frame.vue'
import Tag from '@/components/ds/Tag.vue'
import type { AuditDTO } from '@/types/api'
import PlayerLink from './PlayerLink.vue'
import TeamLine from './TeamLine.vue'

defineOptions({ name: 'AwardCard' })

// One of the Audit's eight awards (E23.1): the award, its category, the
// winner and the value.
defineProps<{ award: AuditDTO['categories'][number] }>()
</script>

<template>
  <Frame as="article" fill-class="flex flex-col gap-2 p-4" :data-award="award.id">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="m-0 font-display text-[22px] leading-tight font-normal">{{ award.awardName }}</h3>
      <Tag v-if="award.kind === 'goofy'" variant="next" size="sm">Goofy</Tag>
    </div>
    <p class="label-mono m-0 text-muted">{{ award.label }}</p>
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
      <div class="flex min-w-0 flex-col gap-1">
        <PlayerLink v-if="award.winner.player" :player="award.winner.player" />
        <TeamLine :team="award.winner.team" size="xs" />
      </div>
      <span class="font-mono text-2xl font-bold" data-test="award-value">{{ award.value }}</span>
    </div>
  </Frame>
</template>
