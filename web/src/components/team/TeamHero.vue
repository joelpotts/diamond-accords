<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { TeamDetailDTO } from '@/types/api'
import Frame from '@/components/ds/Frame.vue'
import StatTile from '@/components/ds/StatTile.vue'
import AbilityTag from '@/components/ds/AbilityTag.vue'
import CrownBadge from '@/components/ds/CrownBadge.vue'
import { teamAbilitySummary } from './teamAbility'
import { readableTextColor } from '@/utils/color'
import { ordinal } from '@/utils/format'
import { divisionShort, signed } from './teamSummary'

defineOptions({ name: 'TeamHero' })

// The Team page's header panel (redesign): the team's code on its own
// colour (TeamRef.colors, generated per team), the name as the page's H1,
// its league and division (to the standings) and home park, then the
// record, division place, streak and run differential. The streak comes
// from the standings, which the page reads; without it a dash. E23.3 adds
// the crowns beside the name, the team's abilities under it, and the
// all-time titles and record as tiles.
const props = defineProps<{ team: TeamDetailDTO; streak?: string }>()

const color = computed(() => props.team.colors[0])
const slab = computed(() =>
  color.value ? { backgroundColor: color.value, color: readableTextColor(color.value) } : undefined,
)
const league = computed(() => props.team.leagueName || props.team.league)
const division = computed(() => props.team.divisionName || props.team.division)
const where = computed(() =>
  division.value && division.value !== league.value
    ? `${league.value} · ${division.value}`
    : league.value,
)
const tiles = computed(() => {
  const t = props.team
  return [
    {
      key: 'record',
      label: 'Win-loss record',
      value: t.record ? `${t.record.w}-${t.record.l}` : '0-0',
    },
    {
      key: 'rank',
      label: division.value ? `In ${divisionShort(division.value)}` : 'In the division',
      value: t.divisionRank ? ordinal(t.divisionRank) : '–',
    },
    { key: 'streak', label: 'Current streak', value: props.streak || '–' },
    {
      key: 'diff',
      label: 'Run differential',
      // sealed until the Audit (E17.1, E17.3): no stats
      value: t.sealed ? 'Sealed' : t.stats ? signed(t.stats.rs - t.stats.ra) : '—',
    },
    // full width on phones: "412-386" doesn't fit half of a 375px screen
    { key: 'titles', label: 'Titles', value: String(t.titles ?? 0), wide: true },
    {
      key: 'all-time',
      label: 'All-time',
      value: t.allTime?.seasons ? `${t.allTime.w}-${t.allTime.l}` : '–',
      wide: true,
    },
  ]
})
</script>

<template>
  <Frame
    as="section"
    shadow="panel"
    aria-labelledby="team-name"
    data-test="team-header"
    fill-class="flex flex-wrap items-stretch gap-4 p-4 md:gap-7 md:p-6"
  >
    <!-- the code on the team's colour: a bar on phones, a block on wider screens -->
    <div
      :class="[
        'flex w-full cut items-center px-4 py-3.5 md:w-[200px] md:flex-col md:items-start md:justify-center md:p-5',
        { 'bg-raised text-text': !color },
      ]"
      :style="slab"
      data-test="team-slab"
    >
      <span class="font-display text-[40px] leading-none md:text-[56px]">{{ team.abbrev }}</span>
    </div>

    <div class="flex min-w-0 flex-[1_1_320px] flex-col justify-center gap-3">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h1
          id="team-name"
          class="m-0 font-display text-[30px] leading-[1.05] font-normal [text-shadow:3px_3px_0_var(--shadow-ink)] md:text-[46px] md:[text-shadow:4px_4px_0_var(--shadow-ink)]"
        >
          {{ team.city }} {{ team.name }}
        </h1>
        <CrownBadge :crowns="team.crowns ?? 0" size="md" />
      </div>
      <div
        v-if="team.teamAbilities.length"
        class="flex flex-wrap items-center gap-2"
        data-test="team-abilities"
      >
        <AbilityTag v-for="a in team.teamAbilities" :key="a.id" :ability="teamAbilitySummary(a)" />
      </div>
      <div class="flex flex-wrap gap-x-4 gap-y-1.5 text-base font-semibold text-muted">
        <RouterLink
          :to="{ name: 'standings', query: { league: league || undefined, season: team.season } }"
          class="focus-ring font-bold text-link no-underline"
          data-test="team-where"
          >{{ where }}</RouterLink
        >
        <span data-test="team-park">Home park: {{ team.park }}</span>
      </div>
    </div>

    <dl
      class="m-0 grid flex-[1_1_100%] grid-cols-2 gap-2.5 self-center md:flex-[0_1_360px]"
      data-test="team-key"
    >
      <StatTile
        v-for="k in tiles"
        :key="k.key"
        :label="k.label"
        :value="k.value"
        variant="highlight"
        :class="{ 'col-span-2 md:col-span-1': 'wide' in k && k.wide }"
        :data-test="`team-${k.key}`"
      />
    </dl>
  </Frame>
</template>
