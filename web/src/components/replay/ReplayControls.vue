<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { SPEEDS, type HalfStart, type PacerState, type Speed } from '@/replay/pacer'
import { inningLabel } from '@/utils/format'

// Replay controls (E7.8): play/pause, speed, half-inning jump and a
// position slider. Plain controls, no animation.
const props = defineProps<{
  state: PacerState
  speed: Speed
  cursor: number
  total: number
  halves: HalfStart[]
  loading: boolean
  /** the game is still in progress: offer "Go live" */
  live: boolean
  gameId: string
}>()
const emit = defineEmits<{
  toggle: []
  speed: [Speed]
  seek: [number]
}>()

const playing = computed(() => props.state === 'playing')
const currentHalf = computed(() => {
  let key = ''
  for (const h of props.halves) if (h.index <= props.cursor) key = h.key
  return key
})
function onHalf(e: Event): void {
  const v = (e.target as HTMLSelectElement).value
  if (v === 'start') emit('seek', 0)
  else if (v === 'end') emit('seek', props.total - 1)
  else {
    const h = props.halves.find((x) => x.key === v)
    if (h) emit('seek', h.index)
  }
}
const btn =
  'rounded border border-slate-300 px-3 py-1.5 text-sm font-medium focus-visible:outline-2 focus-visible:outline-sky-500 dark:border-slate-700'
</script>

<template>
  <section
    class="flex flex-wrap items-center gap-3 rounded-lg border border-slate-200 bg-white p-3 dark:border-slate-800 dark:bg-slate-900"
    aria-label="Replay controls"
    data-test="replay-controls"
  >
    <button
      type="button"
      :class="[btn, 'min-w-20']"
      :aria-pressed="playing"
      data-test="play"
      @click="emit('toggle')"
    >
      {{ playing ? 'Pause' : state === 'ended' ? 'Ended' : 'Play' }}
    </button>

    <div
      role="group"
      aria-label="Speed"
      class="inline-flex rounded-md border border-slate-300 p-0.5 text-sm dark:border-slate-700"
    >
      <button
        v-for="s in SPEEDS"
        :key="s"
        type="button"
        :aria-pressed="speed === s"
        :data-speed="s"
        :class="[
          'rounded px-2.5 py-1 font-medium focus-visible:outline-2 focus-visible:outline-sky-500',
          speed === s
            ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
            : 'text-slate-600 dark:text-slate-400',
        ]"
        @click="emit('speed', s)"
      >
        {{ s }}×
      </button>
    </div>

    <label class="flex items-center gap-2 text-sm text-slate-600 dark:text-slate-400">
      Jump to
      <select
        :value="currentHalf"
        class="rounded border border-slate-300 bg-white px-2 py-1 text-slate-900 focus-visible:outline-2 focus-visible:outline-sky-500 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100"
        data-test="jump"
        @change="onHalf"
      >
        <option value="start">Start</option>
        <option v-for="h in halves" :key="h.key" :value="h.key">
          {{ inningLabel(h.inning, h.half) }}
        </option>
        <option value="end">End</option>
      </select>
    </label>

    <label
      class="flex min-w-48 flex-1 items-center gap-2 text-sm text-slate-600 dark:text-slate-400"
    >
      <span class="sr-only">Position</span>
      <input
        type="range"
        class="w-full accent-sky-600"
        min="0"
        :max="Math.max(0, total - 1)"
        :value="Math.max(0, cursor)"
        :aria-valuetext="`Play ${cursor + 1} of ${total}`"
        data-test="position"
        @input="emit('seek', Number(($event.target as HTMLInputElement).value))"
      />
      <span class="tabular-nums whitespace-nowrap" data-test="progress"
        >{{ cursor + 1 }} / {{ total }}<template v-if="loading">…</template></span
      >
    </label>

    <p v-if="state === 'ended' && live" class="text-sm font-medium" data-test="caught-up">
      Caught up.
      <RouterLink
        :to="{ name: 'game', params: { id: gameId } }"
        class="text-sky-700 underline underline-offset-2 dark:text-sky-400"
        >Go live</RouterLink
      >
    </p>
    <RouterLink
      v-else-if="live"
      :to="{ name: 'game', params: { id: gameId } }"
      class="text-sm text-sky-700 underline underline-offset-2 dark:text-sky-400"
      data-test="back-to-live"
      >Back to live</RouterLink
    >

    <details class="w-full text-xs text-slate-500">
      <summary class="cursor-pointer">Keyboard shortcuts</summary>
      <p class="mt-1">
        Space: play or pause · ← →: previous or next play · Shift + ← →: previous or next
        half-inning
      </p>
    </details>
  </section>
</template>
