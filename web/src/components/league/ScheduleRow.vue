<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { ScheduleGameDTO } from '@/types/api'

defineOptions({ name: 'ScheduleRow' })

// One game of the schedule (E12.3): its local start time, the teams, and
// what happened: a score with links to the game and its replay, a Live
// badge, or "Not played" for a game that broke (its reason is admin-only).
const props = defineProps<{ game: ScheduleGameDTO; showDay?: boolean }>()

const time = computed(() =>
  props.game.scheduledAt
    ? new Intl.DateTimeFormat(undefined, {
        weekday: 'short',
        hour: 'numeric',
        minute: '2-digit',
      }).format(new Date(props.game.scheduledAt))
    : '',
)
const final = computed(() => props.game.status === 'final')
const finalLabel = computed(() => ((props.game.innings ?? 9) > 9 ? `F/${props.game.innings}` : 'F'))
const link = 'font-medium text-sky-700 underline underline-offset-2 dark:text-sky-400'
</script>

<template>
  <li
    class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-3 py-2 text-sm"
    :data-game="game.gameId"
  >
    <span class="flex min-w-0 flex-wrap items-baseline gap-x-3">
      <span class="w-24 shrink-0 tabular-nums text-slate-500" data-test="time">
        <template v-if="showDay && game.gameDay">Day {{ game.gameDay }} · </template>{{ time }}
      </span>
      <span class="font-semibold" data-test="matchup">
        {{ game.away.abbrev }}
        <span v-if="final" class="tabular-nums">{{ game.awayScore }}</span>
        @ {{ game.home.abbrev }}
        <span v-if="final" class="tabular-nums">{{ game.homeScore }}</span>
      </span>
    </span>
    <span class="flex items-center gap-3" data-test="status">
      <template v-if="final">
        <span class="text-slate-500">{{ finalLabel }}</span>
        <RouterLink :to="{ name: 'game', params: { id: game.gameId } }" :class="link"
          >Game</RouterLink
        >
        <RouterLink :to="{ name: 'game-replay', params: { id: game.gameId } }" :class="link"
          >Replay</RouterLink
        >
      </template>
      <RouterLink
        v-else-if="game.status === 'in_progress'"
        :to="{ name: 'game', params: { id: game.gameId } }"
        class="rounded bg-rose-700 px-2 py-0.5 text-xs font-semibold uppercase text-white"
        data-test="live"
        >Live</RouterLink
      >
      <span
        v-else-if="game.status === 'failed' || game.status === 'aborted'"
        class="rounded bg-slate-200 px-2 py-0.5 text-xs font-medium text-slate-700 dark:bg-slate-800 dark:text-slate-300"
        data-test="not-played"
        >Not played</span
      >
      <span v-else class="text-slate-500">Scheduled</span>
    </span>
  </li>
</template>
