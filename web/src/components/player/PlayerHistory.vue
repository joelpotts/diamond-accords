<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getPlayerHistory } from '@/api/league'
import { qk } from '@/api/queryClient'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import { playerHistoryLines } from '@/offseason/history'
import type { PlayerHopperDTO } from '@/types/api'

defineOptions({ name: 'PlayerHistory' })

// The Player page's History section (E23.3): the player's offseason
// upgrades, abilities, gear moves and Hopper events by season, oldest
// first, one line each. Not shown when there is nothing to list.
const props = defineProps<{ playerId: string; hopper?: PlayerHopperDTO }>()

const history = useQuery({
  queryKey: computed(() => qk.playerHistory(props.playerId)),
  queryFn: () => getPlayerHistory(props.playerId),
  staleTime: STALE.history,
})
const lines = computed(() => playerHistoryLines(history.data.value, props.hopper))
</script>

<template>
  <section
    v-if="lines.length"
    aria-labelledby="history-heading"
    class="flex flex-col gap-3.5"
    data-test="player-history"
  >
    <SectionTitle id="history-heading" alt>History</SectionTitle>
    <ul class="m-0 flex list-none flex-col gap-2 p-0">
      <li v-for="l in lines" :key="l.key" data-test="history-line">
        <RouterLink
          v-if="l.serial"
          :to="{ name: 'gear', params: { serial: l.serial } }"
          class="focus-ring text-text no-underline hover:underline"
          >{{ l.text }}</RouterLink
        >
        <template v-else>{{ l.text }}</template>
      </li>
    </ul>
  </section>
</template>
