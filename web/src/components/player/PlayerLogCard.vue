<script setup lang="ts">
import { RouterLink } from 'vue-router'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import MonoTag from '@/components/ds/MonoTag.vue'
import type { LogCard } from './playerSummary'

defineOptions({ name: 'PlayerLogCard' })

// One game of the player's log (FigCraft: Game-log card, Player): the
// game-day and result, home (vs) or away (@) and the opponent's badge, the
// line (hits-at-bats, or innings pitched) and the counts under it. A big
// game is framed in accent-2 on raised; a quiet one sits on the ground with
// the line muted. The whole card links to the game. Outlined and cut, so it
// is two layers (the 2px frame and a fill cut 1.17px less); the li draws
// the focus ring.
defineProps<{ card: LogCard; oppColor?: string }>()
</script>

<template>
  <li class="focus-ring-wrap flex" :data-game="card.id" data-test="game-log-row">
    <RouterLink
      :to="{ name: 'game', params: { id: card.id } }"
      :aria-label="card.label"
      :class="[
        'flex flex-auto cut-md p-0.5 text-text no-underline',
        card.great ? 'bg-accent-2' : 'bg-line',
      ]"
    >
      <span
        :class="[
          'flex flex-auto cut-md-in flex-col gap-2 p-2 md:px-3 md:pt-2.5 md:pb-3',
          card.great ? 'bg-raised' : card.dim ? 'bg-bg' : 'bg-surface',
        ]"
      >
        <span class="flex items-center justify-between gap-1.5">
          <span class="font-mono text-[11px] font-bold tracking-[0.08em] text-muted"
            >GD {{ card.day ?? '–' }}</span
          >
          <span
            :class="['font-display text-xs', card.win ? 'text-text' : 'text-muted']"
            data-test="result"
            >{{ card.result }}</span
          >
        </span>
        <span class="flex items-center gap-1.5">
          <span class="text-[13px] font-bold text-muted">{{ card.where }}</span>
          <TeamBadge :abbrev="card.opp" :color="oppColor" size="xs" ring />
        </span>
        <span class="flex flex-col items-start gap-1.5">
          <span
            :class="['font-display text-xl leading-none', card.dim ? 'text-muted' : 'text-text']"
            data-test="line"
            >{{ card.main }}</span
          >
          <span v-if="card.chips.length" class="flex flex-wrap gap-1">
            <MonoTag v-for="c in card.chips" :key="c" variant="chip">{{ c }}</MonoTag>
          </span>
        </span>
      </span>
    </RouterLink>
  </li>
</template>
