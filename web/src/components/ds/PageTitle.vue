<script setup lang="ts">
defineOptions({ name: 'DsPageTitle' })

// The page H1 (display caps with the hard shadow-ink text shadow) and its
// one-line summary. The `actions` slot sits to the right, bottom-aligned.
defineProps<{ id?: string; subtitle?: string }>()
</script>

<template>
  <div class="flex flex-wrap items-end justify-between gap-4">
    <div class="flex flex-col gap-2.5">
      <h1
        :id="id"
        class="m-0 font-display text-[44px] leading-none font-normal uppercase [text-shadow:3px_3px_0_var(--shadow-ink)] md:text-[64px] md:[text-shadow:5px_5px_0_var(--shadow-ink)]"
      >
        <slot />
      </h1>
      <p v-if="subtitle" class="m-0 text-[17px] font-semibold text-muted" data-test="subtitle">
        {{ subtitle }}
      </p>
    </div>
    <slot name="actions" />
  </div>
</template>
