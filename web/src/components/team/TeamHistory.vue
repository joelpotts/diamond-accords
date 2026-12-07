<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { STALE, getTeamHistory } from '@/api/league'
import { qk } from '@/api/queryClient'
import Frame from '@/components/ds/Frame.vue'
import Tag from '@/components/ds/Tag.vue'
import RevealEntryBody from '@/components/offseason/RevealEntryBody.vue'
import { THIRD_CROWN, newFacesLine } from '@/offseason/copy'
import { seasonHeading } from '@/offseason/history'
import type { TeamRef } from '@/types/api'

defineOptions({ name: 'TeamHistory' })

// The Team page's History tab (E23.3): every Reveal the team was in,
// newest first, one card per season with its place and record, then what
// it got in the Reveal's own wording (RevealEntryBody) and, when the
// Hopper took the team, its reset (its third-crown line already says why
// there is no item, so no second "The Hopper calls."). Read only while the tab is open.
const props = defineProps<{ team: TeamRef }>()

const history = useQuery({
  queryKey: qk.teamHistory(props.team.id),
  queryFn: () => getTeamHistory(props.team.id),
  staleTime: STALE.history,
})
</script>

<template>
  <section aria-labelledby="history-heading" class="flex flex-col gap-3.5" data-test="team-history">
    <h2 id="history-heading" class="sr-only">Offseason history</h2>
    <p v-if="history.isError.value" role="alert" class="m-0 font-semibold text-text">
      Couldn't load the history: {{ history.error.value?.message }}
    </p>
    <div v-else-if="!history.data.value" class="flex flex-col gap-4" data-test="history-loading">
      <span class="sr-only">Loading the history…</span>
      <div class="h-40 bg-raised" />
      <div class="h-40 bg-raised" />
    </div>
    <p
      v-else-if="!history.data.value.seasons.length"
      class="m-0 text-muted"
      data-test="history-empty"
    >
      No offseason changes yet.
    </p>
    <ol v-else class="m-0 flex list-none flex-col gap-5 p-0">
      <li v-for="s in history.data.value.seasons" :key="s.seasonId">
        <Frame
          as="article"
          :highlight="s.champion"
          fill-class="flex flex-col gap-4 p-4 md:p-5"
          :data-history="s.seasonId"
        >
          <h3 class="m-0 flex flex-wrap items-center gap-3 text-lg font-bold">
            <span>{{ seasonHeading(s) }}</span>
            <Tag v-if="s.champion" variant="next" size="sm" data-test="champion">Champion</Tag>
          </h3>
          <div v-if="s.hopper" class="flex flex-col gap-1.5" data-test="history-hopper">
            <p class="m-0 font-semibold">{{ THIRD_CROWN }}</p>
            <p class="m-0">{{ newFacesLine(team, s.hopper.returns) }}</p>
          </div>
          <RevealEntryBody
            :item="s.item"
            :settlement="s.settlement"
            :gear="s.gear"
            :team-ability="s.teamAbility"
          />
        </Frame>
      </li>
    </ol>
  </section>
</template>
