<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import type { AbilitySummary } from '@/types/abilities'

defineOptions({ name: 'DsAbilityTag' })

// A player's ability as a tag (FigCraft: Ability tag): its name in bold on
// raised, outlined in accent-2 (a drawback: muted, no fill). An uncut
// rectangle, so the outline is drawn inside it. Its description opens below
// on hover, on keyboard focus and on a tap (Escape, leaving or a second tap
// closes it), as the legacy AbilityBadge does. Static: no animation.
const props = defineProps<{ ability: AbilitySummary }>()

const tipId = useId()
const hovered = ref(false)
const focused = ref(false)
const tapped = ref(false)
const open = computed(() => hovered.value || focused.value || tapped.value)
const negative = computed(() => props.ability.polarity === 'negative')
const close = () => (hovered.value = focused.value = tapped.value = false)
</script>

<template>
  <span class="relative inline-flex" :data-polarity="ability.polarity">
    <button
      type="button"
      :class="[
        'focus-ring inline-flex h-7 items-center px-2.5 text-[13px] leading-none font-bold tracking-[0.02em] whitespace-nowrap',
        negative
          ? 'text-muted shadow-[inset_0_0_0_2px_var(--muted)]'
          : 'bg-raised text-text shadow-[inset_0_0_0_2px_var(--accent-2)]',
      ]"
      :aria-describedby="open ? tipId : undefined"
      :aria-expanded="open"
      data-test="ability-tag"
      @mouseenter="hovered = true"
      @mouseleave="hovered = false"
      @focus="focused = true"
      @blur="focused = tapped = false"
      @click="tapped = !tapped"
      @keydown.esc="close"
    >
      {{ ability.name }}<span v-if="negative" class="sr-only"> (drawback)</span>
    </button>
    <span
      v-if="open"
      :id="tipId"
      role="tooltip"
      class="absolute top-full left-0 z-10 mt-1.5 w-64 border-2 border-line bg-surface px-3 py-2 text-sm leading-[1.35] font-medium text-text"
      data-test="ability-tip"
      >{{ ability.description }}</span
    >
  </span>
</template>
