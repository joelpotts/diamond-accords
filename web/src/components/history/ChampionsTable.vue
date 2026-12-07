<script setup lang="ts">
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import CrownBadge from '@/components/ds/CrownBadge.vue'
import Tag from '@/components/ds/Tag.vue'
import { teamName } from '@/offseason/copy'
import type { HistorySeasonDTO } from '@/types/api'
import { record } from './historySort'

defineOptions({ name: 'ChampionsTable' })

// The History page's Champions (E23.2): one row per audited season, newest
// first: the champion (with its crowns after the close), the runner-up and
// last place, the sky the champion chose, and a Hopper tag naming the team
// that season's Reveal Hoppered. A table on large screens, a card per
// season on phones. Team names link to the team in that season.
defineProps<{ seasons: HistorySeasonDTO[] }>()

const label = (s: HistorySeasonDTO) => (s.number ? `Season ${s.number}` : s.name)
const places = (s: HistorySeasonDTO) =>
  [
    { key: 'champion', label: 'Champion', p: s.champion },
    { key: 'runner-up', label: 'Runner-up', p: s.runnerUp },
    { key: 'last', label: 'Last place', p: s.last },
  ] as const
</script>

<template>
  <div>
    <!-- Large screens: the table -->
    <div class="hidden lg:block">
      <Frame as="div" shadow="panel">
        <div class="overflow-x-auto">
          <table
            class="w-full min-w-[1000px] table-fixed border-collapse"
            data-test="champions-table"
          >
            <caption class="sr-only">
              Champions by season, newest first
            </caption>
            <colgroup>
              <col class="w-[130px]" />
              <col />
              <col />
              <col />
              <col class="w-[200px]" />
            </colgroup>
            <thead>
              <tr class="bg-raised text-left text-sm font-bold">
                <th scope="col" class="py-3 pl-5">Season</th>
                <th scope="col" class="px-2 py-3">Champion</th>
                <th scope="col" class="px-2 py-3">Runner-up</th>
                <th scope="col" class="px-2 py-3">Last place</th>
                <th scope="col" class="px-2 py-3 pr-5">Sky</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="s in seasons"
                :key="s.id"
                class="border-t-2 border-line align-middle"
                :data-season="s.id"
              >
                <th
                  scope="row"
                  class="py-3 pl-5 text-left font-display text-lg font-normal whitespace-nowrap"
                >
                  {{ label(s) }}
                </th>
                <td v-for="pl in places(s)" :key="pl.key" class="px-2 py-3" :data-col="pl.key">
                  <span class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                    <TeamBadge :abbrev="pl.p.team.abbrev" :color="pl.p.team.colors[0]" size="sm" />
                    <RouterLink
                      :to="{ name: 'team', params: { id: pl.p.team.id }, query: { season: s.id } }"
                      class="focus-ring font-bold text-text no-underline hover:underline"
                      >{{ teamName(pl.p.team) }}</RouterLink
                    >
                    <span class="font-mono text-sm text-muted">{{ record(pl.p.w, pl.p.l) }}</span>
                    <CrownBadge v-if="pl.key === 'champion'" :crowns="s.championCrowns" />
                    <Tag
                      v-if="pl.key === 'champion' && s.hopper"
                      variant="next"
                      size="sm"
                      data-test="hopper-tag"
                      >Hopper: {{ teamName(s.hopper.team) }}</Tag
                    >
                  </span>
                </td>
                <td class="px-2 py-3 pr-5" data-col="sky">
                  <span v-if="s.sky" class="inline-flex items-center gap-2">
                    <span
                      class="inline-block size-3.5 border border-line"
                      :style="{ backgroundColor: s.sky.color }"
                      aria-hidden="true"
                    />
                    {{ s.sky.name }}
                  </span>
                  <span v-else class="text-muted">–</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </Frame>
    </div>

    <!-- Phones and tablets: a card per season -->
    <ol class="m-0 flex list-none flex-col gap-4 p-0 lg:hidden" aria-label="Champions by season">
      <li v-for="s in seasons" :key="s.id" :data-season-card="s.id">
        <Frame as="article" fill-class="flex flex-col gap-2.5 p-4">
          <h3 class="m-0 font-display text-xl font-normal">{{ label(s) }}</h3>
          <dl class="m-0 flex flex-col gap-2">
            <div v-for="pl in places(s)" :key="pl.key" class="flex flex-col gap-0.5">
              <dt class="label-mono text-muted">{{ pl.label }}</dt>
              <dd class="m-0 flex flex-wrap items-center gap-x-2 gap-y-1">
                <TeamBadge :abbrev="pl.p.team.abbrev" :color="pl.p.team.colors[0]" size="sm" />
                <RouterLink
                  :to="{ name: 'team', params: { id: pl.p.team.id }, query: { season: s.id } }"
                  class="focus-ring font-bold text-text no-underline hover:underline"
                  >{{ teamName(pl.p.team) }}</RouterLink
                >
                <span class="font-mono text-sm text-muted">{{ record(pl.p.w, pl.p.l) }}</span>
                <CrownBadge v-if="pl.key === 'champion'" :crowns="s.championCrowns" />
              </dd>
            </div>
          </dl>
          <p v-if="s.sky" class="m-0 inline-flex items-center gap-2 text-[15px]">
            <span
              class="inline-block size-3.5 border border-line"
              :style="{ backgroundColor: s.sky.color }"
              aria-hidden="true"
            />
            Sky: {{ s.sky.name }}
          </p>
          <Tag v-if="s.hopper" variant="next" size="sm" class="self-start" data-test="hopper-tag"
            >Hopper: {{ teamName(s.hopper.team) }}</Tag
          >
        </Frame>
      </li>
    </ol>
  </div>
</template>
