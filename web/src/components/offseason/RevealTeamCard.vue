<script setup lang="ts">
import Frame from '@/components/ds/Frame.vue'
import type { RevealTeamDTO } from '@/types/api'
import RevealEntryBody from './RevealEntryBody.vue'
import TeamLine from './TeamLine.vue'

defineOptions({ name: 'RevealTeamCard' })

// One team in Sunday's Reveal (E23.1): its rank and name, then what it got
// (RevealEntryBody). A team the Hopper takes gets no item.
defineProps<{ entry: RevealTeamDTO }>()
</script>

<template>
  <Frame
    as="article"
    :highlight="entry.rank === 1"
    fill-class="flex flex-col gap-4 p-4"
    :data-reveal="entry.team.id"
  >
    <div class="flex items-center gap-3">
      <span class="font-mono text-lg font-bold">#{{ entry.rank }}</span>
      <TeamLine :team="entry.team" size="md" />
    </div>

    <RevealEntryBody
      :item="entry.item"
      :settlement="entry.settlement"
      :gear="entry.gear"
      :team-ability="entry.teamAbility"
      :skips-item="!entry.item"
    />
  </Frame>
</template>
