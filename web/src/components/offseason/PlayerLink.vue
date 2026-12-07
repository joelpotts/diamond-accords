<script setup lang="ts">
import { RouterLink } from 'vue-router'
import type { PlayerRef } from '@/types/api'

defineOptions({ name: 'OffseasonPlayerLink' })

// A player's name linking to their page (E23.1).
defineProps<{ player: PlayerRef }>()
</script>

<template>
  <RouterLink
    :to="{ name: 'player', params: { id: player.id } }"
    class="focus-ring font-semibold text-link underline underline-offset-2"
    >{{ player.displayName }}</RouterLink
  >
</template>
