<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getActivePinia } from 'pinia'
import Button from '@/components/ds/Button.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import Tag from '@/components/ds/Tag.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import MonoTag from '@/components/ds/MonoTag.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import GlossarySection from '@/components/ds/GlossarySection.vue'
import ReplayTransport from '@/components/replay/ReplayTransport.vue'
import GameSituation from '@/components/game/GameSituation.vue'
import GameLineScore from '@/components/game/GameLineScore.vue'
import GamePlayByPlay from '@/components/game/GamePlayByPlay.vue'
import GameBoxScore from '@/components/game/GameBoxScore.vue'
import MatchupCard from '@/components/game/MatchupCard.vue'
import SprayChart from '@/components/game/SprayChart.vue'
import type { Side } from '@/components/game/gameSummary'
import { ApiError } from '@/api/client'
import { useGameQuery } from '@/composables/useGameQueries'
import { gamePlayers, usePlayerDetail } from '@/composables/useGamePlayers'
import { lastSeasonLine } from '@/game/lastSeason'
import { useTodayLines } from '@/composables/useGameDetailData'
import { useQueryParams } from '@/composables/useSeason'
import { loadEvents } from '@/replay/loadEvents'
import { createPacer, SPEEDS, type Speed } from '@/replay/pacer'
import { disposeGameStore, useGameStore } from '@/stores/game'
import { fromEnvelopeState } from '@/game/stateAdapters'
import { seedFromEvents } from '@/game/lineScore'
import { boxSoFar } from '@/game/boxSoFar'
import { batterLine, pitcherLine } from '@/game/tally'
import { APP_NAME } from '@/router'

defineOptions({ name: 'ReplayView' })

// Route /games/:id/replay (E7.8, redesigned): a stored game played back.
// The controls (play, speed, jump, the half-inning blocks and slider),
// the scoreboard at the replay position (teams and score, inning, count,
// outs, bases, line score), then the batter and pitcher, the play-by-play
// (led by the current play) and the box score or spray chart, all as of
// the replay position: the box score is tallied from the plays so far.
// The URL keeps the position and speed (?seq=&speed=), so a link restores
// both, paused, and the page's choices (?tab=, ?plays=, ?inning=, ?box=).
// Switching games reuses the view: everything follows the id via a key on
// the component in the router view.
const props = defineProps<{ id: string }>()
const route = useRoute()
const router = useRouter()
const pinia = getActivePinia()!

const game = useGameQuery(() => props.id)
const g = computed(() => game.data.value)
const notFound = computed(
  () => game.error.value instanceof ApiError && game.error.value.status === 404,
)

// The replay's store; nothing streams into it.
const store = useGameStore(props.id, pinia)
store.reset()
store.mode = 'replay'

const tick = ref(0) // the pacer isn't reactive: bump on every change
const log = loadEvents(props.id, { onPage: () => pacer.notify() })
const pacer = createPacer({
  events: () => log.events.value,
  apply: (ev) => store.applyEvent(ev),
  seek: (i) => {
    const evs = log.events.value
    const ev = evs[i]!
    store.applySnapshot(
      {
        state: ev.state,
        events: evs.slice(Math.max(0, i - 999), i + 1),
        status: ev.type === 'game_end' ? 'final' : 'live',
      },
      ev.seq,
    )
  },
  complete: () => log.done.value,
  onChange: () => tick.value++,
})

const state = computed(() => (tick.value, pacer.state))
const speed = computed(() => (tick.value, pacer.speed))
const cursor = computed(() => (tick.value, pacer.cursor))
const halves = computed(() => (tick.value, pacer.halves()))

// Everything at the replay position comes from the plays so far.
const played = computed(
  () => (tick.value, log.events.value.slice(0, Math.max(0, pacer.cursor) + 1)),
)
const situation = computed(() => (store.state ? fromEnvelopeState(store.state) : null))
const final = computed(() => played.value[played.value.length - 1]?.type === 'game_end')
const lineScore = computed(() => seedFromEvents(played.value))
const box = computed(() => boxSoFar(played.value, g.value))
const now = computed(() => {
  for (let i = played.value.length - 1; i >= 0; i--) {
    const n = played.value[i]!.narration?.trim()
    if (n) return { seq: played.value[i]!.seq, text: n.split('\n')[0]! }
  }
  return undefined
})
/** half-innings with a run so far, for the controls' blocks */
const runs = computed(() => {
  const keys = new Set<string>()
  let prev = 0
  for (const e of played.value) {
    const total = e.state.score.away + e.state.score.home
    if (total > prev) keys.add(`${e.simTime.inning}-${e.simTime.half}`)
    prev = total
  }
  return keys
})

// Players: names, today's lines (tallied from the plays so far), seasons.
const players = computed(() => gamePlayers(g.value))
const today = useTodayLines(
  () => played.value,
  () => undefined,
)
const batterId = computed(() => store.state?.batterId)
const pitcherId = computed(() => store.state?.pitcherId)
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

const abbrevs = computed(() => ({
  away: g.value?.away.abbrev ?? 'AWAY',
  home: g.value?.home.abbrev ?? 'HOME',
}))
const teams = computed(() =>
  (['away', 'home'] as const).map((side) => {
    const t = g.value?.[side]
    const s = situation.value?.score ?? { away: 0, home: 0 }
    const other = side === 'away' ? 'home' : 'away'
    return {
      side,
      team: t,
      abbrev: t?.abbrev ?? side.toUpperCase(),
      name: t ? `${t.city} ${t.name}` : side.toUpperCase(),
      score: s[side],
      lead: s[side] >= s[other],
    }
  }),
)

// Start, paused, once the requested ?seq is loaded (or everything is).
const wantSeq = Number(route.query.seq) || 1
const wantSpeed = Number(route.query.speed) as Speed
if (SPEEDS.includes(wantSpeed)) pacer.setSpeed(wantSpeed)
watch(
  () => [log.events.value.length, log.done.value] as const,
  ([n, done]) => {
    if (pacer.state !== 'idle' || n === 0) return
    const i = log.events.value.findIndex((e) => e.seq === wantSeq)
    if (i >= 0) pacer.start(i)
    else if (done) pacer.start(wantSeq > 1 ? n - 1 : 0)
  },
  { immediate: true },
)

// Keep ?seq= and ?speed= current: on pause, seek and speed changes, and
// every 5 s while playing (not every event: that's a lot of history).
function syncUrl(): void {
  const seq = log.events.value[pacer.cursor]?.seq
  if (seq === undefined) return
  void router.replace({ query: { ...route.query, seq: String(seq), speed: String(pacer.speed) } })
}
watch([state, speed], syncUrl)
const urlTimer = setInterval(() => pacer.state === 'playing' && syncUrl(), 5000)

// Keyboard: Space, ← →, Shift + ← →; not while typing in a form field.
function onKey(e: KeyboardEvent): void {
  const el = e.target as HTMLElement | null
  if (
    el &&
    (el.isContentEditable || ['INPUT', 'SELECT', 'TEXTAREA', 'BUTTON'].includes(el.tagName))
  ) {
    if (!(el.tagName === 'BUTTON' && e.key !== ' ')) return
  }
  if (e.key === ' ') {
    e.preventDefault()
    pacer.toggle()
  } else if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
    e.preventDefault()
    const d = e.key === 'ArrowRight' ? 1 : -1
    if (e.shiftKey) pacer.stepHalf(d)
    else pacer.step(d)
    syncUrl()
  }
}
onMounted(() => window.addEventListener('keydown', onKey))

onScopeDispose(() => {
  window.removeEventListener('keydown', onKey)
  clearInterval(urlTimer)
  pacer.dispose()
  log.stop()
  disposeGameStore(store, pinia)
})

const live = computed(() => (log.status.value ?? g.value?.status) === 'in_progress')
watch(
  () => g.value,
  (t) => {
    if (t) document.title = `Replay · ${t.away.abbrev} at ${t.home.abbrev} · ${APP_NAME}`
  },
)

// The page's choices, in the URL.
const { set, param } = useQueryParams()
const tabs = [
  { value: 'plays', label: 'Plays' },
  { value: 'matchup', label: 'Matchup' },
  { value: 'box', label: 'Box' },
  { value: 'spray', label: 'Spray' },
] as const
type Tab = (typeof tabs)[number]['value']
const tab = computed<Tab>({
  get: () =>
    (['matchup', 'box', 'spray'] as string[]).includes(param('tab').value)
      ? (param('tab').value as Tab)
      : 'plays',
  set: (v) => set({ tab: v === 'plays' ? undefined : v }),
})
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
const show = (t: Tab, wide: string) => (tab.value === t ? 'flex' : `hidden ${wide}`)

const glossary = [
  {
    term: 'Replay controls',
    abbr: 'PLAY',
    text: 'Play or pause, pick a speed, jump to any half-inning, or drag the bar. Each block above the bar is one half-inning; a diamond means a run scored in it.',
  },
  {
    term: 'Keyboard shortcuts',
    abbr: 'KEYS',
    text: 'Space plays or pauses. Arrow keys step one play; with Shift they jump a half-inning.',
  },
  {
    term: 'Count and outs',
    abbr: '3-2',
    text: 'Balls, then strikes. Four balls is a walk, three strikes is an out. Three outs end the half-inning.',
  },
  {
    term: 'Today and season',
    abbr: 'LINES',
    text: 'Today is how the player has done in this game so far. Season is their line this season.',
  },
  {
    term: 'Announcements',
    abbr: 'A11Y',
    text: 'For screen readers: each new play is announced as the replay reaches it, below 5×. A button at the top of the play-by-play, shown on keyboard focus, turns them off.',
  },
  {
    term: 'Box score',
    abbr: 'SO FAR',
    text: 'Totals up to the current play. They fill in as the replay moves.',
  },
  {
    term: 'Spray chart',
    abbr: 'CHART',
    text: 'Every ball in play so far. Colour shows the result, shape shows the kind of contact. Faded marks are balls whose distance was estimated.',
  },
]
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

  <section v-else class="flex flex-col gap-[18px] md:gap-6" data-test="replay-page">
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
      <div class="flex min-w-0 flex-wrap items-center gap-x-3.5 gap-y-2.5">
        <Tag variant="next" aria-hidden="true">Replay</Tag>
        <h1 class="m-0 font-display text-xl leading-[1.15] font-normal md:text-[26px]">
          <span class="sr-only">Replay: </span>
          <template v-if="g">
            <span class="md:hidden">{{ g.away.abbrev }} at {{ g.home.abbrev }}</span>
            <span class="hidden md:inline"
              >{{ g.away.city }} {{ g.away.name }} at {{ g.home.city }} {{ g.home.name }}</span
            >
          </template>
        </h1>
      </div>
      <Button variant="link" :to="{ name: 'game', params: { id } }" data-test="game-link"
        >Game page →</Button
      >
    </div>

    <p v-if="log.error.value" role="alert" class="m-0 font-semibold" data-test="load-error">
      Couldn't load the game's plays. Try reloading.
    </p>
    <p v-else-if="state === 'idle'" class="m-0 text-muted" data-test="loading">
      Loading the replay…
    </p>

    <template v-else>
      <ReplayTransport
        :state="state"
        :speed="speed"
        :cursor="cursor"
        :total="log.events.value.length"
        :halves="halves"
        :runs="runs"
        :loading="!log.done.value"
        :live="live"
        :game-id="id"
        @toggle="pacer.toggle()"
        @speed="(s) => pacer.setSpeed(s)"
        @seek="(i) => (pacer.seekToIndex(i), syncUrl())"
      />

      <section
        aria-label="Scoreboard"
        class="flex flex-wrap items-center gap-4 border-2 border-line bg-surface p-3.5 md:gap-x-8 md:gap-y-5 md:px-5 md:py-[18px]"
        data-test="scoreboard"
      >
        <div class="flex min-w-0 flex-[1_1_280px] flex-col gap-3">
          <div
            v-for="t in teams"
            :key="t.side"
            class="flex items-center gap-3"
            :data-side="t.side"
            :data-leading="t.lead"
          >
            <TeamBadge :abbrev="t.abbrev" :color="t.team?.colors[0]" size="sm" ring />
            <span
              :class="[
                'min-w-0 flex-1 truncate text-[17px] leading-[1.2]',
                t.lead ? 'font-bold text-text' : 'font-semibold text-muted',
              ]"
              >{{ t.name }}</span
            >
            <span
              :class="[
                'font-display text-[38px] leading-none tabular-nums md:text-[44px]',
                t.lead ? 'text-text [text-shadow:3px_3px_0_var(--shadow-ink)]' : 'text-muted',
              ]"
              data-test="score"
              >{{ t.score }}</span
            >
          </div>
        </div>
        <GameSituation
          v-if="situation"
          :situation="situation"
          class="flex-[1_1_100%] border-y-2 border-dashed border-line py-3 md:flex-none md:border-x-2 md:border-y-0 md:px-7 md:py-0"
        />
        <div class="min-w-0 flex-[1_1_100%] md:flex-[1_1_420px]">
          <GameLineScore
            compact
            :model="lineScore"
            :away="{ abbrev: teams[0]!.abbrev, name: teams[0]!.name }"
            :home="{ abbrev: teams[1]!.abbrev, name: teams[1]!.name }"
            :current="
              situation && !final ? { inning: situation.inning, half: situation.half } : undefined
            "
            :final="final"
          />
        </div>
      </section>

      <!-- Below wide screens: one section at a time -->
      <ToggleGroup v-model="tab" label="Section" :options="tabs" dense class="xl:hidden" />

      <div
        class="grid items-start gap-[18px] xl:grid-cols-[300px_minmax(0,1fr)_420px] xl:gap-7"
        data-test="replay-columns"
      >
        <section
          aria-label="Matchup"
          :class="['min-w-0 flex-col gap-4', show('matchup', 'xl:flex')]"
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
        </section>

        <GamePlayByPlay
          v-model:mode="mode"
          v-model:inning="inning"
          :class="show('plays', 'xl:flex')"
          :events="played"
          :reset-key="store.snapshots"
          :abbrevs="abbrevs"
          :announce="speed < 5"
          :live="final ? undefined : situation?.inning"
        >
          <template #lead>
            <div
              v-if="now"
              class="flex flex-col gap-1.5 border-[3px] border-accent bg-raised px-4 py-3.5"
              data-test="now"
            >
              <MonoTag tone="accent" class="self-start">Now · Play {{ cursor + 1 }}</MonoTag>
              <span
                class="line-clamp-3 h-[4.2em] text-lg leading-[1.4] font-bold"
                :title="now.text"
                >{{ now.text }}</span
              >
            </div>
          </template>
        </GamePlayByPlay>

        <div
          :class="[
            'min-w-0 flex-col gap-4',
            tab === 'box' || tab === 'spray' ? 'flex' : 'hidden xl:flex',
          ]"
        >
          <ToggleGroup v-model="panel" label="Panel" :options="panels" class="hidden xl:flex" />
          <GameBoxScore
            v-if="panel === 'box'"
            v-model:team="boxTeam"
            :box="box"
            :abbrevs="abbrevs"
            partial-note="So far: up to the replay position."
          />
          <SprayChart
            v-else
            :events="played"
            :players="players"
            :away-abbrev="abbrevs.away"
            :home-abbrev="abbrevs.home"
          />
        </div>
      </div>

      <GlossarySection :items="glossary" />
    </template>
  </section>
</template>
