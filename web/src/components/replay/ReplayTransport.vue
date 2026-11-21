<script setup lang="ts">
import { computed, ref } from 'vue'
import Frame from '@/components/ds/Frame.vue'
import Button from '@/components/ds/Button.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import SelectField from '@/components/ds/SelectField.vue'
import { SPEEDS, type HalfStart, type PacerState, type Speed } from '@/replay/pacer'
import { inningLabel } from '@/utils/format'

defineOptions({ name: 'ReplayTransport' })

// The Replay page's controls (redesign): Play or Pause, the speed, "Jump
// to" a half-inning, the keyboard shortcuts; then a block per half-inning
// (played, the one being played, still to come; a diamond where a run
// scored so far), the position slider, and "Play n of N · Bottom 9th".
// While the game is still on: Back to live, or Go live once caught up.
// The blocks are a mouse shortcut; "Jump to" and the slider do the same
// for keyboards and screen readers.
const props = defineProps<{
  state: PacerState
  speed: Speed
  cursor: number
  total: number
  halves: HalfStart[]
  /** keys of the half-innings with a run so far */
  runs: ReadonlySet<string>
  loading: boolean
  /** the game is still in progress: offer "Go live" */
  live: boolean
  gameId: string
}>()
const emit = defineEmits<{ toggle: []; speed: [Speed]; seek: [number] }>()

const playing = computed(() => props.state === 'playing')
const current = computed(() => {
  let h: HalfStart | undefined
  for (const x of props.halves) if (x.index <= props.cursor) h = x
  return h
})
const where = computed(() =>
  current.value ? inningLabel(current.value.inning, current.value.half) : 'Start',
)

const speeds = SPEEDS.map((s) => ({ value: String(s), label: `${s}×` }))
const speedModel = computed({
  get: () => String(props.speed),
  set: (v: string) => emit('speed', Number(v) as Speed),
})
const jump = computed({
  get: () => current.value?.key ?? 'start',
  set: (v: string) => {
    if (v === 'start') emit('seek', 0)
    else if (v === 'end') emit('seek', props.total - 1)
    else {
      const h = props.halves.find((x) => x.key === v)
      if (h) emit('seek', h.index)
    }
  },
})

const blocks = computed(() =>
  props.halves.map((h, i) => {
    const end = props.halves[i + 1]?.index ?? props.total
    const state = end <= props.cursor ? 'played' : h.index <= props.cursor ? 'current' : 'upcoming'
    return { ...h, state, run: props.runs.has(h.key), label: inningLabel(h.inning, h.half) }
  }),
)
const keysOpen = ref(false)
</script>

<template>
  <Frame
    as="section"
    shadow="panel"
    aria-label="Replay controls"
    fill-class="flex flex-col gap-3.5 p-3.5 md:px-5 md:py-4"
    data-test="replay-controls"
  >
    <div class="flex flex-wrap items-center gap-x-3.5 gap-y-2.5">
      <Button
        size="lg"
        :aria-pressed="playing"
        :aria-label="playing ? 'Pause replay' : 'Play replay'"
        data-test="play"
        @click="emit('toggle')"
        >{{ playing ? 'Pause' : state === 'ended' ? 'Ended' : 'Play' }}</Button
      >
      <ToggleGroup v-model="speedModel" label="Speed" :options="speeds" dense data-test="speed" />
      <SelectField v-model="jump" label="Jump to" data-test="jump">
        <option value="start">Start</option>
        <option v-for="h in halves" :key="h.key" :value="h.key">
          {{ inningLabel(h.inning, h.half) }}
        </option>
        <option value="end">End</option>
      </SelectField>
      <Button
        variant="ghost"
        class="md:ml-auto"
        :aria-expanded="keysOpen"
        aria-controls="replay-keys"
        @click="keysOpen = !keysOpen"
        >Shortcuts</Button
      >
    </div>

    <div class="flex flex-col gap-1.5">
      <div aria-hidden="true" class="flex h-3.5 gap-0.5" data-test="halves">
        <span
          v-for="b in blocks"
          :key="b.key"
          :title="b.label + (b.run ? ', a run scored' : '')"
          :data-state="b.state"
          :class="[
            'relative flex-1 cursor-pointer border-2 border-line',
            b.state === 'played'
              ? 'bg-muted'
              : b.state === 'current'
                ? 'bg-accent'
                : 'bg-raised opacity-70',
          ]"
          @click="emit('seek', b.index)"
        >
          <span
            v-if="b.run"
            class="absolute top-1/2 left-1/2 size-[7px] -translate-1/2 rotate-45 bg-accent-2 outline-2 outline-line"
            data-test="run-marker"
          />
        </span>
      </div>
      <input
        type="range"
        class="focus-ring h-6 w-full cursor-pointer accent-accent"
        min="0"
        :max="Math.max(0, total - 1)"
        :value="Math.max(0, cursor)"
        aria-label="Replay position"
        :aria-valuetext="`Play ${cursor + 1} of ${total}, ${where}`"
        data-test="position"
        @input="emit('seek', Number(($event.target as HTMLInputElement).value))"
      />
      <div class="flex flex-wrap justify-between gap-1.5 text-sm font-semibold text-muted">
        <span data-test="progress"
          >Play {{ cursor + 1 }} of {{ total }}<template v-if="loading">…</template> ·
          {{ where }}</span
        >
        <span class="flex items-center gap-1.5"
          ><span aria-hidden="true" class="size-2.5 rotate-45 bg-accent-2" />Run scored</span
        >
      </div>
    </div>

    <p
      v-if="keysOpen"
      id="replay-keys"
      class="m-0 border-2 border-line bg-raised px-3 py-2.5 text-sm leading-normal font-semibold text-muted"
    >
      <b class="text-text">Space</b> play or pause · <b class="text-text">← →</b> previous or next
      play · <b class="text-text">Shift + ← →</b> previous or next half-inning
    </p>

    <p
      v-if="state === 'ended' && live"
      class="m-0 flex items-center gap-3 font-semibold"
      data-test="caught-up"
    >
      Caught up.
      <Button variant="link" :to="{ name: 'game', params: { id: gameId } }">Go live →</Button>
    </p>
    <Button
      v-else-if="live"
      variant="link"
      class="self-start"
      :to="{ name: 'game', params: { id: gameId } }"
      data-test="back-to-live"
      >Back to live →</Button
    >
  </Frame>
</template>
