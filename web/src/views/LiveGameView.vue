<script setup lang="ts">
import { computed, watchEffect } from 'vue'
import { useRouter } from 'vue-router'
import Button from '@/components/ds/Button.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import GlossarySection from '@/components/ds/GlossarySection.vue'
import ConnectionStatus from '@/components/common/ConnectionStatus.vue'
import GameHero from '@/components/game/GameHero.vue'
import GamePlayByPlay from '@/components/game/GamePlayByPlay.vue'
import GameBoxScore from '@/components/game/GameBoxScore.vue'
import MatchupCard from '@/components/game/MatchupCard.vue'
import SprayChart from '@/components/game/SprayChart.vue'
import {
  decisions as decisionsOf,
  glossary as glossaryFor,
  statusLabel,
  type Side,
} from '@/components/game/gameSummary'
import { ApiError } from '@/api/client'
import { useBoxScoreQuery, useGameQuery } from '@/composables/useGameQueries'
import { gamePlayers, usePlayerDetail } from '@/composables/useGamePlayers'
import { lastSeasonLine } from '@/game/lastSeason'
import { refreshOnHalfEnd, useTodayLines } from '@/composables/useGameDetailData'
import { useFullEventLog } from '@/composables/useFullEventLog'
import { refetchGameOnGap, useLineScore } from '@/composables/useLineScore'
import { useQueryParams } from '@/composables/useSeason'
import { useGameStream } from '@/realtime/useGameStream'
import { fromEnvelopeState } from '@/game/stateAdapters'
import { batterLine, pitcherLine } from '@/game/tally'
import { APP_NAME } from '@/router'
import { ordinal } from '@/utils/format'

defineOptions({ name: 'LiveGameView' })

// Route /games/:id (E7.9, redesigned): one game, live or final. The header
// panel (status, teams and score, the decisions or the live situation, the
// line score), then the play-by-play beside the box score or spray chart
// (on phones, tabs: ?tab=plays|box|spray), and the glossary. A game in
// progress adds the batter and the pitcher. The game's own stream feeds
// its store (never the Live stream: one connection per page); the REST
// game gives teams and lineups. Choices go in the URL: ?tab=, ?plays=all,
// ?inning=, ?box=home. Switching games reuses this view, so everything follows the id.
const props = defineProps<{ id: string }>()

const game = useGameQuery(() => props.id)
const notFound = computed(
  () => game.error.value instanceof ApiError && game.error.value.status === 404,
)
// No stream for an unknown game.
const { store, status: connection } = useGameStream(() => (notFound.value ? '' : props.id))

const g = computed(() => game.data.value)
const final = computed(() => ['final', 'failed', 'aborted'].includes(store.value?.status ?? ''))
const phase = computed<'pregame' | 'live' | 'final'>(() =>
  final.value ? 'final' : store.value?.status === 'pregame' ? 'pregame' : 'live',
)
const situation = computed(() => (store.value?.state ? fromEnvelopeState(store.value.state) : null))
const score = computed(() => situation.value?.score ?? g.value?.score ?? { away: 0, home: 0 })
const abbrevs = computed(() => ({
  away: g.value?.away.abbrev ?? 'AWAY',
  home: g.value?.home.abbrev ?? 'HOME',
}))
const innings = computed(() => g.value?.innings ?? situation.value?.inning ?? 9)
const statusText = computed(() =>
  statusLabel(phase.value, g.value?.status, situation.value ?? undefined, innings.value),
)

// The matchup, read by screen readers as the page's h1.
const heading = computed(() => {
  const t = g.value
  if (!t) return 'Game'
  const names = `${t.away.city} ${t.away.name} at ${t.home.city} ${t.home.name}`
  if (phase.value !== 'final') return names
  const [hi, lo] = [score.value.away, score.value.home].sort((a, b) => b - a)
  return `${names}, final, ${hi} to ${lo}${innings.value > 9 ? ` in ${innings.value} innings` : ''}`
})

// Players, today's lines and seasons.
const gameId = computed(() => props.id)
const players = computed(() => gamePlayers(g.value))
const box = useBoxScoreQuery(gameId, () => !!store.value && store.value.status !== 'pregame')
refreshOnHalfEnd(
  () => props.id,
  () => store.value?.latest ?? null,
)
const today = useTodayLines(
  () => store.value?.events ?? [],
  () => box.data.value,
)
const batterId = computed(() => store.value?.state?.batterId)
const pitcherId = computed(() => store.value?.state?.pitcherId)
const batter = computed(() => (batterId.value ? players.value.get(batterId.value) : undefined))
const pitcher = computed(() => (pitcherId.value ? players.value.get(pitcherId.value) : undefined))
const batterDetail = usePlayerDetail(batterId)
const pitcherDetail = usePlayerDetail(pitcherId)
// last season relative to this game's season (E17.3); undefined until loaded
const lastOf = (d: typeof batterDetail.value) =>
  d ? lastSeasonLine(d.career, g.value?.seasonId) : undefined
const batterLast = computed(() => lastOf(batterDetail.value))
const pitcherLast = computed(() => lastOf(pitcherDetail.value))
const teamOf = (side?: Side) => (side ? g.value?.[side] : undefined)

// The line score: the REST seed plus live events. The play-by-play and the
// spray chart need the whole game: the earlier events the store dropped
// after a snapshot are paged in.
const lineScore = useLineScore(
  () => g.value,
  () => store.value?.events ?? [],
)
refetchGameOnGap(() => props.id, lineScore.needsRefetch)
const fullEvents = useFullEventLog(
  () => props.id,
  () => store.value?.events ?? [],
  () => true,
)
const decisions = computed(() => (phase.value === 'final' ? decisionsOf(box.data.value) : []))

// Choices, in the URL.
const { set, param } = useQueryParams()
const tabs = [
  { value: 'plays', label: 'Plays' },
  { value: 'box', label: 'Box score' },
  { value: 'spray', label: 'Spray chart' },
] as const
type Tab = (typeof tabs)[number]['value']
const tab = computed<Tab>({
  get: () =>
    ['box', 'spray'].includes(param('tab').value) ? (param('tab').value as Tab) : 'plays',
  set: (v) => set({ tab: v === 'plays' ? undefined : v }),
})
// Wide screens show the plays beside a panel: the box score or spray chart.
const panels = [
  { value: 'box', label: 'Box score' },
  { value: 'spray', label: 'Spray chart' },
] as const
const panel = computed<'box' | 'spray'>({
  get: () => (tab.value === 'spray' ? 'spray' : 'box'),
  set: (v) => (tab.value = v),
})
const mode = computed<'key' | 'all'>({
  get: () => (param('plays').value === 'all' ? 'all' : 'key'),
  set: (v) => set({ plays: v === 'all' ? v : undefined }),
})
// The inning the play-by-play shows; unset follows the latest.
const inning = computed<number | undefined>({
  get: () => {
    const n = Number(param('inning').value)
    return Number.isInteger(n) && n > 0 ? n : undefined
  },
  set: (v) => set({ inning: v }),
})
const boxTeam = computed<Side>({
  get: () => (param('box').value === 'home' ? 'home' : 'away'),
  set: (v) => set({ box: v === 'home' ? v : undefined }),
})

const glossary = computed(() => glossaryFor(phase.value === 'final' ? innings.value : 9))

// Back where they came from, or to the Schedule on a direct visit.
const router = useRouter()
const canGoBack = computed(() => typeof window !== 'undefined' && !!window.history.state?.back)

// The tab title: "BCN 3 – POR 2 · Top 6th".
watchEffect(() => {
  const t = g.value
  const st = store.value?.state
  if (!t) return
  if (!st) {
    document.title = `${t.away.abbrev} at ${t.home.abbrev} · ${APP_NAME}`
    return
  }
  const where = final.value ? 'Final' : `${st.half === 'top' ? 'Top' : 'Bot'} ${ordinal(st.inning)}`
  document.title = `${t.away.abbrev} ${st.score.away} – ${t.home.abbrev} ${st.score.home} · ${where}`
})
</script>

<template>
  <EmptyState
    v-if="notFound"
    id="game-not-found"
    title="Game not found"
    :level="1"
    data-test="not-found"
  >
    <p class="m-0">There's no game with this id.</p>
    <template #actions>
      <Button to="/" size="lg">Back to the Live Board</Button>
    </template>
  </EmptyState>

  <section v-else class="flex flex-col gap-5 md:gap-7" data-test="game-page">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <Button v-if="canGoBack" variant="link" data-test="back" @click="router.back()"
        >← Back</Button
      >
      <Button v-else to="/schedule" variant="link" data-test="back">← Schedule</Button>
      <ConnectionStatus v-if="store && phase !== 'final'" :status="connection" />
    </div>

    <p
      v-if="g?.status === 'failed'"
      role="alert"
      class="m-0 border-2 border-line bg-surface px-4 py-3 font-semibold"
      data-test="failed"
    >
      This game stopped because of an error<template v-if="g.failureReason"
        >: {{ g.failureReason }}</template
      >.
    </p>
    <p
      v-else-if="g?.status === 'aborted'"
      class="m-0 border-2 border-line bg-surface px-4 py-3 font-semibold"
      data-test="aborted"
    >
      This game was stopped early.
    </p>

    <template v-if="!store || (!g && game.isLoading.value)">
      <h1 class="sr-only">Game</h1>
      <p class="m-0 text-muted" data-test="loading">Loading the game…</p>
    </template>

    <template v-else>
      <GameHero
        :game-id="id"
        :away="g?.away"
        :home="g?.home"
        :phase="phase"
        :status="statusText"
        :game-day="g?.gameDay"
        :score="score"
        :situation="phase === 'live' ? situation : null"
        :decisions="decisions"
        :line-score="lineScore.model()"
        :replay="g?.status === 'final'"
        :heading="heading"
      />

      <!-- Before the first pitch: the lineups -->
      <section
        v-if="phase === 'pregame'"
        aria-labelledby="lineups-heading"
        class="flex flex-col gap-3.5"
        data-test="lineups"
      >
        <SectionTitle id="lineups-heading">Lineups</SectionTitle>
        <p v-if="!g?.lineups" class="m-0 text-muted">Lineups are announced when the game starts.</p>
        <div v-else class="grid gap-3.5 md:grid-cols-2">
          <section
            v-for="side in ['away', 'home'] as const"
            :key="side"
            :aria-label="`${g[side].city} ${g[side].name}`"
            class="border-2 border-line bg-surface"
          >
            <h3
              class="m-0 border-b-2 border-line bg-raised px-4 py-2.5 font-display text-base font-normal"
            >
              {{ g[side].city }} {{ g[side].name }}
            </h3>
            <ol class="m-0 flex list-none flex-col p-0">
              <li
                v-for="p in g.lineups[side]"
                :key="p.player.id"
                class="flex items-baseline gap-3 border-t-2 border-raised px-4 py-2 first:border-t-0"
              >
                <span class="w-5 font-display text-muted">{{ p.order }}</span>
                <span class="min-w-0 flex-1 truncate font-bold">{{ p.player.displayName }}</span>
                <span class="font-mono text-[11px] font-bold text-muted">{{ p.pos }}</span>
              </li>
            </ol>
          </section>
        </div>
      </section>

      <template v-else>
        <!-- Phones and tablets: one section at a time -->
        <ToggleGroup v-model="tab" label="Section" :options="tabs" dense class="lg:hidden" />

        <div
          class="grid items-start gap-5 lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] lg:gap-8"
          data-test="game-columns"
        >
          <!-- In progress: the batter and the pitcher -->
          <div
            v-if="phase === 'live'"
            :class="[
              'grid gap-3.5 sm:grid-cols-2 lg:col-start-2 lg:row-start-1',
              tab === 'plays' ? '' : 'hidden lg:grid',
            ]"
            data-test="matchup"
          >
            <MatchupCard
              role="batter"
              :player="batter"
              :team="teamOf(batter?.side)"
              :today="batterLine(today.batter(batterId))"
              :last="batterLast"
              :abilities="batterDetail?.abilities"
            />
            <MatchupCard
              role="pitcher"
              :player="pitcher"
              :team="teamOf(pitcher?.side)"
              :today="pitcherLine(today.pitcher(pitcherId))"
              :last="pitcherLast"
              :abilities="pitcherDetail?.abilities"
              :pitches="store.state?.pitchCount"
            />
          </div>

          <GamePlayByPlay
            v-model:mode="mode"
            v-model:inning="inning"
            :class="[
              'lg:col-start-1 lg:row-span-2 lg:row-start-1',
              tab === 'plays' ? '' : 'hidden lg:flex',
            ]"
            :events="fullEvents"
            :reset-key="store.snapshots"
            :abbrevs="abbrevs"
            :live="phase === 'live' ? situation?.inning : undefined"
          />

          <div
            :class="[
              'flex min-w-0 flex-col gap-4 lg:col-start-2',
              phase === 'live' ? 'lg:row-start-2' : 'lg:row-start-1',
              tab === 'plays' ? 'hidden lg:flex' : '',
            ]"
          >
            <ToggleGroup v-model="panel" label="Panel" :options="panels" class="hidden lg:flex" />
            <GameBoxScore
              v-if="panel === 'box'"
              v-model:team="boxTeam"
              :box="box.data.value"
              :loading="box.isLoading.value"
              :abbrevs="abbrevs"
            />
            <SprayChart
              v-else
              :events="fullEvents"
              :players="players"
              :away-abbrev="abbrevs.away"
              :home-abbrev="abbrevs.home"
            />
          </div>
        </div>
      </template>

      <GlossarySection :items="glossary" />
    </template>
  </section>
</template>
