<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { PlayerDetailDTO } from '@/types/api'
import Frame from '@/components/ds/Frame.vue'
import StatTile from '@/components/ds/StatTile.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import { readableTextColor } from '@/utils/color'
import { handsLine } from '@/components/team/teamSummary'
import { keyStats, positionName, positionsLine } from './playerSummary'

defineOptions({ name: 'PlayerHero' })

// The Player page's header panel (redesign): the main position and Overall
// on the team's colour (TeamRef.colors, generated per team), the name as
// the page's H1, the team (to its page), positions and hands, then four
// tiles of the season at a glance (a pitcher's or a batter's).
const props = defineProps<{ player: PlayerDetailDTO; season?: string }>()

const pos = computed(() => props.player.positions[0] ?? '')
const color = computed(() => props.player.team?.colors[0])
const ink = computed(() => (color.value ? readableTextColor(color.value) : undefined))
const slab = computed(() =>
  color.value ? { backgroundColor: color.value, color: ink.value } : undefined,
)
// the Overall box inverts the slab: the slab's ink as its fill
const ovr = computed(() =>
  color.value ? { backgroundColor: ink.value, color: color.value } : undefined,
)
const tiles = computed(() => keyStats(props.player))
</script>

<template>
  <Frame
    as="section"
    shadow="panel"
    aria-labelledby="player-name"
    data-test="player-bio"
    fill-class="flex flex-wrap items-stretch gap-[18px] p-4 md:gap-7 md:p-6"
  >
    <div
      :class="[
        'flex w-full cut flex-wrap items-center justify-between gap-3 px-4 py-3.5 md:w-[170px] md:flex-col md:flex-nowrap md:items-start md:justify-center md:gap-2.5 md:p-[18px]',
        { 'bg-raised text-text': !color },
      ]"
      :style="slab"
      data-test="player-slab"
    >
      <span class="flex items-center gap-4 md:flex-col md:items-start md:gap-2.5">
        <span class="font-mono text-[11px] font-bold tracking-[0.14em] uppercase opacity-85">{{
          positionName(pos)
        }}</span>
        <span class="font-display text-[48px] leading-[0.95] md:text-[64px]">{{ pos }}</span>
      </span>
      <span
        :class="[
          'flex cut-sm flex-col items-center gap-0.5 px-3 py-1.5',
          { 'bg-text text-surface': !color },
        ]"
        :style="ovr"
        role="img"
        :aria-label="`Overall ${player.ratings.overall}`"
      >
        <span class="font-mono text-[11px] font-bold tracking-[0.12em]">OVR</span>
        <span class="font-display text-[28px] leading-none">{{ player.ratings.overall }}</span>
      </span>
    </div>

    <div class="flex min-w-0 flex-[1_1_320px] flex-col justify-center gap-3.5">
      <h1
        id="player-name"
        class="m-0 font-display text-[30px] leading-[1.05] font-normal [text-shadow:3px_3px_0_var(--shadow-ink)] md:text-[44px] md:[text-shadow:4px_4px_0_var(--shadow-ink)]"
      >
        {{ player.displayName }}
      </h1>
      <div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-base font-semibold text-muted">
        <RouterLink
          v-if="player.team"
          :to="{ name: 'team', params: { id: player.team.id }, query: season ? { season } : {} }"
          class="focus-ring inline-flex items-center gap-2.5 font-bold text-text no-underline"
          data-test="team-link"
        >
          <TeamBadge :abbrev="player.team.abbrev" :color="player.team.colors[0]" size="sm" ring />
          {{ player.team.city }} {{ player.team.name }}
        </RouterLink>
        <span data-test="positions">{{ positionsLine(player.positions) }}</span>
        <span data-test="bats-throws">{{ handsLine(player) }}</span>
      </div>
    </div>

    <dl
      class="m-0 grid flex-[1_1_100%] grid-cols-2 gap-2.5 self-center md:flex-[0_1_360px]"
      data-test="player-key"
    >
      <StatTile
        v-for="k in tiles"
        :key="k.label"
        :label="k.label"
        :value="k.value"
        variant="highlight-lg"
      />
    </dl>
  </Frame>
</template>
