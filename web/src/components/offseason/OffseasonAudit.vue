<script setup lang="ts">
import { computed } from 'vue'
import Frame from '@/components/ds/Frame.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import Tag from '@/components/ds/Tag.vue'
import CrownBadge from '@/components/ds/CrownBadge.vue'
import { crownLine, THIRD_CROWN, verdictWord } from '@/offseason/copy'
import { seriesOf } from '@/components/team/grievanceText'
import type { AuditDTO, AuditResultDTO } from '@/types/api'
import AwardCard from './AwardCard.vue'
import TeamLine from './TeamLine.vue'

defineOptions({ name: 'OffseasonAudit' })

// Saturday's Audit (E23.1): the season's results, the eight awards, the
// Grievance verdicts and every team's candidates, in standings order.
// States, never explains.
const props = defineProps<{ audit: AuditDTO }>()

const results = computed(() => {
  const r = props.audit.results
  const all: [string, AuditResultDTO | null][] = [
    ['Champion', r.champion],
    ['Runner-up', r.runnerUp],
    ['Last place', r.last],
  ]
  return all.flatMap(([label, res]) => (res ? [{ label, res }] : []))
})
const champion = computed(() => props.audit.results.champion)
/** the champion's crown line; a third crown's already ends with THIRD_CROWN */
const crown = computed(() =>
  champion.value ? crownLine(champion.value.team, champion.value.crowns) : '',
)
const crowns = (n: number) => (n === 1 ? '1 crown' : `${n} crowns`)
</script>

<template>
  <div class="flex flex-col gap-10" data-test="audit">
    <section aria-labelledby="results-heading" class="flex flex-col gap-4">
      <SectionTitle id="results-heading">Results</SectionTitle>
      <div class="grid gap-4 md:grid-cols-3">
        <Frame
          v-for="{ label, res: r } in results"
          :key="label"
          as="article"
          :highlight="label === 'Champion'"
          fill-class="flex flex-col gap-2 p-4"
          :data-result="label"
        >
          <span class="label-mono text-muted">{{ label }}</span>
          <TeamLine :team="r.team" size="md" />
          <span class="font-mono text-lg font-bold">{{ r.w }}-{{ r.l }}</span>
          <span class="flex items-center gap-2 text-[15px] font-semibold text-muted">
            <CrownBadge :crowns="r.crowns" aria-hidden="true" />
            <span data-test="crowns">{{ crowns(r.crowns) }}</span>
          </span>
          <p
            v-if="label === 'Champion' && crown"
            class="m-0 text-[17px] font-semibold"
            data-test="crown-line"
          >
            {{ crown }}
          </p>
        </Frame>
      </div>
    </section>

    <section aria-labelledby="awards-heading" class="flex flex-col gap-4">
      <SectionTitle id="awards-heading">Categories</SectionTitle>
      <div class="grid gap-4 md:grid-cols-2">
        <AwardCard v-for="a in audit.categories" :key="a.id" :award="a" />
      </div>
    </section>

    <section
      v-if="audit.verdicts.length"
      aria-labelledby="verdicts-heading"
      class="flex flex-col gap-4"
    >
      <SectionTitle id="verdicts-heading">Verdicts</SectionTitle>
      <ul class="m-0 flex list-none flex-col gap-3 p-0">
        <li v-for="v in audit.verdicts" :key="v.plaintiff.id" data-test="verdict">
          <Frame fill-class="flex flex-wrap items-center gap-x-4 gap-y-2 p-4">
            <TeamLine :team="v.plaintiff" />
            <span class="font-semibold text-muted">vs</span>
            <TeamLine :team="v.defendant" />
            <span class="text-[15px] font-medium text-muted">{{ v.stakes }}</span>
            <span class="font-mono font-bold">{{ seriesOf(v.series) }}</span>
            <Tag
              v-if="v.verdict"
              :variant="v.verdict === 'upheld' ? 'live' : 'final'"
              size="sm"
              data-test="verdict-word"
              >{{ verdictWord(v.verdict) }}</Tag
            >
          </Frame>
        </li>
      </ul>
    </section>

    <section aria-labelledby="candidates-heading" class="flex flex-col gap-4">
      <SectionTitle id="candidates-heading">Candidates</SectionTitle>
      <div class="grid gap-4 md:grid-cols-2">
        <Frame
          v-for="t in audit.teams"
          :key="t.team.id"
          as="article"
          fill-class="flex flex-col gap-3 p-4"
          :data-candidates="t.team.id"
        >
          <div class="flex items-center gap-3">
            <span class="font-mono text-lg font-bold">#{{ t.rank }}</span>
            <TeamLine :team="t.team" />
          </div>
          <p v-if="t.knownFor.length" class="m-0 text-[15px] font-medium" data-test="known-for">
            Known for: {{ t.knownFor.map((k) => k.label).join(', ') }}.
          </p>
          <p v-if="!t.candidates.length" class="m-0 font-semibold" data-test="no-candidates">
            {{ THIRD_CROWN }}
          </p>
          <ul v-else class="m-0 flex list-none flex-col gap-2 p-0">
            <li v-for="c in t.candidates" :key="c.slot" class="flex flex-col" data-test="candidate">
              <span class="font-bold">{{ c.name }}</span>
              <span class="text-[15px] text-muted">{{ c.description }}</span>
            </li>
          </ul>
        </Frame>
      </div>
    </section>
  </div>
</template>
