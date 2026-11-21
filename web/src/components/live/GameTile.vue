<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import Tag from '@/components/ds/Tag.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import OutsPips from '@/components/ds/OutsPips.vue'
import BasesDiamond from '@/components/ds/BasesDiamond.vue'
import Button from '@/components/ds/Button.vue'
import { useTile } from '@/stores/liveBoard'
import { useHighlight } from '@/composables/useHighlight'
import { useTeamNames } from '@/composables/useTeamNames'
import { ordinal } from '@/utils/format'

defineOptions({ name: 'GameTile' })

// One game on the Live page, as the design's game card: the status bar
// (tag and inning), both teams with the leader in full colour, the count,
// outs and bases, the batter and pitcher, and the latest play-by-play line.
// Every part keeps a fixed height while the game is live, so updates
// replace text without the card (or its grid row) changing size. It takes only the id and reads its own entry, so an event
// re-renders this card and no other (plan §15.3). A big play frames it in
// accent-2 for 3 s; nothing moves.
const props = defineProps<{ gameId: string }>()
const tile = useTile(() => props.gameId)
const highlighted = useHighlight(() => tile.value?.lastBigPlaySeq)
const { name } = useTeamNames()

const live = computed(() => tile.value?.status === 'live')
const final = computed(() => tile.value?.status === 'final')

const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })
/** "Top 7th" while live, "10th inn." for a final in extras, the start time before */
const inning = computed(() => {
  const t = tile.value
  if (!t) return ''
  if (live.value) return `${t.s.half === 'T' ? 'Top' : 'Bot'} ${ordinal(t.s.inn)}`
  if (final.value) return t.s.inn > 9 ? `${ordinal(t.s.inn)} inn.` : ''
  return t.scheduledAt && !Number.isNaN(Date.parse(t.scheduledAt))
    ? clock.format(new Date(t.scheduledAt))
    : ''
})

// Each name is its own string computed, so the team list arriving (or
// refetching unchanged) re-renders no card whose names didn't change.
const awayName = computed(() => name(tile.value?.away?.id, tile.value?.away?.abbrev ?? 'AWAY'))
const homeName = computed(() => name(tile.value?.home?.id, tile.value?.home?.abbrev ?? 'HOME'))

const teams = computed(() => {
  const t = tile.value
  if (!t) return []
  const [a, h] = t.s.score
  return [
    { side: 'away', info: t.away, fallback: 'AWAY', full: awayName.value, score: a, other: h },
    { side: 'home', info: t.home, fallback: 'HOME', full: homeName.value, score: h, other: a },
  ].map((x) => ({
    side: x.side,
    abbrev: x.info?.abbrev ?? x.fallback,
    color: x.info?.colors[0],
    name: x.full,
    score: x.score,
    // the leader (both, when level) in full colour; the trailing team muted
    leading: x.score >= x.other,
  }))
})

/** the latest narration line (its first line only: a colour line may follow) */
const latest = computed(() => {
  const lines = tile.value?.lines ?? []
  return lines[lines.length - 1]?.txt.split('\n')[0] ?? ''
})

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
const countLabel = computed(() =>
  tile.value ? `${plural(tile.value.s.b, 'ball')}, ${plural(tile.value.s.st, 'strike')}` : '',
)

const accessibleName = computed(() => {
  const [away, home] = teams.value
  if (!away || !home) return 'Open game'
  const where = live.value ? inning.value.toLowerCase() : final.value ? 'final' : 'not started'
  return `${away.name} ${away.score}, ${home.name} ${home.score}, ${where}. Open game`
})
</script>

<template>
  <Frame
    v-if="tile"
    :as="RouterLink"
    :to="{ name: 'game', params: { id: gameId } }"
    :aria-label="accessibleName"
    :data-game="gameId"
    :data-status="tile.status"
    :data-highlight="highlighted"
    :highlight="highlighted"
    fill-class="flex flex-col"
  >
    <!-- Status bar -->
    <div
      class="flex items-center justify-between gap-3 border-b-2 border-line bg-raised py-3.5 pr-5 pl-6"
    >
      <div class="flex items-center gap-3">
        <Tag :variant="live ? 'live' : final ? 'final' : 'next'" data-test="status-tag">{{
          live ? 'Live' : final ? 'Final' : 'Up next'
        }}</Tag>
        <span v-if="inning" class="font-display text-[17px]" data-test="inning">{{ inning }}</span>
      </div>
    </div>

    <!-- Teams -->
    <div class="flex flex-col gap-3.5 px-6 py-[22px]">
      <div
        v-for="t in teams"
        :key="t.side"
        class="flex items-center gap-3.5"
        :data-test="t.side"
        :data-leading="t.leading"
      >
        <TeamBadge :abbrev="t.abbrev" :color="t.color" />
        <span
          :class="[
            'min-w-0 flex-1 text-base leading-tight md:text-lg',
            t.leading ? 'font-bold text-text' : 'font-medium text-muted',
          ]"
          >{{ t.name }}</span
        >
        <span
          v-if="tile.status !== 'scheduled'"
          :class="[
            'min-w-11 text-right font-display text-[40px] leading-none tabular-nums',
            t.leading ? 'text-text' : 'text-muted',
          ]"
          data-test="score"
          >{{ t.score }}</span
        >
      </div>
    </div>

    <template v-if="live">
      <!-- Count, outs, bases -->
      <div
        class="mx-6 grid grid-cols-3 gap-3 border-y-2 border-dashed border-line py-4"
        data-test="situation"
      >
        <div class="flex flex-col gap-2">
          <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted">COUNT</span>
          <span
            role="img"
            :aria-label="countLabel"
            class="font-display text-[26px] leading-none"
            data-test="count"
            >{{ tile.s.b }}-{{ tile.s.st }}</span
          >
        </div>
        <div class="flex flex-col gap-2">
          <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted">OUTS</span>
          <OutsPips :outs="tile.s.o" />
        </div>
        <div class="flex flex-col items-start gap-1.5">
          <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted">BASES</span>
          <BasesDiamond
            :first="!!tile.s.bases[0]"
            :second="!!tile.s.bases[1]"
            :third="!!tile.s.bases[2]"
          />
        </div>
      </div>

      <!-- Batter and pitcher: one line each, and the pitch-count line keeps
           its space, so a new batter never changes the card's height -->
      <div class="grid grid-cols-2 gap-4 px-6 py-4" data-test="matchup">
        <div class="flex min-w-0 flex-col gap-1">
          <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted">AT BAT</span>
          <span class="truncate text-[17px] leading-tight font-bold" :title="tile.s.bat">{{
            tile.s.bat || '–'
          }}</span>
        </div>
        <div class="flex min-w-0 flex-col gap-1">
          <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-muted">PITCHING</span>
          <span class="truncate text-[17px] leading-tight font-bold" :title="tile.s.pit">{{
            tile.s.pit || '–'
          }}</span>
          <span class="h-5 text-sm font-medium text-muted" data-test="pitches">{{
            tile.s.pc ? `${tile.s.pc} pitches` : ''
          }}</span>
        </div>
      </div>
    </template>

    <!-- Play-by-play: the latest line only, in a box that is always three
         lines tall (a longer line is cut with an ellipsis), so new plays
         replace the text without the card growing or shrinking -->
    <div
      v-if="tile.status !== 'scheduled'"
      class="mt-auto flex flex-col gap-2 border-t-2 border-line bg-raised px-6 pt-[18px] pb-[22px]"
      data-test="lines"
    >
      <span class="font-mono text-[11px] font-bold tracking-[0.12em] text-link">PLAY-BY-PLAY</span>
      <p
        class="m-0 line-clamp-3 h-[4.125em] text-[17px] leading-snug font-semibold text-text"
        :title="latest"
        data-test="latest-play"
      >
        {{ latest }}
      </p>
      <Button
        v-if="final"
        as="span"
        variant="secondary"
        size="sm"
        class="mt-2.5 self-start"
        data-test="box-score"
        >Box score / Replay →</Button
      >
    </div>
  </Frame>
</template>
