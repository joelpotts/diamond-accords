<script setup lang="ts">
import { ref } from 'vue'
import type { LineupEntryDTO } from '@/types/api'
import NumberChip from '@/components/ds/NumberChip.vue'
import PositionTag from '@/components/ds/PositionTag.vue'
import Overall from '@/components/ds/Overall.vue'
import RatingRow from '@/components/ds/RatingRow.vue'
import Button from '@/components/ds/Button.vue'
import { abilityHint, handsLine, ratingRows } from './teamSummary'

defineOptions({ name: 'LineupList' })

// The batting order on phones (Team page redesign): one row per player
// (order, position, name, hands and how many abilities, Overall) that opens
// to the ratings, each ability with what it does, and the player page. One
// row open at a time.
defineProps<{ lineup: readonly LineupEntryDTO[] }>()

const open = ref<string | null>(null)
const toggle = (id: string) => (open.value = open.value === id ? null : id)
</script>

<template>
  <ol class="m-0 list-none border-2 border-line bg-surface p-0" aria-label="Batting order">
    <li
      v-for="(e, i) in lineup"
      :key="e.player.id"
      :class="i ? 'border-t-2 border-raised' : ''"
      :data-player-row="e.player.id"
    >
      <button
        type="button"
        :aria-expanded="open === e.player.id"
        :aria-controls="`lineup-${e.player.id}`"
        class="focus-ring flex min-h-16 w-full items-center gap-2.5 px-3 py-2.5 text-left text-text"
        @click="toggle(e.player.id)"
      >
        <NumberChip :size="30" tone="accent-2">{{ e.slot }}</NumberChip>
        <PositionTag size="sm">{{ e.position }}</PositionTag>
        <span class="flex min-w-0 flex-1 flex-col gap-0.5">
          <span class="truncate text-base leading-[1.2] font-bold">{{ e.player.displayName }}</span>
          <span class="text-[13px] font-medium text-muted"
            >{{ handsLine(e.player) }}{{ abilityHint(e.abilities.length) }}</span
          >
        </span>
        <Overall :value="e.player.ratings.overall" size="sm" />
        <span
          aria-hidden="true"
          :class="[
            'w-3.5 text-center font-display text-xl text-muted',
            open === e.player.id ? 'rotate-90' : '',
          ]"
          >›</span
        >
      </button>
      <div
        v-if="open === e.player.id"
        :id="`lineup-${e.player.id}`"
        class="flex flex-col gap-3 border-t-2 border-dashed border-line bg-raised px-3.5 pt-3 pb-4"
        data-test="lineup-details"
      >
        <RatingRow
          v-for="r in ratingRows(e.player.ratings)"
          :key="r.label"
          :label="r.label"
          :value="r.value"
          track="surface"
        />
        <div
          v-for="a in e.abilities"
          :key="a.id"
          class="flex flex-col gap-0.5 border-l-3 border-accent-2 pl-2.5"
          data-test="ability"
        >
          <span class="font-display text-sm">{{ a.name }}</span>
          <span class="text-sm leading-[1.35] font-medium text-muted">{{ a.description }}</span>
        </div>
        <Button
          :to="{ name: 'player', params: { id: e.player.id } }"
          variant="link"
          class="self-start"
          >Player page →</Button
        >
      </div>
    </li>
  </ol>
</template>
