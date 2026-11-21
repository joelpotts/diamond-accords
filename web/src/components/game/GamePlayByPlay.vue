<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import MonoTag from '@/components/ds/MonoTag.vue'
import Frame from '@/components/ds/Frame.vue'
import InningPager from './InningPager.vue'
import { FeedModel, type FeedItem } from '@/game/feedModel'
import { useAnnouncer } from '@/composables/useAnnouncer'
import { announceEnabled } from '@/utils/announce'
import { playGroups, type Abbrevs } from './gameSummary'
import type { EngineEvent } from '@/types/events'

defineOptions({ name: 'GamePlayByPlay' })

// The Game page's play-by-play (redesign): half-innings newest first, each
// a panel with its title, the runs scored and the score, its plays newest
// first. Big moments (home runs, the final out) are framed in accent-2;
// RUN SCORES and custom events are tagged. Key plays (each at-bat's
// result) or All pitches (`mode`, in the URL). One inning at a time, picked
// in the inning strip (`inning`, in the URL; unset follows the latest, so a
// live game stays on the inning being played). The events are the whole
// game: the page loads the earlier ones, and the feed rebuilds quietly when
// they arrive. New plays are announced to screen readers (the button shows
// on keyboard focus, as on Live).
const props = withDefaults(
  defineProps<{
    events: readonly EngineEvent[]
    /** changes when the events were replaced (a snapshot): rebuild, announce nothing */
    resetKey?: number
    abbrevs: Abbrevs
    /** whether new plays may be announced */
    announce?: boolean
    /** the inning being played, while live */
    live?: number
  }>(),
  { resetKey: 0, announce: true },
)
const mode = defineModel<'key' | 'all'>('mode', { required: true })
/** the inning shown; undefined: the latest */
const inning = defineModel<number | undefined>('inning')

const { message, say } = useAnnouncer()
let model = new FeedModel()
const items = shallowRef<FeedItem[]>([])
function rebuild(): void {
  model = new FeedModel()
  model.append(props.events)
  items.value = [...model.items]
}
rebuild()
// A snapshot (resetKey) or the earlier events arriving (a new first event)
// rebuilds quietly; anything else is new plays, appended and announced.
watch(
  () => [props.resetKey, props.events[0]?.seq, props.events[props.events.length - 1]?.seq] as const,
  ([reset, first], [prevReset, prevFirst]) => {
    if (reset !== prevReset || first !== prevFirst) {
      rebuild()
      return
    }
    const added = model.append(props.events)
    if (!added.length) return
    items.value = [...model.items]
    if (props.announce) for (const it of added) say(it.action)
  },
)

const all = computed(() => playGroups(items.value, props.abbrevs, mode.value))
/** innings with plays: the newest group's */
const innings = computed(() => all.value[0]?.inning ?? 0)
const shown = computed(() => Math.min(Math.max(1, inning.value ?? innings.value), innings.value))
const page = computed({
  get: () => shown.value,
  // back on the latest inning: follow the game again
  set: (n: number) => (inning.value = n === innings.value ? undefined : n),
})
const groups = computed(() => all.value.filter((g) => g.inning === shown.value))

const modes = [
  { value: 'key', label: 'Key plays' },
  { value: 'all', label: 'All pitches' },
] as const
</script>

<template>
  <section aria-labelledby="pbp-heading" class="flex min-w-0 flex-col gap-4" data-test="feed">
    <SectionTitle id="pbp-heading">
      Play-by-play
      <template #aside>
        <div class="flex flex-wrap items-center gap-2">
          <ToggleGroup v-model="mode" label="Plays shown" :options="modes" dense />
          <button
            type="button"
            class="focus-ring sr-only bg-surface text-sm font-semibold tracking-[0.04em] text-muted uppercase focus:not-sr-only focus:min-h-11 focus:border-2 focus:border-line focus:px-3.5"
            :aria-pressed="!announceEnabled"
            data-test="announce-toggle"
            @click="announceEnabled = !announceEnabled"
          >
            {{ announceEnabled ? 'Mute announcements' : 'Unmute announcements' }}
          </button>
        </div>
      </template>
    </SectionTitle>

    <!-- the page's own lead-in (the Replay page's current play) -->
    <slot name="lead" />

    <InningPager v-if="innings > 1" v-model="page" :innings="innings" :live="live" />

    <div class="flex flex-col gap-3.5" data-test="feed-list">
      <p v-if="!groups.length" class="m-0 text-muted" data-test="feed-empty">No plays yet.</p>
      <section
        v-for="g in groups"
        :key="g.key"
        :aria-label="g.title"
        class="border-2 border-line bg-surface"
        :data-half="`${g.inning}-${g.half}`"
      >
        <div
          class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 border-b-2 border-line bg-raised px-4 py-2.5"
        >
          <h3 class="m-0 font-display text-base leading-[1.2] font-normal">{{ g.title }}</h3>
          <span class="flex items-center gap-2">
            <MonoTag v-if="g.runs" tone="accent" data-test="half-runs"
              >{{ g.runs }} {{ g.runs === 1 ? 'run' : 'runs' }}</MonoTag
            >
            <span class="font-mono text-xs font-bold tracking-[0.06em] text-muted">{{
              g.score
            }}</span>
          </span>
        </div>
        <ol class="m-0 flex list-none flex-col gap-2.5 px-4 pt-3 pb-3.5">
          <li
            v-for="e in g.entries"
            :key="e.key"
            :data-seq="e.seq"
            :data-kind="e.kind"
            :class="e.kind === 'pitch' ? 'pl-[18px]' : ''"
          >
            <Frame
              v-if="e.kind === 'big'"
              shadow="none"
              highlight
              fill-class="flex flex-col gap-2 px-3.5 py-3"
            >
              <MonoTag tone="accent-2">{{ e.tag }}</MonoTag>
              <span class="text-[17px] leading-[1.4] font-bold">{{ e.text }}</span>
              <span v-if="e.note" class="text-[15px] leading-[1.4] font-medium text-muted italic">{{
                e.note
              }}</span>
              <MonoTag v-if="e.score" variant="outline" tone="text" class="self-start">{{
                e.score
              }}</MonoTag>
            </Frame>
            <div v-else class="flex flex-col items-start gap-1.5">
              <MonoTag v-if="e.kind === 'run'" tone="accent">{{ e.tag }}</MonoTag>
              <MonoTag v-else-if="e.kind === 'event'" variant="outline" tone="link">{{
                e.ability ? `Ability · ${e.ability.name}` : e.tag
              }}</MonoTag>
              <span
                :class="[
                  'leading-[1.4]',
                  e.kind === 'pitch'
                    ? 'text-sm font-medium text-muted'
                    : e.kind === 'run'
                      ? 'text-base font-bold'
                      : 'text-base font-semibold',
                ]"
                >{{ e.text }}</span
              >
              <span v-if="e.note" class="text-[15px] leading-[1.4] font-medium text-muted italic">{{
                e.note
              }}</span>
              <MonoTag v-if="e.score" variant="outline" tone="text">{{ e.score }}</MonoTag>
            </div>
          </li>
        </ol>
      </section>
    </div>

    <p class="sr-only" :aria-live="announceEnabled ? 'polite' : 'off'" data-test="feed-announcer">
      {{ message }}
    </p>
  </section>
</template>
