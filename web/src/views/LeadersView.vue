<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getSeason, getStandings, getTeams } from '@/api/league'
import { qk } from '@/api/queryClient'
import type { TeamSummaryDTO } from '@/types/api'
import PageTitle from '@/components/ds/PageTitle.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import ActionLink from '@/components/ds/ActionLink.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import LeaderCard from '@/components/league/LeaderCard.vue'
import LeaderFeature from '@/components/league/LeaderFeature.vue'
import {
  CATEGORIES,
  DEFAULT_STAT,
  EXTRA_GLOSSARY,
  findCategory,
  type LeaderTab,
} from '@/components/league/leaderStats'
import { useQueryParams, useSeasonParam } from '@/composables/useSeason'

// Route /leaders (E12.3, redesigned): batting and pitching (?tab=), one
// category featured with its top 10 (?stat=, the top 50 with ?full=1),
// every category of the tab as a card that features it, then the glossary.
// Phones pick the category with chips instead of the cards.
const { seasons, selected: season } = useSeasonParam()
const { set, param } = useQueryParams()
const found = computed(() => findCategory(param('stat').value))
const tab = computed<LeaderTab>({
  get: () => found.value?.tab ?? (param('tab').value === 'pitching' ? 'pitching' : 'batting'),
  set: (t) => set({ tab: t, stat: undefined, full: undefined }),
})
const tabs = [
  { value: 'batting', label: 'Batting' },
  { value: 'pitching', label: 'Pitching' },
] as const
const cats = computed(() => CATEGORIES[tab.value])
const featured = computed(
  () => found.value?.category ?? cats.value.find((c) => c.stat === DEFAULT_STAT[tab.value])!,
)
const full = computed(() => param('full').value === '1')
const pick = (stat: string) => set({ tab: tab.value, stat, full: undefined })

// Only to tell an unknown season (404) from an empty one.
const detail = useQuery({
  queryKey: computed(() => qk.season(season.value)),
  queryFn: () => getSeason(season.value),
  enabled: computed(() => season.value !== ''),
  staleTime: STALE.seasons,
})
const notFound = computed(
  () => detail.error.value instanceof ApiError && detail.error.value.status === 404,
)

// Games played, for the summary: the most any team has played (shared with
// the Standings page's read).
const standings = useQuery({
  queryKey: computed(() => qk.standings(season.value)),
  queryFn: () => getStandings(season.value),
  enabled: computed(() => season.value !== ''),
  staleTime: STALE.standings,
})
const subtitle = computed(() => {
  const s = standings.data.value
  if (!s) return 'The top 10 in every category'
  const rows = s.leagues.flatMap((l) => l.divisions.flatMap((d) => d.teams))
  const played = Math.max(0, ...rows.map((r) => r.w + r.l))
  return `The top 10 in every category · ${played} game${played === 1 ? '' : 's'} played`
})

// Team colours and names by abbreviation (leader rows carry only that).
const teams = useQuery({ queryKey: qk.teams(), queryFn: getTeams, staleTime: 5 * 60_000 })
const byAbbrev = computed(
  () => new Map<string, TeamSummaryDTO>((teams.data.value?.teams ?? []).map((t) => [t.abbrev, t])),
)
const colorOf = (abbrev: string) => byAbbrev.value.get(abbrev)?.colors[0]

const glossary = computed(() => [
  ...cats.value.map((c) => ({ term: c.label, abbr: c.abbr, text: c.def })),
  ...EXTRA_GLOSSARY[tab.value],
])
// Phones fold the glossary away; larger screens always show it.
const glossOpen = ref(false)
</script>

<template>
  <section aria-labelledby="leaders-heading" class="flex flex-col gap-5 md:gap-8">
    <PageTitle id="leaders-heading" :subtitle="subtitle">
      Leaders
      <template #actions><SeasonPicker themed /></template>
    </PageTitle>

    <EmptyState v-if="notFound" id="no-season" title="Season not found" data-test="not-found">
      <p class="m-0">There's no season at this address.</p>
      <template #actions>
        <ActionLink to="/leaders">Current leaders</ActionLink>
      </template>
    </EmptyState>
    <p
      v-else-if="seasons.isError.value && !season"
      role="alert"
      class="m-0 font-semibold text-text"
      data-test="seasons-error"
    >
      Couldn't load the seasons: {{ seasons.error.value?.message }}
    </p>
    <p v-else-if="seasons.isSuccess.value && !season" class="m-0 text-muted" data-test="no-season">
      No season yet.
    </p>
    <template v-else>
      <ToggleGroup v-model="tab" label="Stat type" :options="tabs" />

      <!-- Phones: the categories as chips that wrap (never a sideways scroller) -->
      <div
        role="group"
        aria-label="Category"
        class="flex flex-wrap gap-2 md:hidden"
        data-test="chips"
      >
        <span v-for="c in cats" :key="c.stat" class="focus-ring-wrap flex">
          <button
            type="button"
            :aria-pressed="c.stat === featured.stat"
            :aria-label="c.label"
            :title="c.label"
            :data-chip="c.stat"
            :class="[
              'min-h-11 min-w-14 cut-sm px-3.5 font-mono text-xs font-bold tracking-[0.06em]',
              c.stat === featured.stat ? 'bg-accent text-on-accent' : 'bg-raised text-text',
            ]"
            @click="pick(c.stat)"
          >
            {{ c.abbr }}
          </button>
        </span>
      </div>

      <LeaderFeature
        :key="featured.stat"
        :season="season"
        :category="featured"
        :full="full"
        :teams="byAbbrev"
      />

      <section aria-labelledby="all-cats" class="hidden flex-col gap-4 md:flex">
        <SectionTitle id="all-cats">
          All {{ tab }} categories
          <template #aside>
            <span class="text-[15px] font-medium text-muted"
              >Pick a category to see its top 10 above</span
            >
          </template>
        </SectionTitle>
        <div
          class="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-x-5 gap-y-6"
          data-test="cards"
        >
          <LeaderCard
            v-for="c in cats"
            :key="c.stat"
            :season="season"
            :category="c"
            :selected="c.stat === featured.stat"
            :color-of="colorOf"
            @pick="pick"
          />
        </div>
      </section>

      <section aria-labelledby="glossary-heading" class="flex flex-col gap-4">
        <SectionTitle id="glossary-heading" alt>
          Reading the leaderboard
          <template #aside>
            <button
              type="button"
              :aria-expanded="glossOpen"
              aria-controls="glossary-list"
              class="focus-ring min-h-11 border-2 border-line px-3.5 text-sm font-semibold tracking-[0.04em] text-muted uppercase md:hidden"
              data-test="glossary-toggle"
              @click="glossOpen = !glossOpen"
            >
              {{ glossOpen ? 'Hide' : `Show all ${glossary.length}` }}
            </button>
          </template>
        </SectionTitle>
        <dl
          id="glossary-list"
          :class="[
            'm-0 grid-cols-1 gap-3 md:grid md:grid-cols-2 lg:grid-cols-4',
            glossOpen ? 'grid' : 'hidden',
          ]"
          data-test="glossary"
        >
          <div
            v-for="g in glossary"
            :key="g.abbr"
            :class="[
              'flex flex-col gap-1.5 border-2 px-4 py-3.5',
              g.abbr === featured.abbr ? 'border-accent-2 bg-raised' : 'border-line bg-surface',
            ]"
          >
            <dt class="flex flex-wrap items-center gap-2 text-base font-bold">
              {{ g.term }}
              <span
                class="bg-raised px-1.5 py-0.5 font-mono text-[11px] font-bold tracking-[0.08em] text-muted"
                >{{ g.abbr }}</span
              >
            </dt>
            <dd class="m-0 text-[15px] leading-[1.45] font-medium text-muted">{{ g.text }}</dd>
          </div>
        </dl>
      </section>
    </template>
  </section>
</template>
