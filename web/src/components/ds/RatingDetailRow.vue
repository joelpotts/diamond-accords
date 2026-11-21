<script setup lang="ts">
import { computed } from 'vue'
import StatBar from './StatBar.vue'
import { ratingVerdict } from '@/game/ratings'

defineOptions({ name: 'DsRatingDetailRow' })

// One rating explained (FigCraft: Rating row): its name and a line on what
// it covers, the 12px bar against the league average (the tick at 50) with
// the verdict under it (Great, Above average, ...), and the number. On
// phones the bar runs under the name and number. `highlight` puts it on
// raised (Overall, at the top of the list). Rows go in a line-bordered box;
// the box draws the rules between them.
const props = withDefaults(
  defineProps<{ label: string; value: number; description?: string; highlight?: boolean }>(),
  { description: undefined, highlight: false },
)
const verdict = computed(() => ratingVerdict(props.value))
</script>

<template>
  <div
    :class="[
      'grid grid-cols-[minmax(0,1fr)_48px] items-center gap-x-3 gap-y-2.5 p-3.5 md:grid-cols-[210px_minmax(0,1fr)_56px] md:gap-x-5 md:gap-y-2 md:px-5',
      highlight ? 'bg-raised' : '',
    ]"
    data-test="rating"
  >
    <div class="flex min-w-0 flex-col gap-0.5 [grid-column:1] [grid-row:1]">
      <span class="text-base font-bold">{{ label }}</span>
      <span v-if="description" class="text-[13px] leading-[1.3] font-medium text-muted">{{
        description
      }}</span>
    </div>
    <div
      class="flex flex-col gap-1.5 [grid-column:1/-1] [grid-row:2] md:[grid-column:2] md:[grid-row:1]"
    >
      <StatBar :value="value / 100" kind="rating" size="xl" />
      <span
        :class="[
          'font-mono text-xs font-bold tracking-[0.06em] uppercase',
          value >= 50 ? 'text-link' : 'text-muted',
        ]"
        data-test="verdict"
        >{{ verdict }}</span
      >
    </div>
    <span
      class="text-right font-display text-[26px] leading-none [grid-column:2] [grid-row:1] md:[grid-column:3]"
      data-test="rating-value"
      >{{ value }}</span
    >
  </div>
</template>
