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
import StatBar from '@/components/ds/StatBar.vue'
import StatTile from '@/components/ds/StatTile.vue'
import { pitchLabel } from '@/game/ratings'
import { SEALED_SHORT } from '@/components/league/sealedCopy'
import { pitcherLine, two } from './teamSummary'

defineOptions({ name: 'PitcherCard' })

// The team's pitcher on the Team page (redesign, "On the mound"): order and
// position, name (to the player page), hands and place in the order,
// Overall; the Pitching and Batting ratings (pitchers bat) and abilities;
// the repertoire with each pitch's grade; the season line as tiles.
// While the team's season is sealed (E17.3) the tiles say so instead.
const props = defineProps<{ entry: LineupEntryDTO; sealed?: boolean }>()

const p = computed(() => props.entry.player)
const line = computed(() => props.entry.pitching)
const season = computed(() => {
  const l = line.value
  if (!l) return []
  return [
    { label: 'Win-loss', value: `${l.w}-${l.l}` },
    { label: 'Earned run avg.', value: two(l.era) },
    { label: 'Strikeouts', value: l.so },
    { label: 'Innings', value: l.ip },
    { label: 'WHIP', value: two(l.whip) },
    { label: 'Walks', value: l.bb },
  ]
})
</script>

<template>
  <Frame
    as="article"
    :aria-label="`${p.displayName}, pitcher`"
    data-test="team-pitcher"
    fill-class="flex flex-wrap gap-5 p-4 md:gap-7 md:px-6 md:py-[22px]"
  >
    <div class="flex min-w-0 flex-[1_1_280px] flex-col gap-3.5">
      <!-- a grid, so the order and position boxes centre on the name's own
           lines (one or two) and the hands line sits under the name -->
      <div class="grid grid-cols-[auto_auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-0.5">
        <NumberChip :size="40" tone="accent-2">{{ entry.slot }}</NumberChip>
        <PositionTag>{{ entry.position }}</PositionTag>
        <RouterLink
          :to="{ name: 'player', params: { id: p.id } }"
          class="focus-ring font-display text-[22px] leading-[1.15] text-text no-underline"
          >{{ p.displayName }}</RouterLink
        >
        <Overall :value="p.ratings.overall" size="lg" class="row-span-2 self-center" />
        <span class="col-start-3 text-sm font-semibold text-muted" data-test="pitcher-meta">{{
          pitcherLine(entry)
        }}</span>
      </div>
      <div class="flex flex-col gap-2">
        <RatingRow
          v-if="(p.ratings.pitching ?? 0) > 0"
          label="Pitching"
          :value="p.ratings.pitching!"
          size="lg"
        />
        <RatingRow label="Batting" :value="p.ratings.batting" size="lg" />
      </div>
      <div v-if="entry.abilities.length" class="flex flex-wrap gap-1.5">
        <AbilityTag v-for="a in entry.abilities" :key="a.id" :ability="a" />
      </div>
    </div>

    <div class="flex min-w-0 flex-[1_1_240px] flex-col gap-2" data-test="repertoire">
      <span class="label-mono text-muted">Repertoire</span>
      <div
        v-for="pt in entry.pitches ?? []"
        :key="pt.kind"
        class="grid grid-cols-[minmax(0,1fr)_36px] items-center gap-x-3 gap-y-1 border-2 border-line bg-raised px-2.5 py-2"
      >
        <span class="text-[15px] font-bold">{{ pitchLabel(pt.kind) }}</span>
        <span class="text-right font-display text-[17px]">{{ pt.grade }}</span>
        <StatBar :value="pt.grade / 100" kind="grade" class="col-span-2" />
      </div>
      <span v-if="!entry.pitches?.length" class="text-muted">—</span>
    </div>

    <div v-if="line" class="flex flex-[1_1_100%] flex-col gap-2 md:flex-[0_1_280px]">
      <!-- where the three columns share a row, the tiles start level with the
           repertoire's first pitch (under its label), not at the card's top -->
      <span aria-hidden="true" class="invisible hidden label-mono lg:block">Season</span>
      <dl
        class="m-0 grid grid-cols-3 content-start gap-2 md:grid-cols-2"
        data-test="pitcher-season"
      >
        <StatTile v-for="k in season" :key="k.label" :label="k.label" :value="k.value" />
      </dl>
    </div>
    <p v-else class="m-0 flex-[0_1_280px] self-center text-muted" data-test="pitcher-season">
      {{ sealed ? SEALED_SHORT : 'No games yet this season.' }}
    </p>
  </Frame>
</template>
