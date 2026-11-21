<script setup lang="ts">
defineOptions({ name: 'DsMonoTag' })

// A stat code or small fact in mono caps (FigCraft: Mono tag): on raised
// (W · L, PCT in the glossary), outlined with a 2px line (Qualified
// players only, an ability in a highlight), or `chip`: a 10px count on
// raised with a 1px line (2 RBI under a game line). A plain rectangle,
// never cut, so the outline is a plain border.
withDefaults(defineProps<{ variant?: 'fill' | 'outline' | 'chip' }>(), { variant: 'fill' })
</script>

<template>
  <span
    :class="[
      'inline-block font-mono font-bold uppercase',
      variant === 'chip'
        ? 'border border-line bg-raised px-[5px] py-px text-[10px] tracking-[0.04em] text-text'
        : [
            'text-[11px] tracking-[0.08em] text-muted',
            variant === 'fill' ? 'bg-raised px-1.5 py-0.5' : 'border-2 border-line px-2 py-0.5',
          ],
    ]"
    ><slot
  /></span>
</template>
