<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { getActivePinia } from 'pinia'
import GameDetail from '@/components/game/GameDetail.vue'
import ReplayControls from '@/components/replay/ReplayControls.vue'
import { ApiError } from '@/api/client'
import { useGameQuery } from '@/composables/useGameQueries'
import { loadEvents } from '@/replay/loadEvents'
import { createPacer, SPEEDS, type Speed } from '@/replay/pacer'
import { disposeGameStore, useGameStore } from '@/stores/game'
import { APP_NAME } from '@/router'

// Route /games/:id/replay (E7.8): a stored game played back through the
// same game store and page body as live (GameDetail, mode replay). The URL
// keeps the position and speed (?seq=&speed=), so a link restores both,
// paused. Switching games reuses the view: everything follows the id via a
// key on the component in the router view.
const props = defineProps<{ id: string }>()
const route = useRoute()
const router = useRouter()
const pinia = getActivePinia()!

const game = useGameQuery(() => props.id)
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

const live = computed(() => (log.status.value ?? game.data.value?.status) === 'in_progress')
watch(
  () => game.data.value,
  (g) => {
    if (g) document.title = `Replay · ${g.away.abbrev} at ${g.home.abbrev} · ${APP_NAME}`
  },
)
</script>

<template>
  <div class="space-y-4">
    <section v-if="notFound" class="space-y-3" data-test="not-found">
      <h1 class="text-2xl font-semibold tracking-tight">Game not found</h1>
      <RouterLink
        to="/"
        class="font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
        >Back to the Live Board</RouterLink
      >
    </section>
    <template v-else>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold tracking-tight">
          Replay<template v-if="game.data.value"
            >: {{ game.data.value.away.abbrev }} at {{ game.data.value.home.abbrev }}</template
          >
        </h1>
        <RouterLink
          :to="{ name: 'game', params: { id } }"
          class="text-sm text-sky-700 underline underline-offset-2 dark:text-sky-400"
          >Game page</RouterLink
        >
      </div>
      <p v-if="log.error.value" class="text-sm text-rose-700" data-test="load-error">
        Couldn't load the game's plays. Try reloading.
      </p>
      <p v-else-if="state === 'idle'" class="text-slate-500" data-test="loading">
        Loading the replay…
      </p>
      <template v-else>
        <ReplayControls
          :state="state"
          :speed="speed"
          :cursor="cursor"
          :total="log.events.value.length"
          :halves="halves"
          :loading="!log.done.value"
          :live="live"
          :game-id="id"
          @toggle="pacer.toggle()"
          @speed="(s) => pacer.setSpeed(s)"
          @seek="(i) => (pacer.seekToIndex(i), syncUrl())"
        />
        <GameDetail :store="store" :game="game.data.value" mode="replay" :speed="speed" />
      </template>
    </template>
  </div>
</template>
