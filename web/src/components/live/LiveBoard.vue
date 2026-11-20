<script setup lang="ts">
import { onScopeDispose, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import GameTile from './GameTile.vue'
import { closeGamesOrder, latestInningOrder, type BoardSort } from './tileSort'
import { useLiveBoardStore } from '@/stores/liveBoard'

// The grid of game cards: as many 370px-minimum columns as fit (three at
// 1280px, one on a phone), with room between rows for the hard shadows. It
// iterates ids only, so a play (which changes one tile's fields, never the
// order) doesn't re-render the grid.
const props = withDefaults(defineProps<{ sort?: BoardSort; resortMs?: number }>(), {
  sort: 'schedule',
  resortMs: 10_000,
})

const store = useLiveBoardStore()
const { order } = storeToRefs(store)

// The ranked orders are recomputed on a timer (and when games come, go or
// end), not on every play, so cards don't jump around.
const ranked = ref<string[]>([])
const resort = () =>
  (ranked.value = (props.sort === 'latest' ? latestInningOrder : closeGamesOrder)(
    store.order,
    store.tiles,
  ))
let timer: ReturnType<typeof setInterval> | undefined

watch(
  () => props.sort,
  (sort) => {
    clearInterval(timer)
    if (sort === 'schedule') return
    resort()
    timer = setInterval(resort, props.resortMs)
  },
  { immediate: true },
)
// Watches only the statuses (which change on game_end), not the scores.
watch(
  () => [store.order, store.order.map((id) => store.tiles.get(id)?.status)] as const,
  () => props.sort !== 'schedule' && resort(),
)
onScopeDispose(() => clearInterval(timer))
</script>

<template>
  <ul
    class="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(min(100%,370px),1fr))] gap-x-6 gap-y-7 p-0"
    aria-label="Games"
    data-test="board"
  >
    <li v-for="id in sort === 'schedule' ? order : ranked" :key="id" class="min-w-0">
      <GameTile :game-id="id" />
    </li>
  </ul>
</template>
