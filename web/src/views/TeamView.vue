<script setup lang="ts">
import { computed, nextTick } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getTeam } from '@/api/league'
import { qk } from '@/api/queryClient'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import SeasonLine from '@/components/player/SeasonLine.vue'
import { BATTING, PITCHING } from '@/components/player/statColumns'
import LineupTable from '@/components/team/LineupTable.vue'
import TeamPitcherCard from '@/components/team/TeamPitcherCard.vue'
import { useQueryParams } from '@/composables/useSeason'
import { avg, ordinal } from '@/utils/format'
import { readableTextColor } from '@/utils/color'
import NotFoundView from './NotFoundView.vue'

defineOptions({ name: 'TeamView' })

// Route /teams/:id (E12.4): the header in the team's colours, then two
// tabs (?tab=): the Lineup (the pitcher's card above the 9 players in
// batting order) and the season Stats. ?season= picks the season (the
// server's current one by default). Visible ratings only.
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

const band = computed(() => {
  const bg = t.value?.colors[0] ?? '#334155'
  return { backgroundColor: bg, color: readableTextColor(bg) }
})
const where = computed(() => {
  if (!t.value) return ''
  const division = t.value.divisionName || t.value.division
  const league = t.value.leagueName || t.value.league
  return division && division !== league ? `${league} · ${division}` : league
})
const pitcher = computed(() => t.value?.lineup.find((e) => e.player.id === t.value?.pitcherId))

// Tabs, kept in ?tab= (Lineup by default).
const TABS = [
  { id: 'lineup', label: 'Lineup' },
  { id: 'stats', label: 'Stats' },
] as const
type Tab = (typeof TABS)[number]['id']
const tab = computed<Tab>(() => (param('tab').value === 'stats' ? 'stats' : 'lineup'))
function select(id: Tab): void {
  set({ tab: id === 'lineup' ? undefined : id })
}
async function onTabKey(e: KeyboardEvent): Promise<void> {
  const i = TABS.findIndex((x) => x.id === tab.value)
  const next =
    e.key === 'ArrowRight'
      ? (i + 1) % TABS.length
      : e.key === 'ArrowLeft'
        ? (i + TABS.length - 1) % TABS.length
        : e.key === 'Home'
          ? 0
          : e.key === 'End'
            ? TABS.length - 1
            : -1
  if (next < 0) return
  e.preventDefault()
  select(TABS[next]!.id)
  await nextTick()
  document.getElementById(`team-tab-${TABS[next]!.id}`)?.focus()
}

const two = (v: number | undefined) => (v === undefined ? '-.--' : v.toFixed(2))
const card =
  'rounded-lg border border-slate-200 bg-white p-3 dark:border-slate-800 dark:bg-slate-900'
const skeleton = 'rounded bg-slate-200 dark:bg-slate-800'
</script>

<template>
  <NotFoundView
    v-if="notFound"
    title="Team not found"
    message="There's no team with this id in this season."
  />
  <section v-else class="space-y-4" data-test="team-page">
    <!-- Loading: plain grey blocks, no animation -->
    <div v-if="team.isLoading.value" class="space-y-4" data-test="loading">
      <h1 class="sr-only">Team</h1>
      <div :class="[skeleton, 'h-28']" />
      <div :class="[skeleton, 'h-40']" />
      <div :class="[skeleton, 'h-64']" />
    </div>

    <template v-else-if="team.isError.value">
      <h1 class="text-2xl font-semibold tracking-tight">Team</h1>
      <p role="alert" class="text-sm text-rose-700" data-test="error">
        Couldn't load the team: {{ team.error.value?.message }}
        <button
          type="button"
          class="ml-2 font-medium underline underline-offset-2"
          data-test="retry"
          @click="team.refetch()"
        >
          Retry
        </button>
      </p>
    </template>

    <template v-else-if="t">
      <!-- Header band in the team's colours -->
      <header class="rounded-lg p-4 sm:p-5" :style="band" data-test="team-header">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="font-mono text-sm font-bold tracking-wide opacity-90">{{ t.abbrev }}</p>
            <h1 class="text-2xl font-semibold tracking-tight sm:text-3xl">
              {{ t.city }} {{ t.name }}
            </h1>
            <p class="mt-1 text-sm opacity-90" data-test="team-where">{{ where }}</p>
          </div>
          <dl class="grid grid-cols-[auto_auto] gap-x-3 gap-y-0.5 text-sm">
            <dt class="opacity-80">Record</dt>
            <dd class="font-semibold tabular-nums" data-test="team-record">
              {{ t.record ? `${t.record.w}-${t.record.l}` : '0-0' }}
              <span v-if="t.divisionRank" class="font-normal" data-test="team-rank">
                · {{ ordinal(t.divisionRank) }} in division
              </span>
            </dd>
            <dt class="opacity-80">Park</dt>
            <dd class="font-semibold" data-test="team-park">{{ t.park }}</dd>
          </dl>
        </div>
      </header>

      <div class="flex flex-wrap items-center justify-between gap-3">
        <div
          role="tablist"
          aria-label="Team"
          class="inline-flex rounded-md border border-slate-300 p-0.5 text-sm dark:border-slate-700"
          @keydown="onTabKey"
        >
          <button
            v-for="x in TABS"
            :id="`team-tab-${x.id}`"
            :key="x.id"
            role="tab"
            type="button"
            :aria-selected="tab === x.id"
            :aria-controls="`team-panel-${x.id}`"
            :tabindex="tab === x.id ? 0 : -1"
            :class="[
              'rounded px-3 py-1 font-medium focus-visible:outline-2 focus-visible:outline-sky-500',
              tab === x.id
                ? 'bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900'
                : 'text-slate-600 dark:text-slate-400',
            ]"
            @click="select(x.id)"
          >
            {{ x.label }}
          </button>
        </div>
        <SeasonPicker />
      </div>

      <!-- Lineup -->
      <div
        v-if="tab === 'lineup'"
        id="team-panel-lineup"
        role="tabpanel"
        aria-labelledby="team-tab-lineup"
        class="space-y-4"
      >
        <TeamPitcherCard v-if="pitcher" :entry="pitcher" />
        <LineupTable :lineup="t.lineup" />
      </div>

      <!-- Stats -->
      <div
        v-else
        id="team-panel-stats"
        role="tabpanel"
        aria-labelledby="team-tab-stats"
        class="space-y-4"
      >
        <dl class="grid grid-cols-2 gap-3 sm:grid-cols-4" data-test="team-totals">
          <div :class="card">
            <dt class="text-xs text-slate-500">Record</dt>
            <dd class="text-xl font-semibold tabular-nums">
              {{ t.record ? `${t.record.w}-${t.record.l}` : '0-0' }}
            </dd>
          </div>
          <div :class="card">
            <dt class="text-xs text-slate-500">Runs scored / allowed</dt>
            <dd class="text-xl font-semibold tabular-nums">{{ t.stats.rs }} / {{ t.stats.ra }}</dd>
          </div>
          <div :class="card">
            <dt class="text-xs text-slate-500">Team AVG</dt>
            <dd class="text-xl font-semibold tabular-nums">
              {{ t.stats.batting.avg === undefined ? '.---' : avg(t.stats.batting.avg) }}
            </dd>
          </div>
          <div :class="card">
            <dt class="text-xs text-slate-500">Team ERA</dt>
            <dd class="text-xl font-semibold tabular-nums">{{ two(t.stats.pitching.era) }}</dd>
          </div>
        </dl>

        <div class="overflow-x-auto rounded-lg border border-slate-200 dark:border-slate-800">
          <table class="w-full text-sm tabular-nums" data-test="team-batting">
            <caption class="px-3 py-2 text-left font-semibold">
              Batting
            </caption>
            <thead
              class="bg-slate-50 text-xs text-slate-600 dark:bg-slate-800/60 dark:text-slate-300"
            >
              <tr>
                <th scope="col" class="px-2 py-1.5 text-left font-medium">Player</th>
                <th
                  v-for="c in BATTING"
                  :key="c.key"
                  scope="col"
                  class="px-2 py-1.5 text-right font-medium"
                >
                  <abbr :title="c.title" class="no-underline">{{ c.label }}</abbr>
                </th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
              <tr v-for="e in t.lineup" :key="e.player.id" data-test="team-batting-row">
                <th scope="row" class="px-2 py-1.5 text-left font-medium whitespace-nowrap">
                  <RouterLink
                    :to="{ name: 'player', params: { id: e.player.id } }"
                    class="text-sky-700 underline-offset-2 hover:underline dark:text-sky-400"
                    >{{ e.player.displayName }}</RouterLink
                  >
                  <span class="ml-1 font-mono text-xs font-normal text-slate-500">{{
                    e.position
                  }}</span>
                </th>
                <td v-for="c in BATTING" :key="c.key" class="px-2 py-1.5 text-right">
                  {{ e.batting ? c.value(e.batting) : c.key === 'g' ? '0' : '' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <SeasonLine
          v-if="pitcher?.pitching"
          :caption="`Pitching · ${pitcher.player.displayName}`"
          :columns="PITCHING"
          :line="pitcher.pitching"
        />
      </div>
    </template>
  </section>
</template>
