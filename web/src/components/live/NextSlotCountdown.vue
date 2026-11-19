<script setup lang="ts">
import { computed } from 'vue'
import { useNow } from '@/composables/useNow'
import type { SlotInfo } from '@/types/liveSummary'

// The countdown to the next game-day round. Only this component reads the
// ticking clock, so only it re-renders each second.
const props = defineProps<{ next: SlotInfo }>()
const now = useNow()

const startsAt = computed(() => Date.parse(props.next.startsAt))
const remaining = computed(() => Math.max(0, Math.ceil((startsAt.value - now.value) / 1000)))
/** "Game-day 2 starts" or, without a number, "Next games start" */
const starts = computed(() =>
  props.next.gameDay ? `Game-day ${props.next.gameDay} starts` : 'Next games start',
)

/** countdown formats seconds as m:ss, or h:mm:ss from an hour */
function countdown(total: number): string {
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = String(total % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`
}

const clock = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' })
const time = (iso: string) => (Number.isNaN(Date.parse(iso)) ? '' : clock.format(new Date(iso)))
</script>

<template>
  <section
    class="rounded-lg border border-sky-200 bg-sky-50 p-4 dark:border-sky-900 dark:bg-sky-950/40"
    :aria-label="`${starts} at ${time(next.startsAt)}`"
    data-test="countdown"
  >
    <p class="text-lg font-semibold">
      <template v-if="remaining > 0">
        {{ starts }} in
        <time :datetime="next.startsAt" class="tabular-nums" data-test="remaining">{{
          countdown(remaining)
        }}</time>
      </template>
      <template v-else>Starting soon…</template>
    </p>
    <ul
      v-if="next.games.length"
      class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm text-slate-600 dark:text-slate-400"
    >
      <li v-for="m in next.games" :key="m.g">
        {{ m.away.abbrev }} @ {{ m.home.abbrev }}
        <span class="tabular-nums">{{ time(m.scheduledAt ?? next.startsAt) }}</span>
      </li>
    </ul>
  </section>
</template>
