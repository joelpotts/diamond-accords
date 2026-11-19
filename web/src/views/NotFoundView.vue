<script setup lang="ts">
import { RouterLink } from 'vue-router'
</script>

<template>
  <section class="space-y-3">
    <h1 class="text-2xl font-semibold tracking-tight">Page not found</h1>
    <p class="text-slate-600 dark:text-slate-400">There's nothing at this address.</p>
    <RouterLink
      to="/"
      class="font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
    >
      Back to the Live Board
    </RouterLink>
  </section>
</template>
