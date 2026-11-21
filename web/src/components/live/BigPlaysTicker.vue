<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import { useLiveBoardStore } from '@/stores/liveBoard'
import type { BigPlay } from '@/stores/liveBoardReducer'
import { announceEnabled } from '@/utils/announce'
import { inningLabel } from '@/utils/format'

// "Around the League": the latest big plays (imp >= 2) from every game,
// newest first, as highlight cards in a grid. Collapsed it shows one row:
// as many cards as fit the width (never a sideways scroll); "More
// highlights" adds rows below for the rest the store keeps (20). The
// biggest plays (imp 3) get the accent-2 frame. Each card's text has a
// fixed height, so new plays never change the section's height.
const store = useLiveBoardStore()

// How many cards fit one row: the number of columns the auto-fill grid
// makes, re-read when it resizes. Without layout (tests, no
// ResizeObserver) it stays at five.
const list = ref<HTMLElement | null>(null)
const perRow = ref(5)
let observer: ResizeObserver | undefined
const measure = (el: HTMLElement) => {
  const tracks = getComputedStyle(el).gridTemplateColumns.split(' ').filter(Boolean).length
  if (el.clientWidth > 0 && tracks > 0) perRow.value = tracks
}
watch(list, (el) => {
  observer?.disconnect()
  if (!el || typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(() => measure(el))
  observer.observe(el)
  measure(el)
})
onScopeDispose(() => observer?.disconnect())

const expanded = ref(false)
const items = computed(() =>
  expanded.value ? store.bigPlays : store.bigPlays.slice(0, perRow.value),
)
const hidden = computed(() => store.bigPlays.length - perRow.value)

// An ability's ID as a label: clutch_gene -> Clutch Gene.
const abilityLabel = (id: string) =>
  id
    .split('_')
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ')

/** "SNK 6 · NCK 6 · BOT 9" (or FINAL, F/10 for the game's last play): the score line */
const scoreLine = (p: BigPlay) => {
  const when =
    p.t === 'game_end'
      ? p.inn > 9
        ? `F/${p.inn}`
        : 'Final'
      : `${p.half === 'T' ? 'Top' : 'Bot'} ${p.inn}`
  return `${p.away} ${p.score[0]} · ${p.home} ${p.score[1]} · ${when}`
}

const describe = (p: BigPlay) =>
  `${p.away} ${p.score[0]}, ${p.home} ${p.score[1]}, ${inningLabel(p.inn, p.half).toLowerCase()}`

// Screen readers hear each new big play once (never the list, so expanding
// or a reconnect doesn't read everything out), unless muted.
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
    class="flex flex-col gap-3.5"
    data-test="ticker"
  >
    <SectionTitle id="ticker-heading" alt>
      Around the League
      <template #aside>
        <!-- For screen readers only (it silences the announcements below):
             visually hidden until it has keyboard focus, so sighted users
             don't see a button that seems to do nothing -->
        <button
          type="button"
          class="focus-ring sr-only bg-surface text-sm font-semibold tracking-[0.04em] text-muted uppercase focus:not-sr-only focus:min-h-11 focus:border-2 focus:border-line focus:px-3.5"
          :aria-pressed="!announceEnabled"
          @click="announceEnabled = !announceEnabled"
        >
          {{ announceEnabled ? 'Mute announcements' : 'Unmute announcements' }}
        </button>
      </template>
    </SectionTitle>

    <ol
      ref="list"
      class="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-3.5 p-0 md:grid-cols-[repeat(auto-fill,minmax(280px,1fr))]"
      data-test="ticker-list"
    >
      <li
        v-for="p in items"
        :key="`${p.g}:${p.seq}`"
        :data-imp="p.imp"
        class="focus-ring-wrap flex min-w-0"
      >
        <RouterLink
          :to="{ name: 'game', params: { id: p.g } }"
          :aria-label="`${p.txt.split('\n')[0]} ${describe(p)}. Open game`"
          :class="[
            'flex flex-1 cut-tab p-[3px] no-underline',
            p.imp >= 3 ? 'bg-accent-2' : 'bg-line',
          ]"
        >
          <span
            :class="[
              'flex flex-1 cut-tab-in flex-col gap-2.5 px-[15px] py-[13px]',
              p.imp >= 3 ? 'bg-raised' : 'bg-surface',
            ]"
          >
            <span class="flex flex-wrap items-center gap-2">
              <span
                :class="[
                  'self-start font-mono text-xs font-bold tracking-[0.06em] uppercase',
                  p.imp >= 3
                    ? 'cut-sm bg-accent-2 px-2 py-[3px] text-on-accent-2'
                    : 'py-[3px] text-muted',
                ]"
                >{{ scoreLine(p) }}</span
              >
              <span
                v-if="p.ab"
                class="cut-sm border-2 border-line px-1.5 py-px font-mono text-[11px] font-bold tracking-[0.06em] text-muted uppercase"
                data-test="ability-chip"
                >{{ abilityLabel(p.ab) }}</span
              >
            </span>
            <!-- three lines, always: a longer play is cut with an ellipsis -->
            <span
              class="line-clamp-3 h-[4.05em] text-[17px] leading-[1.35] font-semibold text-text"
              >{{ p.txt.split('\n')[0] }}</span
            >
          </span>
        </RouterLink>
      </li>
    </ol>
    <button
      v-if="hidden > 0"
      type="button"
      class="focus-ring min-h-11 self-start bg-transparent p-0 text-[15px] font-bold tracking-[0.04em] text-link uppercase"
      :aria-expanded="expanded"
      data-test="more"
      @click="expanded = !expanded"
    >
      {{ expanded ? 'Fewer highlights' : `More highlights (${hidden}) →` }}
    </button>

    <p class="sr-only" role="log" aria-live="polite" data-test="announcer">{{ announcement }}</p>
  </section>
</template>
