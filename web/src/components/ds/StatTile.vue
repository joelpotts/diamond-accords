<script setup lang="ts">
defineOptions({ name: 'DsStatTile' })

// A number with its label (FigCraft: Stat tile), as a dt/dd pair for a
// parent <dl>. A plain rectangle with a 2px line, so a plain border.
//   highlight: the header tile, 28px in link colour on raised (value above).
//   highlight-lg: the same at 30px (the player header).
//   compact: 22px on raised (the pitcher's season on the lineup).
//   abbreviated: 24px on surface, the label followed by the stat's code.
//   season: a season rate: the name in bold over its code on the left, the
//     30px number on the right, on raised.
withDefaults(
  defineProps<{
    label: string
    value: string | number
    abbr?: string
    variant?: 'highlight' | 'highlight-lg' | 'compact' | 'abbreviated' | 'season'
  }>(),
  { abbr: undefined, variant: 'compact' },
)
</script>

<template>
  <div
    v-if="variant === 'season'"
    class="flex items-end justify-between gap-2.5 border-2 border-line bg-raised px-4 py-3.5"
  >
    <div class="flex min-w-0 flex-col gap-1">
      <dt class="text-[15px] leading-[1.2] font-bold">{{ label }}</dt>
      <span v-if="abbr" class="font-mono text-[11px] font-bold tracking-[0.08em] text-muted">{{
        abbr
      }}</span>
    </div>
    <dd class="m-0 font-display text-[30px] leading-none">{{ value }}</dd>
  </div>
  <div
    v-else
    :class="[
      'flex flex-col-reverse justify-end border-2 border-line',
      variant === 'abbreviated' ? 'gap-1.5 bg-surface px-3.5 py-3' : 'gap-1 bg-raised',
      variant === 'compact' ? 'px-3 py-2.5' : variant === 'abbreviated' ? '' : 'px-3.5 py-3',
    ]"
  >
    <dt
      :class="[
        'leading-[1.2] font-semibold text-muted',
        variant === 'compact' ? 'text-xs' : 'text-[13px]',
      ]"
    >
      {{ label }}{{ abbr ? ' ' : ''
      }}<span v-if="abbr" class="font-mono text-[10px] font-bold tracking-[0.06em]">{{
        abbr
      }}</span>
    </dt>
    <dd
      :class="[
        'm-0 font-display leading-none',
        variant === 'highlight'
          ? 'text-[28px] text-link'
          : variant === 'highlight-lg'
            ? 'text-[30px] text-link'
            : variant === 'abbreviated'
              ? 'text-2xl'
              : 'text-[22px]',
      ]"
    >
      {{ value }}
    </dd>
  </div>
</template>
