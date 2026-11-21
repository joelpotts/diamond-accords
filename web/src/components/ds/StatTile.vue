<script setup lang="ts">
defineOptions({ name: 'DsStatTile' })

// A number with its label (FigCraft: Stat tile), as a dt/dd pair for a
// parent <dl>; the value shows above the label. A plain rectangle with a
// 2px line, so a plain border.
//   highlight: the header tile, 28px in link colour on raised.
//   compact: 22px on raised (the pitcher's season on the lineup).
//   abbreviated: 24px on surface, the label followed by the stat's code.
withDefaults(
  defineProps<{
    label: string
    value: string | number
    abbr?: string
    variant?: 'highlight' | 'compact' | 'abbreviated'
  }>(),
  { abbr: undefined, variant: 'compact' },
)
</script>

<template>
  <div
    :class="[
      'flex flex-col-reverse justify-end border-2 border-line',
      variant === 'abbreviated' ? 'gap-1.5 bg-surface px-3.5 py-3' : 'gap-1 bg-raised',
      variant === 'highlight' ? 'px-3.5 py-3' : variant === 'compact' ? 'px-3 py-2.5' : '',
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
          : variant === 'abbreviated'
            ? 'text-2xl'
            : 'text-[22px]',
      ]"
    >
      {{ value }}
    </dd>
  </div>
</template>
