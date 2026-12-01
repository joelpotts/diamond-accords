<script setup lang="ts">
import { computed } from 'vue'

defineOptions({ name: 'DsMonoTag' })

// A stat code or small fact in mono caps (FigCraft: Mono tag): on raised
// (W · L, PCT in the glossary), outlined with a 2px line (Qualified
// players only, an ability in a highlight), or `chip`: a 10px count on
// raised with a 1px line (2 RBI under a game line). A plain rectangle,
// never cut, so the outline is a plain border.
// `tone` colours fill and outline tags: fill `accent` (RUN SCORES),
// `accent-2` (HOME RUN, a winning pitcher's W); outline `link` (FLAVOR
// EVENT) and `text` (a score after a play: BCN 3 · POR 2).
const props = withDefaults(
  defineProps<{
    variant?: 'fill' | 'outline' | 'chip'
    tone?: 'muted' | 'accent' | 'accent-2' | 'link' | 'text'
  }>(),
  { variant: 'fill', tone: 'muted' },
)

const colours = computed(() => {
  if (props.variant === 'fill')
    return props.tone === 'accent'
      ? 'bg-accent text-on-accent'
      : props.tone === 'accent-2'
        ? 'bg-accent-2 text-on-accent-2'
        : 'bg-raised text-muted'
  return props.tone === 'link'
    ? 'border-link text-link'
    : props.tone === 'text'
      ? 'border-line text-text'
      : 'border-line text-muted'
})
</script>

<template>
  <span
    :class="[
      'inline-block font-mono font-bold uppercase',
      variant === 'chip'
        ? 'border border-line bg-raised px-[5px] py-px text-[10px] tracking-[0.04em] text-text'
        : [
            'text-[11px] tracking-[0.08em]',
            variant === 'fill' ? 'px-1.5 py-0.5' : 'border-2 px-2 py-0.5',
            colours,
          ],
    ]"
    ><slot
  /></span>
</template>
