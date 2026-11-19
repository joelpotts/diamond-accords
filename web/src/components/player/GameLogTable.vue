<script setup lang="ts">
import { RouterLink } from 'vue-router'
import type { GameLogRowDTO } from '@/types/api'
import { battingSummary, pitchingSummary } from './statColumns'

defineOptions({ name: 'GameLogTable' })

// A player's games, newest first (E12.4): the day, the opponent, the result
// from the player's side and their line, each linking to the game.
defineProps<{ rows: readonly GameLogRowDTO[] }>()

const dateFmt = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' })

function when(r: GameLogRowDTO): string {
  const day = r.gameDay ? `Day ${r.gameDay}` : ''
  const date = r.endedAt ? dateFmt.format(new Date(r.endedAt)) : ''
  return [day, date].filter(Boolean).join(' · ') || '—'
}

function result(r: GameLogRowDTO): string {
  const us = r.home ? r.score.home : r.score.away
  const them = r.home ? r.score.away : r.score.home
  return `${us > them ? 'W' : us < them ? 'L' : 'T'} ${us}-${them}`
}

function line(r: GameLogRowDTO): string {
  return [r.batting ? battingSummary(r.batting) : '', r.pitching ? pitchingSummary(r.pitching) : '']
    .filter(Boolean)
    .join(' · ')
}
</script>

<template>
  <div class="overflow-x-auto rounded-lg border border-slate-200 dark:border-slate-800">
    <table class="w-full text-sm" data-test="game-log">
      <thead class="bg-slate-50 text-xs text-slate-600 dark:bg-slate-800/60 dark:text-slate-300">
        <tr>
          <th scope="col" class="px-3 py-1.5 text-left font-medium">Date</th>
          <th scope="col" class="px-3 py-1.5 text-left font-medium">Opponent</th>
          <th scope="col" class="px-3 py-1.5 text-left font-medium">Result</th>
          <th scope="col" class="px-3 py-1.5 text-left font-medium">Line</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
        <tr v-for="r in rows" :key="r.gameId" data-test="game-log-row">
          <td class="px-3 py-1.5 whitespace-nowrap text-slate-600 dark:text-slate-400">
            {{ when(r) }}
          </td>
          <td class="px-3 py-1.5 whitespace-nowrap">{{ r.home ? 'vs' : '@' }} {{ r.opponent }}</td>
          <td class="px-3 py-1.5 whitespace-nowrap tabular-nums">
            <RouterLink
              :to="{ name: 'game', params: { id: r.gameId } }"
              class="font-medium text-sky-700 underline-offset-2 hover:underline dark:text-sky-400"
              >{{ result(r) }}</RouterLink
            >
          </td>
          <td class="px-3 py-1.5 whitespace-nowrap tabular-nums">{{ line(r) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
