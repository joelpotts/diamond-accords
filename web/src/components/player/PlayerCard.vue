<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import RatingBar from './RatingBar.vue'
import AbilityBadge from '@/components/abilities/AbilityBadge.vue'
import type { AbilitySummary } from '@/types/abilities'
import type { PlayerMeta, SeasonLine } from '@/composables/useGamePlayers'
import { avg } from '@/utils/format'

// The current batter or pitcher (E7.5): name, position and hand, today's
// line, the season line when known, and visible ratings. Plain text and
// bars; no animation.
const props = defineProps<{
  role: 'batter' | 'pitcher'
  player?: PlayerMeta
  /** today's line, already formatted ("1-for-2, 2B, BB") */
  today: string
  season?: SeasonLine
  /** the player's abilities, as small badges (E9.5) */
  abilities?: readonly AbilitySummary[]
  /** the pitcher's pitch count */
  pitches?: number
  loading?: boolean
}>()

const title = computed(() => (props.role === 'batter' ? 'At bat' : 'Pitching'))
const hand = computed(() =>
  props.player
    ? props.role === 'batter'
      ? `Bats ${props.player.bats}`
      : `Throws ${props.player.throws}`
    : '',
)
const seasonText = computed(() => {
  const s = props.season
  if (!s) return ''
  if (props.role === 'pitcher') return s.era !== undefined ? `ERA ${s.era.toFixed(2)}` : ''
  return [s.avg !== undefined ? `AVG ${avg(s.avg)}` : '', s.hr !== undefined ? `HR ${s.hr}` : '']
    .filter(Boolean)
    .join(' · ')
})
const bars = computed(() => {
  const r = props.player?.ratings
  if (!r) return []
  return props.role === 'batter'
    ? [
        { label: 'Batting', value: r.batting },
        { label: 'Power', value: r.power },
        { label: 'Running', value: r.running },
      ]
    : [
        { label: 'Pitching', value: r.pitching ?? 0 },
        { label: 'Batting', value: r.batting },
      ].filter((b) => b.value > 0)
})
</script>

<template>
  <section
    class="space-y-2 rounded-lg border border-slate-200 bg-white p-3 dark:border-slate-800 dark:bg-slate-900"
    :aria-label="title"
    :data-test="`card-${role}`"
  >
    <h3 class="text-xs font-semibold tracking-wide text-slate-500 uppercase">{{ title }}</h3>
    <p v-if="loading" class="text-sm text-slate-500" data-test="loading">Loading…</p>
    <p v-else-if="!player" class="text-sm text-slate-500" data-test="unknown">Unknown player</p>
    <template v-else>
      <p class="font-semibold">
        <RouterLink
          :to="{ name: 'player', params: { id: player.player.id } }"
          class="underline-offset-2 hover:underline"
          data-test="name"
        >
          {{ player.player.displayName }}</RouterLink
        ><span class="font-normal text-slate-600 dark:text-slate-400">
          · {{ player.pos }} · {{ hand }}</span
        >
      </p>
      <p v-if="role === 'pitcher' && pitches !== undefined" class="text-sm" data-test="pitches">
        Pitches {{ pitches }}
      </p>
      <p class="text-sm" data-test="today"><span class="text-slate-500">Today</span> {{ today }}</p>
      <p v-if="seasonText" class="text-sm" data-test="season">
        <span class="text-slate-500">Season</span> {{ seasonText }}
      </p>
      <ul
        v-if="abilities?.length"
        class="flex flex-wrap gap-1"
        aria-label="Abilities"
        data-test="abilities"
      >
        <li v-for="a in abilities" :key="a.id"><AbilityBadge :ability="a" size="sm" /></li>
      </ul>
      <div v-if="bars.length" class="grid gap-1 pt-1">
        <RatingBar v-for="b in bars" :key="b.label" :label="b.label" :value="b.value" compact />
      </div>
    </template>
  </section>
</template>
