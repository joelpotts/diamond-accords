<script setup lang="ts">
import { computed } from 'vue'
import CountIndicator from './CountIndicator.vue'
import TeamChip from '@/components/common/TeamChip.vue'
import type { Half } from '@/types/events'
import type { ScoreBugStatus, TeamMeta } from '@/types/game'
import { inningLabel, ordinal } from '@/utils/format'

// The score and situation of one game: two team rows (leader in bold), the
// inning with a half arrow, and the count. Purely presentational: the
// parent passes plain values (see game/stateAdapters.ts), so it serves the
// Live Board tile (size sm) and the Live Game page (md) alike.
const props = withDefaults(
  defineProps<{
    away: TeamMeta
    home: TeamMeta
    score: { away: number; home: number }
    inning: number
    half: Half
    balls: number
    strikes: number
    outs: number
    status: ScoreBugStatus
    /** innings played, for "F/10" */
    innings?: number
    /** RFC3339, shown when pregame */
    scheduledAt?: string
    size?: 'sm' | 'md'
  }>(),
  { size: 'md', innings: undefined, scheduledAt: undefined },
)

const final = computed(() => props.status === 'final')
const finalLabel = computed(() =>
  props.innings && props.innings > 9 ? `F/${props.innings}` : 'Final',
)
const startTime = computed(() => {
  if (!props.scheduledAt || Number.isNaN(Date.parse(props.scheduledAt))) return ''
  return new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' }).format(
    new Date(props.scheduledAt),
  )
})

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
/** "Barcelona 3, Portland 2. Top of the 6th, 1 out, count 1 and 2." */
const label = computed(() => {
  const a = props.away.name ?? props.away.abbrev
  const h = props.home.name ?? props.home.abbrev
  if (props.status === 'pregame')
    return `${a} at ${h}. Pregame${startTime.value ? `, starts ${startTime.value}` : ''}.`
  const score = `${a} ${props.score.away}, ${h} ${props.score.home}.`
  if (final.value)
    return `${score} Final${props.innings && props.innings > 9 ? `, ${props.innings} innings` : ''}.`
  const half = props.half === 'top' ? 'Top' : 'Bottom'
  return `${score} ${half} of the ${ordinal(props.inning)}, ${plural(Math.min(props.outs, 3), 'out')}, count ${props.balls} and ${props.strikes}.`
})

const sm = computed(() => props.size === 'sm')
</script>

<template>
  <div
    role="group"
    :aria-label="label"
    :class="sm ? 'grid gap-2' : 'flex flex-wrap items-center justify-between gap-x-6 gap-y-3'"
    data-test="scorebug"
  >
    <!-- Inning (or Final / Pregame) and the count; extras (e.g. bases) via the slot -->
    <div
      :class="[
        'flex items-center justify-between gap-2 font-semibold',
        sm ? 'text-xs' : 'order-last text-sm',
        final ? 'text-slate-400 dark:text-slate-500' : 'text-slate-700 dark:text-slate-300',
      ]"
    >
      <span v-if="final" data-test="final" class="tracking-wide uppercase">{{ finalLabel }}</span>
      <span v-else-if="status === 'pregame'" data-test="pregame">
        Pregame<template v-if="startTime"> · {{ startTime }}</template>
      </span>
      <span v-else data-test="inning" class="flex items-center gap-1">
        <svg
          viewBox="0 0 10 8"
          :class="[sm ? 'h-2 w-2.5' : 'h-2.5 w-3', 'fill-current']"
          aria-hidden="true"
        >
          <polygon :points="half === 'top' ? '5,0 10,8 0,8' : '0,0 10,0 5,8'" />
        </svg>
        <span aria-hidden="true">{{ ordinal(inning) }}</span>
        <span class="sr-only">{{ inningLabel(inning, half) }}</span>
      </span>
      <div v-if="status === 'live'" class="flex items-center gap-2" :class="{ 'ml-4': !sm }">
        <CountIndicator :size="size" :balls="balls" :strikes="strikes" :outs="outs" />
        <slot name="extra" />
      </div>
    </div>

    <!-- Teams and score: the leader in bold -->
    <div :class="['grid gap-1', sm ? '' : 'min-w-40 flex-1', { 'opacity-75': sm && final }]">
      <div
        v-for="side in ['away', 'home'] as const"
        :key="side"
        class="flex items-center justify-between gap-3"
        :data-test="side"
      >
        <span class="flex min-w-0 items-center gap-2">
          <TeamChip :abbrev="props[side].abbrev" :color="props[side].color" />
          <span
            v-if="!sm && props[side].name"
            class="truncate text-sm text-slate-600 dark:text-slate-400"
            >{{ props[side].name }}</span
          >
        </span>
        <span
          v-if="status !== 'pregame'"
          :data-test="`${side}-score`"
          :class="[
            'tabular-nums',
            sm ? 'text-lg' : 'text-2xl',
            score[side] > score[side === 'away' ? 'home' : 'away'] ? 'font-bold' : 'font-medium',
          ]"
          >{{ score[side] }}</span
        >
      </div>
    </div>
  </div>
</template>
