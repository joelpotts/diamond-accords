<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { apiGet } from '@/api/client'
import {
  createSeason,
  fastForwardSeason,
  getSeal,
  getSeasonStatus,
  isTokenRejected,
  listFailedGames,
  replayGame,
  seasonAction,
  setSeal,
  setSeasonPace,
  type SeasonAction,
} from '@/api/admin'
import { qk } from '@/api/queryClient'
import { useAdminToken } from '@/composables/useAdminToken'
import type { SeasonCreateRequest, SeasonsResponse } from '@/types/api'
import { WEEKDAYS, seasonActions, validateSeasonForm, type SeasonForm } from './seasonActions'

defineOptions({ name: 'SeasonControls' })

// The Season panel on /admin (E11.7): create a season, start, pause and
// resume it, change its pace, fast-forward it, watch its status (every
// 10 s) and replay the games that failed. In dev, seal or unseal its stats
// to check the sealed pages (GET/PUT /admin/seasons/{id}/seal).
const props = withDefaults(defineProps<{ refreshMs?: number }>(), { refreshMs: 10_000 })

const client = useQueryClient()
const token = useAdminToken()

const seasons = useQuery({
  queryKey: qk.seasons(),
  queryFn: () => apiGet<SeasonsResponse>('/seasons'),
  retry: false,
})
const selected = ref('')
// Default to the newest season that isn't over (the list is newest first).
watch(
  () => seasons.data.value?.seasons,
  (list) => {
    if (!list?.length || list.some((s) => s.id === selected.value)) return
    selected.value = (list.find((s) => s.status !== 'completed') ?? list[0])!.id
  },
  { immediate: true },
)

const status = useQuery({
  queryKey: computed(() => qk.seasonStatus(selected.value)),
  queryFn: () => getSeasonStatus(selected.value),
  enabled: computed(() => selected.value !== ''),
  refetchInterval: props.refreshMs,
  refetchIntervalInBackground: false,
})
const failed = useQuery({
  queryKey: computed(() => qk.failedGames(selected.value)),
  queryFn: () => listFailedGames(selected.value),
  enabled: computed(() => selected.value !== ''),
  refetchInterval: props.refreshMs,
  refetchIntervalInBackground: false,
})
const actions = computed(() => seasonActions(status.data.value?.status))

function refresh(): void {
  void client.invalidateQueries({ queryKey: ['admin'] })
  void client.invalidateQueries({ queryKey: qk.seasons() })
}
function onError(err: unknown): void {
  if (isTokenRejected(err)) token.reject()
}
const errorOf = (err: unknown) => (err && !isTokenRejected(err) ? (err as Error).message : '')

// ---------------------------------------------------------------- create

const form = reactive<SeasonForm>({
  name: '',
  teams: '20',
  gamesPerTeam: '114',
  slotMinutes: '60',
  startsAt: '',
  seed: '',
  restDays: ['saturday', 'sunday'],
})
const leagues = ref('2')
const divisions = ref('2')
const touched = ref(false)
const problem = computed(() => {
  const p = validateSeasonForm(form)
  if (p) return p
  if (!/^\d+$/.test(leagues.value) || !/^\d+$/.test(divisions.value))
    return 'Leagues and divisions must be whole numbers.'
  return ''
})
const create = useMutation({
  mutationFn: (req: SeasonCreateRequest) => createSeason(req),
  onSuccess: (res) => {
    selected.value = res.id
    refresh()
  },
  onError,
})

function submitCreate(): void {
  touched.value = true
  if (problem.value) return
  const req: SeasonCreateRequest = {
    teams: Number(form.teams),
    leagues: Number(leagues.value),
    divisionsPerLeague: Number(divisions.value),
    gamesPerTeam: Number(form.gamesPerTeam),
    slotLength: `${Number(form.slotMinutes)}m`,
    // The datetime input has no zone: the season's times are UTC.
    startsAt: `${form.startsAt}:00Z`,
    restDays: [...form.restDays],
  }
  if (form.name.trim()) req.name = form.name.trim()
  if (form.seed.trim()) req.seed = form.seed.trim()
  create.mutate(req)
}

// ---------------------------------------------------------------- control

const control = useMutation({
  mutationFn: (a: SeasonAction) => seasonAction(selected.value, a),
  onSuccess: refresh,
  onError,
})
const pace = ref('')
const paceProblem = computed(() =>
  pace.value.trim() === '' || !(Number(pace.value) >= 0)
    ? 'The pace must be a number, 0 or more.'
    : '',
)
const speed = useMutation({
  mutationFn: (p: number) => setSeasonPace(selected.value, p),
  onSuccess: refresh,
  onError,
})
const through = ref('')
const forward = useMutation({
  mutationFn: (day: number) => fastForwardSeason(selected.value, day),
  onSuccess: refresh,
  onError,
})
function fastForward(): void {
  const day = through.value.trim() === '' ? 0 : Number(through.value)
  if (!Number.isInteger(day) || day < 0) return
  const what = day ? `every game through game-day ${day}` : 'every remaining game'
  if (window.confirm(`Run ${what} of ${selected.value} in fast mode now?`)) forward.mutate(day)
}
const replay = useMutation({
  mutationFn: (id: string) => replayGame(id),
  onSuccess: refresh,
  onError,
})
function replayFailed(id: string): void {
  if (window.confirm(`Replay ${id} from the start? Its stored events are deleted first.`))
    replay.mutate(id)
}

// ---------------------------------------------------------------- seal (dev)

const seal = useQuery({
  queryKey: computed(() => qk.seal(selected.value)),
  queryFn: () => getSeal(selected.value),
  enabled: computed(() => selected.value !== ''),
  retry: false,
})
const toggleSeal = useMutation({
  mutationFn: (sealed: boolean) => setSeal(selected.value, sealed),
  // every page's data may change: refetch it all
  onSuccess: () => void client.invalidateQueries(),
  onError,
})
function doToggleSeal(): void {
  const sealed = seal.data.value?.statsSealed
  if (sealed === undefined) return
  const what = sealed
    ? `Unseal the stats of ${selected.value}? The pages show its numbers before the Audit.`
    : `Seal the stats of ${selected.value}? The pages hide its numbers until you unseal them or the Audit runs.`
  if (window.confirm(what)) toggleSeal.mutate(!sealed)
}

const controlError = computed(
  () =>
    errorOf(toggleSeal.error.value) ||
    errorOf(control.error.value) ||
    errorOf(speed.error.value) ||
    errorOf(forward.error.value) ||
    errorOf(replay.error.value),
)

const field =
  'w-full rounded border border-slate-300 bg-white px-2 py-1.5 text-sm focus-visible:outline-2 focus-visible:outline-sky-500 dark:border-slate-700 dark:bg-slate-950'
const button =
  'rounded bg-sky-700 px-3 py-1.5 text-sm font-medium text-white disabled:cursor-not-allowed disabled:opacity-40'
const time = (iso: string | null | undefined) =>
  iso ? iso.replace('T', ' ').replace('Z', ' UTC') : '—'
</script>

<template>
  <div class="space-y-6" data-test="season-controls">
    <!-- Which season -->
    <label v-if="seasons.data.value?.seasons.length" class="block max-w-sm space-y-1 text-sm">
      <span class="font-medium">Season</span>
      <select v-model="selected" :class="field" data-test="season-select">
        <option v-for="s in seasons.data.value.seasons" :key="s.id" :value="s.id">
          {{ s.id }} · {{ s.name }} ({{ s.status }})
        </option>
      </select>
    </label>
    <p v-else-if="!seasons.isLoading.value" class="text-sm text-slate-500" data-test="no-seasons">
      No season yet: create one below.
    </p>

    <!-- Status and controls -->
    <div v-if="status.data.value" class="space-y-3" data-test="season-status">
      <dl
        class="grid grid-cols-2 gap-x-4 gap-y-1 rounded-lg border border-slate-200 bg-white p-3 text-sm sm:grid-cols-4 dark:border-slate-800 dark:bg-slate-900"
      >
        <dt class="text-slate-500">Status</dt>
        <dd class="font-semibold" data-test="status">{{ status.data.value.status }}</dd>
        <dt class="text-slate-500">Game-day</dt>
        <dd>{{ status.data.value.currentGameDay }} of {{ status.data.value.gameDays }}</dd>
        <dt class="text-slate-500">Next slot</dt>
        <dd>{{ time(status.data.value.nextSlotAt) }}</dd>
        <dt class="text-slate-500">Games final</dt>
        <dd>{{ status.data.value.final }} of {{ status.data.value.totalGames }}</dd>
        <dt class="text-slate-500">Running</dt>
        <dd>{{ status.data.value.live }} live, {{ status.data.value.fast }} fast</dd>
        <dt class="text-slate-500">Waiting</dt>
        <dd>{{ status.data.value.queued }} due ({{ status.data.value.behind }} behind)</dd>
        <dt class="text-slate-500">Failed</dt>
        <dd>{{ status.data.value.failed }}</dd>
        <dt class="text-slate-500">Pace</dt>
        <dd>{{ status.data.value.paceMultiplier }}</dd>
      </dl>

      <div
        v-if="seal.data.value"
        class="flex flex-wrap items-center gap-2 text-sm"
        data-test="season-seal"
      >
        <span>
          Stats:
          <strong data-test="seal-state">{{
            seal.data.value.statsSealed ? 'sealed' : 'open'
          }}</strong>
          <span
            v-if="seal.data.value.statsSealed && seal.data.value.unsealsAt"
            class="text-slate-500"
          >
            (Audit {{ time(seal.data.value.unsealsAt) }})</span
          >
        </span>
        <button
          v-if="seal.data.value.canToggle"
          type="button"
          :class="button"
          :disabled="toggleSeal.isPending.value"
          data-test="seal-toggle"
          @click="doToggleSeal"
        >
          {{ seal.data.value.statsSealed ? 'Unseal stats' : 'Seal stats' }}
        </button>
        <span v-else class="text-slate-500" data-test="seal-dev-only"
          >(toggle: APP_ENV=dev only)</span
        >
      </div>

      <div class="flex flex-wrap gap-2">
        <button
          v-for="a in ['start', 'pause', 'resume'] as const"
          :key="a"
          type="button"
          :class="button"
          :disabled="!actions[a] || control.isPending.value"
          :data-test="`season-${a}`"
          @click="control.mutate(a)"
        >
          {{ a[0]!.toUpperCase() + a.slice(1) }}
        </button>
      </div>

      <div class="flex flex-wrap items-end gap-2">
        <label class="block space-y-1 text-sm">
          <span class="font-medium">Pace multiplier</span>
          <input
            v-model="pace"
            inputmode="decimal"
            :class="field"
            placeholder="1"
            data-test="pace"
          />
        </label>
        <button
          type="button"
          :class="button"
          :disabled="!actions.speed || !!paceProblem || speed.isPending.value"
          data-test="season-speed"
          @click="speed.mutate(Number(pace))"
        >
          Set pace
        </button>
        <label class="block space-y-1 text-sm">
          <span class="font-medium"
            >Through game-day <span class="font-normal text-slate-500">(blank: all)</span></span
          >
          <input v-model="through" inputmode="numeric" :class="field" data-test="through" />
        </label>
        <button
          type="button"
          :class="button"
          :disabled="!actions.fastForward || forward.isPending.value"
          data-test="season-fast-forward"
          @click="fastForward"
        >
          Fast-forward
        </button>
      </div>
      <p
        v-if="forward.data.value"
        class="text-sm text-slate-600 dark:text-slate-300"
        data-test="forwarded"
      >
        Running {{ forward.data.value.games }} games in fast mode.
      </p>
      <p v-if="controlError" role="alert" class="text-sm text-rose-700" data-test="control-error">
        {{ controlError }}
      </p>
    </div>

    <!-- Failed games -->
    <section v-if="failed.data.value?.games.length" class="space-y-2" data-test="failed-games">
      <h3 class="font-semibold">Failed games</h3>
      <ul
        class="divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900"
      >
        <li
          v-for="g in failed.data.value.games"
          :key="g.id"
          class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-sm"
          :data-game="g.id"
        >
          <span>
            <span class="font-semibold">{{ g.away.abbrev }} @ {{ g.home.abbrev }}</span>
            <template v-if="g.gameDay"> · game-day {{ g.gameDay }}</template>
            <span class="block font-mono text-xs text-slate-500"
              >{{ g.id }} · {{ g.failureReason }}</span
            >
          </span>
          <button
            type="button"
            :class="button"
            :disabled="replay.isPending.value"
            data-test="replay"
            @click="replayFailed(g.id)"
          >
            Replay
          </button>
        </li>
      </ul>
    </section>

    <!-- Create -->
    <form
      class="max-w-xl space-y-3"
      novalidate
      data-test="season-form"
      @submit.prevent="submitCreate"
    >
      <h3 class="font-semibold">New season</h3>
      <div class="grid gap-3 sm:grid-cols-3">
        <label class="block space-y-1 text-sm">
          <span class="font-medium">Teams</span>
          <input v-model="form.teams" inputmode="numeric" :class="field" data-test="teams" />
        </label>
        <label class="block space-y-1 text-sm">
          <span class="font-medium">Leagues</span>
          <input v-model="leagues" inputmode="numeric" :class="field" data-test="leagues" />
        </label>
        <label class="block space-y-1 text-sm">
          <span class="font-medium">Divisions per league</span>
          <input v-model="divisions" inputmode="numeric" :class="field" data-test="divisions" />
        </label>
        <label class="block space-y-1 text-sm">
          <span class="font-medium">Games per team</span>
          <input v-model="form.gamesPerTeam" inputmode="numeric" :class="field" data-test="games" />
        </label>
        <label class="block space-y-1 text-sm">
          <span class="font-medium">Slot (minutes)</span>
          <input v-model="form.slotMinutes" inputmode="numeric" :class="field" data-test="slot" />
        </label>
        <label class="block space-y-1 text-sm">
          <span class="font-medium">Starts (UTC)</span>
          <input v-model="form.startsAt" type="datetime-local" :class="field" data-test="starts" />
        </label>
        <label class="block space-y-1 text-sm">
          <span class="font-medium"
            >Name <span class="font-normal text-slate-500">(optional)</span></span
          >
          <input v-model="form.name" :class="field" data-test="name" />
        </label>
        <label class="block space-y-1 text-sm">
          <span class="font-medium"
            >Seed <span class="font-normal text-slate-500">(optional)</span></span
          >
          <input
            v-model="form.seed"
            inputmode="numeric"
            :class="field"
            placeholder="1"
            data-test="seed"
          />
        </label>
      </div>
      <fieldset class="text-sm">
        <legend class="font-medium">Rest days (no games)</legend>
        <label
          v-for="d in WEEKDAYS"
          :key="d"
          class="mr-3 inline-flex items-center gap-1 capitalize"
        >
          <input v-model="form.restDays" type="checkbox" :value="d" :data-test="`rest-${d}`" />
          {{ d }}
        </label>
      </fieldset>
      <p
        v-if="touched && problem"
        role="alert"
        class="text-sm text-rose-700"
        data-test="form-problem"
      >
        {{ problem }}
      </p>
      <p
        v-if="errorOf(create.error.value)"
        role="alert"
        class="text-sm text-rose-700"
        data-test="create-error"
      >
        {{ errorOf(create.error.value) }}
      </p>
      <p
        v-if="create.data.value"
        class="text-sm text-slate-600 dark:text-slate-300"
        data-test="created"
      >
        Created {{ create.data.value.id }}: {{ create.data.value.totalGames }} games over
        {{ create.data.value.gameDays }} game-days.
      </p>
      <button type="submit" :class="button" :disabled="create.isPending.value" data-test="create">
        Create season
      </button>
    </form>
  </div>
</template>
