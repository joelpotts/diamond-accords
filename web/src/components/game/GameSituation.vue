<script setup lang="ts">
import MonoTag from '@/components/ds/MonoTag.vue'
import OutsPips from '@/components/ds/OutsPips.vue'
import BasesDiamond from '@/components/ds/BasesDiamond.vue'
import type { Situation } from '@/types/game'
import { ordinal } from '@/utils/format'

defineOptions({ name: 'GameSituation' })

// Where a game stands (the Game page's live header, the Replay scoreboard):
// the inning (TOP or BOT and its number), the count, the outs pips and the
// bases. Its parent places it (class goes on the dl).
defineProps<{ situation: Situation }>()
</script>

<template>
  <dl
    class="m-0 grid grid-cols-[auto_auto_auto_auto] justify-start gap-x-4 gap-y-1.5 md:gap-x-6"
    data-test="situation"
  >
    <div class="flex flex-col gap-1.5">
      <dt class="label-mono">Inning</dt>
      <dd class="m-0 flex items-center gap-2">
        <MonoTag tone="accent-2">{{ situation.half === 'top' ? 'Top' : 'Bot' }}</MonoTag>
        <span class="font-display text-2xl leading-none">{{ ordinal(situation.inning) }}</span>
      </dd>
    </div>
    <div class="flex flex-col gap-1.5">
      <dt class="label-mono">Count</dt>
      <dd
        class="m-0 font-display text-2xl leading-none whitespace-nowrap"
        :aria-label="`${situation.balls} balls, ${situation.strikes} strikes`"
        data-test="count"
      >
        {{ situation.balls }}-{{ situation.strikes }}
      </dd>
    </div>
    <div class="flex flex-col gap-1.5">
      <dt class="label-mono">Outs</dt>
      <dd class="m-0"><OutsPips :outs="situation.outs" /></dd>
    </div>
    <div class="flex flex-col gap-1.5">
      <dt class="label-mono">Bases</dt>
      <dd class="m-0">
        <BasesDiamond
          :first="situation.bases[0]"
          :second="situation.bases[1]"
          :third="situation.bases[2]"
        />
      </dd>
    </div>
  </dl>
</template>
