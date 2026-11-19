<script setup lang="ts">
import { onScopeDispose, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import GameTile from './GameTile.vue'
import { closeGamesOrder, type BoardSort } from './tileSort'
import { useLiveBoardStore } from '@/stores/liveBoard'

// The grid of tiles. It iterates ids only, so a play (which changes one
// tile's fields, never the order) doesn't re-render the grid.
const props = withDefaults(defineProps<{ sort?: BoardSort; resortMs?: number }>(), {
  sort: 'schedule',
  resortMs: 10_000,
})

const store = useLiveBoardStore()
const { order } = storeToRefs(store)

// "Close games first" is recomputed on a timer (and when games come, go or
// end), not on every play, so tiles don't jump around.
const closeOrder = ref<string[]>([])
const resort = () => (closeOrder.value = closeGamesOrder(store.order, store.tiles))
let timer: ReturnType<typeof setInterval> | undefined

watch(
  () => props.sort,
  (sort) => {
    clearInterval(timer)
    if (sort !== 'close') return
    resort()
    timer = setInterval(resort, props.resortMs)
  },
  { immediate: true },
)
// Watches only the statuses (which change on game_end), not the scores.
watch(
  () => [store.order, store.order.map((id) => store.tiles.get(id)?.status)] as const,
  () => props.sort === 'close' && resort(),
)
onScopeDispose(() => clearInterval(timer))
</script>

<template>
  <ul
    class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5"
    aria-label="Games"
    data-test="board"
  >
    <li v-for="id in sort === 'close' ? closeOrder : order" :key="id">
      <GameTile :game-id="id" />
    </li>
  </ul>
</template>
