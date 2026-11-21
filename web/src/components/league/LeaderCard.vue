<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getLeaders } from '@/api/league'
import { qk } from '@/api/queryClient'
import Frame from '@/components/ds/Frame.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import { rankLabel, type LeaderCategory } from './leaderStats'

defineOptions({ name: 'LeaderCard' })

// One category in the Leaders page's grid (E12.3, redesigned): its name and
// code, the leader (badge, name, value) and the next two, and a button that
// features the category above ("Showing above" once it is). It reads the
// same top-10 query as the featured panel, so picking it costs no request.
// The leader's colour comes in as a plain string from the page.
const props = defineProps<{
  season: string
  category: LeaderCategory
  selected: boolean
  colorOf: (abbrev: string) => string | undefined
}>()
const emit = defineEmits<{ pick: [stat: string] }>()

const leaders = useQuery({
  queryKey: computed(() => qk.leaders(props.season, props.category.stat, 10)),
  queryFn: () => getLeaders(props.season, props.category.stat, 10),
  enabled: computed(() => props.season !== ''),
  staleTime: STALE.leaders,
})
const rows = computed(() => leaders.data.value?.rows ?? [])
const lead = computed(() => rows.value[0])
const leadColor = computed(() => (lead.value ? props.colorOf(lead.value.teamAbbrev) : undefined))
const next = computed(() =>
  rows.value.slice(1, 3).map((r, i) => ({ ...r, label: rankLabel(rows.value, i + 1) })),
)
</script>

<template>
  <Frame
    as="article"
    :aria-label="category.label"
    :highlight="selected"
    :data-stat="category.stat"
    fill-class="flex flex-col"
  >
    <div class="flex items-center justify-between gap-2 border-b-2 border-line bg-raised px-4 py-3">
      <h3 class="m-0 text-base leading-[1.2] font-bold">{{ category.label }}</h3>
      <span class="font-mono text-xs font-bold tracking-[0.08em] text-muted">{{
        category.abbr
      }}</span>
    </div>

    <p v-if="leaders.isLoading.value" class="m-0 px-4 py-3.5 text-muted" data-test="loading">
      Loading…
    </p>
    <p
      v-else-if="leaders.isError.value"
      role="alert"
      class="m-0 px-4 py-3.5 font-semibold text-text"
      data-test="error"
    >
      Couldn't load: {{ leaders.error.value?.message }}
    </p>
    <p v-else-if="!lead" class="m-0 px-4 py-3.5 text-muted" data-test="empty">No one yet.</p>
    <template v-else>
      <div class="flex items-center gap-2.5 px-4 pt-3.5 pb-2.5" :data-player="lead.playerId">
        <TeamBadge :abbrev="lead.teamAbbrev" :color="leadColor" size="sm" />
        <span class="min-w-0 flex-1 truncate text-base leading-[1.2] font-bold">{{
          lead.name
        }}</span>
        <span class="font-display text-[26px] leading-none text-link" data-test="value">{{
          category.format(lead.value)
        }}</span>
      </div>
      <ol class="m-0 flex list-none flex-col gap-1.5 px-4 pt-0 pb-3">
        <li
          v-for="r in next"
          :key="r.playerId"
          class="flex items-center gap-2.5 text-[15px] font-semibold text-muted"
          :data-player="r.playerId"
        >
          <span class="w-6 text-center font-display text-[13px]">{{ r.label }}</span>
          <span class="min-w-0 flex-1 truncate"
            >{{ r.name }}
            <span class="font-mono text-[11px] font-bold">{{ r.teamAbbrev }}</span></span
          >
          <span class="font-display text-[15px] text-text">{{ category.format(r.value) }}</span>
        </li>
      </ol>
    </template>

    <div class="mt-auto px-4 pb-3.5">
      <button
        type="button"
        :aria-pressed="selected"
        :class="[
          'focus-ring min-h-11 w-full text-sm font-bold tracking-[0.06em] uppercase',
          selected ? 'bg-accent-2 text-on-accent-2' : 'border-2 border-line text-text',
        ]"
        data-test="pick"
        @click="emit('pick', category.stat)"
      >
        {{ selected ? 'Showing above' : 'Top 10 →' }}
      </button>
    </div>
  </Frame>
</template>
