<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import LastTenPips from './LastTenPips.vue'
import type { StandingsRowDTO } from '@/types/api'
import { sortStandings, type SortDir, type StandingsKey } from './standingsSort'
import {
  diffText,
  divisionSummary,
  gbLine,
  gbNumber,
  gbText,
  lastTen,
  teamName,
} from './standingsSummary'

defineOptions({ name: 'StandingsTable' })

// One division's standings as the redesign's panel (E12.3): the server's
// rows and order. Large screens get the full table, whose headers sort the
// division on the client (clicking again flips it); phones get one row per
// team that opens to show the rest. Rank is always the server's standing.
const props = defineProps<{
  league: string
  division: string
  rows: StandingsRowDTO[]
  /** the biggest |run differential| on the page, so every bar shares a scale */
  maxDiff: number
}>()

const columns: { key: StandingsKey; full: string; abbr: string }[] = [
  { key: 'w', full: 'Wins', abbr: 'W' },
  { key: 'l', full: 'Losses', abbr: 'L' },
  { key: 'pct', full: 'Win %', abbr: 'PCT' },
  { key: 'gb', full: 'Games back', abbr: 'GB' },
  { key: 'rs', full: 'Runs scored', abbr: 'RS' },
  { key: 'ra', full: 'Runs allowed', abbr: 'RA' },
  { key: 'diff', full: 'Run diff.', abbr: 'DIFF' },
  { key: 'streak', full: 'Streak', abbr: 'STRK' },
  { key: 'last10', full: 'Last 10', abbr: 'L10' },
]
/** the sortable headers: Team, then the stats */
const headers = [{ key: 'team' as const, full: 'Team', abbr: '' }, ...columns]
/** column widths after Rank and Team, from the design's grid */
const widths: Partial<Record<StandingsKey, string>> = {
  w: 'w-[60px]',
  l: 'w-[60px]',
  pct: 'w-[104px]',
  gb: 'w-[80px]',
  rs: 'w-[80px]',
  ra: 'w-[80px]',
  diff: 'w-[112px]',
  streak: 'w-[72px]',
  // 184px, not the design's 164: ten squares and the record fit on one line
  last10: 'w-[184px]',
}

const sortKey = ref<StandingsKey | null>(null)
const sortDir = ref<SortDir>('desc')
const sorted = computed(() => sortStandings(props.rows, sortKey.value, sortDir.value))
const rank = computed(() => new Map(props.rows.map((r, i) => [r.team.id, i + 1])))
const summary = computed(() => divisionSummary(props.rows))

function sortBy(key: StandingsKey): void {
  if (sortKey.value === key) sortDir.value = sortDir.value === 'desc' ? 'asc' : 'desc'
  else {
    sortKey.value = key
    sortDir.value = key === 'team' || key === 'l' || key === 'gb' || key === 'ra' ? 'asc' : 'desc'
  }
}
function ariaSort(key: StandingsKey): 'ascending' | 'descending' | 'none' {
  if (sortKey.value !== key) return 'none'
  return sortDir.value === 'asc' ? 'ascending' : 'descending'
}

const leader = (r: StandingsRowDTO) => gbNumber(r.gb) === 0
const pctWidth = (r: StandingsRowDTO) => `${Math.round(Math.min(1, Number(r.pct) || 0) * 100)}%`
/** half of the 88px diff bar each side of zero */
const diffBar = (r: StandingsRowDTO) => {
  const half = Math.round((Math.abs(r.diff) / props.maxDiff) * 42)
  return r.diff >= 0
    ? { left: '44px', width: `${half}px` }
    : { left: `${44 - half}px`, width: `${half}px` }
}
const streakWin = (r: StandingsRowDTO) => r.streak.startsWith('W')
const rowLabel = (r: StandingsRowDTO) =>
  `${rank.value.get(r.team.id)}. ${teamName(r)}, ${r.w} wins, ${r.l} losses, ${leader(r) ? 'division leader' : gbLine(r)}`

// Phones: one row open at a time.
const open = ref<string | null>(null)
const toggle = (id: string) => (open.value = open.value === id ? null : id)
const details = (r: StandingsRowDTO) => [
  { label: 'Win %', value: r.pct },
  { label: 'Games back', value: gbText(r.gb) },
  { label: 'Streak', value: r.streak || '–' },
  { label: 'Runs scored', value: r.rs },
  { label: 'Runs allowed', value: r.ra },
  { label: 'Run diff.', value: diffText(r.diff) },
]
const slug = computed(() => props.division.toLowerCase().replace(/[^a-z0-9]+/g, '-'))
</script>

<template>
  <Frame as="section" shadow="panel" :aria-label="division" :data-division-panel="division">
    <!-- Division header -->
    <div
      class="flex flex-wrap items-end justify-between gap-x-4 gap-y-2 px-3.5 py-4 lg:pt-[18px] lg:pr-5 lg:pb-4 lg:pl-6"
    >
      <div class="flex flex-col gap-1">
        <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted uppercase">{{
          league
        }}</span>
        <h2
          class="m-0 flex items-center gap-2.5 font-display text-[22px] leading-[1.1] font-normal"
        >
          <span aria-hidden="true" class="size-3.5 shrink-0 rotate-45 bg-accent" />{{ division }}
        </h2>
      </div>
      <span
        v-if="summary"
        class="text-[15px] font-semibold text-muted"
        data-test="division-summary"
        >{{ summary }}</span
      >
    </div>

    <!-- Large screens: the table (it scrolls inside the panel if it must) -->
    <div class="hidden overflow-x-auto lg:block">
      <table class="w-full min-w-[1120px] table-fixed border-collapse" :data-division="division">
        <caption class="sr-only">
          {{
            division
          }}
          standings
        </caption>
        <colgroup>
          <col class="w-[72px]" />
          <col />
          <col v-for="c in columns" :key="c.key" :class="widths[c.key]" />
        </colgroup>
        <thead>
          <tr class="border-t-2 border-line bg-raised">
            <th scope="col" class="py-3 pl-5 text-center align-bottom">
              <span class="text-sm leading-tight font-bold">Rank</span>
            </th>
            <th
              v-for="c in headers"
              :key="c.key"
              scope="col"
              :aria-sort="ariaSort(c.key)"
              :class="[
                'px-1 py-3 align-bottom',
                c.key === 'team' || c.key === 'last10' ? 'text-left' : 'text-center',
              ]"
            >
              <button
                type="button"
                :data-sort="c.key"
                :class="[
                  'focus-ring inline-flex flex-col gap-1',
                  c.key === 'team' || c.key === 'last10' ? 'items-start' : 'items-center',
                ]"
                @click="sortBy(c.key)"
              >
                <span class="text-sm leading-tight font-bold text-text">{{ c.full }}</span>
                <abbr
                  v-if="c.abbr"
                  :title="c.full"
                  class="font-mono text-[11px] font-bold tracking-[0.1em] text-muted no-underline"
                  >{{ c.abbr }}</abbr
                >
              </button>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in sorted"
            :key="r.team.id"
            :data-team="r.team.id"
            :class="['relative h-[68px] border-t-2 border-line', leader(r) ? 'bg-raised' : '']"
          >
            <td class="py-2.5 pl-5 text-center">
              <span
                :class="[
                  'inline-flex size-8 items-center justify-center font-display text-base',
                  leader(r) ? 'cut-sm bg-accent-2 text-on-accent-2' : 'text-muted',
                ]"
                data-col="rank"
                >{{ rank.get(r.team.id) }}</span
              >
            </td>
            <th scope="row" class="px-1 py-2.5 text-left font-normal">
              <span class="flex min-w-0 items-center gap-3">
                <TeamBadge :abbrev="r.team.abbrev" :color="r.team.colors[0]" size="row" />
                <!-- the link covers the whole row -->
                <RouterLink
                  :to="{ name: 'team', params: { id: r.team.id } }"
                  :aria-label="rowLabel(r)"
                  class="focus-ring truncate text-[17px] leading-tight font-bold text-text no-underline after:absolute after:inset-0"
                  >{{ teamName(r) }}</RouterLink
                >
              </span>
            </th>
            <td class="text-center font-display text-xl" data-col="w">{{ r.w }}</td>
            <td class="text-center font-display text-xl text-muted" data-col="l">{{ r.l }}</td>
            <td class="text-center">
              <span class="flex flex-col items-center gap-1.5">
                <span class="font-display text-lg" data-col="pct">{{ r.pct }}</span>
                <span
                  aria-hidden="true"
                  class="block h-1.5 w-[72px] bg-raised shadow-[inset_0_0_0_1px_var(--line)]"
                  ><span class="block h-full bg-accent" :style="{ width: pctWidth(r) }"
                /></span>
              </span>
            </td>
            <td class="text-center text-lg font-semibold" data-col="gb">{{ gbText(r.gb) }}</td>
            <td class="text-center text-lg font-semibold" data-col="rs">{{ r.rs }}</td>
            <td class="text-center text-lg font-semibold" data-col="ra">{{ r.ra }}</td>
            <td class="text-center">
              <span class="flex flex-col items-center gap-1.5">
                <span
                  :class="['font-display text-lg', r.diff >= 0 ? 'text-text' : 'text-muted']"
                  data-col="diff"
                  >{{ diffText(r.diff) }}</span
                >
                <span
                  aria-hidden="true"
                  class="relative block h-1.5 w-[88px] bg-raised shadow-[inset_0_0_0_1px_var(--line)]"
                >
                  <span class="absolute -top-[3px] left-[43px] h-3 w-0.5 bg-line" />
                  <span
                    :class="['absolute top-0 h-1.5', r.diff >= 0 ? 'bg-accent-2' : 'bg-muted']"
                    :style="diffBar(r)"
                  />
                </span>
              </span>
            </td>
            <td class="text-center">
              <!-- A win streak is a filled tag. Any other is outlined: a
                   line-coloured shape with the fill inset 2px, so the outline
                   follows the cut corners too (a clip-path would cut a border). -->
              <span
                v-if="streakWin(r)"
                class="inline-block cut-sm bg-accent-2 px-2 py-1 font-mono text-[13px] font-bold tracking-[0.06em] text-on-accent-2"
                data-col="streak"
                >{{ r.streak }}</span
              >
              <span v-else class="inline-block cut-sm bg-line p-0.5" data-test="streak-outline">
                <span
                  class="block cut-sm-in bg-raised px-1.5 py-0.5 font-mono text-[13px] font-bold tracking-[0.06em] text-muted"
                  data-col="streak"
                  >{{ r.streak || '–' }}</span
                >
              </span>
            </td>
            <td class="pr-5">
              <span class="flex items-center gap-2">
                <LastTenPips :row="r" />
                <span class="text-sm font-bold whitespace-nowrap text-muted" data-col="last10">{{
                  lastTen(r).text
                }}</span>
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Phones and tablets: one row per team, opening to the rest -->
    <ol class="m-0 list-none p-0 lg:hidden" :aria-label="`${division} standings`">
      <li
        v-for="r in rows"
        :key="r.team.id"
        class="border-t-2 border-line"
        :data-team-row="r.team.id"
      >
        <button
          type="button"
          :aria-expanded="open === r.team.id"
          :aria-controls="`${slug}-${r.team.id}`"
          class="focus-ring flex min-h-16 w-full items-center gap-2.5 px-3.5 py-2.5 text-left text-text"
          @click="toggle(r.team.id)"
        >
          <span
            :class="[
              'inline-flex size-[26px] shrink-0 items-center justify-center font-display text-sm',
              leader(r) ? 'cut-sm bg-accent-2 text-on-accent-2' : 'text-muted',
            ]"
            >{{ rank.get(r.team.id) }}</span
          >
          <TeamBadge :abbrev="r.team.abbrev" :color="r.team.colors[0]" size="sm" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <span class="truncate text-base leading-tight font-bold">{{ teamName(r) }}</span>
            <span class="text-[13px] font-medium text-muted">{{ gbLine(r) }}</span>
          </span>
          <span class="flex flex-col items-end gap-0.5">
            <span class="font-display text-[19px] leading-none">{{ r.w }}-{{ r.l }}</span>
            <span class="font-mono text-[10px] font-bold tracking-[0.08em] text-muted">W-L</span>
          </span>
          <span
            aria-hidden="true"
            :class="[
              'w-3.5 text-center font-display text-xl text-muted',
              open === r.team.id ? 'rotate-90' : '',
            ]"
            >›</span
          >
        </button>
        <div
          v-if="open === r.team.id"
          :id="`${slug}-${r.team.id}`"
          class="flex flex-col gap-3.5 border-t-2 border-dashed border-line bg-raised px-3.5 pt-3.5 pb-[18px]"
          data-test="row-details"
        >
          <dl class="m-0 grid grid-cols-3 gap-x-2.5 gap-y-3.5">
            <div v-for="d in details(r)" :key="d.label" class="flex flex-col gap-1">
              <dt class="text-[13px] leading-tight font-semibold text-muted">{{ d.label }}</dt>
              <dd class="m-0 font-display text-xl leading-none text-text">{{ d.value }}</dd>
            </div>
          </dl>
          <div class="flex flex-col gap-1.5">
            <span class="text-[13px] font-semibold text-muted"
              >Last 10 games · {{ lastTen(r).text }}</span
            >
            <LastTenPips :row="r" size="lg" />
          </div>
          <RouterLink
            :to="{ name: 'team', params: { id: r.team.id } }"
            class="focus-ring inline-flex min-h-11 items-center self-start text-[15px] font-bold tracking-[0.04em] text-link uppercase no-underline"
            >Team page →</RouterLink
          >
        </div>
      </li>
    </ol>
  </Frame>
</template>
