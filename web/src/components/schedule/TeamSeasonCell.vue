<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import { clock, extraMark, type TeamGame } from './scheduleSummary'

defineOptions({ name: 'TeamSeasonCell' })

// One game of a team's season on the Schedule page (redesign): the
// game-day, home (vs) or away (@) and the opponent's badge, then the result
// ("W 6-3") or the first pitch. The team's next game is framed in accent-2.
// The whole cell links to the game. Outlined and cut, so it is two layers
// (the 2px frame and a fill cut 1.17px less); the li draws the focus ring.
const props = defineProps<{
  row: TeamGame
  oppName: string
  oppColor?: string
  next?: boolean
}>()

const g = computed(() => props.row.game)
const final = computed(() => props.row.win !== undefined)
const notPlayed = computed(() => g.value.status === 'failed' || g.value.status === 'aborted')
const live = computed(() => g.value.status === 'in_progress')
const flag = computed(() => (live.value ? 'LIVE' : props.next ? 'NEXT' : extraMark(g.value)))
const result = computed(() => {
  const r = props.row
  if (final.value) return `${r.win ? 'W' : 'L'} ${r.mine}-${r.theirs}`
  if (notPlayed.value) return 'Not played'
  if (live.value) return 'Live'
  return clock(g.value.scheduledAt) || '—'
})
const label = computed(() => {
  const r = props.row
  const where = r.home ? `home against ${props.oppName}` : `away at ${props.oppName}`
  const what = final.value
    ? `${r.win ? 'won' : 'lost'} ${r.mine} to ${r.theirs}`
    : notPlayed.value
      ? 'not played'
      : live.value
        ? 'live now'
        : clock(g.value.scheduledAt)
  return [`Game-day ${g.value.gameDay}`, where, what].filter(Boolean).join(', ')
})
const fill = computed(() => (final.value ? (props.row.win ? 'bg-raised' : 'bg-surface') : 'bg-bg'))
</script>

<template>
  <li class="focus-ring-wrap flex" :data-game="g.gameId">
    <RouterLink
      :to="{ name: 'game', params: { id: g.gameId } }"
      :aria-label="label"
      :class="[
        'flex flex-auto cut-md p-0.5 text-text no-underline',
        next || live ? 'bg-accent-2' : 'bg-line',
      ]"
    >
      <span
        :class="[
          'flex flex-auto cut-md-in flex-col gap-2 px-2 pt-2 pb-2.5 md:px-3 md:pt-2.5 md:pb-3',
          fill,
        ]"
      >
        <span class="flex items-center justify-between gap-1">
          <span class="font-mono text-[11px] font-bold tracking-[0.08em] text-muted"
            >GD {{ g.gameDay }}</span
          >
          <span
            v-if="flag"
            :class="[
              'font-mono text-[10px] font-bold tracking-[0.08em]',
              next || live ? 'text-link' : 'text-muted',
            ]"
            data-test="flag"
            >{{ flag }}</span
          >
        </span>
        <span class="flex items-center gap-2">
          <span class="text-[13px] font-bold text-muted">{{ row.home ? 'vs' : '@' }}</span>
          <TeamBadge :abbrev="row.opp.abbrev" :color="oppColor" size="sm" />
        </span>
        <span
          v-if="final"
          :class="['font-display text-lg leading-none', row.win ? 'text-text' : 'text-muted']"
          data-test="result"
          >{{ result }}</span
        >
        <span
          v-else
          :class="[
            'text-sm leading-[1.2] font-semibold',
            next || live ? 'text-text' : 'text-muted',
          ]"
          data-test="result"
          >{{ result }}</span
        >
      </span>
    </RouterLink>
  </li>
</template>
