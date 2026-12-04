<script setup lang="ts">
import { computed } from 'vue'
import Tag from '@/components/ds/Tag.vue'
import type { GearRarity } from '@/types/api'
import { RARITY_LABEL } from './gearFormat'

defineOptions({ name: 'GearRarityBadge' })

// A piece's rarity (E20.3): a static text badge from the design system's
// Tag. Standard is plain, Custom accent, Prototype accent-2. No glow, no
// animation.
const props = defineProps<{ rarity: GearRarity }>()
const variant = computed(() =>
  props.rarity === 'prototype' ? 'next' : props.rarity === 'custom' ? 'live' : 'quiet',
)
</script>

<template>
  <Tag :variant="variant" size="sm" :data-rarity="rarity">{{ RARITY_LABEL[rarity] }}</Tag>
</template>
