<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { GearDTO } from '@/types/api'
import GearRarityBadge from './GearRarityBadge.vue'
import { effectText, showsSerial } from './gearFormat'

defineOptions({ name: 'GearItem' })

// One piece in a slot (E20.3): its name (a link to the gear page), the
// rarity badge, the serial name under a Custom or Prototype name, the
// effect and where it came from. Static: no animation.
const props = defineProps<{ piece: GearDTO }>()
const effect = computed(() => effectText(props.piece))
</script>

<template>
  <div class="flex min-w-0 flex-col gap-1" :data-gear="piece.serial">
    <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
      <RouterLink
        :to="{ name: 'gear', params: { serial: piece.serial } }"
        class="focus-ring cursor-pointer font-display text-base leading-[1.2] text-text underline-offset-2 hover:underline"
        data-test="gear-link"
        >{{ piece.name }}</RouterLink
      >
      <GearRarityBadge :rarity="piece.rarity" />
    </div>
    <span v-if="showsSerial(piece)" class="font-mono text-xs text-muted" data-test="gear-serial">{{
      piece.serialName
    }}</span>
    <span class="text-[15px] leading-[1.4] font-semibold" data-test="gear-effect">{{
      effect
    }}</span>
    <span class="text-sm text-muted" data-test="gear-provenance">{{ piece.provenance }}</span>
  </div>
</template>
