<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import AbilityTag from '@/components/ds/AbilityTag.vue'
import RatingRow from '@/components/ds/RatingRow.vue'
import { positionName } from '@/components/player/playerSummary'
import { hand } from '@/components/team/teamSummary'
import type { AbilitySummary } from '@/types/abilities'
import type { PlayerMeta } from '@/composables/useGamePlayers'
import type { LastSeason } from '@/game/lastSeason'
import type { TeamRef } from '@/types/api'
import { avg, ordinal } from '@/utils/format'

defineOptions({ name: 'MatchupCard' })

// The batter or the pitcher of a game in progress (the Replay design's
// matchup card): the role and team badge, the name (to the player page),
// position, hand and batting order or pitch count, the abilities, today's
// line and last season's (E17.3: the season before the game's, in every
// game, sealed or not), and the visible ratings against the league
// average. Fixed text lines, so a new batter never moves the page.
const props = defineProps<{
  role: 'batter' | 'pitcher'
  player?: PlayerMeta
  team?: TeamRef
  /** today's line, already formatted ("1-for-2, 2B, BB") */
  today: string
  /** last season's line (game/lastSeason.ts); "Last season", "—" until it loads */
  last?: LastSeason
  abilities?: readonly AbilitySummary[]
  pitches?: number
}>()

const meta = computed(() => {
  const p = props.player
  if (!p) return ''
  return props.role === 'batter'
    ? `${positionName(p.pos)} · Bats ${hand(p.bats)} · ${ordinal(p.order)} in the order`
    : `Pitcher · Throws ${hand(p.throws)}${props.pitches !== undefined ? ` · ${props.pitches} pitches` : ''}`
})
const lastLabel = computed(() => props.last?.label ?? 'Last season')
const season = computed(() => {
  const s = props.last?.line
  if (!s) return '—'
  if (props.role === 'pitcher') return s.era !== undefined ? `${s.era.toFixed(2)} ERA` : '—'
  const parts = [
    s.avg !== undefined ? `${avg(s.avg)} AVG` : '',
    s.hr !== undefined ? `${s.hr} HR` : '',
  ]
  return parts.filter(Boolean).join(' · ') || '—'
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
    :aria-label="role === 'batter' ? 'At bat' : 'Pitching'"
    class="flex min-w-0 flex-col border-2 border-line bg-surface"
    :data-test="`card-${role}`"
  >
    <div
      class="flex items-center justify-between gap-3 border-b-2 border-line bg-raised px-3.5 py-2.5"
    >
      <span class="label-mono">{{ role === 'batter' ? 'At bat' : 'Pitching' }}</span>
      <TeamBadge v-if="team" :abbrev="team.abbrev" :color="team.colors[0]" size="sm" ring />
    </div>
    <div class="flex flex-col gap-3 p-3.5">
      <p v-if="!player" class="m-0 text-muted" data-test="unknown">Waiting for the next batter…</p>
      <template v-else>
        <div class="flex flex-col gap-1">
          <RouterLink
            :to="{ name: 'player', params: { id: player.player.id } }"
            class="focus-ring max-w-full self-start truncate font-display text-lg leading-tight text-text no-underline"
            :title="player.player.displayName"
            data-test="name"
            >{{ player.player.displayName }}</RouterLink
          >
          <span
            class="truncate text-[13px] font-semibold text-muted"
            :title="meta"
            data-test="meta"
            >{{ meta }}</span
          >
        </div>
        <ul
          v-if="abilities?.length"
          class="m-0 flex list-none flex-wrap gap-1.5 p-0"
          aria-label="Abilities"
          data-test="abilities"
        >
          <li v-for="a in abilities" :key="a.id"><AbilityTag :ability="a" /></li>
        </ul>
        <dl class="m-0 grid grid-cols-2 gap-2">
          <div class="flex flex-col gap-1 border-2 border-line px-2.5 py-2">
            <dt class="font-mono text-[10px] font-bold tracking-[0.1em] text-muted uppercase">
              Today
            </dt>
            <dd
              class="m-0 line-clamp-3 h-[4.125em] text-[15px] leading-snug font-semibold"
              :title="today || '—'"
              data-test="today"
            >
              {{ today || '—' }}
            </dd>
          </div>
          <div class="flex flex-col gap-1 border-2 border-line px-2.5 py-2">
            <dt
              class="font-mono text-[10px] font-bold tracking-[0.1em] text-muted uppercase"
              :title="last?.title"
              data-test="last-label"
            >
              {{ lastLabel }}
            </dt>
            <dd
              class="m-0 line-clamp-3 h-[4.125em] text-[15px] leading-snug font-semibold"
              :title="season"
              data-test="season"
            >
              {{ season }}
            </dd>
          </div>
        </dl>
        <div v-if="bars.length" class="flex flex-col gap-1.5">
          <RatingRow v-for="b in bars" :key="b.label" :label="b.label" :value="b.value" />
        </div>
      </template>
    </div>
  </section>
</template>
