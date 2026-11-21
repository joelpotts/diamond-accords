<script setup lang="ts">
import { computed } from 'vue'
import type { LineScoreModel } from '@/game/lineScore'
import type { Half } from '@/types/events'

defineOptions({ name: 'GameLineScore' })

// The Game page's line score (redesign): innings 1..max(9, played), then
// R, H, E. An inning a team scored in is filled with accent; R sits on
// raised. The half being played (live) is outlined. A real table; it
// scrolls inside its own box when a long game doesn't fit a phone.
const props = defineProps<{
  model: LineScoreModel
  away: { abbrev: string; name: string }
  home: { abbrev: string; name: string }
  current?: { inning: number; half: Half }
  final?: boolean
  /** the phone sizes at every width (the Replay scoreboard's narrow column) */
  compact?: boolean
}>()
// classes that apply from md, unless compact
const md = (c: string) => (props.compact ? '' : c)

const columns = computed(() =>
  Math.max(
    9,
    props.model.innings.away.length,
    props.model.innings.home.length,
    props.current?.inning ?? 0,
  ),
)
const rows = computed(() => [
  { side: 'away' as const, team: props.away, half: 'top' as Half },
  { side: 'home' as const, team: props.home, half: 'bottom' as Half },
])

/** A cell: runs, blank when unplayed, X when a final's home half wasn't needed. */
function cell(side: 'away' | 'home', i: number): string {
  const runs = props.model.innings[side][i]
  if (runs !== undefined) return String(runs)
  const last = props.model.innings.away.length
  const homeLeads = props.model.totals.home.r > props.model.totals.away.r
  if (side === 'home' && props.final && homeLeads && i === last - 1) return 'X'
  return ''
}
const isCurrent = (half: Half, i: number) =>
  !props.final && props.current?.half === half && props.current.inning === i + 1
const runsIn = (side: 'away' | 'home', i: number) => (props.model.innings[side][i] ?? 0) > 0

const head = 'py-2 text-center font-mono text-[11px] font-bold text-muted'
</script>

<template>
  <div class="overflow-x-auto">
    <table
      :class="[
        'w-full min-w-[300px] border-2 border-line font-display text-[13px]',
        md('md:min-w-[560px] md:text-base'),
      ]"
      data-test="line-score"
    >
      <caption class="sr-only">
        Line score
      </caption>
      <thead>
        <tr>
          <th scope="col" :class="['w-11', md('md:w-[72px]')]">
            <span class="sr-only">Team</span>
          </th>
          <th v-for="i in columns" :key="i" scope="col" :class="head">
            <abbr :title="`Inning ${i}`" class="no-underline">{{ i }}</abbr>
          </th>
          <th scope="col" :class="head"><abbr title="Runs" class="no-underline">R</abbr></th>
          <th scope="col" :class="head"><abbr title="Hits" class="no-underline">H</abbr></th>
          <th scope="col" :class="head"><abbr title="Errors" class="no-underline">E</abbr></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in rows" :key="r.side" class="border-t-2 border-raised" :data-side="r.side">
          <th scope="row" class="py-2 pl-2.5 text-left font-normal md:pl-2.5">
            <abbr :title="r.team.name" class="no-underline">{{ r.team.abbrev }}</abbr>
          </th>
          <td
            v-for="(_, i) in columns"
            :key="i"
            :class="[
              'min-w-[22px] py-2 text-center tabular-nums',
              md('md:min-w-[34px]'),
              runsIn(r.side, i) ? 'bg-accent text-on-accent' : 'text-muted',
              isCurrent(r.half, i) ? 'shadow-[inset_0_0_0_2px_var(--accent)]' : '',
            ]"
            :data-current="isCurrent(r.half, i) || undefined"
          >
            {{ cell(r.side, i) }}
          </td>
          <td
            :class="[
              'min-w-7 bg-raised py-2 text-center text-[15px] tabular-nums',
              md('md:min-w-10 md:text-[19px]'),
            ]"
            data-test="runs"
          >
            {{ model.totals[r.side].r }}
          </td>
          <td :class="['min-w-7 py-2 text-center tabular-nums', md('md:min-w-10')]">
            {{ model.totals[r.side].h }}
          </td>
          <td :class="['min-w-7 py-2 text-center tabular-nums', md('md:min-w-10')]">
            {{ model.totals[r.side].e }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
