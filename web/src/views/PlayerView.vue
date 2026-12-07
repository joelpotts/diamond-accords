<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useInfiniteQuery, useQuery } from '@tanstack/vue-query'
import { ApiError } from '@/api/client'
import { STALE, getPlayer, getTeams } from '@/api/league'
import { qk } from '@/api/queryClient'
import type { TeamSummaryDTO } from '@/types/api'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import EmptyState from '@/components/ds/EmptyState.vue'
import Button from '@/components/ds/Button.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import StatTile from '@/components/ds/StatTile.vue'
import GlossarySection from '@/components/ds/GlossarySection.vue'
import RatingDetailRow from '@/components/ds/RatingDetailRow.vue'
import AbilityItem from '@/components/ds/AbilityItem.vue'
import GearItem from '@/components/gear/GearItem.vue'
import { slotRows } from '@/components/gear/gearFormat'
import SeasonPicker from '@/components/league/SeasonPicker.vue'
import PlayerHero from '@/components/player/PlayerHero.vue'
import PlayerLogCard from '@/components/player/PlayerLogCard.vue'
import CareerTable from '@/components/player/CareerTable.vue'
import PlayerHistory from '@/components/player/PlayerHistory.vue'
import SealedNotice from '@/components/league/SealedNotice.vue'
import { careerTables } from '@/components/player/careerRows'
import {
  battingBlock,
  formLine,
  glossary as glossaryFor,
  isPitcher,
  logCard,
  pitchRows,
  pitchingBlock,
  ratingRows,
  type LogKind,
} from '@/components/player/playerSummary'
import { useQueryParams } from '@/composables/useSeason'

defineOptions({ name: 'PlayerView' })

// Route /players/:id (E12.4, redesigned): the header (position and Overall
// on the team's colour, the season at a glance), the ratings explained
// against the league average, the repertoire (pitchers), the abilities
// (beside the ratings, or in their own row when there are more than fit),
// the season lines, the game log as cards (a pitcher's in ?log=, pitching
// or batting), 20 games at a time, and the glossary. ?season= picks the
// season. Visible ratings only: never hidden attributes, never /admin/.
// E17.3: a sealed season's lines and game log give way to the sealed
// notice, and the career by season and team (unsealed seasons only, from
// the same response) follows the season. E23.3: the offseason History
// (upgrades, abilities, gear and the Hopper) follows the abilities.
const props = defineProps<{ id: string }>()

const PAGE = 20
const { set, param } = useQueryParams()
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

// Opponents' names and colours, by abbreviation (log rows carry only that).
const teams = useQuery({ queryKey: qk.teams(), queryFn: getTeams, staleTime: 5 * 60_000 })
const byAbbrev = computed(
  () => new Map<string, TeamSummaryDTO>((teams.data.value?.teams ?? []).map((t) => [t.abbrev, t])),
)
const oppName = (abbrev: string) => {
  const t = byAbbrev.value.get(abbrev)
  return t ? `${t.city} ${t.name}` : abbrev
}

const pitcher = computed(() => (p.value ? isPitcher(p.value) : false))
const ratings = computed(() => (p.value ? ratingRows(p.value) : []))
const pitches = computed(() => (p.value ? pitchRows(p.value) : []))
const abilities = computed(() => p.value?.abilities ?? [])
// Bat, Glove and Kit, each with the player's piece or empty (E20.3).
const gearRows = computed(() => slotRows(p.value?.gear ?? []))
// More than fit beside the ratings (the design: four for a batter, seven
// beside a pitcher's longer column) get a row of their own.
const wide = computed(() => abilities.value.length > (pitcher.value ? 7 : 4))

/** the season's stats are sealed until its Audit: the API's answer */
const sealed = computed(() => p.value?.season.sealed === true)
const unsealsAt = computed(() => p.value?.season.unsealsAt)
const career = computed(() => careerTables(p.value?.career))

const seasons = computed(() => {
  const s = p.value?.season
  if (!s || s.sealed) return []
  const blocks = []
  if (s.pitching && pitcher.value) blocks.push(pitchingBlock(s.pitching))
  if (s.batting) blocks.push(battingBlock(s.batting))
  if (s.pitching && !pitcher.value) blocks.push(pitchingBlock(s.pitching))
  return blocks
})

// A pitcher's log shows their pitching (?log=batting for their hitting).
const logTabs = [
  { value: 'pitching', label: 'Pitching' },
  { value: 'batting', label: 'Batting' },
] as const
const logKind = computed<LogKind>({
  get: () => (pitcher.value && param('log').value !== 'batting' ? 'pitching' : 'batting'),
  set: (v) => set({ log: v === 'pitching' ? undefined : v }),
})
const cards = computed(() =>
  log.value
    .map((g) => logCard(g, logKind.value, oppName(g.opponent)))
    .filter((c) => c !== undefined),
)
const form = computed(() => formLine(log.value, logKind.value))

const glossary = computed(() => glossaryFor(pitcher.value))

// Back where they came from, or to the Leaders page on a direct visit.
const router = useRouter()
const canGoBack = computed(() => typeof window !== 'undefined' && !!window.history.state?.back)
</script>

<template>
  <EmptyState
    v-if="notFound"
    id="player-not-found"
    title="Player not found"
    :level="1"
    data-test="not-found"
  >
    <p class="m-0">There's no player with this id in this season.</p>
    <template #actions>
      <Button to="/leaders" size="lg">Leaders</Button>
    </template>
  </EmptyState>

  <section v-else class="flex flex-col gap-7 md:gap-10" data-test="player-page">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <Button v-if="canGoBack" variant="link" data-test="back" @click="router.back()"
        >← Back</Button
      >
      <Button v-else to="/leaders" variant="link" data-test="back">← Leaders</Button>
      <SeasonPicker themed />
    </div>

    <template v-if="query.isLoading.value">
      <h1 class="sr-only">Player</h1>
      <p class="m-0 text-muted" data-test="loading">Loading the player…</p>
    </template>

    <template v-else-if="query.isError.value && !p">
      <h1 class="m-0 font-display text-[44px] leading-none font-normal uppercase">Player</h1>
      <p role="alert" class="m-0 font-semibold text-text" data-test="error">
        Couldn't load the player: {{ query.error.value?.message }}
      </p>
      <Button variant="outline" class="self-start" data-test="retry" @click="query.refetch()"
        >Retry</Button
      >
    </template>

    <template v-else-if="p">
      <PlayerHero :player="p" :season="season || undefined" />

      <div class="flex flex-wrap items-start gap-7">
        <div class="flex min-w-0 flex-[3_1_480px] flex-col gap-7">
          <section aria-labelledby="ratings-heading" class="flex flex-col gap-3.5">
            <SectionTitle id="ratings-heading">
              Ratings
              <template #aside>
                <span class="text-sm font-medium text-muted"
                  >Scale 1–100 · the line marks 50, league average</span
                >
              </template>
            </SectionTitle>
            <div
              class="flex flex-col divide-y-2 divide-raised border-2 border-line bg-surface"
              data-test="ratings"
            >
              <RatingDetailRow
                v-for="(r, i) in ratings"
                :key="r.key"
                :label="r.label"
                :value="r.value"
                :description="r.description"
                :highlight="i === 0"
                :data-rating="r.key"
              />
            </div>
          </section>

          <section
            v-if="pitches.length"
            aria-labelledby="repertoire-heading"
            class="flex flex-col gap-3.5"
          >
            <SectionTitle id="repertoire-heading">
              Repertoire
              <template #aside>
                <span class="text-sm font-medium text-muted"
                  >{{ pitches.length }} pitch{{ pitches.length === 1 ? '' : 'es' }} · rated
                  1–100</span
                >
              </template>
            </SectionTitle>
            <div
              class="flex flex-col divide-y-2 divide-raised border-2 border-line bg-surface"
              data-test="repertoire"
            >
              <RatingDetailRow
                v-for="(r, i) in pitches"
                :key="r.key"
                :label="r.label"
                :value="r.value"
                :description="r.description"
                :highlight="i === 0"
              />
            </div>
          </section>
        </div>

        <!-- Abilities beside the ratings; on wider screens a long list gets
             its own row below instead (phones always list them here). Gear
             (E20.3) follows in the same column: three rows, never longer. -->
        <div class="flex min-w-0 flex-[2_1_320px] flex-col gap-7">
          <section
            aria-labelledby="abilities-heading"
            :class="['flex flex-col gap-3.5', wide ? 'md:hidden' : '']"
          >
            <SectionTitle id="abilities-heading" alt>
              Abilities
              <span
                v-if="abilities.length"
                class="bg-accent-2 px-2 py-0.5 font-mono text-[13px] font-bold text-on-accent-2"
                data-test="ability-count"
                >{{ abilities.length }}</span
              >
            </SectionTitle>
            <ul
              class="m-0 flex list-none flex-col divide-y-2 divide-raised border-2 border-line bg-surface p-0"
              data-test="abilities"
            >
              <li v-for="a in abilities" :key="a.id"><AbilityItem :ability="a" /></li>
              <li
                v-if="!abilities.length"
                class="px-[18px] py-3.5 text-muted"
                data-test="ability-empty"
              >
                No special abilities
              </li>
            </ul>
          </section>

          <section aria-labelledby="gear-heading" class="flex flex-col gap-3.5" data-test="gear">
            <SectionTitle id="gear-heading" alt>
              Gear
              <template #aside>
                <RouterLink
                  :to="{ name: 'lost-and-found' }"
                  class="focus-ring cursor-pointer text-sm font-semibold text-muted underline underline-offset-2"
                  data-test="lost-and-found-link"
                  >Lost &amp; Found</RouterLink
                >
              </template>
            </SectionTitle>
            <dl
              class="m-0 flex flex-col divide-y-2 divide-raised border-2 border-line bg-surface"
              data-test="gear-slots"
            >
              <div
                v-for="row in gearRows"
                :key="row.slot"
                class="flex gap-3 py-3 pr-2.5 pl-3.5 md:py-3.5 md:pr-3 md:pl-[18px]"
                :data-slot="row.slot"
              >
                <dt class="label-mono w-14 shrink-0 pt-1 text-muted">{{ row.label }}</dt>
                <dd class="m-0 min-w-0 flex-auto">
                  <GearItem v-if="row.piece" :piece="row.piece" />
                  <span v-else class="text-muted" data-test="gear-empty">Empty</span>
                </dd>
              </div>
            </dl>
          </section>
        </div>
      </div>

      <section
        v-if="wide"
        aria-labelledby="abilities-wide-heading"
        class="hidden flex-col gap-3.5 md:flex"
      >
        <SectionTitle id="abilities-wide-heading" alt>
          Abilities
          <span class="bg-accent-2 px-2 py-0.5 font-mono text-[13px] font-bold text-on-accent-2">{{
            abilities.length
          }}</span>
        </SectionTitle>
        <ul
          class="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(340px,1fr))] gap-3 p-0"
          data-test="abilities-wide"
        >
          <li v-for="a in abilities" :key="a.id" class="flex">
            <AbilityItem :ability="a" boxed class="flex-1" />
          </li>
        </ul>
      </section>

      <PlayerHistory :player-id="p.id" :hopper="p.hopper" />

      <section
        v-for="s in seasons"
        :key="s.key"
        :aria-labelledby="`season-${s.key}`"
        class="flex flex-col gap-3.5"
        :data-test="`season-${s.key}`"
      >
        <SectionTitle :id="`season-${s.key}`">
          {{ s.title }}
          <template #aside>
            <span class="text-sm font-medium text-muted">{{ s.meta }}</span>
          </template>
        </SectionTitle>
        <dl class="m-0 grid grid-cols-2 gap-2 md:grid-cols-4 md:gap-3">
          <StatTile
            v-for="k in s.rates"
            :key="k.abbr"
            :label="k.label"
            :abbr="k.abbr"
            :value="k.value"
            :data-stat="k.abbr.toLowerCase()"
            variant="season"
          />
        </dl>
        <dl
          class="m-0 grid grid-cols-3 gap-2 md:grid-cols-[repeat(auto-fill,minmax(130px,1fr))] md:gap-3"
        >
          <StatTile
            v-for="k in s.counts"
            :key="k.abbr"
            :label="k.label"
            :abbr="k.abbr"
            :value="k.value"
            :data-stat="k.abbr.toLowerCase()"
            variant="abbreviated"
          />
        </dl>
      </section>
      <section
        v-if="sealed"
        aria-labelledby="season-sealed"
        class="flex flex-col gap-3.5"
        data-test="season-sealed"
      >
        <SectionTitle id="season-sealed">This season</SectionTitle>
        <SealedNotice :unseals-at="unsealsAt" />
      </section>
      <p v-else-if="!seasons.length" class="m-0 text-muted" data-test="no-season">
        No games yet this season.
      </p>

      <section aria-labelledby="career-heading" class="flex flex-col gap-3.5" data-test="career">
        <SectionTitle id="career-heading">
          Career
          <template #aside>
            <span class="text-sm font-medium text-muted">By season and team</span>
          </template>
        </SectionTitle>
        <CareerTable
          v-for="c in career"
          :key="c.kind"
          :table="c"
          :player-id="p.id"
          :caption="`Career ${c.kind}, by season and team`"
        />
        <p v-if="!career.length" class="m-0 text-muted" data-test="no-career">
          No finished seasons yet.
        </p>
      </section>

      <section
        v-if="sealed"
        aria-labelledby="log-sealed"
        class="flex flex-col gap-3.5"
        data-test="log-sealed"
      >
        <SectionTitle id="log-sealed" alt>Game log</SectionTitle>
        <SealedNotice what="This season's game log" singular :unseals-at="unsealsAt" />
      </section>

      <section v-else-if="log.length" aria-labelledby="log-heading" class="flex flex-col gap-3.5">
        <SectionTitle id="log-heading" alt>
          Game log
          <template #aside>
            <span class="text-sm font-medium text-muted" data-test="form">{{ form }}</span>
          </template>
        </SectionTitle>
        <ToggleGroup v-if="pitcher" v-model="logKind" label="Game log view" :options="logTabs" />
        <ol
          class="m-0 grid list-none grid-cols-3 gap-2 p-0 md:grid-cols-[repeat(auto-fill,minmax(140px,1fr))] md:gap-3"
          data-test="game-log"
        >
          <PlayerLogCard
            v-for="c in cards"
            :key="c.id"
            :card="c"
            :opp-color="byAbbrev.get(c.opp)?.colors[0]"
          />
        </ol>
        <p v-if="!cards.length" class="m-0 text-muted" data-test="no-log">
          No {{ logKind }} in these games.
        </p>
        <Button
          v-if="query.hasNextPage.value"
          variant="raised"
          class="self-start"
          :disabled="query.isFetchingNextPage.value"
          data-test="load-more"
          @click="query.fetchNextPage()"
        >
          Load more
        </Button>
      </section>

      <GlossarySection :items="glossary" />
    </template>
  </section>
</template>
