<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ScoreBug from './ScoreBug.vue'
import PlayByPlayFeed from './PlayByPlayFeed.vue'
import LineScore from './LineScore.vue'
import BoxScore from './BoxScore.vue'
import SprayChart from './SprayChart.vue'
import MiniDiamond from '@/components/live/MiniDiamond.vue'
import PlayerCard from '@/components/player/PlayerCard.vue'
import { fromEnvelopeState } from '@/game/stateAdapters'
import { batterLine, pitcherLine } from '@/game/tally'
import { seedFromEvents } from '@/game/lineScore'
import { useBoxScoreQuery } from '@/composables/useGameQueries'
import { gamePlayers, usePlayerDetail } from '@/composables/useGamePlayers'
import { refreshOnHalfEnd, useTodayLines } from '@/composables/useGameDetailData'
import { useFullEventLog } from '@/composables/useFullEventLog'
import { refetchGameOnGap, useLineScore } from '@/composables/useLineScore'
import type { GameStore } from '@/stores/game'
import type { GameDTO } from '@/types/api'
import type { ScoreBugStatus, TeamMeta } from '@/types/game'

// One game's page body (E7.9): scorebug, bases, batter and pitcher, the
// play-by-play, and the line score / box score. It takes a game store, so
// live (useGameStream) and replay (E7.8) share it. Static text and simple
// images, no animation.
const props = defineProps<{
  store: GameStore
  game?: GameDTO
  mode: 'live' | 'replay'
  /** replay speed: at 5× and up plays come too fast to announce */
  speed?: number
}>()

const route = useRoute()
const router = useRouter()

const gameId = computed(() => props.store.gameId)
const situation = computed(() => (props.store.state ? fromEnvelopeState(props.store.state) : null))
const final = computed(() => ['final', 'failed', 'aborted'].includes(props.store.status))
const status = computed<ScoreBugStatus>(() =>
  final.value ? 'final' : props.store.status === 'pregame' ? 'pregame' : 'live',
)
const meta = (side: 'away' | 'home'): TeamMeta => {
  const t = props.game?.[side]
  return t
    ? { abbrev: t.abbrev, color: t.colors[0], name: `${t.city} ${t.name}` }
    : { abbrev: side.toUpperCase() }
}
const away = computed(() => meta('away'))
const home = computed(() => meta('home'))

// Players, today's lines and seasons.
const players = computed(() => gamePlayers(props.game))
const box = useBoxScoreQuery(gameId, () => props.store.status !== 'pregame')
if (props.mode === 'live')
  refreshOnHalfEnd(
    () => gameId.value,
    () => props.store.latest,
  )
const today = useTodayLines(
  () => props.store.events,
  () => box.data.value,
)
const batterId = computed(() => props.store.state?.batterId)
const pitcherId = computed(() => props.store.state?.pitcherId)
const batter = computed(() => (batterId.value ? players.value.get(batterId.value) : undefined))
const pitcher = computed(() => (pitcherId.value ? players.value.get(pitcherId.value) : undefined))
const batterDetail = usePlayerDetail(batterId)
const pitcherDetail = usePlayerDetail(pitcherId)
const batterSeason = computed(() => batterDetail.value?.season)
const pitcherSeason = computed(() => pitcherDetail.value?.season)

// Who's on base, by name.
const runners = computed(() => {
  const bases = props.store.state?.bases ?? [null, null, null]
  return (['1B', '2B', '3B'] as const)
    .map((label, i) => ({ label, id: bases[i] }))
    .filter((b) => b.id)
    .map((b) => `${b.label} ${players.value.get(b.id!)?.player.lastName ?? '—'}`)
})

// Line score: REST seed plus live events; in replay, the events played so
// far (the REST line score is the final one).
const liveLine = useLineScore(
  () => (props.mode === 'replay' ? undefined : props.game),
  () => props.store.events,
)
if (props.mode === 'live') refetchGameOnGap(() => gameId.value, liveLine.needsRefetch)
const lineModel = computed(() =>
  props.mode === 'replay' ? seedFromEvents(props.store.events) : liveLine.model(),
)
// The spray chart needs the whole game: live pages page in what the store
// dropped after a snapshot; replay has what has been played so far.
const sprayEvents = useFullEventLog(
  () => gameId.value,
  () => props.store.events,
  () => props.mode === 'live',
)
const announce = computed(() => props.mode !== 'replay' || (props.speed ?? 1) < 5)

// Tabs, synced to ?tab=box. A final game opens on the box score.
const tab = computed<'line' | 'box'>(() => {
  const q = route.query.tab
  if (q === 'box' || q === 'line') return q
  return final.value ? 'box' : 'line'
})
function selectTab(t: 'line' | 'box'): void {
  void router.replace({ query: { ...route.query, tab: t } })
}
function onTabKey(e: KeyboardEvent): void {
  if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
    selectTab(tab.value === 'line' ? 'box' : 'line')
    ;(
      document.getElementById(`tab-${tab.value === 'line' ? 'box' : 'line'}`) as HTMLElement | null
    )?.focus()
  }
}
</script>

<template>
  <div
    class="grid gap-4 lg:grid-cols-[18rem_minmax(0,1fr)_minmax(0,22rem)]"
    data-test="game-detail"
  >
    <!-- Scorebug: across the top; sticky on phones -->
    <div
      class="sticky top-0 z-10 -mx-4 border-b border-slate-200 bg-white/95 px-4 py-3 lg:static lg:col-span-3 lg:mx-0 lg:rounded-lg lg:border dark:border-slate-800 dark:bg-slate-900/95"
    >
      <ScoreBug
        :away="away"
        :home="home"
        :score="situation?.score ?? { away: 0, home: 0 }"
        :inning="situation?.inning ?? 1"
        :half="situation?.half ?? 'top'"
        :balls="situation?.balls ?? 0"
        :strikes="situation?.strikes ?? 0"
        :outs="situation?.outs ?? 0"
        :status="status"
        :innings="final ? (game?.innings ?? situation?.inning) : undefined"
        :scheduled-at="game?.scheduledAt ?? undefined"
      />
    </div>

    <!-- Pregame: the lineups -->
    <section v-if="status === 'pregame'" class="space-y-3 lg:col-span-3" data-test="lineups">
      <h2 class="text-lg font-semibold">Lineups</h2>
      <p v-if="!game?.lineups" class="text-sm text-slate-500">
        Lineups are announced when the game starts.
      </p>
      <div v-else class="grid gap-4 sm:grid-cols-2">
        <ol v-for="side in ['away', 'home'] as const" :key="side" class="space-y-1 text-sm">
          <li class="font-semibold">{{ (side === 'away' ? away : home).name }}</li>
          <li v-for="p in game.lineups[side]" :key="p.player.id">
            {{ p.order }}. {{ p.player.displayName }} · {{ p.pos }}
          </li>
        </ol>
      </div>
    </section>

    <template v-else>
      <!-- Left: bases, batter, pitcher -->
      <div class="space-y-3">
        <div
          v-if="!final"
          class="flex items-center gap-4 rounded-lg border border-slate-200 bg-white p-3 dark:border-slate-800 dark:bg-slate-900"
          data-test="bases"
        >
          <MiniDiamond
            size="lg"
            :first="situation?.bases[0] ?? false"
            :second="situation?.bases[1] ?? false"
            :third="situation?.bases[2] ?? false"
          />
          <p class="text-sm text-slate-600 dark:text-slate-400">
            {{ runners.length ? runners.join(' · ') : 'Bases empty' }}
          </p>
        </div>
        <div v-if="!final" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-1">
          <PlayerCard
            role="batter"
            :player="batter"
            :loading="!game"
            :today="batterLine(today.batter(batterId))"
            :season="batterSeason"
            :abilities="batterDetail?.abilities"
          />
          <PlayerCard
            role="pitcher"
            :player="pitcher"
            :loading="!game"
            :today="pitcherLine(today.pitcher(pitcherId))"
            :season="pitcherSeason"
            :abilities="pitcherDetail?.abilities"
            :pitches="store.state?.pitchCount"
          />
        </div>
      </div>

      <!-- Centre: the play-by-play -->
      <PlayByPlayFeed
        class="min-w-0"
        :events="store.events"
        :reset-key="store.snapshots"
        :away-abbrev="away.abbrev"
        :home-abbrev="home.abbrev"
        :announce="announce"
      />

      <!-- Right: line score / box score, then the spray chart (E12.5) -->
      <div class="min-w-0 space-y-3">
        <div
          role="tablist"
          aria-label="Score"
          class="inline-flex rounded-md border border-slate-300 p-0.5 text-sm dark:border-slate-700"
          @keydown="onTabKey"
        >
          <button
            v-for="t in [
              { id: 'line', label: 'Line score' },
              { id: 'box', label: 'Box score' },
            ] as const"
            :id="`tab-${t.id}`"
            :key="t.id"
            role="tab"
            type="button"
            :aria-selected="tab === t.id"
            :aria-controls="`panel-${t.id}`"
            :tabindex="tab === t.id ? 0 : -1"
            :class="[
              'rounded px-3 py-1 font-medium focus-visible:outline-2 focus-visible:outline-sky-500',
              tab === t.id
                ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
                : 'text-slate-600 dark:text-slate-400',
            ]"
            @click="selectTab(t.id)"
          >
            {{ t.label }}
          </button>
        </div>
        <div v-if="tab === 'line'" id="panel-line" role="tabpanel" aria-labelledby="tab-line">
          <LineScore
            :model="lineModel"
            :away-abbrev="away.abbrev"
            :home-abbrev="home.abbrev"
            :current="situation ? { inning: situation.inning, half: situation.half } : undefined"
            :final="final"
          />
        </div>
        <div v-else id="panel-box" role="tabpanel" aria-labelledby="tab-box">
          <BoxScore
            :box="box.data.value"
            :loading="box.isLoading.value"
            :replay="mode === 'replay'"
          />
        </div>
        <SprayChart
          :events="sprayEvents"
          :players="players"
          :away-abbrev="away.abbrev"
          :home-abbrev="home.abbrev"
        />
      </div>
    </template>
  </div>
</template>
