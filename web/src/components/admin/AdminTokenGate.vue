<script setup lang="ts">
import { ref } from 'vue'
import { checkAdminToken, isTokenRejected } from '@/api/admin'
import { useAdminToken } from '@/composables/useAdminToken'

// Asks for the admin token (E7.7), checks it with GET /admin/ping, and
// shows its slot once there's a token. The server enforces it: this only
// collects it.
const { hasToken, rejected, save, forget, reject } = useAdminToken()
const value = ref('')
const checking = ref(false)
const problem = ref('')

async function submit(): Promise<void> {
  const v = value.value.trim()
  if (!v) return
  checking.value = true
  problem.value = ''
  save(v)
  try {
    await checkAdminToken()
    value.value = ''
  } catch (err) {
    if (isTokenRejected(err)) reject()
    else problem.value = err instanceof Error ? err.message : String(err)
  } finally {
    checking.value = false
  }
}
</script>

<template>
  <div v-if="hasToken && !checking" class="space-y-6">
    <div class="flex justify-end">
      <button
        type="button"
        class="text-sm text-slate-600 underline underline-offset-2 hover:text-slate-900 focus-visible:outline-2 focus-visible:outline-sky-500 dark:text-slate-400"
        data-test="forget-token"
        @click="forget"
      >
        Forget token
      </button>
    </div>
    <slot />
  </div>
  <form
    v-else
    class="max-w-sm space-y-3 rounded-lg border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900"
    data-test="token-gate"
    @submit.prevent="submit"
  >
    <p
      v-if="rejected"
      class="text-sm font-medium text-rose-700 dark:text-rose-400"
      role="alert"
      data-test="token-rejected"
    >
      Token rejected. Check it and try again.
    </p>
    <label class="block space-y-1 text-sm">
      <span class="font-medium">Admin token</span>
      <input
        v-model="value"
        type="password"
        autocomplete="off"
        required
        class="w-full rounded border border-slate-300 bg-white px-2 py-1.5 focus-visible:outline-2 focus-visible:outline-sky-500 dark:border-slate-700 dark:bg-slate-950"
        :aria-describedby="problem ? 'token-problem' : undefined"
      />
    </label>
    <p v-if="problem" id="token-problem" class="text-sm text-rose-700" role="alert">
      {{ problem }}
    </p>
    <button
      type="submit"
      :disabled="checking"
      class="rounded bg-slate-900 px-3 py-1.5 text-sm font-medium text-white disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sky-500 dark:bg-slate-100 dark:text-slate-900"
    >
      {{ checking ? 'Checking…' : 'Save' }}
    </button>
    <p class="text-xs text-slate-500">Kept for this tab only.</p>
  </form>
</template>
