<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import Button from '@/components/ds/Button.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import NumberChip from '@/components/ds/NumberChip.vue'
import Pill from '@/components/ds/Pill.vue'
import AbilityTag from '@/components/ds/AbilityTag.vue'
import CrownBadge from '@/components/ds/CrownBadge.vue'
import Tag from '@/components/ds/Tag.vue'
import { crownsText, teamAbilitySummary } from '@/components/team/teamAbility'
import StatBar from '@/components/ds/StatBar.vue'
import LastTenPips from './LastTenPips.vue'
import type { StandingsRowDTO } from '@/types/api'
import { sortStandings, type SortDir, type StandingsKey } from './standingsSort'
import { seriesOf, standingsGrievance } from '@/components/team/grievanceText'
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
// A sealed season (E17.3) shows wins and losses only: no other columns,
// sorts or phone details, no division summary or leader highlight; the
// phone rows are links to the team page. Grievances (E21.1) are a last,
// unsorted column, shown sealed or not (head-to-head records stay open);
// sealed phone rows carry them under the team's name.
const props = defineProps<{
  league: string
  division: string
  rows: StandingsRowDTO[]
  /** the biggest |run differential| on the page, so every bar shares a scale */
  maxDiff: number
  sealed?: boolean
}>()

/** the only columns while the season is sealed */
const SEALED_COLUMNS: StandingsKey[] = ['w', 'l']
const allColumns: { key: StandingsKey; full: string; abbr: string }[] = [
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
const columns = computed(() =>
  props.sealed ? allColumns.filter((c) => SEALED_COLUMNS.includes(c.key)) : allColumns,
)
const shows = (key: StandingsKey) => columns.value.some((c) => c.key === key)
/** the sortable headers: Team, then the stats */
const headers = computed(() => [{ key: 'team' as const, full: 'Team', abbr: '' }, ...columns.value])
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
const summary = computed(() => (props.sealed ? '' : divisionSummary(props.rows)))
/** the Grievance column's width: "vs", an xs badge, "12-10" and padding */
const GRIEVANCE_WIDTH = 136
/** a Grievance column only when the season filed some */
const hasGrievances = computed(() => props.rows.some((r) => r.grievance))
// With a Grievance column the full table still fits a 1280px screen
// without scrolling, leaving Team about 230px.
const tableWidth = computed(() => {
  if (!hasGrievances.value) return props.sealed ? '480px' : '1120px'
  return props.sealed ? `${480 + GRIEVANCE_WIDTH}px` : '1200px'
})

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

const leader = (r: StandingsRowDTO) => !props.sealed && gbNumber(r.gb) === 0
/** the run differential against the page's biggest, for the diverging bar */
const diffShare = (r: StandingsRowDTO) => (props.maxDiff ? (r.diff ?? 0) / props.maxDiff : 0)
const streakWin = (r: StandingsRowDTO) => r.streak.startsWith('W')
const rowLabel = (r: StandingsRowDTO) => {
  // E23.3: the crowns and the team's abilities, which sit beside the name
  const extra = [crownsText(r.crowns), ...r.teamAbilities.map((a) => a.name)]
    .filter(Boolean)
    .map((x) => `, ${x}`)
    .join('')
  const base = `${rank.value.get(r.team.id)}. ${teamName(r)}${extra}, ${r.w} wins, ${r.l} losses`
  if (props.sealed) return base
  return `${base}, ${leader(r) ? 'division leader' : gbLine(r)}`
}

// Phones: one row open at a time.
const open = ref<string | null>(null)
const toggle = (id: string) => (open.value = open.value === id ? null : id)
const details = (r: StandingsRowDTO) => [
  { label: 'Win %', value: r.pct },
  { label: 'Games back', value: gbText(r.gb) },
  { label: 'Streak', value: r.streak || '–' },
  { label: 'Runs scored', value: r.rs ?? '—' },
  { label: 'Runs allowed', value: r.ra ?? '—' },
  { label: 'Run diff.', value: diffText(r.diff) },
  // a whole line, so "vs LGV 12-10" never wraps
  ...(hasGrievances.value
    ? [{ label: 'Grievance', value: standingsGrievance(r.grievance), wide: true }]
    : []),
]
const slug = computed(() => props.division.toLowerCase().replace(/[^a-z0-9]+/g, '-'))
</script>

<template>
  <Frame as="section" shadow="panel" :aria-label="division" :data-division-panel="division">
    <!-- Division header -->
    <SectionTitle
      :eyebrow="league"
      size="lg"
      class="px-3.5 py-4 lg:pt-[18px] lg:pr-5 lg:pb-4 lg:pl-6"
    >
      {{ division }}
      <template #aside>
        <span
          v-if="summary"
          class="text-[15px] font-semibold text-muted"
          data-test="division-summary"
          >{{ summary }}</span
        >
      </template>
    </SectionTitle>

    <!-- Large screens: the table (it scrolls inside the panel if it must) -->
    <div class="hidden overflow-x-auto lg:block">
      <table
        class="w-full table-fixed border-collapse"
        :style="{ minWidth: tableWidth }"
        :data-division="division"
      >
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
          <col v-if="hasGrievances" :style="{ width: `${GRIEVANCE_WIDTH}px` }" />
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
            <!-- not sortable: no button -->
            <th v-if="hasGrievances" scope="col" class="px-1 py-3 pr-5 text-left align-bottom">
              <span class="inline-flex flex-col items-start gap-1">
                <span class="text-sm leading-tight font-bold text-text">Grievance</span>
                <abbr
                  title="Grievance"
                  class="font-mono text-[11px] font-bold tracking-[0.1em] text-muted no-underline"
                  >GRV</abbr
                >
              </span>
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
              <NumberChip :tone="leader(r) ? 'accent-2' : 'plain'" data-col="rank">{{
                rank.get(r.team.id)
              }}</NumberChip>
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
                <!-- E23.3: crowns and the team ability, above the row link -->
                <CrownBadge :crowns="r.crowns" aria-hidden="true" />
                <span
                  v-for="a in r.teamAbilities"
                  :key="a.id"
                  class="relative z-10 shrink-0"
                  data-test="team-ability"
                  ><AbilityTag :ability="teamAbilitySummary(a)"
                /></span>
              </span>
            </th>
            <td class="text-center font-display text-xl" data-col="w">{{ r.w }}</td>
            <td class="text-center font-display text-xl text-muted" data-col="l">{{ r.l }}</td>
            <td v-if="shows('pct')" class="text-center">
              <span class="flex flex-col items-center gap-1.5">
                <span class="font-display text-lg" data-col="pct">{{ r.pct }}</span>
                <StatBar :value="Number(r.pct)" class="w-[72px]" />
              </span>
            </td>
            <td v-if="shows('gb')" class="text-center text-lg font-semibold" data-col="gb">
              {{ gbText(r.gb) }}
            </td>
            <td v-if="shows('rs')" class="text-center text-lg font-semibold" data-col="rs">
              {{ r.rs ?? '—' }}
            </td>
            <td v-if="shows('ra')" class="text-center text-lg font-semibold" data-col="ra">
              {{ r.ra ?? '—' }}
            </td>
            <td v-if="shows('diff')" class="text-center">
              <span class="flex flex-col items-center gap-1.5">
                <span
                  :class="['font-display text-lg', (r.diff ?? 0) >= 0 ? 'text-text' : 'text-muted']"
                  data-col="diff"
                  >{{ diffText(r.diff) }}</span
                >
                <StatBar :value="diffShare(r)" diverging class="w-[88px]" />
              </span>
            </td>
            <td v-if="shows('streak')" class="text-center">
              <!-- a win streak is filled; any other is the outlined, muted pill -->
              <Pill :tone="streakWin(r) ? 'accent-2' : 'muted'" data-col="streak">{{
                r.streak || '–'
              }}</Pill>
            </td>
            <td v-if="shows('last10')" class="pr-5">
              <span class="flex items-center gap-2">
                <LastTenPips :row="r" />
                <span class="text-sm font-bold whitespace-nowrap text-muted" data-col="last10">{{
                  lastTen(r).text
                }}</span>
              </span>
            </td>
            <td v-if="hasGrievances" class="pr-5">
              <!-- "vs [LGV] 3-2": the badge is the abbreviation -->
              <span
                v-if="r.grievance"
                class="flex items-center gap-1.5 text-sm font-semibold whitespace-nowrap"
                :aria-label="`vs ${r.grievance.defendant.abbrev} ${seriesOf(r.grievance)}`"
                data-col="grievance"
              >
                <span aria-hidden="true">vs</span>
                <TeamBadge
                  :abbrev="r.grievance.defendant.abbrev"
                  :color="r.grievance.defendant.colors[0]"
                  size="xs"
                  aria-hidden="true"
                />
                <span aria-hidden="true">{{ seriesOf(r.grievance) }}</span>
              </span>
              <span v-else class="text-muted" data-col="grievance">–</span>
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
        <!-- sealed: wins and losses only, nothing to open; the row goes to the team -->
        <RouterLink
          v-if="sealed"
          :to="{ name: 'team', params: { id: r.team.id } }"
          :aria-label="rowLabel(r)"
          class="focus-ring flex min-h-16 w-full items-center gap-2.5 px-3.5 py-2.5 text-left text-text no-underline"
          data-test="sealed-row"
        >
          <NumberChip :size="26" tone="plain">{{ rank.get(r.team.id) }}</NumberChip>
          <TeamBadge :abbrev="r.team.abbrev" :color="r.team.colors[0]" size="sm" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <!-- the badges wrap under a long name rather than cut it -->
            <span class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1">
              <span class="max-w-full truncate text-base leading-tight font-bold">{{
                teamName(r)
              }}</span>
              <CrownBadge :crowns="r.crowns" aria-hidden="true" />
              <Tag v-for="a in r.teamAbilities" :key="a.id" variant="next" size="sm">{{
                a.name
              }}</Tag>
            </span>
            <span
              v-if="r.grievance"
              class="text-[13px] font-medium text-muted"
              data-test="sealed-grievance"
              >Grievance: {{ standingsGrievance(r.grievance) }}</span
            >
          </span>
          <span class="flex flex-col items-end gap-0.5">
            <span class="font-display text-[19px] leading-none">{{ r.w }}-{{ r.l }}</span>
            <span class="font-mono text-[10px] font-bold tracking-[0.08em] text-muted">W-L</span>
          </span>
          <span aria-hidden="true" class="w-3.5 text-center font-display text-xl text-muted"
            >›</span
          >
        </RouterLink>
        <button
          v-else
          type="button"
          :aria-expanded="open === r.team.id"
          :aria-controls="`${slug}-${r.team.id}`"
          class="focus-ring flex min-h-16 w-full items-center gap-2.5 px-3.5 py-2.5 text-left text-text"
          @click="toggle(r.team.id)"
        >
          <NumberChip :size="26" :tone="leader(r) ? 'accent-2' : 'plain'">{{
            rank.get(r.team.id)
          }}</NumberChip>
          <TeamBadge :abbrev="r.team.abbrev" :color="r.team.colors[0]" size="sm" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <!-- the badges wrap under a long name rather than cut it -->
            <span class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1">
              <span class="max-w-full truncate text-base leading-tight font-bold">{{
                teamName(r)
              }}</span>
              <CrownBadge :crowns="r.crowns" />
              <Tag v-for="a in r.teamAbilities" :key="a.id" variant="next" size="sm">{{
                a.name
              }}</Tag>
            </span>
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
          v-if="!sealed && open === r.team.id"
          :id="`${slug}-${r.team.id}`"
          class="flex flex-col gap-3.5 border-t-2 border-dashed border-line bg-raised px-3.5 pt-3.5 pb-[18px]"
          data-test="row-details"
        >
          <dl class="m-0 grid grid-cols-3 gap-x-2.5 gap-y-3.5">
            <div
              v-for="d in details(r)"
              :key="d.label"
              :class="['flex flex-col gap-1', 'wide' in d && d.wide ? 'col-span-3' : '']"
            >
              <dt class="text-[13px] leading-tight font-semibold text-muted">{{ d.label }}</dt>
              <dd class="m-0 font-display text-xl leading-none text-text">{{ d.value }}</dd>
            </div>
          </dl>
          <div v-if="r.teamAbilities.length" class="flex flex-wrap items-center gap-2">
            <span class="text-[13px] font-semibold text-muted">Team ability</span>
            <AbilityTag v-for="a in r.teamAbilities" :key="a.id" :ability="teamAbilitySummary(a)" />
          </div>
          <div class="flex flex-col gap-1.5">
            <span class="text-[13px] font-semibold text-muted"
              >Last 10 games · {{ lastTen(r).text }}</span
            >
            <LastTenPips :row="r" size="lg" />
          </div>
          <Button
            :to="{ name: 'team', params: { id: r.team.id } }"
            variant="link"
            class="self-start"
            >Team page →</Button
          >
        </div>
      </li>
    </ol>
  </Frame>
</template>
