<script setup lang="ts">
import { RouterLink } from 'vue-router'

// The 404 page, and the "not found" state of pages with an id (E12.4:
// "Team not found", "Player not found").
withDefaults(defineProps<{ title?: string; message?: string }>(), {
  title: 'Page not found',
  message: "There's nothing at this address.",
})
</script>

<template>
  <section class="space-y-3" data-test="not-found">
    <h1 class="text-2xl font-semibold tracking-tight">{{ title }}</h1>
    <p class="text-slate-600 dark:text-slate-400">{{ message }}</p>
    <RouterLink
      to="/"
      class="font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
    >
      Back to the Live Board
    </RouterLink>
  </section>
</template>
