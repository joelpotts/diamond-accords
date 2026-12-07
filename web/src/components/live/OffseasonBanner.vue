<script setup lang="ts">
import { computed } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getCycle } from '@/api/league'
import { qk } from '@/api/queryClient'
import Button from '@/components/ds/Button.vue'
import Frame from '@/components/ds/Frame.vue'
import { cycleMayChange } from '@/components/offseason/reveal'
import { auditTime } from '@/utils/format'

defineOptions({ name: 'OffseasonBanner' })

// The Live page's weekend banner (E23.1), from GET /cycle: after the close
// "The season is over" with the Audit's time; once the Audit or the Reveal
// is out, a button to the Offseason page. Nothing while a season runs or
// without a cycle.
const cycle = useQuery({
  queryKey: qk.publicCycle(),
  queryFn: getCycle,
  staleTime: STALE.cycle,
  refetchInterval: (q) => (cycleMayChange(q.state.data) ? STALE.cycle : false),
})

const banner = computed(() => {
  const c = cycle.data.value
  switch (c?.state) {
    case 'closed': {
      const at = auditTime(c.auditAt ?? '')
      return { title: 'The season is over.', line: at ? `The Audit: ${at}.` : '', link: false }
    }
    case 'audited':
      return { title: 'The Audit is in.', line: '', link: true }
    case 'revealed':
      return { title: 'The Reveal is out.', line: '', link: true }
  }
  return null
})
</script>

<template>
  <Frame
    v-if="banner"
    as="aside"
    highlight
    aria-label="Offseason"
    fill-class="flex flex-wrap items-center justify-between gap-4 px-5 py-4"
    data-test="offseason-banner"
  >
    <div class="flex flex-col gap-1">
      <p class="m-0 font-display text-[26px] leading-tight">{{ banner.title }}</p>
      <p v-if="banner.line" class="m-0 text-[17px] font-semibold text-muted">{{ banner.line }}</p>
    </div>
    <Button v-if="banner.link" to="/offseason" size="md" data-test="offseason-link"
      >Go to the Offseason</Button
    >
  </Frame>
</template>
