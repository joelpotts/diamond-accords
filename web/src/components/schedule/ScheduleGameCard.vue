<script setup lang="ts">
import { computed } from 'vue'
import type { ScheduleGameDTO } from '@/types/api'
import GameCard from '@/components/ds/GameCard.vue'
import Tag from '@/components/ds/Tag.vue'
import Button from '@/components/ds/Button.vue'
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
      leading: !final.value || a > h,
    },
    {
      key: 'home',
      abbrev: g.home.abbrev,
      name: props.homeName,
      color: props.homeColor,
      score: h,
      leading: !final.value || h > a,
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
</script>

<template>
  <GameCard
    :aria-label="label"
    :data-game="game.gameId"
    :teams="rows"
    :show-score="scored"
    size="md"
  >
    <template #status>
      <Tag v-if="final" variant="final">Final{{ extra ? ` · ${game.innings}` : '' }}</Tag>
      <Tag v-else-if="live" variant="live">Live</Tag>
      <Tag v-else-if="notPlayed" variant="quiet" data-test="not-played">Not played</Tag>
      <Tag v-else variant="quiet">Scheduled</Tag>
    </template>

    <template #footer>
      <div
        v-if="final"
        class="mt-auto flex flex-wrap gap-2.5 border-t-2 border-dashed border-line px-6 pt-3.5 pb-[18px]"
      >
        <Button :to="{ name: 'game', params: { id: game.gameId } }" variant="outline"
          >Box score</Button
        >
        <Button :to="{ name: 'game-replay', params: { id: game.gameId } }" variant="secondary"
          >Replay →</Button
        >
      </div>
      <div
        v-else-if="live"
        class="mt-auto flex gap-2.5 border-t-2 border-dashed border-line px-6 pt-3.5 pb-[18px]"
      >
        <Button :to="{ name: 'game', params: { id: game.gameId } }" data-test="live"
          >Watch live →</Button
        >
      </div>
      <div
        v-else-if="!notPlayed"
        class="mt-auto flex items-center justify-between gap-2.5 border-t-2 border-dashed border-line px-6 pt-3.5 pb-[18px]"
      >
        <div class="flex flex-col gap-0.5">
          <span class="label-mono text-muted">First pitch</span>
          <span class="font-display text-xl text-link" data-test="time">{{ time || '—' }}</span>
        </div>
        <Button :to="{ name: 'game', params: { id: game.gameId } }" variant="outline"
          >Matchup</Button
        >
      </div>
    </template>
  </GameCard>
</template>
