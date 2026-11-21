<script setup lang="ts">
defineOptions({ name: 'DsMonoTag' })

// A stat code or small fact in mono caps (FigCraft: Mono tag): on raised
// (W · L, PCT in the glossary) or outlined with a 2px line (Qualified
// players only, an ability in a highlight). A plain rectangle, never cut,
// so the outline is a plain border.
withDefaults(defineProps<{ variant?: 'fill' | 'outline' }>(), { variant: 'fill' })
</script>

<template>
  <span
    :class="[
      'inline-block font-mono text-[11px] font-bold tracking-[0.08em] text-muted uppercase',
      variant === 'fill' ? 'bg-raised px-1.5 py-0.5' : 'border-2 border-line px-2 py-0.5',
    ]"
    ><slot
  /></span>
</template>
