<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import type { AbilitySummary } from '@/types/abilities'

// An ability as a small pill (E9.5): its name, coloured by polarity, and its
// description in a tooltip that opens on hover, on keyboard focus and on a
// tap (a second tap, Escape or leaving closes it). Static: it never flashes
// or animates when the ability fires. Without a description (a feed line has
// only the name) it is plain text.
const props = withDefaults(
  defineProps<{
    ability: Pick<AbilitySummary, 'id' | 'name'> & Partial<AbilitySummary>
    size?: 'sm' | 'md'
  }>(),
  { size: 'sm' },
)

const tipId = useId()
const hovered = ref(false)
const focused = ref(false)
const tapped = ref(false)
const open = computed(() => hovered.value || focused.value || tapped.value)
const negative = computed(() => props.ability.polarity === 'negative')
const hasTip = computed(() => !!props.ability.description)

const pill = computed(() =>
  [
    'inline-flex items-center rounded-full border font-medium',
    props.size === 'md' ? 'px-3 py-1 text-sm' : 'px-2 py-0.5 text-xs',
    negative.value
      ? 'border-rose-200 bg-rose-50 text-rose-800 dark:border-rose-900 dark:bg-rose-950/50 dark:text-rose-200'
      : 'border-sky-200 bg-sky-50 text-sky-800 dark:border-sky-800 dark:bg-sky-950/50 dark:text-sky-200',
  ].join(' '),
)

function close(): void {
  hovered.value = focused.value = tapped.value = false
}
</script>

<template>
  <span class="relative inline-block" :data-polarity="ability.polarity ?? 'positive'">
    <button
      v-if="hasTip"
      type="button"
      :class="[
        pill,
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-500',
      ]"
      :aria-describedby="open ? tipId : undefined"
      :aria-expanded="open"
      data-test="ability-badge"
      @mouseenter="hovered = true"
      @mouseleave="hovered = false"
      @focus="focused = true"
      @blur="focused = tapped = false"
      @click="tapped = !tapped"
      @keydown.esc="close"
    >
      {{ ability.name }}<span v-if="negative" class="sr-only"> (drawback)</span>
    </button>
    <span v-else :class="pill" data-test="ability-badge">
      {{ ability.name }}<span v-if="negative" class="sr-only"> (drawback)</span>
    </span>
    <span
      v-if="hasTip && open"
      :id="tipId"
      role="tooltip"
      class="absolute top-full left-0 z-10 mt-1 w-56 rounded-md border border-slate-200 bg-white p-2 text-xs font-normal text-slate-700 shadow dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200"
      data-test="ability-tip"
      >{{ ability.description }}</span
    >
  </span>
</template>
