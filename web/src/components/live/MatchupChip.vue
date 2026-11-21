<script setup lang="ts">
import TeamBadge from '@/components/ds/TeamBadge.vue'

defineOptions({ name: 'MatchupChip' })

// One matchup of the next game-day in the Live page's next-up banner
// (FigCraft: Matchup chip): away badge "at" home badge, then the first
// pitch. Screen readers get it as one sentence. A plain rectangle on
// raised, so a plain border.
defineProps<{
  away: { abbrev: string; colors: readonly string[] }
  home: { abbrev: string; colors: readonly string[] }
  time: string
}>()
</script>

<template>
  <div class="flex h-full flex-col gap-2 border-2 border-line bg-raised p-3">
    <span class="sr-only">{{ away.abbrev }} at {{ home.abbrev }}, {{ time }}</span>
    <span class="flex flex-wrap items-center gap-2" aria-hidden="true">
      <TeamBadge :abbrev="away.abbrev" :color="away.colors[0]" size="sm" />
      <span class="text-sm font-bold text-muted">at</span>
      <TeamBadge :abbrev="home.abbrev" :color="home.colors[0]" size="sm" />
    </span>
    <span class="text-sm font-medium text-muted tabular-nums" aria-hidden="true">{{ time }}</span>
  </div>
</template>
