<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import ScoreBug from '@/components/game/ScoreBug.vue'
import MiniDiamond from './MiniDiamond.vue'
import { useTile } from '@/stores/liveBoard'
import { useHighlight } from '@/composables/useHighlight'
import { fromSummaryState } from '@/game/stateAdapters'
import type { ScoreBugStatus, TeamMeta } from '@/types/game'
import { inningLabel } from '@/utils/format'

defineOptions({ name: 'GameTile' })

// One game on the Live Board: the shared ScoreBug (size sm) with the bases,
// then the batter and pitcher and the latest narration. It takes only the
// id and reads its own entry, so an event re-renders this tile and no other
// (plan §15.3).
const props = defineProps<{ gameId: string }>()
const tile = useTile(() => props.gameId)
// A big play lights the tile for 3 s (E7.1c); a newer one restarts it.
const highlighted = useHighlight(() => tile.value?.lastBigPlaySeq)

const final = computed(() => tile.value?.status === 'final')
/** "Final", or "F/10" for extra innings */
const finalLabel = computed(() => {
  const inn = tile.value?.s.inn ?? 9
  return inn > 9 ? `F/${inn}` : 'Final'
})
const away = computed(() => tile.value?.away?.abbrev ?? 'AWAY')
const home = computed(() => tile.value?.home?.abbrev ?? 'HOME')
const awayMeta = computed<TeamMeta>(() => ({
  abbrev: away.value,
  color: tile.value?.away?.colors[0],
}))
const homeMeta = computed<TeamMeta>(() => ({
  abbrev: home.value,
  color: tile.value?.home?.colors[0],
}))
const situation = computed(() => fromSummaryState(tile.value!.s))
const status = computed<ScoreBugStatus>(() =>
  tile.value?.status === 'scheduled' ? 'pregame' : (tile.value?.status ?? 'live'),
)
const awayScore = computed(() => situation.value.score.away)
const homeScore = computed(() => situation.value.score.home)
/** the latest two narration lines (first line only: a colour line may follow) */
const lines = computed(() =>
  (tile.value?.lines ?? [])
    .slice(-2)
    .map((l) => l.txt.split('\n')[0] ?? '')
    .filter(Boolean),
)
const accessibleName = computed(() => {
  const t = tile.value
  if (!t) return 'Open game'
  const where = final.value
    ? finalLabel.value.toLowerCase()
    : inningLabel(t.s.inn, t.s.half).toLowerCase()
  return `${away.value} ${awayScore.value}, ${home.value} ${homeScore.value}, ${where}. Open game`
})
</script>

<template>
  <RouterLink
    v-if="tile"
    :to="{ name: 'game', params: { id: gameId } }"
    :aria-label="accessibleName"
    :data-game="gameId"
    :data-status="tile.status"
    :data-highlight="highlighted"
    :class="[
      'group flex flex-col gap-2 rounded-lg border bg-white p-3 shadow-sm transition-[box-shadow,background-color,border-color] duration-500 hover:shadow-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-500 motion-reduce:transition-none dark:bg-slate-900',
      highlighted
        ? 'border-amber-400 bg-amber-50 ring-2 ring-amber-400 motion-safe:animate-big-play dark:border-amber-500 dark:bg-amber-950/30'
        : 'border-slate-200 dark:border-slate-800',
    ]"
  >
    <ScoreBug
      size="sm"
      :away="awayMeta"
      :home="homeMeta"
      :score="situation.score"
      :inning="situation.inning"
      :half="situation.half"
      :balls="situation.balls"
      :strikes="situation.strikes"
      :outs="situation.outs"
      :status="status"
      :innings="final ? situation.inning : undefined"
      :scheduled-at="tile.scheduledAt"
    >
      <template #extra>
        <MiniDiamond
          :first="situation.bases[0]"
          :second="situation.bases[1]"
          :third="situation.bases[2]"
        />
      </template>
    </ScoreBug>

    <!-- Batter and pitcher -->
    <div
      v-if="!final && (tile.s.bat || tile.s.pit)"
      class="flex justify-between gap-2 text-xs text-slate-600 dark:text-slate-400"
      data-test="matchup"
    >
      <span class="truncate"><span class="font-semibold">AB</span> {{ tile.s.bat }}</span>
      <span class="truncate"
        ><span class="font-semibold">P</span> {{ tile.s.pit
        }}<template v-if="tile.s.pc"> ({{ tile.s.pc }})</template></span
      >
    </div>

    <!-- Latest narration -->
    <ul
      v-if="lines.length"
      class="grid gap-1 border-t border-slate-100 pt-2 text-xs text-slate-600 dark:border-slate-800 dark:text-slate-400"
      data-test="lines"
    >
      <li
        v-for="(line, i) in lines"
        :key="i"
        class="line-clamp-2"
        :class="{ 'text-slate-900 dark:text-slate-100': i === lines.length - 1 }"
      >
        {{ line }}
      </li>
    </ul>

    <p
      v-if="final"
      class="text-xs font-medium text-sky-700 dark:text-sky-400"
      data-test="box-score"
    >
      Box score / Replay →
    </p>
  </RouterLink>
</template>
