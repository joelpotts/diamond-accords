<script setup lang="ts">
import AdminTokenGate from '@/components/admin/AdminTokenGate.vue'
import CycleControls from '@/components/admin/CycleControls.vue'
import ExhibitionForm from '@/components/admin/ExhibitionForm.vue'
import LiveRunnersList from '@/components/admin/LiveRunnersList.vue'
import SeasonControls from '@/components/admin/SeasonControls.vue'
import { useAdminToken } from '@/composables/useAdminToken'

// Route /admin (E7.7): start exhibitions and see what's running; create and
// operate seasons (E11.7); the persistent league's weekly cycle (E16.5).
// One token prompt serves them all.
const { hasToken } = useAdminToken()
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

    <!-- The League cycle section hides itself on a random league. -->
    <CycleControls v-if="hasToken" />

    <section aria-labelledby="season-heading" class="space-y-2">
      <h2 id="season-heading" class="text-lg font-semibold">Season</h2>
      <SeasonControls v-if="hasToken" />
      <p v-else class="text-sm text-slate-500" data-test="season-needs-token">
        Enter the admin token above to manage seasons.
      </p>
    </section>
  </div>
</template>
