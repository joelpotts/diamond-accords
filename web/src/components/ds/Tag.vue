<script setup lang="ts">
defineOptions({ name: 'DsTag' })

// A status tag: LIVE (accent), FINAL (inverted text), NEXT UP (accent-2),
// or quiet (muted text, no fill). Mono caps with the small cut.
withDefaults(defineProps<{ variant?: 'live' | 'final' | 'next' | 'quiet' }>(), {
  variant: 'live',
})
</script>

<template>
  <span
    :class="[
      'inline-block cut-sm px-2.5 py-1 font-mono text-xs leading-4 font-bold tracking-[0.14em] uppercase',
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
