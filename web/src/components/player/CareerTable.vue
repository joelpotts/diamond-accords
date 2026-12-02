<script setup lang="ts">
import { RouterLink } from 'vue-router'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import type { CareerTable } from './careerRows'

defineOptions({ name: 'CareerTable' })

// One of the Player page's career tables (E17.3): a row per season and team
// (the season links to the player's page for it, the team to its page for
// that season) and a "Career" totals row. One table at every width,
// scrolling inside its wrapper on phones.
defineProps<{ table: CareerTable; playerId: string; caption: string }>()
</script>

<template>
  <div class="overflow-x-auto border-2 border-line bg-surface">
    <table
      class="w-full min-w-[720px] border-collapse whitespace-nowrap"
      :data-test="`career-${table.kind}`"
    >
      <caption class="sr-only">
        {{
          caption
        }}
      </caption>
      <thead>
        <tr class="bg-raised">
          <th scope="col" class="py-3 pl-4 text-left align-bottom text-sm font-bold">Season</th>
          <th scope="col" class="px-2 py-3 text-left align-bottom text-sm font-bold">Team</th>
          <th v-for="c in table.cols" :key="c.key" scope="col" class="px-2 py-3 align-bottom">
            <abbr
              :title="c.full"
              class="font-mono text-[11px] font-bold tracking-[0.1em] text-muted no-underline"
              >{{ c.abbr }}</abbr
            >
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="r in table.rows"
          :key="r.key"
          class="h-12 border-t-2 border-raised"
          data-test="career-row"
        >
          <th scope="row" class="pl-4 text-left text-base font-bold">
            <RouterLink
              :to="{ name: 'player', params: { id: playerId }, query: { season: r.season.id } }"
              class="focus-ring text-link no-underline"
              data-test="career-season"
              >{{ r.season.name }}</RouterLink
            >
          </th>
          <td class="px-2">
            <RouterLink
              :to="{ name: 'team', params: { id: r.team.id }, query: { season: r.season.id } }"
              class="focus-ring inline-flex items-center gap-2 font-semibold text-text no-underline"
              data-test="career-team"
            >
              <TeamBadge :abbrev="r.team.abbrev" :color="r.team.colors[0]" size="xs" />
              {{ r.team.city }} {{ r.team.name }}
            </RouterLink>
          </td>
          <td
            v-for="c in table.cols"
            :key="c.key"
            :class="[
              'px-2 text-center',
              c.rate ? 'font-display text-base' : 'text-base font-semibold',
            ]"
            :data-col="c.key"
          >
            {{ r.cells[c.key] }}
          </td>
        </tr>
        <tr
          v-if="table.total"
          class="h-12 border-t-2 border-line bg-raised"
          data-test="career-total"
        >
          <th scope="row" colspan="2" class="pl-4 text-left text-base font-bold">Career</th>
          <td
            v-for="c in table.cols"
            :key="c.key"
            :class="[
              'px-2 text-center',
              c.rate ? 'font-display text-base' : 'text-base font-semibold',
            ]"
            :data-col="c.key"
          >
            {{ table.total[c.key] }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
