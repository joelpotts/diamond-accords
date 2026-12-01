<script setup lang="ts">
defineOptions({ name: 'DsTag' })

// A status tag (FigCraft: Status tag): LIVE (accent), FINAL (inverted
// text), NEXT UP (accent-2), or quiet (muted text, no fill). Mono caps with
// the small cut. `sm` is the Highlight tag: tighter tracking, 22px tall
// (the score line on an Around the League card).
withDefaults(defineProps<{ variant?: 'live' | 'final' | 'next' | 'quiet'; size?: 'md' | 'sm' }>(), {
  variant: 'live',
  size: 'md',
})
</script>

<template>
  <span
    :class="[
      'inline-block cut-sm font-mono text-xs leading-4 font-bold uppercase',
      size === 'sm' ? 'px-2 py-[3px] tracking-[0.06em]' : 'px-2.5 py-1 tracking-[0.14em]',
      {
        'bg-accent text-on-accent': variant === 'live',
        'bg-text text-surface': variant === 'final',
        'bg-accent-2 text-on-accent-2': variant === 'next',
        'pl-0 text-muted': variant === 'quiet',
      },
    ]"
    ><slot
  /></span>
</template>
