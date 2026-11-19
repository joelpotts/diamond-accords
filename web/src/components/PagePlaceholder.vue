<script setup lang="ts">
// Stands in for a view a later story builds.
defineProps<{
  title: string
  /** the story that builds the real view, e.g. "E7.1b" */
  story: string
}>()
</script>

<template>
  <section class="space-y-3">
    <h1 class="text-2xl font-semibold tracking-tight">{{ title }}</h1>
    <p class="text-slate-600 dark:text-slate-400">
      <slot>Coming soon.</slot>
    </p>
    <p class="text-sm text-slate-500">Built in {{ story }}.</p>
  </section>
</template>
