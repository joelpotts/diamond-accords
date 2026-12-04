<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getGear } from '@/api/league'
import { qk } from '@/api/queryClient'
import PageTitle from '@/components/ds/PageTitle.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import Button from '@/components/ds/Button.vue'
import GearRarityBadge from '@/components/gear/GearRarityBadge.vue'
import { SLOT_LABEL, effectText, showsSerial } from '@/components/gear/gearFormat'
import EmptyState from '@/components/ds/EmptyState.vue'

defineOptions({ name: 'GearView' })

// Route /gear/:serial (E20.3): one piece of gear: its badge, serial and
// type names, description and effect, who holds it (or the Lost & Found),
// and its history as a plain list, oldest first. Static: no animation. An
// unknown serial gets the themed empty state, like an unknown player.
const props = defineProps<{ serial: string }>()

const query = useQuery({
  queryKey: computed(() => qk.gear(props.serial)),
  queryFn: () => getGear(props.serial),
  staleTime: STALE.gear,
  retry: (n, err) => !(err instanceof ApiError && err.status === 404) && n < 2,
})
const page = computed(() => query.data.value)
const piece = computed(() => page.value?.piece)
const notFound = computed(
  () => query.error.value instanceof ApiError && query.error.value.status === 404,
)
</script>

<template>
  <EmptyState
    v-if="notFound"
    id="gear-not-found"
    title="No such piece of gear"
    :level="1"
    data-test="not-found"
  >
    <p class="m-0">There's no piece of gear with this serial.</p>
    <template #actions>
      <Button to="/gear" size="lg">Lost &amp; Found</Button>
    </template>
  </EmptyState>

  <section v-else class="flex flex-col gap-7 md:gap-10" data-test="gear-page">
    <template v-if="query.isLoading.value">
      <h1 class="sr-only">Gear</h1>
      <p class="m-0 text-muted" data-test="loading">Loading the gear…</p>
    </template>

    <template v-else-if="query.isError.value">
      <h1 class="m-0 font-display text-[44px] leading-none font-normal uppercase">Gear</h1>
      <p role="alert" class="m-0 font-semibold text-text" data-test="error">
        Couldn't load the gear: {{ query.error.value?.message }}
      </p>
      <Button variant="outline" class="self-start" data-test="retry" @click="query.refetch()"
        >Retry</Button
      >
    </template>

    <template v-else-if="piece && page">
      <PageTitle>{{ piece.name }}</PageTitle>

      <div
        class="flex flex-col gap-3 border-2 border-line bg-surface p-4 md:p-5"
        data-test="gear-card"
      >
        <div class="flex flex-wrap items-center gap-2.5">
          <GearRarityBadge :rarity="piece.rarity" />
          <span class="label-mono text-muted">{{ SLOT_LABEL[piece.slot] }}</span>
          <span
            v-if="showsSerial(piece)"
            class="font-mono text-sm text-muted"
            data-test="serial-name"
            >{{ piece.serialName }}</span
          >
        </div>
        <p class="m-0 text-sm text-muted" data-test="type-name">{{ piece.typeName }}</p>
        <p class="m-0 text-[17px] leading-normal font-medium" data-test="description">
          {{ piece.description }}
        </p>
        <p class="m-0 text-[17px] font-bold" data-test="effect">{{ effectText(piece) }}</p>
        <p class="m-0" data-test="holder">
          <template v-if="piece.holder">
            Held by
            <RouterLink
              :to="{ name: 'player', params: { id: piece.holder.id } }"
              class="focus-ring cursor-pointer font-bold text-text underline underline-offset-2"
              data-test="holder-link"
              >{{ piece.holder.displayName }}</RouterLink
            ><template v-if="piece.holderTeam">
              of the
              <RouterLink
                :to="{ name: 'team', params: { id: piece.holderTeam.id } }"
                class="focus-ring cursor-pointer font-bold text-text underline underline-offset-2"
                data-test="holder-team-link"
                >{{ piece.holderTeam.city }} {{ piece.holderTeam.name }}</RouterLink
              ></template
            >
          </template>
          <template v-else>In the Lost &amp; Found</template>
        </p>
        <p class="m-0 text-sm text-muted" data-test="provenance">{{ piece.provenance }}</p>
      </div>

      <section aria-labelledby="history-heading" class="flex flex-col gap-3.5">
        <SectionTitle id="history-heading">History</SectionTitle>
        <ol class="m-0 flex flex-col gap-2 pl-6" data-test="history">
          <li v-for="h in page.history" :key="h.seq" class="text-[15px] leading-[1.4]">
            {{ h.text }}
          </li>
        </ol>
      </section>

      <RouterLink
        :to="{ name: 'lost-and-found' }"
        class="focus-ring cursor-pointer self-start font-semibold text-text underline underline-offset-2"
        data-test="lost-and-found-link"
        >Browse the Lost &amp; Found</RouterLink
      >
    </template>
  </section>
</template>
