<script setup lang="ts">
defineOptions({ name: 'DsSectionTitle' })

// A section heading: display type after a 14px diamond in accent, or
// accent-2 with `alt`. The `aside` slot sits to the right.
withDefaults(defineProps<{ id?: string; alt?: boolean }>(), { alt: false })
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-2">
    <h2 :id="id" class="m-0 flex items-center gap-2.5 font-display text-xl leading-6 font-normal">
      <span
        aria-hidden="true"
        :class="['size-3.5 shrink-0 rotate-45', alt ? 'bg-accent-2' : 'bg-accent']"
      />
      <slot />
    </h2>
    <slot name="aside" />
  </div>
</template>
