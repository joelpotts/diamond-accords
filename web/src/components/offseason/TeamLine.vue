<script setup lang="ts">
import { RouterLink } from 'vue-router'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import { teamName } from '@/offseason/copy'
import type { TeamRef } from '@/types/api'

defineOptions({ name: 'OffseasonTeamLine' })

// A team on the Offseason page (E23.1): its badge and its name, linking to
// the team page.
withDefaults(defineProps<{ team: TeamRef; size?: 'md' | 'sm' | 'xs' }>(), { size: 'sm' })
</script>

<template>
  <span class="inline-flex min-w-0 items-center gap-2.5">
    <TeamBadge :abbrev="team.abbrev" :color="team.colors[0]" :size="size" />
    <RouterLink
      :to="{ name: 'team', params: { id: team.id } }"
      class="focus-ring min-w-0 font-bold text-text no-underline hover:underline"
      >{{ teamName(team) }}</RouterLink
    >
  </span>
</template>
