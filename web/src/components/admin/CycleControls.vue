<script setup lang="ts">
import { computed } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { advanceCycle, getCycleStatus, isTokenRejected, retryCycleStep } from '@/api/admin'
import { qk } from '@/api/queryClient'
import { useAdminToken } from '@/composables/useAdminToken'
import {
  advanceLabel,
  canAdvance,
  canRetry,
  localTime,
  stateLabel,
  stepLabel,
  utcTime,
  waitingSentence,
} from './cycleActions'

defineOptions({ name: 'CycleControls' })

// The League cycle panel on /admin (E16.5): where the persistent league is
// in its week, the failing step and a retry, the last steps, and (in dev)
// an Advance button. The whole section is hidden on a random league.
const props = withDefaults(defineProps<{ refreshMs?: number }>(), { refreshMs: 10_000 })

const client = useQueryClient()
const token = useAdminToken()

const status = useQuery({
  queryKey: qk.cycle(),
  queryFn: getCycleStatus,
  refetchInterval: props.refreshMs,
  refetchIntervalInBackground: false,
  retry: false,
})
const s = computed(() => status.data.value)

function refresh(): void {
  void client.invalidateQueries({ queryKey: ['admin'] })
  void client.invalidateQueries({ queryKey: qk.seasons() })
}
function onError(err: unknown): void {
  if (isTokenRejected(err)) token.reject()
}
const errorOf = (err: unknown) => (err && !isTokenRejected(err) ? (err as Error).message : '')

const advance = useMutation({ mutationFn: advanceCycle, onSuccess: refresh, onError })
const retry = useMutation({ mutationFn: retryCycleStep, onSuccess: refresh, onError })

function doAdvance(): void {
  if (!s.value) return
  if (window.confirm(`${advanceLabel(s.value)}? This skips the waiting time.`)) advance.mutate()
}
function doRetry(): void {
  const f = s.value?.failed
  if (f && window.confirm(`Run the ${stepLabel(f.step)} step again now?`)) retry.mutate()
}

const actionError = computed(() => errorOf(advance.error.value) || errorOf(retry.error.value))
const advanced = computed(() => {
  const r = advance.data.value
  if (!r) return ''
  return r.action === 'fast_forward'
    ? `Running ${r.games} games in fast mode.`
    : `${stepLabel(r.step!)} done.`
})

const times = computed(() => {
  const t = s.value?.times
  if (!t) return []
  return [
    { label: 'Start', at: t.startsAt },
    { label: 'Close', at: t.closeAt },
    { label: 'Audit', at: t.auditAt },
    { label: 'Reveal', at: t.revealAt },
    { label: 'Next season', at: t.nextSeasonAt },
  ]
})

const button =
  'cursor-pointer rounded bg-sky-700 px-3 py-1.5 text-sm font-medium text-white disabled:cursor-not-allowed disabled:opacity-40'
</script>

<template>
  <section
    v-if="s?.enabled"
    aria-labelledby="cycle-heading"
    class="space-y-3"
    data-test="cycle-controls"
  >
    <h2 id="cycle-heading" class="text-lg font-semibold">League cycle</h2>

    <dl
      class="grid grid-cols-2 gap-x-4 gap-y-1 rounded-lg border border-slate-200 bg-white p-3 text-sm sm:grid-cols-4 dark:border-slate-800 dark:bg-slate-900"
    >
      <dt class="text-slate-500">Season</dt>
      <dd class="font-semibold" data-test="cycle-season">
        {{ s.season ? `Season ${s.season.number}` : '—' }}
      </dd>
      <dt class="text-slate-500">State</dt>
      <dd class="font-semibold" data-test="cycle-state">{{ stateLabel(s) }}</dd>
      <dt class="text-slate-500">Next</dt>
      <dd data-test="cycle-next">{{ s.next ? stepLabel(s.next.step) : '—' }}</dd>
      <dt class="text-slate-500">Waiting for</dt>
      <dd data-test="cycle-waiting">{{ waitingSentence(s) }}</dd>
    </dl>

    <div v-if="times.length" class="overflow-x-auto">
      <table class="text-left text-sm" data-test="cycle-times">
        <thead class="text-slate-500">
          <tr>
            <th scope="col" class="pr-4 font-normal">This week</th>
            <th scope="col" class="font-normal">When (UTC, then your time)</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="t in times" :key="t.label" class="align-top">
            <th scope="row" class="pr-4 pb-1 font-medium whitespace-nowrap">{{ t.label }}</th>
            <td class="pb-1">
              {{ utcTime(t.at) }}
              <span class="block text-xs text-slate-500">{{ localTime(t.at) }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div
      v-if="s.failed"
      role="alert"
      class="space-y-2 rounded-lg border-2 border-rose-600 bg-white p-3 text-sm dark:bg-slate-900"
      data-test="cycle-failed"
    >
      <p class="font-semibold text-rose-700">
        The {{ stepLabel(s.failed.step) }} step failed ({{ s.failed.attempts }}
        {{ s.failed.attempts === 1 ? 'attempt' : 'attempts' }}).
      </p>
      <p class="font-mono text-xs break-words" data-test="cycle-error">{{ s.failed.error }}</p>
      <p class="text-slate-600 dark:text-slate-300">
        Next automatic try: {{ utcTime(s.failed.retryAt) }}.
      </p>
      <button
        type="button"
        :class="button"
        :disabled="!canRetry(s) || retry.isPending.value"
        data-test="cycle-retry"
        @click="doRetry"
      >
        Retry now
      </button>
    </div>

    <div v-if="s.canAdvance" class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        :class="button"
        :disabled="!canAdvance(s) || advance.isPending.value"
        data-test="cycle-advance"
        @click="doAdvance"
      >
        {{ advanceLabel(s) }}
      </button>
      <span class="text-xs text-slate-500">Dev only</span>
    </div>
    <p
      v-if="advanced"
      class="text-sm text-slate-600 dark:text-slate-300"
      data-test="cycle-advanced"
    >
      {{ advanced }}
    </p>
    <p v-if="actionError" role="alert" class="text-sm text-rose-700" data-test="cycle-action-error">
      {{ actionError }}
    </p>

    <div v-if="s.history?.length" class="space-y-1">
      <h3 class="text-sm font-semibold">Recent steps</h3>
      <div
        class="max-h-64 overflow-y-auto rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900"
        data-test="cycle-history"
      >
        <table class="w-full text-left text-sm">
          <thead class="sticky top-0 bg-slate-50 text-slate-500 dark:bg-slate-800">
            <tr>
              <th scope="col" class="px-3 py-1 font-normal">Season</th>
              <th scope="col" class="px-3 py-1 font-normal">Step</th>
              <th scope="col" class="px-3 py-1 font-normal">Result</th>
              <th scope="col" class="px-3 py-1 font-normal">Due</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
            <tr v-for="h in s.history" :key="`${h.seasonId}/${h.step}`">
              <td class="px-3 py-1">{{ h.seasonId }}</td>
              <td class="px-3 py-1">{{ stepLabel(h.step) }}</td>
              <td class="px-3 py-1" :class="h.status === 'failed' ? 'text-rose-700' : ''">
                {{ h.status === 'done' ? 'Done' : `Failed (${h.attempts})` }}
              </td>
              <td class="px-3 py-1 whitespace-nowrap">{{ utcTime(h.dueAt) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
  <p v-else-if="status.isLoading.value" class="text-sm text-slate-500" data-test="cycle-loading">
    Loading…
  </p>
</template>
