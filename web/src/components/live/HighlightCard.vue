<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import { RouterLink } from 'vue-router'
import Tag from '@/components/ds/Tag.vue'
import MonoTag from '@/components/ds/MonoTag.vue'

defineOptions({ name: 'HighlightCard' })

// One big play on the Live page's Around the League row (FigCraft:
// Highlight card): the score line as a Highlight tag, the ability that
// fired (if any), and the call. The card is a link with the single top
// right cut, framed in two layers so the frame follows the cut; the biggest
// plays get the accent-2 frame on raised. The call keeps three lines'
// height (ellipsis), so a new play never changes the row's height. Its
// parent draws the focus ring (focus-ring-wrap).
defineProps<{
  to: RouteLocationRaw
  label: string
  scoreLine: string
  call: string
  ability?: string
  big: boolean
}>()
</script>

<template>
  <RouterLink
    :to="to"
    :aria-label="label"
    :class="['flex flex-1 cut-tab p-[3px] no-underline', big ? 'bg-accent-2' : 'bg-line']"
  >
    <span
      :class="[
        'flex flex-1 cut-tab-in flex-col gap-2.5 px-[15px] py-[13px]',
        big ? 'bg-raised' : 'bg-surface',
      ]"
    >
      <span class="flex flex-wrap items-center gap-2">
        <Tag :variant="big ? 'next' : 'quiet'" size="sm" class="self-start">{{ scoreLine }}</Tag>
        <MonoTag v-if="ability" variant="outline" data-test="ability-chip">{{ ability }}</MonoTag>
      </span>
      <span class="line-clamp-3 h-[4.05em] text-[17px] leading-[1.35] font-semibold text-text">{{
        call
      }}</span>
    </span>
  </RouterLink>
</template>
