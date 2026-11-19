<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useInfiniteQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getPlayer } from '@/api/league'
import { qk } from '@/api/queryClient'
import AbilityList from '@/components/abilities/AbilityList.vue'
import TeamChip from '@/components/common/TeamChip.vue'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import GameLogTable from '@/components/player/GameLogTable.vue'
import RatingBar from '@/components/player/RatingBar.vue'
import SeasonLine from '@/components/player/SeasonLine.vue'
import { BATTING, PITCHING } from '@/components/player/statColumns'
import { useQueryParams } from '@/composables/useSeason'
import { applicableRatings, pitchLabel } from '@/game/ratings'
import NotFoundView from './NotFoundView.vue'

defineOptions({ name: 'PlayerView' })

// Route /players/:id (E12.4): bio, the applicable visible ratings (bars,
// and the same values as a radar), abilities, the repertoire, the season
// lines and the game log, 20 games at a time. ?season= picks the season.
// Visible ratings only: never hidden attributes, never /admin/.
const props = defineProps<{ id: string }>()

// The radar is its own chunk, loaded after the page.
const RatingsRadar = defineAsyncComponent(() => import('@/components/player/RatingsRadar.vue'))

const PAGE = 20
const { param } = useQueryParams()
const season = param('season')

// Page 1 is the whole player; "Load more" asks for the next page of the
// game log (the rest of each later response is the same player).
const query = useInfiniteQuery({
  queryKey: computed(() => [...qk.player(props.id), season.value] as const),
  queryFn: ({ pageParam }) =>
    getPlayer(props.id, {
      season: season.value || undefined,
      gameLogLimit: PAGE,
      gameLogOffset: pageParam,
    }),
  initialPageParam: 0,
  getNextPageParam: (last) => {
    const { offset, items, total } = last.gameLog
    return offset + items.length < total ? offset + items.length : undefined
  },
  staleTime: STALE.player,
})
const p = computed(() => query.data.value?.pages[0])
const log = computed(() => query.data.value?.pages.flatMap((pg) => pg.gameLog.items) ?? [])
const notFound = computed(
  () => query.error.value instanceof ApiError && query.error.value.status === 404,
)

const ratings = computed(() => applicableRatings(p.value?.ratings))
const nickname = computed(() => (p.value?.nickname ? `“${p.value.nickname}”` : ''))
const fullName = computed(() => (p.value ? `${p.value.firstName} ${p.value.lastName}` : ''))

const card =
  'rounded-lg border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900'
const h2 = 'mb-3 text-lg font-semibold'
const skeleton = 'rounded bg-slate-200 dark:bg-slate-800'
</script>

<template>
  <NotFoundView
    v-if="notFound"
    title="Player not found"
    message="There's no player with this id in this season."
  />
  <section v-else class="space-y-4" data-test="player-page">
    <!-- Loading: plain grey blocks, no animation -->
    <div v-if="query.isLoading.value" class="space-y-4" data-test="loading">
      <h1 class="sr-only">Player</h1>
      <div :class="[skeleton, 'h-20']" />
      <div class="grid gap-4 lg:grid-cols-2">
        <div :class="[skeleton, 'h-56']" />
        <div :class="[skeleton, 'h-56']" />
      </div>
    </div>

    <template v-else-if="query.isError.value && !p">
      <h1 class="text-2xl font-semibold tracking-tight">Player</h1>
      <p role="alert" class="text-sm text-rose-700" data-test="error">
        Couldn't load the player: {{ query.error.value?.message }}
        <button
          type="button"
          class="ml-2 font-medium underline underline-offset-2"
          data-test="retry"
          @click="query.refetch()"
        >
          Retry
        </button>
      </p>
    </template>

    <template v-else-if="p">
      <!-- Bio -->
      <header class="flex flex-wrap items-start justify-between gap-3" data-test="player-bio">
        <div class="min-w-0 space-y-1">
          <h1 class="text-2xl font-semibold tracking-tight sm:text-3xl">
            {{ fullName }}
            <span v-if="nickname" class="font-normal text-slate-500" data-test="nickname">{{
              nickname
            }}</span>
          </h1>
          <p class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <RouterLink
              v-if="p.team"
              :to="{ name: 'team', params: { id: p.team.id }, query: season ? { season } : {} }"
              class="inline-flex items-center gap-1.5 font-medium text-sky-700 underline-offset-2 hover:underline dark:text-sky-400"
              data-test="team-link"
            >
              <TeamChip :abbrev="p.team.abbrev" :color="p.team.colors[0]" />
              {{ p.team.city }} {{ p.team.name }}
            </RouterLink>
            <span data-test="positions">{{ p.positions.join(', ') }}</span>
            <span class="text-slate-600 dark:text-slate-400" data-test="bats-throws"
              >Bats {{ p.bats }} · Throws {{ p.throws }}</span
            >
          </p>
        </div>
        <SeasonPicker />
      </header>

      <div class="grid gap-4 lg:grid-cols-2">
        <!-- Ratings -->
        <section :class="card" aria-labelledby="ratings-heading">
          <h2 id="ratings-heading" :class="h2">Ratings</h2>
          <div class="grid items-center gap-4 sm:grid-cols-[minmax(0,1fr)_15rem]">
            <ul class="space-y-1.5" data-test="ratings">
              <li v-for="r in ratings" :key="r.key" :data-rating="r.key">
                <RatingBar :label="r.label" :value="r.value" />
              </li>
            </ul>
            <RatingsRadar v-if="ratings.length >= 3" :ratings="ratings" class="mx-auto" />
          </div>
          <p class="mt-2 text-xs text-slate-500">1-100; the mark is 50, the league average.</p>
        </section>

        <!-- Abilities and repertoire -->
        <div class="space-y-4">
          <section :class="card" aria-labelledby="abilities-heading">
            <h2 id="abilities-heading" :class="h2">Abilities</h2>
            <AbilityList :abilities="p.abilities" />
          </section>
          <section
            v-if="p.pitches.length"
            :class="card"
            aria-labelledby="repertoire-heading"
            data-test="repertoire"
          >
            <h2 id="repertoire-heading" :class="h2">Repertoire</h2>
            <ul class="space-y-1.5">
              <li v-for="pt in p.pitches" :key="pt.kind">
                <RatingBar :label="pitchLabel(pt.kind)" :value="pt.grade" />
              </li>
            </ul>
          </section>
        </div>
      </div>

      <!-- Season -->
      <section class="space-y-3" aria-labelledby="season-heading">
        <h2 id="season-heading" class="text-lg font-semibold">Season</h2>
        <SeasonLine
          v-if="p.season.batting"
          caption="Batting"
          :columns="BATTING"
          :line="p.season.batting"
          data-test="season-batting"
        />
        <SeasonLine
          v-if="p.season.pitching"
          caption="Pitching"
          :columns="PITCHING"
          :line="p.season.pitching"
          data-test="season-pitching"
        />
        <p
          v-if="!p.season.batting && !p.season.pitching"
          class="text-sm text-slate-500"
          data-test="no-season"
        >
          No games yet this season.
        </p>
      </section>

      <!-- Game log -->
      <section v-if="log.length" class="space-y-3" aria-labelledby="log-heading">
        <h2 id="log-heading" class="text-lg font-semibold">Game log</h2>
        <GameLogTable :rows="log" />
        <button
          v-if="query.hasNextPage.value"
          type="button"
          class="rounded border border-slate-300 px-3 py-1.5 text-sm font-medium disabled:cursor-not-allowed disabled:opacity-40 dark:border-slate-700"
          :disabled="query.isFetchingNextPage.value"
          data-test="load-more"
          @click="query.fetchNextPage()"
        >
          Load more
        </button>
      </section>
    </template>
  </section>
</template>
