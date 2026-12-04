<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { STALE, getLostAndFound } from '@/api/league'
import { qk } from '@/api/queryClient'
import PageTitle from '@/components/ds/PageTitle.vue'
import Button from '@/components/ds/Button.vue'
import GearRarityBadge from '@/components/gear/GearRarityBadge.vue'
import { SLOT_LABEL, effectText } from '@/components/gear/gearFormat'
import { useQueryParams } from '@/composables/useSeason'

defineOptions({ name: 'LostAndFoundView' })

// Route /gear (E20.3): the Lost & Found, every piece without a holder, by
// serial, 50 a page (Previous/Next, ?page=). Static: no animation.
const PAGE = 50
const { set, param } = useQueryParams()
const pageNo = computed(() => Math.max(1, Number(param('page').value) || 1))
const offset = computed(() => (pageNo.value - 1) * PAGE)

const query = useQuery({
  queryKey: computed(() => qk.lostAndFound(offset.value)),
  queryFn: () => getLostAndFound(PAGE, offset.value),
  staleTime: STALE.gear,
  placeholderData: keepPreviousData,
})
const items = computed(() => query.data.value?.items ?? [])
const total = computed(() => query.data.value?.total ?? 0)
const hasNext = computed(() => offset.value + items.value.length < total.value)
const go = (n: number) => set({ page: n > 1 ? String(n) : undefined })
</script>

<template>
  <section class="flex flex-col gap-7 md:gap-10" data-test="lost-and-found">
    <PageTitle
      :subtitle="total ? `${total} piece${total === 1 ? '' : 's'} without an owner` : undefined"
      >Lost &amp; Found</PageTitle
    >

    <p v-if="query.isLoading.value" class="m-0 text-muted" data-test="loading">
      Loading the Lost &amp; Found…
    </p>
    <template v-else-if="query.isError.value">
      <p role="alert" class="m-0 font-semibold text-text" data-test="error">
        Couldn't load the Lost &amp; Found: {{ query.error.value?.message }}
      </p>
      <Button variant="outline" class="self-start" data-test="retry" @click="query.refetch()"
        >Retry</Button
      >
    </template>
    <p v-else-if="!items.length" class="m-0 text-lg font-medium text-muted" data-test="empty">
      Nothing here. Everything has been claimed.
    </p>
    <template v-else>
      <div class="overflow-x-auto border-2 border-line bg-surface">
        <table
          class="w-full border-collapse text-left text-[15px]"
          data-test="lost-and-found-table"
        >
          <thead>
            <tr class="label-mono text-muted">
              <th scope="col" class="px-3 py-2.5">Slot</th>
              <th scope="col" class="px-3 py-2.5">Piece</th>
              <th scope="col" class="px-3 py-2.5">Effect</th>
              <th scope="col" class="px-3 py-2.5">Since</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="g in items"
              :key="g.serial"
              class="border-t-2 border-raised"
              :data-gear="g.serial"
            >
              <td class="px-3 py-2.5 whitespace-nowrap">{{ SLOT_LABEL[g.slot] }}</td>
              <td class="px-3 py-2.5">
                <span class="flex flex-wrap items-center gap-2">
                  <RouterLink
                    :to="{ name: 'gear', params: { serial: g.serial } }"
                    class="focus-ring cursor-pointer font-bold text-text underline-offset-2 hover:underline"
                    data-test="gear-link"
                    >{{ g.name }}</RouterLink
                  >
                  <GearRarityBadge :rarity="g.rarity" />
                </span>
              </td>
              <td class="px-3 py-2.5">{{ effectText(g) }}</td>
              <td class="px-3 py-2.5 text-muted">
                {{ g.provenance.replace('In the Lost & Found since ', '') }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="flex flex-wrap gap-3" data-test="pager">
        <Button
          variant="outline"
          :disabled="pageNo === 1"
          data-test="previous"
          @click="go(pageNo - 1)"
          >Previous</Button
        >
        <Button variant="outline" :disabled="!hasNext" data-test="next" @click="go(pageNo + 1)"
          >Next</Button
        >
      </div>
    </template>
  </section>
</template>
