<script setup lang="ts">
import PagePlaceholder from '@/components/PagePlaceholder.vue'
defineProps<{ id: string }>()
</script>

<template>
  <PagePlaceholder title="Team" story="E12.4">Roster and stats for team {{ id }}.</PagePlaceholder>
</template>
