<script setup lang="ts">
import PagePlaceholder from '@/components/PagePlaceholder.vue'
defineProps<{ id: string }>()
</script>

<template>
  <PagePlaceholder title="Player" story="E12.4"
    >Ratings and stats for player {{ id }}.</PagePlaceholder
  >
</template>
