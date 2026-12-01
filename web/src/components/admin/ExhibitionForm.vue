<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { apiGet } from '@/api/client'
import { isTokenRejected, startExhibition } from '@/api/admin'
import { qk } from '@/api/queryClient'
import { useAdminToken } from '@/composables/useAdminToken'
import type { ExhibitionRequest, ExhibitionResponse, RunMode, TeamsResponse } from '@/types/api'

// Start an exhibition (E7.7): two teams, an optional seed, live or fast.
// Teams come from GET /teams; if that's unavailable, type the team ids.
const client = useQueryClient()
const token = useAdminToken()

const teams = useQuery({
  queryKey: qk.teams(),
  queryFn: () => apiGet<TeamsResponse>('/teams'),
  retry: false,
  staleTime: 5 * 60_000,
})
const typed = computed(() => teams.isError.value)

const picked = reactive({ away: '', home: '' })
const seed = ref('')
const mode = ref<RunMode>('live')
const touched = ref(false)

const validation = computed(() => {
  if (!picked.away.trim() || !picked.home.trim()) return 'Choose both teams.'
  if (picked.away.trim() === picked.home.trim()) return 'Choose two different teams.'
  if (seed.value.trim() && !/^\d{1,20}$/.test(seed.value.trim()))
    return 'The seed must be a whole number, or blank.'
  return ''
})

const started = ref<ExhibitionResponse | null>(null)
const start = useMutation({
  mutationFn: (req: ExhibitionRequest) => startExhibition(req),
  onSuccess: (res) => {
    started.value = res
    void client.invalidateQueries({ queryKey: qk.liveGames() })
  },
  onError: (err) => {
    if (isTokenRejected(err)) token.reject()
  },
})
const errorText = computed(() => {
  const err = start.error.value
  return err && !isTokenRejected(err) ? (err as Error).message : ''
})

function submit(): void {
  touched.value = true
  started.value = null
  if (validation.value) return
  const req: ExhibitionRequest = {
    awayTeamId: picked.away.trim(),
    homeTeamId: picked.home.trim(),
    mode: mode.value,
  }
  if (seed.value.trim()) req.seed = seed.value.trim()
  start.mutate(req)
}

const field =
  'w-full rounded border border-slate-300 bg-white px-2 py-1.5 text-sm focus-visible:outline-2 focus-visible:outline-sky-500 dark:border-slate-700 dark:bg-slate-950'
const teamLabel = (t: TeamsResponse['teams'][number]) => `${t.abbrev} · ${t.city} ${t.name}`
</script>

<template>
  <form class="max-w-xl space-y-4" novalidate data-test="exhibition-form" @submit.prevent="submit">
    <p
      v-if="typed"
      class="text-sm text-amber-700 dark:text-amber-400"
      data-test="teams-unavailable"
    >
      Team list unavailable: type the team ids.
    </p>
    <div class="grid gap-3 sm:grid-cols-2">
      <label v-for="side in ['away', 'home'] as const" :key="side" class="block space-y-1 text-sm">
        <span class="font-medium">{{ side === 'away' ? 'Away team' : 'Home team' }}</span>
        <input
          v-if="typed"
          v-model="picked[side]"
          :data-test="`${side}-input`"
          :class="field"
          placeholder="e.g. omnidyne-ironclads"
          :aria-invalid="touched && !!validation"
          :aria-describedby="touched && validation ? 'exhibition-problem' : undefined"
        />
        <select
          v-else
          v-model="picked[side]"
          :data-test="`${side}-select`"
          :class="field"
          :disabled="teams.isLoading.value"
          :aria-invalid="touched && !!validation"
          :aria-describedby="touched && validation ? 'exhibition-problem' : undefined"
        >
          <option value="">{{ teams.isLoading.value ? 'Loading teams…' : 'Choose a team' }}</option>
          <option v-for="t in teams.data.value?.teams ?? []" :key="t.id" :value="t.id">
            {{ teamLabel(t) }}
          </option>
        </select>
      </label>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block space-y-1 text-sm">
        <span class="font-medium"
          >Seed <span class="font-normal text-slate-500">(optional)</span></span
        >
        <input
          v-model="seed"
          inputmode="numeric"
          :class="field"
          placeholder="random"
          data-test="seed"
          :aria-describedby="touched && validation ? 'exhibition-problem' : undefined"
        />
      </label>
      <fieldset class="space-y-1 text-sm">
        <legend class="font-medium">Mode</legend>
        <div class="flex gap-4 pt-1.5">
          <label class="flex items-center gap-1.5"
            ><input v-model="mode" type="radio" value="live" /> Live (paced)</label
          >
          <label class="flex items-center gap-1.5"
            ><input v-model="mode" type="radio" value="fast" data-test="mode-fast" /> Fast</label
          >
        </div>
      </fieldset>
    </div>

    <p
      v-if="touched && validation"
      id="exhibition-problem"
      class="text-sm text-rose-700 dark:text-rose-400"
      role="alert"
      data-test="validation"
    >
      {{ validation }}
    </p>
    <p
      v-if="errorText"
      class="text-sm text-rose-700 dark:text-rose-400"
      role="alert"
      data-test="api-error"
    >
      {{ errorText }}
    </p>

    <button
      type="submit"
      :disabled="start.isPending.value"
      class="rounded bg-slate-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-500 dark:bg-slate-100 dark:text-slate-900"
      data-test="start"
    >
      {{ start.isPending.value ? 'Starting…' : 'Start exhibition' }}
    </button>

    <p
      v-if="started"
      class="rounded-md border border-emerald-300 bg-emerald-50 p-3 text-sm dark:border-emerald-800 dark:bg-emerald-950/40"
      role="status"
      data-test="started"
    >
      Game started.
      <RouterLink
        :to="{ name: 'game', params: { id: started.gameId } }"
        class="font-medium underline underline-offset-2"
        data-test="watch-live"
        >Watch live</RouterLink
      >
      ·
      <RouterLink to="/" class="underline underline-offset-2">Live Board</RouterLink>
      <span class="block text-xs text-slate-600 dark:text-slate-400"
        >{{ started.gameId }} · seed {{ started.seed }} · {{ started.mode }}</span
      >
    </p>
  </form>
</template>
