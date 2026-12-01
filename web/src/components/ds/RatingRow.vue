<script setup lang="ts">
import StatBar from './StatBar.vue'

defineOptions({ name: 'DsRatingRow' })

// One 1-100 rating as a row: its name, the rating bar against the league
// average (the tick at 50) and the number. lg is the pitcher's card; md the
// lineup cards and phone rows (`track="surface"` on a raised panel).
withDefaults(
  defineProps<{ label: string; value: number; size?: 'md' | 'lg'; track?: 'raised' | 'surface' }>(),
  { size: 'md', track: 'raised' },
)
</script>

<template>
  <div
    :class="[
      'grid items-center',
      size === 'lg'
        ? 'grid-cols-[96px_minmax(0,1fr)_36px] gap-3'
        : 'grid-cols-[70px_minmax(0,1fr)_30px] gap-2.5',
    ]"
    data-test="rating"
  >
    <span :class="['font-semibold text-muted', size === 'lg' ? 'text-sm' : 'text-[13px]']">{{
      label
    }}</span>
    <StatBar :value="value / 100" kind="rating" :size="size" :track="track" />
    <span
      :class="['text-right font-display', size === 'lg' ? 'text-[17px]' : 'text-[15px]']"
      data-test="rating-value"
      >{{ value }}</span
    >
  </div>
</template>
