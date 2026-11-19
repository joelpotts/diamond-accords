<script setup lang="ts">
import AbilityBadge from './AbilityBadge.vue'
import type { AbilitySummary } from '@/types/abilities'

// A player's abilities, each as a badge with its full description below
// (E9.5). The player page (E12.4) puts this under the ratings.
defineProps<{ abilities: readonly AbilitySummary[] }>()
</script>

<template>
  <section aria-label="Abilities" data-test="ability-list">
    <ul v-if="abilities.length" class="grid gap-2">
      <li v-for="a in abilities" :key="a.id" class="grid gap-0.5" data-test="ability-item">
        <span><AbilityBadge :ability="{ ...a, description: undefined }" size="md" /></span>
        <p class="text-sm text-slate-700 dark:text-slate-300" data-test="ability-description">
          {{ a.description }}
        </p>
      </li>
    </ul>
    <p v-else class="text-sm text-slate-500" data-test="ability-empty">No special abilities</p>
  </section>
</template>
