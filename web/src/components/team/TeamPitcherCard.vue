<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import AbilityBadge from '@/components/abilities/AbilityBadge.vue'
import RatingBar from '@/components/player/RatingBar.vue'
import { pitchLabel } from '@/game/ratings'
import type { LineupEntryDTO } from '@/types/api'

defineOptions({ name: 'TeamPitcherCard' })

// A team's pitcher (E12.4), above the lineup: there is one, who pitches
// every inning of every game (no rotation or bullpen), so the card says so.
// Pitching and Batting (pitchers bat, no DH), the repertoire and the season
// pitching line.
const props = defineProps<{ entry: LineupEntryDTO }>()

const p = computed(() => props.entry.player)
const line = computed(() => props.entry.pitching)
const two = (v: number | undefined) => (v === undefined ? '-.--' : v.toFixed(2))
</script>

<template>
  <section
    class="rounded-lg border-2 border-sky-300 bg-sky-50/60 p-4 dark:border-sky-800 dark:bg-sky-950/30"
    aria-labelledby="team-pitcher-heading"
    data-test="team-pitcher"
  >
    <div class="flex flex-wrap items-baseline justify-between gap-2">
      <h2 id="team-pitcher-heading" class="text-lg font-semibold">
        <RouterLink
          :to="{ name: 'player', params: { id: p.id } }"
          class="text-sky-800 underline-offset-2 hover:underline dark:text-sky-300"
          >{{ p.displayName }}</RouterLink
        >
      </h2>
      <p class="text-sm font-medium text-slate-600 dark:text-slate-300">
        Pitches every game · Throws {{ p.throws }} · Bats {{ p.bats }} · #{{ entry.slot }} in the
        order
      </p>
    </div>

    <div class="mt-3 grid gap-4 sm:grid-cols-2">
      <div class="space-y-1.5">
        <RatingBar
          v-if="(p.ratings.pitching ?? 0) > 0"
          label="Pitching"
          :value="p.ratings.pitching!"
        />
        <RatingBar label="Batting" :value="p.ratings.batting" />
        <p v-if="entry.abilities.length" class="flex flex-wrap gap-1 pt-1">
          <AbilityBadge v-for="a in entry.abilities" :key="a.id" :ability="a" size="sm" />
        </p>
      </div>
      <div class="space-y-2 text-sm">
        <div>
          <h3 class="text-xs font-semibold tracking-wide text-slate-500 uppercase">Repertoire</h3>
          <ul v-if="entry.pitches?.length" class="flex flex-wrap gap-x-3" data-test="repertoire">
            <li v-for="pt in entry.pitches" :key="pt.kind">
              {{ pitchLabel(pt.kind) }}
              <span class="text-slate-500 tabular-nums">{{ pt.grade }}</span>
            </li>
          </ul>
          <p v-else class="text-slate-500">—</p>
        </div>
        <p v-if="line" class="tabular-nums" data-test="pitcher-season">
          {{ line.w }}-{{ line.l }}, {{ two(line.era) }} ERA, {{ line.ip }} IP, {{ line.so }} SO,
          {{ two(line.whip) }} WHIP
        </p>
        <p v-else class="text-slate-500" data-test="pitcher-season">No games yet this season.</p>
      </div>
    </div>
  </section>
</template>
