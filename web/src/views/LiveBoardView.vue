<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import PageTitle from '@/components/ds/PageTitle.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import Button from '@/components/ds/Button.vue'
import SelectField from '@/components/ds/SelectField.vue'
import BigPlaysTicker from '@/components/live/BigPlaysTicker.vue'
import LiveBoard from '@/components/live/LiveBoard.vue'
import NextSlotCountdown from '@/components/live/NextSlotCountdown.vue'
import OffseasonBanner from '@/components/live/OffseasonBanner.vue'
import { loadSort, saveSort, type BoardSort } from '@/components/live/tileSort'
import { useLiveStream } from '@/realtime/useLiveStream'

// Route `/`: every active game on one page, fed by the one Live stream.
// Three states (the design's Live page): games in progress; between
// game-days (the next-up banner, the ticker and the final scores); and
// nothing to show. Over the weekend the Offseason banner (E23.1) sits on
// top.
const { store } = useLiveStream()

const sort = ref<BoardSort>(loadSort())
watch(sort, saveSort)

const loading = computed(() => store.snapshotAt === null)

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

/** the line under the H1: "6 games · 5 in progress · 1 final" */
const subtitle = computed(() => {
  if (loading.value) return 'Connecting to the live feed…'
  const tiles = store.order.map((id) => store.tiles.get(id)).filter((t) => t !== undefined)
  const count = (s: string) => tiles.filter((t) => t.status === s).length
  if (store.phase === 'live') {
    return [
      plural(tiles.length, 'game'),
      count('live') && `${count('live')} in progress`,
      count('final') && `${count('final')} final`,
      count('scheduled') && `${count('scheduled')} up next`,
    ]
      .filter(Boolean)
      .join(' · ')
  }
  if (store.phase === 'between_rounds') {
    const finals = count('final')
    return finals ? `Between game-days · ${plural(finals, 'final score')}` : 'Between game-days'
  }
  return 'Nothing on the schedule'
})
</script>

<template>
  <section aria-labelledby="live-heading" class="flex flex-col gap-8 md:gap-11">
    <PageTitle id="live-heading" :subtitle="subtitle">
      Live
      <template #actions>
        <SelectField v-if="store.phase === 'live'" v-model="sort" label="Sort" data-test="sort">
          <option value="schedule">Schedule order</option>
          <option value="close">Closest games first</option>
          <option value="latest">Latest inning first</option>
        </SelectField>
      </template>
    </PageTitle>

    <OffseasonBanner />

    <p v-if="loading" class="sr-only" data-test="loading">Connecting to the live feed…</p>

    <template v-else-if="store.phase === 'live'">
      <BigPlaysTicker />
      <section aria-labelledby="games-heading" class="flex flex-col gap-4">
        <SectionTitle id="games-heading">
          Games
          <template #aside>
            <span class="text-[15px] font-medium text-muted">Tap a game to open it</span>
          </template>
        </SectionTitle>
        <LiveBoard :sort="sort" />
      </section>
    </template>

    <template v-else-if="store.phase === 'between_rounds'">
      <NextSlotCountdown v-if="store.nextSlot" :next="store.nextSlot" />
      <BigPlaysTicker />
      <section
        v-if="store.order.length"
        aria-labelledby="finals-heading"
        class="flex flex-col gap-4"
      >
        <SectionTitle id="finals-heading" data-test="finals-heading">
          Final scores
          <template #aside>
            <span class="text-[15px] font-medium text-muted">Tap a game to open it</span>
          </template>
        </SectionTitle>
        <LiveBoard />
      </section>
    </template>

    <EmptyState v-else id="no-games" title="No games right now" data-test="empty">
      <p class="m-0">
        The diamond is quiet. A gorgeous night at 72 degrees, and not a pitch in sight. Check the
        schedule for the next game-day.
      </p>
      <p class="mt-3 text-base">
        Or start an exhibition from
        <RouterLink to="/admin" class="focus-ring text-link underline underline-offset-2"
          >Admin</RouterLink
        >.
      </p>
      <template #actions>
        <Button to="/schedule" size="lg">View schedule</Button>
      </template>
    </EmptyState>
  </section>
</template>
