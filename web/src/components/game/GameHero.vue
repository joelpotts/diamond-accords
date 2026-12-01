<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import Tag from '@/components/ds/Tag.vue'
import Button from '@/components/ds/Button.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import MonoTag from '@/components/ds/MonoTag.vue'
import GameLineScore from './GameLineScore.vue'
import GameSituation from './GameSituation.vue'
import type { Decision, Side } from './gameSummary'
import type { LineScoreModel } from '@/game/lineScore'
import type { Situation } from '@/types/game'
import type { TeamRef } from '@/types/api'

defineOptions({ name: 'GameHero' })

// The Game page's header panel (redesign): the status bar (the status tag,
// the game-day, Watch replay once it's over), each team (badge, name,
// home or away, score; the winner or leader in text, the other muted), then
// the decisions (final) or the situation (live: inning, count, outs,
// bases), and the line score. The h1 reads the whole matchup.
const props = defineProps<{
  gameId: string
  away?: TeamRef
  home?: TeamRef
  phase: 'pregame' | 'live' | 'final'
  status: string
  gameDay?: number | null
  score: { away: number; home: number }
  situation?: Situation | null
  decisions: readonly Decision[]
  lineScore: LineScoreModel
  /** a stopped game has no replay */
  replay: boolean
  heading: string
}>()

const name = (t?: TeamRef, side?: Side) => (t ? `${t.city} ${t.name}` : (side ?? '').toUpperCase())
const teams = computed(() =>
  (['away', 'home'] as const).map((side) => {
    const t = props[side]
    const other = side === 'away' ? 'home' : 'away'
    const ahead = props.score[side] > props.score[other]
    const tied = props.score[side] === props.score[other]
    return {
      side,
      team: t,
      abbrev: t?.abbrev ?? side.toUpperCase(),
      name: name(t, side),
      // pregame and ties: both teams in text
      lead: props.phase === 'pregame' || tied || ahead,
      score: props.score[side],
    }
  }),
)
const tag = computed(() =>
  props.phase === 'final' ? 'final' : props.phase === 'live' ? 'live' : 'next',
)
</script>

<template>
  <Frame as="section" aria-labelledby="game-heading" data-test="game-hero">
    <h1 id="game-heading" class="sr-only">{{ heading }}</h1>
    <div
      class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5 border-b-2 border-line bg-raised px-3.5 py-3 md:px-6 md:py-3.5"
    >
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <Tag :variant="status.startsWith('Stopped') ? 'quiet' : tag" data-test="status">{{
          status
        }}</Tag>
        <span
          v-if="gameDay"
          class="font-mono text-[11px] font-bold tracking-[0.1em] text-muted uppercase"
          data-test="game-day"
          >Game-day {{ gameDay }}</span
        >
      </div>
      <Button
        v-if="phase === 'final' && replay"
        :to="{ name: 'game-replay', params: { id: gameId } }"
        data-test="replay-link"
        >Watch replay</Button
      >
    </div>

    <div class="flex flex-wrap items-center gap-[18px] p-3.5 md:gap-x-10 md:gap-y-6 md:p-6">
      <div class="flex min-w-0 flex-[1_1_340px] flex-col gap-3.5">
        <div
          v-for="t in teams"
          :key="t.side"
          class="flex items-center gap-3.5"
          :data-side="t.side"
          :data-leading="t.lead"
        >
          <span class="flex md:hidden"
            ><TeamBadge :abbrev="t.abbrev" :color="t.team?.colors[0]" size="sm" ring
          /></span>
          <span class="hidden md:flex"
            ><TeamBadge :abbrev="t.abbrev" :color="t.team?.colors[0]" size="md" ring
          /></span>
          <div class="flex min-w-0 flex-1 flex-col gap-0.5">
            <RouterLink
              v-if="t.team"
              :to="`/teams/${t.team.id}`"
              :class="[
                'focus-ring self-start text-[17px] leading-[1.2] no-underline md:text-xl',
                t.lead ? 'font-bold text-text' : 'font-semibold text-muted',
              ]"
              data-test="team-name"
              >{{ t.name }}</RouterLink
            >
            <span v-else class="text-[17px] font-bold md:text-xl">{{ t.name }}</span>
            <span class="text-[13px] font-semibold text-muted">{{
              t.side === 'away' ? 'Away' : 'Home'
            }}</span>
          </div>
          <span
            v-if="phase !== 'pregame'"
            :class="[
              'font-display text-[44px] leading-none tabular-nums md:text-[60px]',
              t.lead ? 'text-text [text-shadow:4px_4px_0_var(--shadow-ink)]' : 'text-muted',
            ]"
            data-test="score"
            >{{ t.score }}</span
          >
        </div>
      </div>

      <dl
        v-if="phase === 'final' && decisions.length"
        class="m-0 flex flex-[1_1_100%] flex-col gap-2.5 border-2 border-line bg-raised px-4 py-3.5 md:flex-[0_1_400px]"
        data-test="decisions"
      >
        <div v-for="d in decisions" :key="d.tag" class="flex items-baseline gap-2.5">
          <dt class="flex">
            <MonoTag
              :variant="d.tag === 'W' ? 'fill' : 'outline'"
              :tone="d.tag === 'W' ? 'accent-2' : 'muted'"
              class="min-w-9 text-center"
              >{{ d.tag }}</MonoTag
            >
          </dt>
          <dd class="m-0 text-[15px] leading-[1.35] font-semibold">{{ d.text }}</dd>
        </div>
      </dl>

      <GameSituation
        v-else-if="phase === 'live' && situation"
        :situation="situation"
        class="flex-[1_1_100%] md:flex-[0_1_auto]"
      />
    </div>

    <div v-if="phase !== 'pregame'" class="px-3 pb-4 md:px-6 md:pb-[22px]">
      <GameLineScore
        :model="lineScore"
        :away="{ abbrev: teams[0]!.abbrev, name: teams[0]!.name }"
        :home="{ abbrev: teams[1]!.abbrev, name: teams[1]!.name }"
        :current="situation ? { inning: situation.inning, half: situation.half } : undefined"
        :final="phase === 'final'"
      />
    </div>
  </Frame>
</template>
