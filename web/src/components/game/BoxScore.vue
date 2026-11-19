<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { BoxScoreDTO, TeamBoxDTO } from '@/types/api'

// The box score (E7.6): per team, batting with notes, the pitcher's line,
// and fielding notes. Data from GET /games/{id}/boxscore (the parent
// refreshes it while the game is live).
const props = defineProps<{ box?: BoxScoreDTO; loading?: boolean; replay?: boolean }>()

const teams = computed(() => (props.box ? [props.box.teams.away, props.box.teams.home] : []))

/** "2B: Rivera, Soto 2" notes from the batting lines. */
function notes(t: TeamBoxDTO): { label: string; text: string }[] {
  const list = (pick: (l: TeamBoxDTO['batting'][number]) => number) =>
    t.batting
      .filter((l) => pick(l) > 0)
      .map((l) => (pick(l) > 1 ? `${l.player.lastName} ${pick(l)}` : l.player.lastName))
      .join(', ')
  return [
    { label: '2B', text: list((l) => l.d2b) },
    { label: '3B', text: list((l) => l.d3b) },
    { label: 'HR', text: list((l) => l.hr) },
    { label: 'SB', text: list((l) => l.sb) },
  ].filter((n) => n.text)
}

function fieldingNotes(t: TeamBoxDTO): { label: string; text: string }[] {
  const list = (pick: (l: TeamBoxDTO['fielding'][number]) => number) =>
    t.fielding
      .filter((l) => pick(l) > 0)
      .map((l) => (pick(l) > 1 ? `${l.player.lastName} ${pick(l)}` : l.player.lastName))
      .join(', ')
  return [
    { label: 'E', text: list((l) => l.e) },
    { label: 'DP', text: list((l) => l.dp) },
  ].filter((n) => n.text)
}

const th = 'px-2 py-1 text-right font-medium whitespace-nowrap'
const td = 'px-2 py-1 text-right tabular-nums whitespace-nowrap'
</script>

<template>
  <div class="space-y-6" data-test="box-score">
    <p v-if="loading && !box" class="text-sm text-slate-500">Loading the box score…</p>
    <p v-if="replay" class="text-xs text-slate-500" data-test="final-box-label">
      {{
        box?.partial
          ? 'Box score so far, not at the replay position.'
          : 'Final box score: the whole game, not the replay position.'
      }}
    </p>
    <p v-else-if="box?.partial" class="text-xs text-slate-500">
      In progress: updated at the end of each half-inning.
    </p>
    <section
      v-for="t in teams"
      :key="t.team.id"
      class="space-y-2"
      :data-test="`box-${t.team.abbrev}`"
    >
      <h3 class="font-semibold">{{ t.team.city }} {{ t.team.name }}</h3>
      <div class="overflow-x-auto">
        <table class="w-full border-collapse text-sm">
          <caption class="sr-only">
            {{
              t.team.abbrev
            }}
            batting
          </caption>
          <thead>
            <tr class="border-b border-slate-200 text-xs text-slate-500 dark:border-slate-700">
              <th
                scope="col"
                class="sticky left-0 bg-white px-2 py-1 text-left font-medium dark:bg-slate-900"
              >
                Batter
              </th>
              <th scope="col" :class="th">AB</th>
              <th scope="col" :class="th">R</th>
              <th scope="col" :class="th">H</th>
              <th scope="col" :class="th">RBI</th>
              <th scope="col" :class="th">BB</th>
              <th scope="col" :class="th">SO</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="l in t.batting"
              :key="l.player.id"
              class="border-b border-slate-100 dark:border-slate-800"
            >
              <th
                scope="row"
                class="sticky left-0 bg-white px-2 py-1 text-left font-normal whitespace-nowrap dark:bg-slate-900"
              >
                <RouterLink
                  :to="{ name: 'player', params: { id: l.player.id } }"
                  class="underline-offset-2 hover:underline"
                  >{{ l.player.displayName }}</RouterLink
                >
                <span class="ml-1 text-xs text-slate-500">{{ l.pos }}</span>
              </th>
              <td :class="td">{{ l.ab }}</td>
              <td :class="td">{{ l.r }}</td>
              <td :class="td">{{ l.h }}</td>
              <td :class="td">{{ l.rbi }}</td>
              <td :class="td">{{ l.bb }}</td>
              <td :class="td">{{ l.so }}</td>
            </tr>
          </tbody>
          <tfoot>
            <tr class="font-semibold">
              <th scope="row" class="sticky left-0 bg-white px-2 py-1 text-left dark:bg-slate-900">
                Totals
              </th>
              <td :class="td">{{ t.totals.ab }}</td>
              <td :class="td">{{ t.totals.r }}</td>
              <td :class="td">{{ t.totals.h }}</td>
              <td :class="td">{{ t.totals.rbi }}</td>
              <td :class="td">{{ t.totals.bb }}</td>
              <td :class="td">{{ t.totals.so }}</td>
            </tr>
          </tfoot>
        </table>
      </div>
      <p v-for="n in notes(t)" :key="n.label" class="text-xs" data-test="note">
        <span class="font-semibold">{{ n.label }}:</span> {{ n.text }}
      </p>

      <div class="overflow-x-auto">
        <table class="w-full border-collapse text-sm">
          <caption class="sr-only">
            {{
              t.team.abbrev
            }}
            pitching
          </caption>
          <thead>
            <tr class="border-b border-slate-200 text-xs text-slate-500 dark:border-slate-700">
              <th
                scope="col"
                class="sticky left-0 bg-white px-2 py-1 text-left font-medium dark:bg-slate-900"
              >
                Pitcher
              </th>
              <th scope="col" :class="th">IP</th>
              <th scope="col" :class="th">H</th>
              <th scope="col" :class="th">R</th>
              <th scope="col" :class="th">ER</th>
              <th scope="col" :class="th">BB</th>
              <th scope="col" :class="th">SO</th>
              <th scope="col" :class="th">HR</th>
              <th scope="col" :class="th">PC-ST</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in t.pitching" :key="p.player.id">
              <th
                scope="row"
                class="sticky left-0 bg-white px-2 py-1 text-left font-normal whitespace-nowrap dark:bg-slate-900"
              >
                <RouterLink
                  :to="{ name: 'player', params: { id: p.player.id } }"
                  class="underline-offset-2 hover:underline"
                  >{{ p.player.displayName }}</RouterLink
                >
                <span v-if="p.decision" class="ml-1 text-xs font-semibold" data-test="decision"
                  >({{ p.decision }})</span
                >
              </th>
              <td :class="td" data-test="ip">{{ p.ip }}</td>
              <td :class="td">{{ p.h }}</td>
              <td :class="td">{{ p.r }}</td>
              <td :class="td">{{ p.er }}</td>
              <td :class="td">{{ p.bb }}</td>
              <td :class="td">{{ p.so }}</td>
              <td :class="td">{{ p.hr }}</td>
              <td :class="td">{{ p.pitches }}-{{ p.strikes }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-for="n in fieldingNotes(t)" :key="n.label" class="text-xs" data-test="note">
        <span class="font-semibold">{{ n.label }}:</span> {{ n.text }}
      </p>
    </section>
  </div>
</template>
