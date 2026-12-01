<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import SprayLegend from './SprayLegend.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import SelectField from '@/components/ds/SelectField.vue'
import Button from '@/components/ds/Button.vue'
import {
  HIT_TYPE_LABEL,
  HIT_TYPE_SHAPE,
  OUTCOME_COLOR,
  OUTCOME_LABEL,
  SprayTracker,
  countPoints,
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

// The spray chart (E12.5; restyled with the Game redesign): where every
// ball in play of the game landed, and what came of it. Colour is the
// result (out, hit, home run, error), shape the kind of contact; a faded
// mark's distance is estimated. Plain SVG, in feet from home plate, no
// animation. It takes the events (live: the whole log; replay: what has
// been played) and the lineups, for names.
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
  { value: 'both' as const, label: 'Both' },
  { value: 'away' as const, label: props.awayAbbrev },
  { value: 'home' as const, label: props.homeAbbrev },
])
// "67 balls in play · 19 hits"
const meta = computed(() => {
  const c = countPoints(points.value)
  return `${c.total} ${c.total === 1 ? 'ball' : 'balls'} in play · ${c.hits} ${c.hits === 1 ? 'hit' : 'hits'}`
})
const tableOpen = ref(false)
// Fair territory (home plate to the fence) and the infield dirt, closed.
const field = 'M0,0' + fence.replace(/^M/, 'L') + 'Z'
const dirt = 'M0,0' + infieldArc.replace(/^M/, 'L') + 'Z'
</script>

<template>
  <section
    aria-labelledby="spray-heading"
    class="flex min-w-0 flex-col gap-3.5"
    data-test="spray-chart"
  >
    <SectionTitle id="spray-heading" alt>
      Spray chart
      <template #aside>
        <span class="text-sm font-medium text-muted" data-test="spray-meta">{{ meta }}</span>
      </template>
    </SectionTitle>
    <div class="flex flex-wrap items-center gap-2">
      <ToggleGroup
        v-model="team"
        label="Team"
        :options="teamOptions"
        dense
        data-test="spray-team"
      />
      <SelectField
        v-model="batterSel"
        label="Batter"
        select-class="max-w-[200px]"
        data-test="spray-batter"
      >
        <option value="">All batters</option>
        <option v-for="b in batters" :key="b.id" :value="b.id">{{ b.name }}</option>
      </SelectField>
    </div>

    <div class="border-2 border-line bg-surface p-2.5">
      <svg
        :viewBox="viewBox"
        role="img"
        :aria-label="label"
        class="block h-auto w-full"
        data-test="spray-svg"
      >
        <path :d="field" fill="var(--raised)" stroke="var(--line)" stroke-width="5" />
        <path :d="dirt" fill="var(--bg)" stroke="var(--line)" stroke-width="3" />
        <path :d="diamond" fill="none" stroke="var(--muted)" stroke-width="3" />
        <g>
          <g
            v-for="(item, i) in placed"
            :key="item.p.seq"
            :tabindex="i === rovingIdx ? 0 : -1"
            role="img"
            :aria-label="describe(item.p)"
            class="cursor-pointer outline-none"
            data-test="spray-point"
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
              :r="R + 7"
              fill="none"
              stroke="var(--link)"
              stroke-width="4"
            />
            <path
              :d="item.d"
              :fill="OUTCOME_COLOR[item.p.outcome]"
              :opacity="item.p.estimated ? 0.4 : 1"
              stroke="var(--surface)"
              stroke-width="2.5"
            />
          </g>
        </g>
      </svg>
    </div>

    <p class="m-0 min-h-5 text-sm font-semibold text-muted" data-test="spray-tooltip">
      <template v-if="activePoint">{{ describe(activePoint) }}</template>
      <template v-else-if="!points.length">No balls in play yet.</template>
    </p>

    <SprayLegend />

    <Button
      variant="ghost"
      class="self-start"
      :aria-expanded="tableOpen"
      aria-controls="spray-table"
      @click="tableOpen = !tableOpen"
      >{{ tableOpen ? 'Hide the table' : 'Table of balls in play' }}</Button
    >
    <div
      v-show="tableOpen"
      id="spray-table"
      class="max-h-80 overflow-y-auto border-2 border-line bg-surface"
      data-test="spray-table"
    >
      <table class="w-full border-collapse text-left text-sm font-semibold">
        <caption class="sr-only">
          {{
            label
          }}
        </caption>
        <thead
          class="bg-raised font-mono text-[11px] font-bold tracking-[0.06em] text-muted uppercase"
        >
          <tr>
            <th scope="col" class="px-3 py-2">Inning</th>
            <th scope="col" class="px-3 py-2">Batter</th>
            <th scope="col" class="px-3 py-2">Result</th>
            <th scope="col" class="px-3 py-2">Distance</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="p in points"
            :key="p.seq"
            class="border-t-2 border-raised"
            data-test="spray-row"
          >
            <td class="px-3 py-2 font-mono text-[11px] font-bold text-muted">
              {{ p.half === 'top' ? 'TOP' : 'BOT' }} {{ p.inning }}
            </td>
            <td class="px-3 py-2">{{ nameOf(p.batterId) }} · {{ HIT_TYPE_LABEL[p.hitType] }}</td>
            <td class="px-3 py-2 text-muted">{{ OUTCOME_LABEL[p.outcome] }}</td>
            <td class="px-3 py-2 text-muted">
              {{ p.estimated ? '~' : '' }}{{ Math.round(p.distanceFt) }} ft
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
