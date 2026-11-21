<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { ScheduleGameDTO } from '@/types/api'
import Frame from '@/components/ds/Frame.vue'
import Tag from '@/components/ds/Tag.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import ActionLink from '@/components/ds/ActionLink.vue'
import { clock } from './scheduleSummary'

defineOptions({ name: 'ScheduleGameCard' })

// One game of a game-day on the Schedule page (redesign): its state tag,
// both teams (badge, full name, score once final) and what to do next: the
// box score and replay of a final, the game page of a live game, or the
// first pitch and the matchup of one still to come. A game that broke is
// "Not played" (its reason is admin-only). Names and colours come from GET
// /teams as plain strings, so a refetch of the list doesn't redraw cards.
const props = defineProps<{
  game: ScheduleGameDTO
  awayName: string
  homeName: string
  awayColor?: string
  homeColor?: string
}>()

const final = computed(() => props.game.status === 'final')
const live = computed(() => props.game.status === 'in_progress')
const notPlayed = computed(() => props.game.status === 'failed' || props.game.status === 'aborted')
const extra = computed(() => (props.game.innings ?? 9) > 9)
const scored = computed(
  () =>
    (final.value || live.value) &&
    props.game.awayScore !== undefined &&
    props.game.homeScore !== undefined,
)
const time = computed(() => clock(props.game.scheduledAt))

const rows = computed(() => {
  const g = props.game
  const a = g.awayScore ?? 0
  const h = g.homeScore ?? 0
  return [
    {
      key: 'away',
      abbrev: g.away.abbrev,
      name: props.awayName,
      color: props.awayColor,
      score: a,
      lead: !final.value || a > h,
    },
    {
      key: 'home',
      abbrev: g.home.abbrev,
      name: props.homeName,
      color: props.homeColor,
      score: h,
      lead: !final.value || h > a,
    },
  ]
})

const label = computed(() => {
  const g = props.game
  const at = scored.value
    ? `${props.awayName} ${g.awayScore} at ${props.homeName} ${g.homeScore}`
    : `${props.awayName} at ${props.homeName}`
  if (final.value) return `${at}, final${extra.value ? ` in ${g.innings} innings` : ''}`
  if (live.value) return `${at}, live`
  if (notPlayed.value) return `${at}, not played`
  return time.value ? `${at}, ${time.value}` : at
})

const outlined =
  'focus-ring inline-flex min-h-11 items-center border-2 border-line px-4 text-[15px] font-bold tracking-[0.06em] text-text uppercase no-underline'
</script>

<template>
  <Frame as="article" :aria-label="label" :data-game="game.gameId" fill-class="flex flex-col">
    <div
      class="flex items-center justify-between gap-3 border-b-2 border-line bg-raised py-3 pr-5 pl-6"
    >
      <Tag v-if="final" variant="final">Final{{ extra ? ` · ${game.innings}` : '' }}</Tag>
      <Tag v-else-if="live" variant="live">Live</Tag>
      <Tag v-else-if="notPlayed" variant="quiet" data-test="not-played">Not played</Tag>
      <Tag v-else variant="quiet">Scheduled</Tag>
    </div>

    <div class="flex flex-col gap-3 px-6 py-[18px]">
      <div v-for="r in rows" :key="r.key" class="flex items-center gap-3.5" :data-side="r.key">
        <TeamBadge :abbrev="r.abbrev" :color="r.color" />
        <span
          :class="[
            'min-w-0 flex-1 text-base leading-[1.2] md:text-lg',
            r.lead ? 'font-bold text-text' : 'font-medium text-muted',
          ]"
          data-test="team-name"
          >{{ r.name }}</span
        >
        <span
          v-if="scored"
          :class="[
            'min-w-10 text-right font-display text-[34px] leading-none',
            r.lead ? 'text-text' : 'text-muted',
          ]"
          data-test="score"
          >{{ r.score }}</span
        >
      </div>
    </div>

    <div
      v-if="final"
      class="mt-auto flex flex-wrap gap-2.5 border-t-2 border-dashed border-line px-6 pt-3.5 pb-[18px]"
    >
      <RouterLink :to="{ name: 'game', params: { id: game.gameId } }" :class="outlined"
        >Box score</RouterLink
      >
      <ActionLink
        :to="{ name: 'game-replay', params: { id: game.gameId } }"
        variant="secondary"
        size="sm"
        >Replay →</ActionLink
      >
    </div>
    <div
      v-else-if="live"
      class="mt-auto flex gap-2.5 border-t-2 border-dashed border-line px-6 pt-3.5 pb-[18px]"
    >
      <span class="focus-ring-wrap inline-flex">
        <RouterLink
          :to="{ name: 'game', params: { id: game.gameId } }"
          class="flex min-h-11 items-center cut-md bg-accent px-4 text-[15px] font-bold tracking-[0.06em] text-on-accent uppercase no-underline"
          data-test="live"
          >Watch live →</RouterLink
        >
      </span>
    </div>
    <div
      v-else-if="!notPlayed"
      class="mt-auto flex items-center justify-between gap-2.5 border-t-2 border-dashed border-line px-6 pt-3.5 pb-[18px]"
    >
      <div class="flex flex-col gap-0.5">
        <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted uppercase"
          >First pitch</span
        >
        <span class="font-display text-xl text-link" data-test="time">{{ time || '—' }}</span>
      </div>
      <RouterLink :to="{ name: 'game', params: { id: game.gameId } }" :class="outlined"
        >Matchup</RouterLink
      >
    </div>
  </Frame>
</template>
