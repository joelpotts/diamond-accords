<script setup lang="ts">
import AdminTokenGate from '@/components/admin/AdminTokenGate.vue'
import ExhibitionForm from '@/components/admin/ExhibitionForm.vue'
import LiveRunnersList from '@/components/admin/LiveRunnersList.vue'

// Route /admin (E7.7): start exhibitions and see what's running. Season
// controls are E11.7.
</script>

<template>
  <div class="space-y-8">
    <h1 class="text-2xl font-semibold tracking-tight">Admin</h1>

    <section aria-labelledby="exhibition-heading" class="space-y-3">
      <h2 id="exhibition-heading" class="text-lg font-semibold">Exhibition</h2>
      <AdminTokenGate>
        <ExhibitionForm />
      </AdminTokenGate>
    </section>

    <section aria-labelledby="runners-heading" class="space-y-3">
      <h2 id="runners-heading" class="text-lg font-semibold">Live games</h2>
      <LiveRunnersList />
    </section>

    <section aria-labelledby="season-heading" class="space-y-2">
      <h2 id="season-heading" class="text-lg font-semibold">Season</h2>
      <p class="text-sm text-slate-500">
        Season controls arrive with the season scheduler (E11.7).
      </p>
    </section>
  </div>
</template>
