<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import type { AbilitySummary } from '@/types/abilities'

defineOptions({ name: 'DsAbilityTag' })

// A player's ability as a tag (FigCraft: Ability tag): its name in bold on
// raised, outlined in accent-2 (a drawback: muted, no fill). An uncut
// rectangle, so the outline is drawn inside it. Its description opens below
// on hover, on keyboard focus and on a tap (Escape, leaving or a second tap
// closes it), as the legacy AbilityBadge does. Static: no animation. The
// description is teleported to the body at a fixed position (below the tag,
// or above it near the bottom of the window), so a card's cut corners
// (clip-path) never cut it off.
const props = defineProps<{ ability: AbilitySummary }>()

const tipId = useId()
const hovered = ref(false)
const focused = ref(false)
const tapped = ref(false)
const open = computed(() => hovered.value || focused.value || tapped.value)
const negative = computed(() => props.ability.polarity === 'negative')
const close = () => (hovered.value = focused.value = tapped.value = false)

const button = ref<HTMLButtonElement | null>(null)
const place = ref<Record<string, string>>({})
const TIP_W = 256
watch(open, async (o) => {
  if (!o || !button.value) return
  await nextTick()
  const r = button.value.getBoundingClientRect()
  const left = `${Math.max(8, Math.min(r.left, window.innerWidth - TIP_W - 8))}px`
  place.value =
    r.bottom + 140 < window.innerHeight
      ? { top: `${r.bottom + 6}px`, left }
      : { bottom: `${window.innerHeight - r.top + 6}px`, left }
})
</script>

<template>
  <span class="relative inline-flex" :data-polarity="ability.polarity">
    <button
      ref="button"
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
    <Teleport to="body">
      <span
        v-if="open"
        :id="tipId"
        role="tooltip"
        :style="place"
        class="fixed z-50 w-64 border-2 border-line bg-surface px-3 py-2 font-body text-sm leading-[1.35] font-medium text-text"
        data-test="ability-tip"
        >{{ ability.description }}</span
      >
    </Teleport>
  </span>
</template>
