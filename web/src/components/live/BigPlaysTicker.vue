<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useLiveBoardStore } from '@/stores/liveBoard'
import type { BigPlay } from '@/stores/liveBoardReducer'
import { announceEnabled } from '@/utils/announce'
import { inningLabel } from '@/utils/format'

// "Around the League": the latest big plays (imp >= 2) from every game,
// newest first. The store keeps 20; 5 show on wide screens, 3 on phones,
// the rest behind "More".
const store = useLiveBoardStore()

const wide = ref(false)
const query =
  typeof window !== 'undefined' && window.matchMedia
    ? window.matchMedia('(min-width: 768px)')
    : null
if (query) {
  wide.value = query.matches
  const onChange = (e: MediaQueryListEvent) => (wide.value = e.matches)
  query.addEventListener('change', onChange)
  onScopeDispose(() => query.removeEventListener('change', onChange))
}

const expanded = ref(false) // "More"
const collapsed = ref(false) // phones: the whole section folds
const visibleCount = computed(() => (wide.value ? 5 : 3))
const items = computed(() =>
  expanded.value ? store.bigPlays : store.bigPlays.slice(0, visibleCount.value),
)
const hidden = computed(() => store.bigPlays.length - visibleCount.value)

// An ability's ID as a chip label: clutch_gene -> Clutch Gene.
const abilityLabel = (id: string) =>
  id
    .split('_')
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ')

const describe = (p: BigPlay) =>
  `${p.away} ${p.score[0]}, ${p.home} ${p.score[1]}, ${inningLabel(p.inn, p.half).toLowerCase()}`

// Screen readers hear each new big play once (never the list, so expanding
// "More" or a reconnect doesn't read everything out), unless muted.
const announcement = ref('')
watch(
  () => store.bigPlays[0],
  (newest, before) => {
    if (!newest || !announceEnabled.value) return
    if (before && newest.g === before.g && newest.seq === before.seq) return
    announcement.value = `${newest.txt} ${describe(newest)}.`
  },
)
</script>

<template>
  <section
    v-if="store.bigPlays.length"
    aria-labelledby="ticker-heading"
    class="space-y-2"
    data-test="ticker"
  >
    <div class="flex items-center justify-between gap-2">
      <h2
        id="ticker-heading"
        class="text-sm font-semibold tracking-wide text-slate-600 uppercase dark:text-slate-400"
      >
        <button
          type="button"
          class="inline-flex items-center gap-1 md:pointer-events-none"
          :aria-expanded="!collapsed"
          aria-controls="ticker-list"
          @click="collapsed = !collapsed"
        >
          Around the League
          <svg
            viewBox="0 0 10 6"
            class="h-1.5 w-2.5 fill-current md:hidden"
            :class="{ 'rotate-180': !collapsed }"
            aria-hidden="true"
          >
            <polygon points="0,0 10,0 5,6" />
          </svg>
        </button>
      </h2>
      <button
        type="button"
        class="text-xs text-slate-500 underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-sky-500"
        :aria-pressed="!announceEnabled"
        @click="announceEnabled = !announceEnabled"
      >
        {{ announceEnabled ? 'Mute announcements' : 'Unmute announcements' }}
      </button>
    </div>

    <div id="ticker-list" :class="collapsed ? 'hidden md:block' : 'block'">
      <ol class="grid gap-2 md:grid-cols-3 xl:grid-cols-5">
        <li v-for="p in items" :key="`${p.g}:${p.seq}`" :data-imp="p.imp">
          <RouterLink
            :to="{ name: 'game', params: { id: p.g } }"
            :class="[
              'flex h-full flex-col gap-1 rounded-md border px-3 py-2 text-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-500',
              p.imp >= 3
                ? 'border-amber-400 bg-amber-50 dark:border-amber-500/60 dark:bg-amber-950/40'
                : 'border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900',
            ]"
          >
            <span class="text-xs font-semibold text-slate-500 dark:text-slate-400">
              {{ p.away }} {{ p.score[0] }}, {{ p.home }} {{ p.score[1] }} ·
              {{ inningLabel(p.inn, p.half) }}
            </span>
            <span
              v-if="p.ab"
              class="w-fit rounded-full bg-sky-100 px-2 py-0.5 text-xs font-medium text-sky-800 dark:bg-sky-900/60 dark:text-sky-200"
              data-test="ability-chip"
              >{{ abilityLabel(p.ab) }}</span
            >
            <span :class="['line-clamp-2', { 'font-semibold': p.imp >= 3 }]">{{
              p.txt.split('\n')[0]
            }}</span>
          </RouterLink>
        </li>
      </ol>
      <button
        v-if="hidden > 0"
        type="button"
        class="mt-2 text-xs font-medium text-sky-700 underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-sky-500 dark:text-sky-400"
        :aria-expanded="expanded"
        @click="expanded = !expanded"
      >
        {{ expanded ? 'Fewer' : `More (${hidden})` }}
      </button>
    </div>

    <p class="sr-only" role="log" aria-live="polite" data-test="announcer">{{ announcement }}</p>
  </section>
</template>
