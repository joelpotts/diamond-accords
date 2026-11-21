<script setup lang="ts">
import { computed } from 'vue'
import { useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getSchedule, getSeason, getTeam, getTeams } from '@/api/league'
import { qk } from '@/api/queryClient'
import type { TeamSummaryDTO } from '@/types/api'
import PageTitle from '@/components/ds/PageTitle.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import ActionLink from '@/components/ds/ActionLink.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import Frame from '@/components/ds/Frame.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import GameDayStrip from '@/components/schedule/GameDayStrip.vue'
import ScheduleGameCard from '@/components/schedule/ScheduleGameCard.vue'
import TeamSeasonCell from '@/components/schedule/TeamSeasonCell.vue'
import {
  dayMeta,
  dayState,
  nextGame,
  nextLine,
  teamGame,
  teamRecord,
} from '@/components/schedule/scheduleSummary'
import { useQueryParams, useSeasonParam } from '@/composables/useSeason'

// Route /schedule (E12.3, redesigned): the season's games by game-day
// (?view=day, ?gameDay=) as cards, or one team's whole season (?view=team,
// ?team=) as a grid under its record. Every choice is in the URL. Times
// show in the viewer's zone; days are game-days, not calendar dates (the
// season skips weekends).
const PAGE = 200 // the server's maximum: a whole season in one request
const { seasons, selected: season } = useSeasonParam()
const { set, param } = useQueryParams()
const view = computed({
  get: () => (param('view').value === 'team' ? 'team' : 'day'),
  set: (v: 'day' | 'team') => set({ view: v }),
})
const views = [
  { value: 'day', label: 'By game-day' },
  { value: 'team', label: 'By team' },
] as const
const team = param('team')

const detail = useQuery({
  queryKey: computed(() => qk.season(season.value)),
  queryFn: () => getSeason(season.value),
  enabled: computed(() => season.value !== ''),
  staleTime: STALE.seasons,
})
const notFound = computed(
  () => detail.error.value instanceof ApiError && detail.error.value.status === 404,
)
const gameDays = computed(() => detail.data.value?.gameDays ?? 0)
const current = computed(() => detail.data.value?.currentGameDay ?? 0)
const gameDay = computed({
  get: () => {
    const n = Number(param('gameDay').value)
    if (Number.isInteger(n) && n >= 1) return n
    return current.value || 1
  },
  set: (n: number) => set({ gameDay: n }),
})

// Names and colours for the badges, shared with the other pages.
const teams = useQuery({ queryKey: qk.teams(), queryFn: getTeams, staleTime: 5 * 60_000 })
const teamList = computed(() => teams.data.value?.teams ?? [])
const byId = computed(() => new Map(teamList.value.map((t) => [t.id, t])))
const fullName = (t: TeamSummaryDTO) => `${t.city} ${t.name}`
const nameOf = (id: string, abbrev: string) => {
  const t = byId.value.get(id)
  return t ? fullName(t) : abbrev
}
const colorOf = (id: string) => byId.value.get(id)?.colors[0]

const subtitle = computed(() => {
  const d = detail.data.value
  if (!d || !d.gameDays) return ''
  const played = d.status === 'completed' ? d.gameDays : Math.max(0, d.currentGameDay - 1)
  const perDay = Math.floor(teamList.value.length / 2)
  return [`${d.gameDays} game-days`, perDay ? `${perDay} games each` : '', `${played} played`]
    .filter(Boolean)
    .join(' · ')
})

// By game-day. While the day has live games it refreshes every 30 s.
const day = useQuery({
  queryKey: computed(() => qk.schedule(season.value, { gameDay: gameDay.value })),
  queryFn: () => getSchedule(season.value, { gameDay: gameDay.value, limit: 200 }),
  enabled: computed(() => view.value === 'day' && season.value !== '' && gameDays.value > 0),
  staleTime: STALE.schedule,
  refetchInterval: (q) =>
    q.state.data?.items.some((g) => g.status === 'in_progress') ? 30_000 : false,
})
const dayItems = computed(() => day.data.value?.items ?? [])
const meta = computed(() =>
  dayMeta(
    dayItems.value,
    dayState(gameDay.value, current.value, detail.data.value?.status) === 'current',
  ),
)

// By team: the whole season (a page of 200 covers it; Load more if not).
const picked = computed(() => byId.value.get(team.value))
const teamGames = useInfiniteQuery({
  queryKey: computed(() => qk.schedule(season.value, { team: team.value })),
  queryFn: ({ pageParam }) =>
    getSchedule(season.value, { team: team.value, limit: PAGE, offset: pageParam }),
  initialPageParam: 0,
  getNextPageParam: (last) =>
    last.offset + last.items.length < last.total ? last.offset + last.items.length : undefined,
  enabled: computed(() => view.value === 'team' && season.value !== '' && team.value !== ''),
  staleTime: STALE.schedule,
})
const teamRows = computed(() =>
  (teamGames.data.value?.pages.flatMap((p) => p.items) ?? []).map((g) => teamGame(g, team.value)),
)
const record = computed(() => teamRecord(teamRows.value))
const next = computed(() => nextGame(teamRows.value))
const stats = computed(() => [
  { label: 'Record', value: `${record.value.w}-${record.value.l}` },
  { label: 'Home', value: `${record.value.homeW}-${record.value.homeL}` },
  { label: 'Away', value: `${record.value.awayW}-${record.value.awayL}` },
  { label: 'Streak', value: record.value.streak || '–' },
])
// The home park, from the team page's read.
const teamDetail = useQuery({
  queryKey: computed(() => [...qk.team(team.value), season.value] as const),
  queryFn: () => getTeam(team.value, season.value || undefined),
  enabled: computed(() => view.value === 'team' && team.value !== '' && season.value !== ''),
  staleTime: STALE.team,
})
</script>

<template>
  <section aria-labelledby="schedule-heading" class="flex flex-col gap-6 md:gap-8">
    <PageTitle id="schedule-heading" :subtitle="subtitle">
      Schedule
      <template #actions><SeasonPicker themed /></template>
    </PageTitle>

    <EmptyState v-if="notFound" id="no-season" title="Season not found" data-test="not-found">
      <p class="m-0">There's no season at this address.</p>
      <template #actions>
        <ActionLink to="/schedule">Current schedule</ActionLink>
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
      <ToggleGroup v-model="view" label="Show the schedule" :options="views" />

      <!-- By game-day -->
      <template v-if="view === 'day'">
        <GameDayStrip
          v-if="gameDays > 0"
          v-model="gameDay"
          :game-days="gameDays"
          :current="current"
          :status="detail.data.value?.status"
        />
        <p
          v-if="detail.isLoading.value || day.isLoading.value"
          class="m-0 text-muted"
          data-test="loading"
        >
          Loading the schedule…
        </p>
        <p
          v-else-if="detail.isError.value || day.isError.value"
          role="alert"
          class="m-0 font-semibold text-text"
          data-test="error"
        >
          Couldn't load the schedule: {{ (detail.error.value ?? day.error.value)?.message }}
        </p>
        <p v-else-if="!dayItems.length" class="m-0 text-muted" data-test="empty">
          No games scheduled.
        </p>
        <section v-else aria-labelledby="gd-title" class="flex flex-col gap-4">
          <SectionTitle id="gd-title">
            Game-day {{ gameDay }} of {{ gameDays }}
            <template #aside>
              <span class="text-base font-semibold text-muted" data-test="day-meta">{{
                meta
              }}</span>
            </template>
          </SectionTitle>
          <div
            class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,370px),1fr))] gap-x-6 gap-y-7"
            data-test="games"
          >
            <ScheduleGameCard
              v-for="g in dayItems"
              :key="g.gameId"
              :game="g"
              :away-name="nameOf(g.away.id, g.away.abbrev)"
              :home-name="nameOf(g.home.id, g.home.abbrev)"
              :away-color="colorOf(g.away.id)"
              :home-color="colorOf(g.home.id)"
            />
          </div>
        </section>
      </template>

      <!-- By team -->
      <template v-else>
        <section aria-label="Teams" class="flex flex-wrap gap-2.5" data-test="team-picker">
          <span v-for="t in teamList" :key="t.id" class="focus-ring-wrap flex">
            <button
              type="button"
              :aria-label="fullName(t)"
              :aria-pressed="t.id === team"
              :data-team="t.id"
              :class="['flex cut-md p-[3px]', t.id === team ? 'bg-accent-2' : 'bg-transparent']"
              @click="set({ team: t.id })"
            >
              <TeamBadge :abbrev="t.abbrev" :color="t.colors[0]" />
            </button>
          </span>
        </section>

        <p v-if="!team" class="m-0 text-muted" data-test="choose-team">
          Choose a team to see its games.
        </p>
        <template v-else>
          <Frame
            as="section"
            shadow="panel"
            aria-labelledby="team-name"
            fill-class="flex flex-wrap items-center justify-between gap-6 p-6"
            data-test="team-header"
          >
            <div class="flex min-w-0 items-center gap-[18px]">
              <TeamBadge :abbrev="picked?.abbrev ?? ''" :color="picked?.colors[0]" size="xl" />
              <div class="flex min-w-0 flex-col gap-1.5">
                <h2 id="team-name" class="m-0 font-display text-[26px] leading-[1.1] font-normal">
                  {{ picked ? fullName(picked) : team }}
                </h2>
                <span
                  v-if="teamDetail.data.value?.park"
                  class="text-[15px] font-semibold text-muted"
                  data-test="park"
                  >Home park: {{ teamDetail.data.value.park }}</span
                >
              </div>
            </div>
            <dl
              class="m-0 grid max-w-[520px] flex-[1_1_360px] grid-cols-2 gap-x-6 gap-y-4 sm:grid-cols-4 sm:gap-y-3"
              data-test="team-stats"
            >
              <div v-for="s in stats" :key="s.label" class="flex flex-col gap-1.5">
                <dt class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted uppercase">
                  {{ s.label }}
                </dt>
                <dd class="m-0 font-display text-[26px] leading-none">{{ s.value }}</dd>
              </div>
            </dl>
          </Frame>

          <p v-if="teamGames.isLoading.value" class="m-0 text-muted" data-test="loading">
            Loading the schedule…
          </p>
          <p
            v-else-if="teamGames.isError.value"
            role="alert"
            class="m-0 font-semibold text-text"
            data-test="error"
          >
            Couldn't load the schedule: {{ teamGames.error.value?.message }}
          </p>
          <p v-else-if="!teamRows.length" class="m-0 text-muted" data-test="empty">
            No games scheduled.
          </p>
          <section v-else aria-labelledby="season-title" class="flex flex-col gap-4">
            <SectionTitle id="season-title" alt>
              Season
              <template #aside>
                <span class="text-base font-semibold text-muted" data-test="next-line">{{
                  nextLine(next)
                }}</span>
              </template>
            </SectionTitle>
            <ol
              class="m-0 grid list-none grid-cols-3 gap-2 p-0 md:grid-cols-[repeat(auto-fill,minmax(140px,1fr))] md:gap-3"
              data-test="games"
            >
              <TeamSeasonCell
                v-for="r in teamRows"
                :key="r.game.gameId"
                :row="r"
                :opp-name="nameOf(r.opp.id, r.opp.abbrev)"
                :opp-color="colorOf(r.opp.id)"
                :next="r === next"
              />
            </ol>
            <span v-if="teamGames.hasNextPage.value" class="focus-ring-wrap inline-flex self-start">
              <button
                type="button"
                class="min-h-11 cut-md bg-raised px-5 text-[15px] font-bold tracking-[0.06em] text-text uppercase disabled:opacity-40"
                :disabled="teamGames.isFetchingNextPage.value"
                data-test="load-more"
                @click="teamGames.fetchNextPage()"
              >
                Load more
              </button>
            </span>
          </section>
        </template>
      </template>
    </template>
  </section>
</template>
