<script setup lang="ts">
defineOptions({ name: 'DsSectionTitle' })

// A section heading (FigCraft: Section title): display type after a 14px
// diamond in accent, or accent-2 with `alt`. The `aside` slot sits to the
// right. `eyebrow` puts a Mono/label line above it and `size="lg"` is the
// 22px panel heading (a Standings division).
withDefaults(defineProps<{ id?: string; alt?: boolean; eyebrow?: string; size?: 'md' | 'lg' }>(), {
  alt: false,
  eyebrow: undefined,
  size: 'md',
})
</script>

<template>
  <div
    :class="[
      'flex flex-wrap justify-between',
      eyebrow ? 'items-end gap-x-4 gap-y-2' : 'items-center gap-2',
    ]"
  >
    <div class="flex flex-col gap-1">
      <span v-if="eyebrow" class="label-mono text-muted">{{ eyebrow }}</span>
      <h2
        :id="id"
        :class="[
          'm-0 flex items-center gap-2.5 font-display font-normal',
          size === 'lg' ? 'text-[22px] leading-[1.1]' : 'text-xl leading-6',
        ]"
      >
        <span
          aria-hidden="true"
          :class="['size-3.5 shrink-0 rotate-45', alt ? 'bg-accent-2' : 'bg-accent']"
        />
        <slot />
      </h2>
    </div>
    <slot name="aside" />
  </div>
</template>
