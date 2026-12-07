<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getHistory } from '@/api/league'
import { qk } from '@/api/queryClient'
import PageTitle from '@/components/ds/PageTitle.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import Button from '@/components/ds/Button.vue'
import ChampionsTable from '@/components/history/ChampionsTable.vue'
import HistoryTeamsTable from '@/components/history/HistoryTeamsTable.vue'
import RecordsGrid from '@/components/history/RecordsGrid.vue'
import HopperHistory from '@/components/history/HopperHistory.vue'
import { historySummary } from '@/components/history/historySort'

defineOptions({ name: 'HistoryView' })

// Route /history (E23.2): the league's past in one read: every audited
// season's champion, runner-up and last place with the champion's crowns
// and the sky it chose, every team's honours, the all-time records and the
// Hopper's resets. Static: no glossary for lore terms, no animation.
const history = useQuery({ queryKey: qk.history(), queryFn: getHistory, staleTime: STALE.history })
const data = computed(() => history.data.value)
const subtitle = computed(() => (data.value?.seasons.length ? historySummary(data.value) : ''))
</script>

<template>
  <section aria-labelledby="history-heading" class="flex flex-col gap-6 md:gap-9">
    <PageTitle id="history-heading" :subtitle="subtitle">History</PageTitle>

    <p
      v-if="history.isError.value"
      role="alert"
      class="m-0 font-semibold text-text"
      data-test="error"
    >
      Couldn't load the history: {{ history.error.value?.message }}
    </p>
    <div v-else-if="!data" class="flex flex-col gap-4" data-test="loading">
      <span class="sr-only">Loading the history…</span>
      <div class="h-64 bg-raised" />
      <div class="h-40 bg-raised" />
    </div>
    <EmptyState
      v-else-if="!data.seasons.length"
      id="no-history"
      title="No seasons completed yet"
      data-test="empty"
    >
      <p class="m-0">The first season's results appear here after its Audit.</p>
      <template #actions>
        <Button to="/standings" size="lg">View standings</Button>
      </template>
    </EmptyState>
    <template v-else>
      <section aria-labelledby="champions-heading" class="flex flex-col gap-3.5">
        <SectionTitle id="champions-heading">Champions</SectionTitle>
        <ChampionsTable :seasons="data.seasons" />
      </section>
      <section aria-labelledby="teams-heading" class="flex flex-col gap-3.5">
        <SectionTitle id="teams-heading" alt>Teams</SectionTitle>
        <HistoryTeamsTable :teams="data.teams" />
      </section>
      <section aria-labelledby="records-heading" class="flex flex-col gap-3.5">
        <SectionTitle id="records-heading">Records</SectionTitle>
        <RecordsGrid :records="data.records" />
      </section>
      <section aria-labelledby="hopper-heading" class="flex flex-col gap-3.5">
        <SectionTitle id="hopper-heading" alt>The Hopper</SectionTitle>
        <HopperHistory :hopper="data.hopper" />
      </section>
    </template>
  </section>
</template>
