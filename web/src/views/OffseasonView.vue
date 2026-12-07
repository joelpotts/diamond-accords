<script setup lang="ts">
import { computed, watch } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getCycle, getOffseason } from '@/api/league'
import { qk } from '@/api/queryClient'
import PageTitle from '@/components/ds/PageTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import Button from '@/components/ds/Button.vue'
import SelectField from '@/components/ds/SelectField.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import OffseasonAudit from '@/components/offseason/OffseasonAudit.vue'
import OffseasonReveal from '@/components/offseason/OffseasonReveal.vue'
import {
  cycleMayChange,
  offseasonSeasons,
  pickOffseasonSeason,
  pickView,
  type OffseasonView,
} from '@/components/offseason/reveal'
import { useCurrentSeason, useQueryParams } from '@/composables/useSeason'
import { ACCORDS_OBSERVED } from '@/offseason/copy'
import { auditTime } from '@/utils/format'

// Route /offseason (E23.1): Saturday's Audit and Sunday's Reveal for the
// whole league. ?season= picks a past offseason (else the latest one with
// an Audit), ?view=audit|reveal the half (the Reveal once it is out). All
// at once and static: no countdown, no animation, no glossary.
const { set, param } = useQueryParams()
const { seasons } = useCurrentSeason()

const cycle = useQuery({
  queryKey: qk.publicCycle(),
  queryFn: getCycle,
  staleTime: STALE.cycle,
  // Refetch only while a step is still to publish, so the page switches.
  refetchInterval: (q) => (cycleMayChange(q.state.data) ? STALE.cycle : false),
})

const asked = param('season')
const choices = computed(() => offseasonSeasons(seasons.data.value?.seasons ?? []))
const seasonId = computed(
  () => asked.value || pickOffseasonSeason(cycle.data.value, seasons.data.value?.seasons ?? []),
)
// The default needs both reads; a failed cycle read just loses the hint.
const settled = computed(
  () => asked.value !== '' || (seasons.isFetched.value && cycle.isFetched.value),
)

const off = useQuery({
  queryKey: computed(() => qk.offseason(seasonId.value)),
  queryFn: () => getOffseason(seasonId.value),
  enabled: computed(() => settled.value && seasonId.value !== ''),
  staleTime: STALE.offseason,
})
// A step published on the shown season: read it again.
watch(
  () => cycle.data.value?.state,
  (now, before) => {
    if (before && now !== before && cycle.data.value?.seasonId === seasonId.value)
      void off.refetch()
  },
)

const notFound = computed(
  () => off.error.value instanceof ApiError && off.error.value.status === 404,
)
const data = computed(() => off.data.value)
const empty = computed(
  () => settled.value && (seasonId.value === '' || (data.value !== undefined && !data.value.audit)),
)

/** the cycle, when it is on the shown season */
const cycleOn = computed(() => {
  const c = cycle.data.value
  return c?.enabled && c.seasonId === seasonId.value ? c : undefined
})
const auditAt = computed(() => {
  const c = cycle.data.value
  return c?.state === 'running' || c?.state === 'closed' ? auditTime(c.auditAt ?? '') : ''
})

const view = computed<OffseasonView>({
  get: () => pickView(data.value, param('view').value),
  set: (v) => set({ view: v }),
})
const views = [
  { value: 'audit', label: 'Audit' },
  { value: 'reveal', label: 'Reveal' },
] as const

const subtitle = computed(() => {
  const d = data.value
  if (!d?.audit) return ''
  const n = d.season.number
  const season = n ? `Season ${n}` : d.season.id
  if (d.reveal) return `${season} · ${ACCORDS_OBSERVED}`
  const reveal = cycleOn.value?.revealAt ? auditTime(cycleOn.value.revealAt) : ''
  return reveal ? `${season} · The Reveal: ${reveal}` : season
})

const pick = computed({
  get: () => seasonId.value,
  set: (id: string) => set({ season: id, view: undefined }),
})
</script>

<template>
  <section aria-labelledby="offseason-heading" class="flex flex-col gap-6 md:gap-8">
    <PageTitle id="offseason-heading" :subtitle="subtitle">
      Offseason
      <template #actions>
        <SelectField
          v-if="choices.length > 1"
          v-model="pick"
          label="Season"
          select-class="max-w-[60vw]"
          data-test="season-picker"
        >
          <option v-for="s in choices" :key="s.id" :value="s.id">
            {{ s.number ? `Season ${s.number}` : s.name }}
          </option>
        </SelectField>
      </template>
    </PageTitle>

    <EmptyState v-if="notFound" id="no-season" title="Season not found" data-test="not-found">
      <p class="m-0">There's no season at this address.</p>
      <template #actions>
        <Button to="/offseason" size="lg">Latest offseason</Button>
      </template>
    </EmptyState>
    <EmptyState v-else-if="empty" id="no-offseason" title="No offseason yet" data-test="empty">
      <p class="m-0">{{ auditAt ? `The Audit: ${auditAt}.` : 'Nothing has been audited yet.' }}</p>
      <template #actions>
        <Button to="/standings" size="lg">View standings</Button>
      </template>
    </EmptyState>
    <p
      v-else-if="off.isError.value"
      role="alert"
      class="m-0 font-semibold text-text"
      data-test="error"
    >
      Couldn't load the offseason: {{ off.error.value?.message }}
    </p>
    <div v-else-if="!data" class="flex flex-col gap-4" data-test="loading">
      <span class="sr-only">Loading the offseason…</span>
      <div class="h-10 w-56 bg-raised" />
      <div class="h-40 bg-raised" />
    </div>
    <template v-else-if="data.audit">
      <ToggleGroup v-if="data.reveal" v-model="view" label="Show" :options="views" />
      <OffseasonReveal v-if="view === 'reveal' && data.reveal" :reveal="data.reveal" />
      <OffseasonAudit v-else :audit="data.audit" />
    </template>
  </section>
</template>
