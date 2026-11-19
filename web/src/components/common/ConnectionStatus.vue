<script setup lang="ts">
import { computed } from 'vue'
import { useLiveBoardStore } from '@/stores/liveBoard'
import type { SseStatus } from '@/realtime/sse'

// A stream's state: the Live stream's by default (the header), or the one
// passed (the game page's own stream). Hidden when closed.
const props = defineProps<{ status?: SseStatus }>()
const store = useLiveBoardStore()

const view = computed(() => {
  switch (props.status ?? store.connection) {
    case 'open':
      return { text: 'Live', dot: 'bg-emerald-500 animate-pulse motion-reduce:animate-none' }
    case 'connecting':
      return { text: 'Connecting…', dot: 'bg-slate-400' }
    case 'reconnecting':
      return { text: 'Reconnecting…', dot: 'bg-amber-500' }
    default:
      return null
  }
})
</script>

<template>
  <div aria-live="polite" class="text-sm" data-test="connection">
    <span
      v-if="view"
      class="inline-flex items-center gap-1.5 font-medium text-slate-700 dark:text-slate-300"
    >
      <span :class="['size-2 rounded-full', view.dot]" aria-hidden="true" />
      {{ view.text }}
    </span>
  </div>
</template>
