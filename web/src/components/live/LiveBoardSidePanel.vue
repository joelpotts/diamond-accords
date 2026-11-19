<script setup lang="ts">
import { onScopeDispose, ref, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { qk } from '@/api/queryClient'
import { useLiveBoardStore } from '@/stores/liveBoard'
import LeadersSnippet from './LeadersSnippet.vue'
import StandingsSnippet from './StandingsSnippet.vue'

defineOptions({ name: 'LiveBoardSidePanel' })

// The Live Board's side panel (E12.2): standings and leaders next to the
// games. From xl up it is a column beside the grid; below, a collapsible
// section under it (closed by default on a phone; the choice is kept).
// Standings refetch when a game ends (at most once per throttleMs),
// leaders when a round ends: never on a play.
const props = withDefaults(defineProps<{ season: string; throttleMs?: number }>(), {
  throttleMs: 10_000,
})

const OPEN_KEY = 'liveBoard.sidePanel.open'
function initiallyOpen(): boolean {
  try {
    const saved = localStorage.getItem(OPEN_KEY)
    if (saved !== null) return saved === '1'
  } catch {
    // storage unavailable: fall through to the default
  }
  return typeof window !== 'undefined' && window.matchMedia?.('(min-width: 768px)').matches === true
}
const open = ref(initiallyOpen())
watch(open, (v) => {
  try {
    localStorage.setItem(OPEN_KEY, v ? '1' : '0')
  } catch {
    // not remembered: fine
  }
})

const store = useLiveBoardStore()
const client = useQueryClient()
const refreshStandings = () =>
  void client.invalidateQueries({ queryKey: qk.standings(props.season) })

// Throttled: the first game_end refetches at once; more within the window
// make one more refetch at its end.
let lastRefresh = -Infinity
let trailing: ReturnType<typeof setTimeout> | undefined
watch(
  () => store.lastGameEndAt,
  (at) => {
    if (at === null) return
    const now = Date.now()
    if (now - lastRefresh >= props.throttleMs) {
      lastRefresh = now
      refreshStandings()
    } else if (!trailing) {
      trailing = setTimeout(
        () => {
          trailing = undefined
          lastRefresh = Date.now()
          refreshStandings()
        },
        props.throttleMs - (now - lastRefresh),
      )
    }
  },
)
watch(
  () => store.phase,
  (phase, before) => {
    if (phase === 'between_rounds' && before !== 'between_rounds') {
      void client.invalidateQueries({ queryKey: ['leaders', props.season] })
    }
  },
)
onScopeDispose(() => clearTimeout(trailing))
</script>

<template>
  <aside aria-label="Standings and leaders" class="min-w-0 space-y-3" data-test="side-panel">
    <button
      type="button"
      class="flex w-full items-center justify-between rounded border border-slate-200 bg-white px-3 py-2 text-sm font-semibold xl:hidden dark:border-slate-800 dark:bg-slate-900"
      :aria-expanded="open"
      aria-controls="side-panel-body"
      data-test="side-panel-toggle"
      @click="open = !open"
    >
      Standings &amp; leaders
      <span aria-hidden="true">{{ open ? '–' : '+' }}</span>
    </button>
    <div
      id="side-panel-body"
      :class="['space-y-6', open ? '' : 'hidden xl:block']"
      data-test="side-panel-body"
    >
      <StandingsSnippet :season="season" />
      <LeadersSnippet :season="season" />
    </div>
  </aside>
</template>
