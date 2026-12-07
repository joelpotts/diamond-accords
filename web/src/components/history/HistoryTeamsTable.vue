<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import CrownBadge from '@/components/ds/CrownBadge.vue'
import Tag from '@/components/ds/Tag.vue'
import { teamName } from '@/offseason/copy'
import type { HistoryTeamDTO } from '@/types/api'
import {
  DEFAULT_SORT,
  firstDir,
  record,
  sortTeams,
  type HistoryTeamKey,
  type SortDir,
} from './historySort'

defineOptions({ name: 'HistoryTeamsTable' })

// The History page's Teams (E23.2): every team's titles, crowns, all-time
// record, seasons, last places and the seasons the Hopper reset it. The
// headers sort it (titles, most first, by default; clicking again flips);
// phones get one row per team that opens to the rest.
const props = defineProps<{ teams: HistoryTeamDTO[] }>()

const columns: { key: HistoryTeamKey; full: string }[] = [
  { key: 'team', full: 'Team' },
  { key: 'titles', full: 'Titles' },
  { key: 'crowns', full: 'Crowns' },
  { key: 'pct', full: 'All-time W-L' },
  { key: 'seasons', full: 'Seasons' },
  { key: 'lastPlaces', full: 'Last places' },
]

const sortKey = ref<HistoryTeamKey>(DEFAULT_SORT.key)
const sortDir = ref<SortDir>(DEFAULT_SORT.dir)
const rows = computed(() => sortTeams(props.teams, sortKey.value, sortDir.value))

function sortBy(key: HistoryTeamKey): void {
  if (sortKey.value === key) sortDir.value = sortDir.value === 'desc' ? 'asc' : 'desc'
  else {
    sortKey.value = key
    sortDir.value = firstDir(key)
  }
}
function ariaSort(key: HistoryTeamKey): 'ascending' | 'descending' | 'none' {
  if (sortKey.value !== key) return 'none'
  return sortDir.value === 'asc' ? 'ascending' : 'descending'
}

const allTime = (t: HistoryTeamDTO) => (t.seasons ? `${record(t.w, t.l)} (${t.pct})` : '–')

// Phones: one row open at a time.
const open = ref<string | null>(null)
const toggle = (id: string) => (open.value = open.value === id ? null : id)
</script>

<template>
  <div>
    <!-- Large screens: the table -->
    <div class="hidden lg:block">
      <Frame as="div" shadow="panel">
        <div class="overflow-x-auto">
          <table class="w-full min-w-[900px] border-collapse" data-test="teams-table">
            <caption class="sr-only">
              Every team's honours
            </caption>
            <thead>
              <tr class="bg-raised text-sm font-bold">
                <th
                  v-for="c in columns"
                  :key="c.key"
                  scope="col"
                  :aria-sort="ariaSort(c.key)"
                  :class="['px-2 py-3', c.key === 'team' ? 'pl-5 text-left' : 'text-center']"
                >
                  <button
                    type="button"
                    :data-sort="c.key"
                    class="focus-ring font-bold text-text"
                    @click="sortBy(c.key)"
                  >
                    {{ c.full }}
                  </button>
                </th>
                <th scope="col" class="px-2 py-3 pr-5 text-left">Hopper</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="t in rows"
                :key="t.team.id"
                class="border-t-2 border-line"
                :data-team="t.team.id"
              >
                <th scope="row" class="py-3 pl-5 text-left font-normal">
                  <span class="flex items-center gap-2.5">
                    <TeamBadge :abbrev="t.team.abbrev" :color="t.team.colors[0]" size="sm" />
                    <RouterLink
                      :to="{ name: 'team', params: { id: t.team.id } }"
                      class="focus-ring font-bold text-text no-underline hover:underline"
                      >{{ teamName(t.team) }}</RouterLink
                    >
                  </span>
                </th>
                <td class="px-2 py-3 text-center font-display text-xl" data-col="titles">
                  {{ t.titles }}
                </td>
                <td class="px-2 py-3 text-center" data-col="crowns">
                  <span class="inline-flex items-center justify-center gap-1.5">
                    <CrownBadge :crowns="t.crowns" aria-hidden="true" />
                    <span>{{ t.crowns }}</span>
                  </span>
                </td>
                <td class="px-2 py-3 text-center font-mono" data-col="pct">{{ allTime(t) }}</td>
                <td class="px-2 py-3 text-center" data-col="seasons">{{ t.seasons }}</td>
                <td class="px-2 py-3 text-center" data-col="lastPlaces">{{ t.lastPlaces }}</td>
                <td class="px-2 py-3 pr-5" data-col="hopper">
                  <span v-if="t.hoppered.length" class="flex flex-wrap gap-1.5">
                    <Tag v-for="n in t.hoppered" :key="n" variant="quiet" size="sm"
                      >Season {{ n }}</Tag
                    >
                  </span>
                  <span v-else class="text-muted">–</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </Frame>
    </div>

    <!-- Phones and tablets: rows that open -->
    <div class="lg:hidden">
      <Frame as="div">
        <ol class="m-0 list-none p-0" aria-label="Teams">
          <li
            v-for="(t, i) in rows"
            :key="t.team.id"
            :class="i ? 'border-t-2 border-line' : ''"
            :data-team-row="t.team.id"
          >
            <button
              type="button"
              :aria-expanded="open === t.team.id"
              :aria-controls="`history-team-${t.team.id}`"
              class="focus-ring flex min-h-14 w-full items-center gap-2.5 px-3.5 py-2.5 text-left text-text"
              @click="toggle(t.team.id)"
            >
              <TeamBadge :abbrev="t.team.abbrev" :color="t.team.colors[0]" size="sm" />
              <span class="flex min-w-0 flex-1 flex-wrap items-center gap-x-1.5 gap-y-1">
                <span class="max-w-full truncate font-bold">{{ teamName(t.team) }}</span>
                <CrownBadge :crowns="t.crowns" />
              </span>
              <span class="flex flex-col items-end">
                <span class="font-display text-[19px] leading-none">{{ t.titles }}</span>
                <span class="font-mono text-[10px] font-bold tracking-[0.08em] text-muted"
                  >TITLES</span
                >
              </span>
              <span aria-hidden="true" class="w-3.5 text-center font-display text-xl text-muted"
                >›</span
              >
            </button>
            <div
              v-if="open === t.team.id"
              :id="`history-team-${t.team.id}`"
              class="flex flex-col gap-3 border-t-2 border-dashed border-line bg-raised px-3.5 pt-3.5 pb-4"
              data-test="team-details"
            >
              <dl class="m-0 grid grid-cols-2 gap-x-2.5 gap-y-3">
                <div class="flex flex-col gap-1">
                  <dt class="text-[13px] font-semibold text-muted">All-time W-L</dt>
                  <dd class="m-0 font-mono">{{ allTime(t) }}</dd>
                </div>
                <div class="flex flex-col gap-1">
                  <dt class="text-[13px] font-semibold text-muted">Crowns</dt>
                  <dd class="m-0">{{ t.crowns }}</dd>
                </div>
                <div class="flex flex-col gap-1">
                  <dt class="text-[13px] font-semibold text-muted">Seasons</dt>
                  <dd class="m-0">{{ t.seasons }}</dd>
                </div>
                <div class="flex flex-col gap-1">
                  <dt class="text-[13px] font-semibold text-muted">Last places</dt>
                  <dd class="m-0">{{ t.lastPlaces }}</dd>
                </div>
                <div v-if="t.hoppered.length" class="col-span-2 flex flex-col gap-1">
                  <dt class="text-[13px] font-semibold text-muted">Hopper</dt>
                  <dd class="m-0 flex flex-wrap gap-1.5">
                    <Tag v-for="n in t.hoppered" :key="n" variant="quiet" size="sm"
                      >Season {{ n }}</Tag
                    >
                  </dd>
                </div>
              </dl>
              <RouterLink
                :to="{ name: 'team', params: { id: t.team.id } }"
                class="focus-ring self-start font-bold text-link no-underline"
                >Team page →</RouterLink
              >
            </div>
          </li>
        </ol>
      </Frame>
    </div>
  </div>
</template>
