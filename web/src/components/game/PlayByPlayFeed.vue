<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { FeedModel, type EventItem, type FeedItem } from '@/game/feedModel'
import { useAnnouncer } from '@/composables/useAnnouncer'
import { announceEnabled } from '@/utils/announce'
import AbilityBadge from '@/components/abilities/AbilityBadge.vue'
import type { EngineEvent } from '@/types/events'

// The play-by-play (E7.4): newest first, a separator per half-inning,
// styled by importance. Plain text: no animation.
const props = withDefaults(
  defineProps<{
    events: readonly EngineEvent[]
    /** changes when the events were replaced (a snapshot): rebuild, announce nothing */
    resetKey?: number
    awayAbbrev: string
    homeAbbrev: string
    maxItems?: number
    /** whether new plays may be announced (replay turns it off at high speed); the viewer's toggle still applies */
    announce?: boolean
  }>(),
  { resetKey: 0, maxItems: 300, announce: true },
)

const { message, say } = useAnnouncer()
let model = new FeedModel()
const items = shallowRef<FeedItem[]>([])
const shown = ref(props.maxItems)

function rebuild(): void {
  model = new FeedModel()
  model.append(props.events)
  items.value = [...model.items]
  shown.value = props.maxItems
}
rebuild()

// One watcher for both: a snapshot replaces the events and bumps resetKey,
// and the order those reach us isn't fixed. A reset rebuilds silently; new
// plays are appended and announced.
watch(
  () => [props.resetKey, props.events[props.events.length - 1]?.seq] as const,
  ([reset], [prevReset]) => {
    if (reset !== prevReset) {
      rebuild()
      return
    }
    const added = model.append(props.events)
    if (!added.length) return
    items.value = [...model.items]
    if (props.announce) for (const it of added) say(it.action)
  },
)

// Newest first, grouped by half-inning: each half's heading, then its plays
// newest first. At most `shown` plays (older ones behind "Show earlier").
interface Group {
  key: string
  label?: string
  plays: EventItem[]
}
const groups = computed<Group[]>(() => {
  const out: Group[] = []
  let current: Group = { key: 'pre', plays: [] }
  for (const it of items.value) {
    if (it.kind === 'separator') {
      if (current.plays.length || current.label) out.push(current)
      current = { key: it.key, label: it.label, plays: [] }
    } else current.plays.push(it)
  }
  if (current.plays.length || current.label) out.push(current)
  // Keep the newest `shown` plays.
  let budget = shown.value
  const visible: Group[] = []
  for (const g of out.reverse()) {
    if (budget <= 0) break
    const plays = g.plays.slice(-budget).reverse()
    budget -= plays.length
    visible.push({ ...g, plays })
  }
  return visible
})
const total = computed(() => items.value.filter((it) => it.kind === 'event').length)
const hidden = computed(() => Math.max(0, total.value - shown.value))

const scoreText = (s: { away: number; home: number }) =>
  `${props.awayAbbrev} ${s.away}, ${props.homeAbbrev} ${s.home}`

const styles: Record<number, string> = {
  0: 'text-xs text-slate-500 dark:text-slate-400',
  1: 'text-sm',
  2: 'text-sm font-semibold border-l-4 border-sky-500 pl-2',
  3: 'text-sm font-semibold rounded bg-amber-50 px-2 py-1 ring-1 ring-amber-300 dark:bg-amber-950/40 dark:ring-amber-700',
}
</script>

<template>
  <section class="space-y-2" aria-labelledby="feed-heading" data-test="feed">
    <div class="flex items-center justify-between gap-2">
      <h2
        id="feed-heading"
        class="text-sm font-semibold tracking-wide text-slate-600 uppercase dark:text-slate-400"
      >
        Play-by-play
      </h2>
      <label class="flex items-center gap-1.5 text-xs text-slate-600 dark:text-slate-400">
        <input
          v-model="announceEnabled"
          type="checkbox"
          class="focus-visible:outline-2 focus-visible:outline-sky-500"
        />
        Announce plays
      </label>
    </div>

    <ol aria-label="Play-by-play" class="grid gap-1.5" data-test="feed-list">
      <template v-for="g in groups" :key="g.key">
        <li
          v-if="g.label"
          class="mt-2 border-b border-slate-200 pb-1 text-xs font-semibold tracking-wide text-slate-500 uppercase dark:border-slate-800"
          data-test="separator"
        >
          {{ g.label }}
        </li>
        <li
          v-for="it in g.plays"
          :key="it.key"
          :data-seq="it.seq"
          :data-imp="it.imp"
          :class="['break-words', styles[it.imp] ?? styles[1]]"
        >
          <AbilityBadge v-if="it.ability" :ability="it.ability" size="sm" class="mr-1" />
          <span
            v-else-if="it.badge"
            class="mr-1 rounded bg-violet-100 px-1.5 py-0.5 text-xs font-medium text-violet-800 dark:bg-violet-900/50 dark:text-violet-200"
            data-test="badge"
            >{{ it.badge }}</span
          >
          {{ it.action }}
          <span v-if="it.score" class="ml-1 font-semibold whitespace-nowrap" data-test="score">{{
            scoreText(it.score)
          }}</span>
          <span
            v-if="it.color"
            class="block font-normal text-slate-500 italic dark:text-slate-400"
            data-test="color"
            >{{ it.color }}</span
          >
        </li>
      </template>
    </ol>
    <button
      v-if="hidden > 0"
      type="button"
      class="text-xs font-medium text-sky-700 underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-sky-500 dark:text-sky-400"
      @click="shown += 100"
    >
      Show earlier plays ({{ hidden }})
    </button>

    <p class="sr-only" :aria-live="announceEnabled ? 'polite' : 'off'" data-test="feed-announcer">
      {{ message }}
    </p>
  </section>
</template>
