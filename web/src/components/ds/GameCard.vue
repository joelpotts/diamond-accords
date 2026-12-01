<script setup lang="ts">
import type { Component } from 'vue'
import Frame from './Frame.vue'
import TeamBadge from './TeamBadge.vue'

defineOptions({ name: 'DsGameCard' })

// One game as the design's Game card (FigCraft: Game card): the framed
// card, the status bar on raised (the `status` slot: a Tag, the inning),
// then a row per team: badge, full name and score, the leading or winning
// team in bold text and the other muted. What follows is the page's own:
// the default slot (a live game's situation) and the `footer` slot (the
// play-by-play, or the box-score and replay links). `size` is the Live
// card (lg: 40px scores) or the Schedule card (md: 34px). Attributes (to,
// aria-label, data-*) go to the frame, so `as` can make the card a link.
withDefaults(
  defineProps<{
    as?: string | Component
    teams: readonly {
      key: string
      abbrev: string
      color?: string
      name: string
      score: number
      leading: boolean
    }[]
    showScore?: boolean
    highlight?: boolean
    size?: 'lg' | 'md'
  }>(),
  { as: 'article', showScore: true, highlight: false, size: 'lg' },
)
</script>

<template>
  <Frame :as="as" :highlight="highlight" fill-class="flex flex-col">
    <div
      :class="[
        'flex items-center justify-between gap-3 border-b-2 border-line bg-raised pr-5 pl-6',
        size === 'lg' ? 'py-3.5' : 'py-3',
      ]"
    >
      <div class="flex items-center gap-3"><slot name="status" /></div>
    </div>

    <div :class="['flex flex-col px-6', size === 'lg' ? 'gap-3.5 py-[22px]' : 'gap-3 py-[18px]']">
      <div
        v-for="t in teams"
        :key="t.key"
        class="flex items-center gap-3.5"
        :data-test="t.key"
        :data-side="t.key"
        :data-leading="t.leading"
      >
        <TeamBadge :abbrev="t.abbrev" :color="t.color" />
        <span
          :class="[
            'min-w-0 flex-1 text-base md:text-lg',
            size === 'lg' ? 'leading-tight' : 'leading-[1.2]',
            t.leading ? 'font-bold text-text' : 'font-medium text-muted',
          ]"
          data-test="team-name"
          >{{ t.name }}</span
        >
        <span
          v-if="showScore"
          :class="[
            'text-right font-display leading-none tabular-nums',
            size === 'lg' ? 'min-w-11 text-[40px]' : 'min-w-10 text-[34px]',
            t.leading ? 'text-text' : 'text-muted',
          ]"
          data-test="score"
          >{{ t.score }}</span
        >
      </div>
    </div>

    <slot />
    <slot name="footer" />
  </Frame>
</template>
