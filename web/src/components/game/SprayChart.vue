<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import SprayLegend from './SprayLegend.vue'
import {
  HIT_TYPE_LABEL,
  HIT_TYPE_SHAPE,
  OUTCOME_COLOR,
  OUTCOME_LABEL,
  SprayTracker,
  fenceDistance,
  filterPoints,
  markerPath,
  summaryLabel,
  toXY,
  type SprayPoint,
  type TeamFilter,
} from '@/game/sprayModel'
import type { PlayerMeta } from '@/composables/useGamePlayers'
import type { EngineEvent } from '@/types/events'

// The spray chart (E12.5): where every ball in play of the game landed, and
// what came of it. Plain SVG, in feet from home plate, no animation. It
// takes the events (live: the whole log; replay: what has been played) and
// the lineups, for names.
defineOptions({ name: 'SprayChart' })

const props = defineProps<{
  events: readonly EngineEvent[]
  players: ReadonlyMap<string, PlayerMeta>
  awayAbbrev: string
  homeAbbrev: string
}>()

// Pair balls with outcomes as events arrive.
const tracker = new SprayTracker()
const all = shallowRef<readonly SprayPoint[]>([])
watch(
  () => [props.events, props.events.length, props.events[props.events.length - 1]?.seq] as const,
  () => {
    all.value = tracker.sync(props.events)
  },
  { immediate: true },
)

// Filters.
const team = ref<TeamFilter>('both')
const batterSel = ref('')
const nameOf = (id: string): string => props.players.get(id)?.player.displayName ?? id
const batters = computed(() => {
  const ids = [...new Set(filterPoints(all.value, team.value).map((p) => p.batterId))]
  return ids.map((id) => ({ id, name: nameOf(id) })).sort((a, b) => a.name.localeCompare(b.name))
})
const batterId = computed(() =>
  batters.value.some((b) => b.id === batterSel.value) ? batterSel.value : '',
)
const points = computed(() => filterPoints(all.value, team.value, batterId.value || undefined))
const label = computed(() => summaryLabel(points.value))

// Geometry, in feet. The chart is y-up; SVG is y-down, so y is negated.
const VIEW = { x: -350, y: -450, w: 700, h: 470 }
const viewBox = `${VIEW.x} ${VIEW.y} ${VIEW.w} ${VIEW.h}`
const R = 9
const line = (d: number, deg: number) => {
  const { x, y } = toXY(d, deg)
  return `${x.toFixed(1)},${(-y).toFixed(1)}`
}
const foulLines = `M${line(440, -45)}L0,0L${line(440, 45)}`
const fence =
  'M' +
  Array.from({ length: 31 }, (_, i) => line(fenceDistance(-45 + i * 3), -45 + i * 3)).join('L')
// The infield: bases 90 ft apart, and the dirt's arc 95 ft from the mound.
const B = 90 / Math.SQRT2
const diamond = `M0,0L${B.toFixed(1)},${-B.toFixed(1)}L0,${-(2 * B).toFixed(1)}L${-B.toFixed(1)},${-B.toFixed(1)}z`
const infieldArc =
  'M' +
  Array.from({ length: 21 }, (_, i) => {
    const a = (-60 + i * 6) * (Math.PI / 180)
    return `${(95 * Math.sin(a)).toFixed(1)},${-(60.5 + 95 * Math.cos(a)).toFixed(1)}`
  }).join('L')

const placed = computed(() =>
  points.value.map((p) => {
    const { x, y } = toXY(p.distanceFt, p.spray)
    return { p, cx: x, cy: -y, d: markerPath(HIT_TYPE_SHAPE[p.hitType], x, -y, R) }
  }),
)

// The point being looked at (hover or focus) and the roving tabindex.
const active = ref<number | null>(null)
const focusIdx = ref(0)
const rovingIdx = computed(() => Math.min(focusIdx.value, Math.max(0, points.value.length - 1)))
const activePoint = computed(() => points.value.find((p) => p.seq === active.value))

function describe(p: SprayPoint): string {
  const dist = `${p.estimated ? '~' : ''}${Math.round(p.distanceFt)} ft`
  return [
    `${p.half === 'top' ? 'Top' : 'Bottom'} ${p.inning}`,
    nameOf(p.batterId),
    OUTCOME_LABEL[p.outcome],
    `${HIT_TYPE_LABEL[p.hitType]}, ${p.exitVelo.toFixed(1)} mph, ${p.launchAngle.toFixed(1)}°`,
    dist,
  ].join(' · ')
}

function onKey(e: KeyboardEvent, i: number): void {
  const n = points.value.length
  const to: Record<string, number> = {
    ArrowRight: Math.min(n - 1, i + 1),
    ArrowDown: Math.min(n - 1, i + 1),
    ArrowLeft: Math.max(0, i - 1),
    ArrowUp: Math.max(0, i - 1),
    Home: 0,
    End: n - 1,
  }
  const next = to[e.key]
  if (next === undefined) return
  e.preventDefault()
  focusIdx.value = next
  const el = (e.currentTarget as SVGElement).parentElement?.children[next] as SVGElement | undefined
  el?.focus()
}

const teamOptions = computed(() => [
  { id: 'both', label: 'Both teams' },
  { id: 'away', label: props.awayAbbrev },
  { id: 'home', label: props.homeAbbrev },
])
</script>

<template>
  <section class="space-y-2" data-test="spray-chart">
    <h2 class="text-lg font-semibold">Spray chart</h2>
    <div class="flex flex-wrap items-center gap-2 text-sm">
      <label class="flex items-center gap-1">
        <span class="text-slate-600 dark:text-slate-400">Team</span>
        <select
          v-model="team"
          class="rounded border border-slate-300 bg-white px-1 py-0.5 dark:border-slate-700 dark:bg-slate-900"
          data-test="spray-team"
        >
          <option v-for="o in teamOptions" :key="o.id" :value="o.id">{{ o.label }}</option>
        </select>
      </label>
      <label class="flex items-center gap-1">
        <span class="text-slate-600 dark:text-slate-400">Batter</span>
        <select
          v-model="batterSel"
          class="max-w-40 rounded border border-slate-300 bg-white px-1 py-0.5 dark:border-slate-700 dark:bg-slate-900"
          data-test="spray-batter"
        >
          <option value="">All batters</option>
          <option v-for="b in batters" :key="b.id" :value="b.id">{{ b.name }}</option>
        </select>
      </label>
    </div>

    <svg
      :viewBox="viewBox"
      role="img"
      :aria-label="label"
      class="block h-auto w-full max-w-[480px] min-w-[300px] rounded-md border border-slate-200 bg-emerald-50 dark:border-slate-800 dark:bg-slate-900"
      data-test="spray-svg"
    >
      <g fill="none" stroke="#94a3b8" stroke-width="2">
        <path :d="foulLines" />
        <path :d="fence" stroke="#475569" stroke-width="3" />
        <path :d="infieldArc" />
        <path :d="diamond" />
      </g>
      <g>
        <g
          v-for="(item, i) in placed"
          :key="item.p.seq"
          :tabindex="i === rovingIdx ? 0 : -1"
          role="img"
          :aria-label="describe(item.p)"
          class="cursor-pointer outline-none"
          :data-test="'spray-point'"
          :data-outcome="item.p.outcome"
          :data-estimated="item.p.estimated"
          @mouseenter="active = item.p.seq"
          @mouseleave="active = null"
          @focus="((active = item.p.seq), (focusIdx = i))"
          @blur="active = null"
          @keydown="onKey($event, i)"
        >
          <circle
            v-if="active === item.p.seq"
            :cx="item.cx"
            :cy="item.cy"
            :r="R + 6"
            fill="none"
            stroke="#0ea5e9"
            stroke-width="3"
          />
          <path
            :d="item.d"
            :fill="
              item.p.estimated && item.p.outcome !== 'pending'
                ? 'none'
                : OUTCOME_COLOR[item.p.outcome]
            "
            :stroke="OUTCOME_COLOR[item.p.outcome]"
            stroke-width="3"
          />
        </g>
      </g>
    </svg>

    <p class="min-h-5 text-sm text-slate-700 dark:text-slate-300" data-test="spray-tooltip">
      <template v-if="activePoint">{{ describe(activePoint) }}</template>
      <template v-else-if="!points.length">No balls in play yet.</template>
    </p>

    <SprayLegend />

    <details class="text-sm" data-test="spray-table">
      <summary class="cursor-pointer font-medium">Table of balls in play</summary>
      <div class="mt-1 overflow-x-auto">
        <table class="w-full text-left text-xs">
          <caption class="sr-only">
            {{
              label
            }}
          </caption>
          <thead>
            <tr>
              <th scope="col" class="pr-3">Inning</th>
              <th scope="col" class="pr-3">Batter</th>
              <th scope="col" class="pr-3">Result</th>
              <th scope="col" class="pr-3">Zone</th>
              <th scope="col">Distance</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in points" :key="p.seq" data-test="spray-row">
              <td class="pr-3">{{ p.half === 'top' ? 'Top' : 'Bot' }} {{ p.inning }}</td>
              <td class="pr-3">{{ nameOf(p.batterId) }}</td>
              <td class="pr-3">{{ OUTCOME_LABEL[p.outcome] }}</td>
              <td class="pr-3">{{ p.zone.replace(/_/g, ' ') }}</td>
              <td>{{ p.estimated ? '~' : '' }}{{ Math.round(p.distanceFt) }} ft</td>
            </tr>
          </tbody>
        </table>
      </div>
    </details>
  </section>
</template>
