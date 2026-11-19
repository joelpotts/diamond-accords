<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import BigPlaysTicker from '@/components/live/BigPlaysTicker.vue'
import LiveBoard from '@/components/live/LiveBoard.vue'
import LiveBoardSidePanel from '@/components/live/LiveBoardSidePanel.vue'
import NextSlotCountdown from '@/components/live/NextSlotCountdown.vue'
import { loadSort, saveSort, type BoardSort } from '@/components/live/tileSort'
import { useLiveStream } from '@/realtime/useLiveStream'
import { useBoardSeason } from '@/composables/useSeason'

// Route `/`: every active game on one page, fed by the one Live stream.
// Three phases: games live; between rounds (finals, and the countdown when
// a slot is known); idle (nothing to show).
const { store } = useLiveStream()

const sort = ref<BoardSort>(loadSort())
watch(sort, saveSort)

const loading = computed(() => store.snapshotAt === null)

// The side panel (E12.2) shows the current season's standings and leaders;
// with no season (exhibitions only) it isn't rendered and the grid takes
// the full width.
const season = useBoardSeason()
</script>

<template>
  <div :class="['grid gap-6', season ? 'xl:grid-cols-[minmax(0,1fr)_20rem]' : '']">
    <section class="min-w-0 space-y-4" aria-labelledby="live-heading">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h1 id="live-heading" class="text-2xl font-semibold tracking-tight">Live</h1>
        <label
          v-if="store.phase === 'live'"
          class="flex items-center gap-2 text-sm text-slate-600 dark:text-slate-400"
        >
          Sort
          <select
            v-model="sort"
            class="rounded border border-slate-300 bg-white px-2 py-1 text-slate-900 focus-visible:outline-2 focus-visible:outline-sky-500 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100"
          >
            <option value="schedule">Schedule order</option>
            <option value="close">Close games first</option>
          </select>
        </label>
      </div>

      <p v-if="loading" class="text-slate-500" data-test="loading">Connecting to the live feed…</p>

      <template v-else-if="store.phase === 'live'">
        <BigPlaysTicker />
        <LiveBoard :sort="sort" />
      </template>

      <template v-else-if="store.phase === 'between_rounds'">
        <NextSlotCountdown v-if="store.nextSlot" :next="store.nextSlot" />
        <BigPlaysTicker />
        <template v-if="store.order.length">
          <h2 class="text-lg font-semibold" data-test="finals-heading">Final scores</h2>
          <LiveBoard />
        </template>
      </template>

      <div
        v-else
        class="rounded-lg border border-dashed border-slate-300 p-8 text-center dark:border-slate-700"
        data-test="empty"
      >
        <p class="font-medium">No games live right now</p>
        <p class="mt-1 text-sm text-slate-600 dark:text-slate-400">
          Start an exhibition from
          <RouterLink to="/admin" class="underline underline-offset-2">Admin</RouterLink>, or see
          the <RouterLink to="/schedule" class="underline underline-offset-2">schedule</RouterLink>.
        </p>
      </div>
    </section>

    <LiveBoardSidePanel v-if="season" :season="season" />
  </div>
</template>
