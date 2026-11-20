<script setup lang="ts">
import { computed } from 'vue'

defineOptions({ name: 'DsOutsPips' })

// Outs as three small cut squares: filled in accent, empty in raised; they
// differ in lightness, not only hue.
const props = defineProps<{ outs: number }>()

const n = computed(() => Math.min(Math.max(Math.trunc(props.outs) || 0, 0), 3))
const label = computed(() => `${n.value} ${n.value === 1 ? 'out' : 'outs'}`)
</script>

<template>
  <div role="img" :aria-label="label" class="flex h-[26px] items-center gap-2">
    <span
      v-for="i in 3"
      :key="i"
      :data-on="i <= n"
      :class="['size-[18px] cut-xs border-3 border-line', i <= n ? 'bg-accent' : 'bg-raised']"
    />
  </div>
</template>
