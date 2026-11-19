<script setup lang="ts">
import { computed, watchEffect } from 'vue'
import { RouterLink } from 'vue-router'
import GameDetail from '@/components/game/GameDetail.vue'
import ConnectionStatus from '@/components/common/ConnectionStatus.vue'
import { ApiError } from '@/api/client'
import { useGameQuery } from '@/composables/useGameQueries'
import { useGameStream } from '@/realtime/useGameStream'
import { APP_NAME } from '@/router'
import { ordinal } from '@/utils/format'

// Route /games/:id (E7.9): the live game. The game's own stream feeds its
// store (never the Live stream: one connection per page), and the REST game
// gives teams and lineups. Switching games reuses this view, so everything
// follows the id.
const props = defineProps<{ id: string }>()

const game = useGameQuery(() => props.id)
const notFound = computed(
  () => game.error.value instanceof ApiError && game.error.value.status === 404,
)
// No stream for an unknown game.
const { store, status } = useGameStream(() => (notFound.value ? '' : props.id))

const final = computed(() => ['final', 'failed', 'aborted'].includes(store.value?.status ?? ''))

// The tab title: "BCN 3 – POR 2 · Top 6th".
watchEffect(() => {
  const g = game.data.value
  const st = store.value?.state
  if (!g) return
  if (!st) {
    document.title = `${g.away.abbrev} at ${g.home.abbrev} · ${APP_NAME}`
    return
  }
  const where = final.value ? 'Final' : `${st.half === 'top' ? 'Top' : 'Bot'} ${ordinal(st.inning)}`
  document.title = `${g.away.abbrev} ${st.score.away} – ${g.home.abbrev} ${st.score.home} · ${where}`
})
</script>

<template>
  <div class="space-y-4">
    <section v-if="notFound" class="space-y-3" data-test="not-found">
      <h1 class="text-2xl font-semibold tracking-tight">Game not found</h1>
      <p class="text-slate-600 dark:text-slate-400">There's no game with this id.</p>
      <RouterLink
        to="/"
        class="font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
        >Back to the Live Board</RouterLink
      >
    </section>

    <template v-else>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h1 class="text-2xl font-semibold tracking-tight">
          <template v-if="game.data.value"
            >{{ game.data.value.away.abbrev }} at {{ game.data.value.home.abbrev }}</template
          >
          <template v-else>Game</template>
        </h1>
        <div class="flex items-center gap-4">
          <RouterLink
            v-if="final"
            :to="{ name: 'game-replay', params: { id } }"
            class="text-sm font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400"
            data-test="replay-link"
            >Watch replay</RouterLink
          >
          <ConnectionStatus v-if="!final" :status="status" />
        </div>
      </div>

      <p
        v-if="game.data.value?.status === 'failed'"
        class="rounded-md border border-rose-300 bg-rose-50 p-3 text-sm dark:border-rose-800 dark:bg-rose-950/40"
        data-test="failed"
      >
        This game stopped because of an error<template v-if="game.data.value.failureReason"
          >: {{ game.data.value.failureReason }}</template
        >.
      </p>
      <p
        v-else-if="game.data.value?.status === 'aborted'"
        class="text-sm text-slate-600"
        data-test="aborted"
      >
        This game was stopped early.
      </p>

      <p
        v-if="!store || (!game.data.value && game.isLoading.value)"
        class="text-slate-500"
        data-test="loading"
      >
        Loading the game…
      </p>
      <GameDetail v-if="store" :store="store" :game="game.data.value" mode="live" />
    </template>
  </div>
</template>
