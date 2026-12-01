<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import type { PairRecordDTO, StandingsRowDTO, TeamRef } from '@/types/api'
import { isWinning, matrix } from './headToHead'

defineOptions({ name: 'HeadToHeadMatrix' })

// The head-to-head matrix (E17.2): each row team's wins and losses against
// each column team this season, plus its total against the other league.
// Static; it scrolls inside its own wrapper with the team column pinned.
// "—" is the team itself; an empty cell, two teams that haven't met (both
// say so to screen readers).
const props = defineProps<{
  /** the shown league's teams, in standings order */
  rows: StandingsRowDTO[]
  /** the other leagues' teams, totalled in one column (none: no column) */
  others: StandingsRowDTO[]
  records: PairRecordDTO[]
}>()

const lines = computed(() => matrix(props.rows, props.others, props.records))
const full = (t: TeamRef) => `${t.city} ${t.name}`
const caption = "Head-to-head: the row team's wins and losses against the column team"
</script>

<template>
  <div class="flex flex-col gap-2">
    <!-- The caption's words, outside the scroll box so phones see all of
    them; screen readers get the caption itself. -->
    <p aria-hidden="true" class="m-0 text-sm font-semibold text-muted">{{ caption }}</p>
    <!-- relative: the sr-only cell text is absolutely positioned, and must
    stay inside the scroll box, not widen the page -->
    <div class="relative overflow-x-auto" data-test="head-to-head">
      <table class="border-collapse text-center text-[15px]">
        <caption class="sr-only">
          {{
            caption
          }}
        </caption>
        <thead>
          <tr class="bg-raised">
            <th scope="col" class="sticky left-0 z-10 bg-raised px-3 py-2 text-left">
              <span class="text-sm font-bold">Team</span>
            </th>
            <th
              v-for="r in rows"
              :key="r.team.id"
              scope="col"
              :abbr="full(r.team)"
              class="min-w-14 px-2 py-2"
              :data-col="r.team.id"
            >
              <abbr
                :title="full(r.team)"
                class="font-mono text-xs font-bold tracking-[0.08em] text-text no-underline"
                >{{ r.team.abbrev }}</abbr
              >
            </th>
            <th
              v-if="others.length"
              scope="col"
              class="min-w-20 px-2 py-2 text-sm font-bold whitespace-nowrap"
            >
              Other league
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="line in lines"
            :key="line.team.id"
            class="border-t-2 border-line"
            :data-row="line.team.id"
          >
            <th scope="row" class="sticky left-0 z-10 bg-surface px-3 py-1.5 text-left font-normal">
              <RouterLink
                :to="{ name: 'team', params: { id: line.team.id } }"
                :aria-label="full(line.team)"
                :title="full(line.team)"
                class="focus-ring inline-flex cursor-pointer"
              >
                <TeamBadge :abbrev="line.team.abbrev" :color="line.team.colors[0]" size="xs" />
              </RouterLink>
            </th>
            <td
              v-for="(cell, i) in line.cells"
              :key="rows[i]!.team.id"
              class="px-2 py-1.5 whitespace-nowrap"
              :data-cell="`${line.team.id}:${rows[i]!.team.id}`"
            >
              <template v-if="cell === 'self'">
                <span class="text-muted" aria-hidden="true">—</span>
                <span class="sr-only">same team</span>
              </template>
              <span v-else-if="cell === null" class="sr-only">has not played</span>
              <span v-else :class="isWinning(cell) ? 'font-bold text-text' : 'text-muted'"
                >{{ cell.w }}-{{ cell.l }}</span
              >
            </td>
            <td
              v-if="others.length"
              class="px-2 py-1.5 whitespace-nowrap"
              :data-cell="`${line.team.id}:other`"
            >
              <span v-if="line.other.w + line.other.l === 0" class="sr-only">has not played</span>
              <span v-else :class="isWinning(line.other) ? 'font-bold text-text' : 'text-muted'"
                >{{ line.other.w }}-{{ line.other.l }}</span
              >
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
