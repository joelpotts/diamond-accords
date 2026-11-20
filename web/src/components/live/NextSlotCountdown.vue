<script setup lang="ts">
import { computed } from 'vue'
import Frame from '@/components/ds/Frame.vue'
import Tag from '@/components/ds/Tag.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import { useNow } from '@/composables/useNow'
import type { SlotInfo } from '@/types/liveSummary'

// The next-up banner between game-days: the countdown to the next round and
// its matchups. Only this component reads the ticking clock, so only it
// re-renders each second.
const props = defineProps<{ next: SlotInfo }>()
const now = useNow()

const startsAt = computed(() => Date.parse(props.next.startsAt))
const remaining = computed(() => Math.max(0, Math.ceil((startsAt.value - now.value) / 1000)))
/** "Game-day 2 starts in" or, without a number, "Next games start in" */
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

const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })
const time = (iso: string) => (Number.isNaN(Date.parse(iso)) ? '' : clock.format(new Date(iso)))
</script>

<template>
  <Frame
    as="section"
    shadow="panel"
    aria-labelledby="next-up"
    data-test="countdown"
    fill-class="flex flex-col gap-[22px] p-5 md:p-7"
  >
    <div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
      <div class="flex flex-col gap-2.5">
        <Tag variant="next" class="self-start">Next up</Tag>
        <h2 id="next-up" class="m-0 font-display text-2xl leading-tight font-normal md:text-[28px]">
          <template v-if="remaining > 0">{{ starts }} in</template>
          <template v-else>Starting soon</template>
        </h2>
      </div>
      <time
        v-if="remaining > 0"
        :datetime="next.startsAt"
        class="font-display text-5xl leading-none text-link tabular-nums md:text-[64px]"
        data-test="remaining"
        >{{ countdown(remaining) }}</time
      >
    </div>
    <ul
      v-if="next.games.length"
      class="m-0 grid list-none grid-cols-2 gap-2.5 p-0 md:grid-cols-[repeat(auto-fill,minmax(160px,1fr))]"
      data-test="matchups"
    >
      <li
        v-for="m in next.games"
        :key="m.g"
        class="flex flex-col gap-2 border-2 border-line bg-raised p-3"
      >
        <span class="sr-only"
          >{{ m.away.abbrev }} at {{ m.home.abbrev }},
          {{ time(m.scheduledAt ?? next.startsAt) }}</span
        >
        <span class="flex flex-wrap items-center gap-2" aria-hidden="true">
          <TeamBadge :abbrev="m.away.abbrev" :color="m.away.colors[0]" size="sm" />
          <span class="text-sm font-bold text-muted">at</span>
          <TeamBadge :abbrev="m.home.abbrev" :color="m.home.colors[0]" size="sm" />
        </span>
        <span class="text-sm font-medium text-muted tabular-nums" aria-hidden="true">{{
          time(m.scheduledAt ?? next.startsAt)
        }}</span>
      </li>
    </ul>
  </Frame>
</template>
