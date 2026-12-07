<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getStandings, getTeam } from '@/api/league'
import { qk } from '@/api/queryClient'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import Button from '@/components/ds/Button.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import SelectField from '@/components/ds/SelectField.vue'
import StatTile from '@/components/ds/StatTile.vue'
import GlossarySection from '@/components/ds/GlossarySection.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import TeamHero from '@/components/team/TeamHero.vue'
import TeamGrievances from '@/components/team/TeamGrievances.vue'
import TeamHistory from '@/components/team/TeamHistory.vue'
import PitcherCard from '@/components/team/PitcherCard.vue'
import LineupCard from '@/components/team/LineupCard.vue'
import LineupList from '@/components/team/LineupList.vue'
import TeamBattingTable from '@/components/team/TeamBattingTable.vue'
import SealedNotice from '@/components/league/SealedNotice.vue'
import { sortLineup } from '@/components/team/lineupSort'
import { GLOSSARY_LINEUP, GLOSSARY_STATS, LINEUP_SORTS, two } from '@/components/team/teamSummary'
import { useQueryParams } from '@/composables/useSeason'

defineOptions({ name: 'TeamView' })

// Route /teams/:id (E12.4, redesigned): the team's header (code on its
// colour, record, place, streak, run differential), then two views in
// ?tab=: the Lineup (the pitcher on the mound, then the nine in batting
// order as cards, or rows that open on phones; ?sort= orders them by a
// rating) and the season Stats (batting with the team's totals, then the
// pitcher's line). ?season= picks the season (the server's current one by
// default). Visible ratings only. E23.3: a third tab, History, lists the
// team's Reveals, newest first.
const props = defineProps<{ id: string }>()

const { set, param } = useQueryParams()
const season = param('season')

const team = useQuery({
  queryKey: computed(() => [...qk.team(props.id), season.value] as const),
  queryFn: () => getTeam(props.id, season.value || undefined),
  staleTime: STALE.team,
})
const t = computed(() => team.data.value)
const notFound = computed(
  () => team.error.value instanceof ApiError && team.error.value.status === 404,
)

// The streak is the standings' (shared with the Standings page's read).
const standings = useQuery({
  queryKey: computed(() => qk.standings(t.value?.season ?? '')),
  queryFn: () => getStandings(t.value!.season),
  enabled: computed(() => !!t.value?.season),
  staleTime: STALE.standings,
})
const streak = computed(
  () =>
    standings.data.value?.leagues
      .flatMap((l) => l.divisions.flatMap((d) => d.teams))
      .find((r) => r.team.id === props.id)?.streak,
)

const pitcher = computed(() => t.value?.lineup.find((e) => e.player.id === t.value?.pitcherId))

const tabs = [
  { value: 'lineup', label: 'Lineup' },
  { value: 'stats', label: 'Stats' },
  { value: 'history', label: 'History' },
] as const
type Tab = (typeof tabs)[number]['value']
const tab = computed({
  get: (): Tab => tabs.find((x) => x.value === param('tab').value)?.value ?? 'lineup',
  set: (v: Tab) => set({ tab: v === 'lineup' ? undefined : v }),
})

const sortParam = param('sort')
const sortChoice = computed({
  get: () => LINEUP_SORTS.find((s) => s.value === sortParam.value)?.value ?? 'slot',
  set: (v: string) => set({ sort: v === 'slot' ? undefined : v }),
})
const lineup = computed(() =>
  sortLineup(t.value?.lineup ?? [], LINEUP_SORTS.find((s) => s.value === sortChoice.value)!.sort),
)

const pitching = computed(() => {
  const l = pitcher.value?.pitching
  if (!l) return []
  return [
    { label: 'Win-loss', abbr: 'W-L', value: `${l.w}-${l.l}` },
    { label: 'Earned run avg.', abbr: 'ERA', value: two(l.era) },
    { label: 'Walks + hits / inning', abbr: 'WHIP', value: two(l.whip) },
    { label: 'Innings pitched', abbr: 'IP', value: l.ip },
    { label: 'Strikeouts', abbr: 'SO', value: l.so },
    { label: 'Walks', abbr: 'BB', value: l.bb },
    { label: 'Hits allowed', abbr: 'H', value: l.h },
    { label: 'Earned runs', abbr: 'ER', value: l.er },
    { label: 'Home runs allowed', abbr: 'HR', value: l.hr },
  ]
})

const glossary = computed(() => (tab.value === 'lineup' ? GLOSSARY_LINEUP : GLOSSARY_STATS))
</script>

<template>
  <EmptyState
    v-if="notFound"
    id="team-not-found"
    title="Team not found"
    :level="1"
    data-test="not-found"
  >
    <p class="m-0">There's no team with this id in this season.</p>
    <template #actions>
      <Button to="/standings" size="lg">Standings</Button>
    </template>
  </EmptyState>

  <section v-else class="flex flex-col gap-6 md:gap-9" data-test="team-page">
    <template v-if="team.isLoading.value">
      <h1 class="sr-only">Team</h1>
      <p class="m-0 text-muted" data-test="loading">Loading the team…</p>
    </template>

    <template v-else-if="team.isError.value">
      <h1 class="m-0 font-display text-[44px] leading-none font-normal uppercase">Team</h1>
      <p role="alert" class="m-0 font-semibold text-text" data-test="error">
        Couldn't load the team: {{ team.error.value?.message }}
      </p>
      <Button variant="outline" class="self-start" data-test="retry" @click="team.refetch()"
        >Retry</Button
      >
    </template>

    <template v-else-if="t">
      <TeamHero :team="t" :streak="streak" />
      <TeamGrievances
        v-if="t.grievances"
        :filed="t.grievances.filed"
        :named="t.grievances.named"
        data-test="team-grievances"
      />

      <div class="flex flex-wrap items-center justify-between gap-3">
        <ToggleGroup
          v-model="tab"
          label="View"
          :options="tabs"
          class="flex-[1_1_100%] md:flex-none"
        />
        <SeasonPicker themed />
      </div>

      <!-- Lineup -->
      <template v-if="tab === 'lineup'">
        <section v-if="pitcher" aria-labelledby="mound" class="flex flex-col gap-3.5">
          <SectionTitle id="mound" alt>On the mound</SectionTitle>
          <PitcherCard :entry="pitcher" :sealed="t.sealed" />
        </section>

        <section aria-labelledby="order" class="flex flex-col gap-3.5" data-test="lineup">
          <SectionTitle id="order">
            Batting order
            <template #aside>
              <div class="flex flex-wrap items-center gap-x-5 gap-y-2">
                <span class="text-sm font-medium text-muted">
                  <span class="md:hidden">Abilities: open a player to read them</span>
                  <span class="hidden md:inline"
                    >Abilities: hover or tap a tag to see what it does</span
                  >
                </span>
                <SelectField v-model="sortChoice" label="Sort" data-test="lineup-sort">
                  <option v-for="s in LINEUP_SORTS" :key="s.value" :value="s.value">
                    {{ s.label }}
                  </option>
                </SelectField>
              </div>
            </template>
          </SectionTitle>
          <ol
            class="m-0 hidden list-none grid-cols-[repeat(auto-fill,minmax(360px,1fr))] gap-x-5 gap-y-6 p-0 md:grid"
            aria-label="Batting order"
            data-test="lineup-cards"
          >
            <li v-for="e in lineup" :key="e.player.id" class="min-w-0">
              <LineupCard :entry="e" />
            </li>
          </ol>
          <LineupList :lineup="lineup" class="md:hidden" />
        </section>
      </template>

      <!-- History (E23.3): read only while the tab is open -->
      <TeamHistory v-else-if="tab === 'history'" :team="t" />

      <!-- Stats -->
      <template v-else>
        <section aria-labelledby="bat-stats" class="flex flex-col gap-3.5">
          <SectionTitle id="bat-stats">
            Batting
            <template #aside>
              <span v-if="!t.sealed" class="text-sm font-medium text-muted" data-test="bat-meta"
                >In batting order · {{ t.stats?.games ?? 0 }} game{{
                  (t.stats?.games ?? 0) === 1 ? '' : 's'
                }}</span
              >
            </template>
          </SectionTitle>
          <SealedNotice v-if="t.sealed" :unseals-at="t.unsealsAt" />
          <TeamBattingTable v-else :lineup="t.lineup" :totals="t.stats?.batting" />
        </section>

        <section v-if="pitcher" aria-labelledby="pit-stats" class="flex flex-col gap-3.5">
          <SectionTitle id="pit-stats" alt>
            Pitching
            <template #aside>
              <span class="text-sm font-medium text-muted">{{ pitcher.player.displayName }}</span>
            </template>
          </SectionTitle>
          <SealedNotice
            v-if="t.sealed"
            what="This season's pitching numbers"
            :unseals-at="t.unsealsAt"
          />
          <dl
            v-else-if="pitching.length"
            class="m-0 grid grid-cols-3 gap-2 md:grid-cols-[repeat(auto-fill,minmax(130px,1fr))] md:gap-3"
            data-test="team-pitching"
          >
            <StatTile
              v-for="k in pitching"
              :key="k.abbr"
              :label="k.label"
              :abbr="k.abbr"
              :value="k.value"
              variant="abbreviated"
            />
          </dl>
          <p v-else class="m-0 text-muted" data-test="team-pitching">No games yet this season.</p>
        </section>
      </template>

      <GlossarySection v-if="tab !== 'history'" :key="tab" :items="glossary" />
    </template>
  </section>
</template>
