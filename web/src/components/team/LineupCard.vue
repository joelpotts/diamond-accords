<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { LineupEntryDTO } from '@/types/api'
import Frame from '@/components/ds/Frame.vue'
import NumberChip from '@/components/ds/NumberChip.vue'
import PositionTag from '@/components/ds/PositionTag.vue'
import Overall from '@/components/ds/Overall.vue'
import RatingRow from '@/components/ds/RatingRow.vue'
import AbilityTag from '@/components/ds/AbilityTag.vue'
import { handsLine, ratingRows } from './teamSummary'

defineOptions({ name: 'LineupCard' })

// One player of the batting order on the Team page (redesign, md and up):
// order and position, name (to the player page), hands and Overall; the
// four ratings against the league average; the abilities, whose
// descriptions open on hover, focus or tap.
const props = defineProps<{ entry: LineupEntryDTO }>()

const p = computed(() => props.entry.player)
const label = computed(
  () =>
    `${props.entry.slot}. ${p.value.displayName}, ${props.entry.position}, overall ${p.value.ratings.overall}`,
)
</script>

<template>
  <Frame
    as="article"
    :aria-label="label"
    :data-player="p.id"
    fill-class="flex flex-col gap-3.5 px-[18px] py-4"
  >
    <div class="flex items-center gap-2.5">
      <NumberChip :size="40" tone="accent-2">{{ entry.slot }}</NumberChip>
      <PositionTag>{{ entry.position }}</PositionTag>
      <div class="flex min-w-0 flex-auto flex-col gap-0.5">
        <RouterLink
          :to="{ name: 'player', params: { id: p.id } }"
          class="focus-ring truncate text-[17px] leading-[1.2] font-bold text-text no-underline"
          :title="p.displayName"
          >{{ p.displayName }}</RouterLink
        >
        <span class="text-[13px] font-medium text-muted">{{ handsLine(p) }}</span>
      </div>
      <Overall :value="p.ratings.overall" />
    </div>
    <div class="flex flex-col gap-[7px]">
      <RatingRow
        v-for="r in ratingRows(p.ratings)"
        :key="r.label"
        :label="r.label"
        :value="r.value"
      />
    </div>
    <div class="mt-auto flex min-h-[30px] flex-wrap gap-1.5">
      <AbilityTag v-for="a in entry.abilities" :key="a.id" :ability="a" />
      <span v-if="!entry.abilities.length" class="self-center text-[13px] font-medium text-muted"
        >No abilities</span
      >
    </div>
  </Frame>
</template>
