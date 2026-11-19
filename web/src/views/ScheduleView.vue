<script setup lang="ts">
import { computed } from 'vue'
import { useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getSchedule, getSeason, getTeams } from '@/api/league'
import { qk } from '@/api/queryClient'
import ScheduleRow from '@/components/league/ScheduleRow.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import { useQueryParams, useSeasonParam } from '@/composables/useSeason'
import NotFoundView from './NotFoundView.vue'

// Route /schedule (E12.3): the season's games by game-day (?view=day,
// ?gameDay=) or by team (?view=team, ?team=, 50 at a time). Every filter is
// in the URL. Times show in the viewer's zone; days are game-days, not
// calendar dates (the season skips weekends).
const PAGE = 50
const { seasons, selected: season } = useSeasonParam()
const { set, param } = useQueryParams()
const view = computed(() => (param('view').value === 'team' ? 'team' : 'day'))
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
const gameDay = computed(() => {
  const n = Number(param('gameDay').value)
  if (Number.isInteger(n) && n >= 1) return n
  return detail.data.value?.currentGameDay || 1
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

// By team, a page at a time.
const teams = useQuery({
  queryKey: qk.teams(),
  queryFn: getTeams,
  enabled: computed(() => view.value === 'team'),
  staleTime: 5 * 60_000,
})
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
const teamItems = computed(() => teamGames.data.value?.pages.flatMap((p) => p.items) ?? [])

const tab = (active: boolean) =>
  `rounded px-3 py-1.5 text-sm font-medium ${active ? 'bg-sky-700 text-white' : 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-200'}`
const button =
  'rounded border border-slate-300 px-3 py-1.5 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-40 dark:border-slate-700'
const field =
  'rounded border border-slate-300 bg-white px-2 py-1.5 text-sm dark:border-slate-700 dark:bg-slate-950'
const list =
  'divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900'
</script>

<template>
  <NotFoundView v-if="notFound" />
  <section v-else class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-semibold tracking-tight">Schedule</h1>
      <SeasonPicker />
    </div>

    <p
      v-if="seasons.isError.value && !season"
      role="alert"
      class="text-sm text-rose-700"
      data-test="seasons-error"
    >
      Couldn't load the seasons: {{ seasons.error.value?.message }}
    </p>
    <p v-else-if="seasons.isSuccess.value && !season" class="text-slate-500" data-test="no-season">
      No season yet.
    </p>
    <template v-else>
      <div class="flex gap-2" role="group" aria-label="Show the schedule">
        <button
          type="button"
          :class="tab(view === 'day')"
          :aria-pressed="view === 'day'"
          data-test="view-day"
          @click="set({ view: 'day' })"
        >
          By game-day
        </button>
        <button
          type="button"
          :class="tab(view === 'team')"
          :aria-pressed="view === 'team'"
          data-test="view-team"
          @click="set({ view: 'team' })"
        >
          By team
        </button>
      </div>

      <!-- By game-day -->
      <template v-if="view === 'day'">
        <div v-if="gameDays > 0" class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            :class="button"
            :disabled="gameDay <= 1"
            data-test="prev-day"
            @click="set({ gameDay: gameDay - 1 })"
          >
            ‹ Previous
          </button>
          <label class="text-sm">
            <span class="sr-only">Game-day</span>
            <select
              :value="gameDay"
              :class="field"
              data-test="day-picker"
              @change="set({ gameDay: Number(($event.target as HTMLSelectElement).value) })"
            >
              <option v-for="d in gameDays" :key="d" :value="d">
                Game-day {{ d }} of {{ gameDays }}
              </option>
            </select>
          </label>
          <button
            type="button"
            :class="button"
            :disabled="gameDay >= gameDays"
            data-test="next-day"
            @click="set({ gameDay: gameDay + 1 })"
          >
            Next ›
          </button>
        </div>
        <p
          v-if="detail.isLoading.value || day.isLoading.value"
          class="text-sm text-slate-500"
          data-test="loading"
        >
          Loading the schedule…
        </p>
        <p
          v-else-if="detail.isError.value || day.isError.value"
          role="alert"
          class="text-sm text-rose-700"
          data-test="error"
        >
          Couldn't load the schedule: {{ (detail.error.value ?? day.error.value)?.message }}
        </p>
        <p
          v-else-if="!day.data.value?.items.length"
          class="text-sm text-slate-500"
          data-test="empty"
        >
          No games scheduled.
        </p>
        <ul v-else :class="list" data-test="games">
          <ScheduleRow v-for="g in day.data.value.items" :key="g.gameId" :game="g" />
        </ul>
      </template>

      <!-- By team -->
      <template v-else>
        <label class="block max-w-xs space-y-1 text-sm">
          <span class="font-medium">Team</span>
          <select
            :value="team"
            :class="[field, 'w-full']"
            data-test="team-picker"
            @change="set({ team: ($event.target as HTMLSelectElement).value })"
          >
            <option value="">Choose a team</option>
            <option v-for="t in teams.data.value?.teams ?? []" :key="t.id" :value="t.id">
              {{ t.abbrev }} · {{ t.city }} {{ t.name }}
            </option>
          </select>
        </label>
        <p v-if="!team" class="text-sm text-slate-500" data-test="choose-team">
          Choose a team to see its games.
        </p>
        <p v-else-if="teamGames.isLoading.value" class="text-sm text-slate-500" data-test="loading">
          Loading the schedule…
        </p>
        <p
          v-else-if="teamGames.isError.value"
          role="alert"
          class="text-sm text-rose-700"
          data-test="error"
        >
          Couldn't load the schedule: {{ teamGames.error.value?.message }}
        </p>
        <p v-else-if="!teamItems.length" class="text-sm text-slate-500" data-test="empty">
          No games scheduled.
        </p>
        <template v-else>
          <ul :class="list" data-test="games">
            <ScheduleRow v-for="g in teamItems" :key="g.gameId" :game="g" show-day />
          </ul>
          <button
            v-if="teamGames.hasNextPage.value"
            type="button"
            :class="button"
            :disabled="teamGames.isFetchingNextPage.value"
            data-test="load-more"
            @click="teamGames.fetchNextPage()"
          >
            Load more
          </button>
        </template>
      </template>
    </template>
  </section>
</template>
