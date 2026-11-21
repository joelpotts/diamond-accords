<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useQuery } from '@tanstack/vue-query'
import { STALE, getLeaders } from '@/api/league'
import { qk } from '@/api/queryClient'
import type { TeamSummaryDTO } from '@/types/api'
import Frame from '@/components/ds/Frame.vue'
import Tag from '@/components/ds/Tag.vue'
import TeamBadge from '@/components/ds/TeamBadge.vue'
import { barWidth, rankLabel, spotNote, type LeaderCategory } from './leaderStats'

defineOptions({ name: 'LeaderFeature' })

// The Leaders page's featured category (redesign): its name, code, tags and
// definition; the leader in a spotlight (badge, name, team, value, and whom
// they lead); then ranks 2 to 10 with a bar against the leader. "Full
// leaderboard" (?full=1) lists the top 50 instead. Teams are looked up by
// abbreviation for their colour and name.
const props = defineProps<{
  season: string
  category: LeaderCategory
  full: boolean
  teams: ReadonlyMap<string, TeamSummaryDTO>
}>()

const route = useRoute()
const limit = computed(() => (props.full ? 50 : 10))
const leaders = useQuery({
  queryKey: computed(() => qk.leaders(props.season, props.category.stat, limit.value)),
  queryFn: () => getLeaders(props.season, props.category.stat, limit.value),
  enabled: computed(() => props.season !== ''),
  staleTime: STALE.leaders,
})
const rows = computed(() => leaders.data.value?.rows ?? [])
const lead = computed(() => rows.value[0])
const rest = computed(() =>
  rows.value.slice(1).map((r, i) => ({
    ...r,
    label: rankLabel(rows.value, i + 1),
    width: barWidth(props.category, lead.value!.value, r.value),
  })),
)
const note = computed(() => spotNote(props.category, rows.value))
const leadTag = computed(() => `${rankLabel(rows.value, 0) === '1' ? 'No. 1' : 'T1'} · Leader`)
const teamName = (abbrev: string) => {
  const t = props.teams.get(abbrev)
  return t ? `${t.city} ${t.name}` : abbrev
}
const color = (abbrev: string) => props.teams.get(abbrev)?.colors[0]
</script>

<template>
  <Frame as="section" shadow="panel" aria-labelledby="feat-title" :data-feature="category.stat">
    <div
      class="flex flex-wrap items-start justify-between gap-x-6 gap-y-3 border-b-2 border-line bg-raised px-4 py-[18px] md:px-[26px] md:pt-[22px] md:pb-5"
    >
      <div class="flex min-w-0 flex-col gap-2.5">
        <div class="flex flex-wrap items-center gap-2.5">
          <h2 id="feat-title" class="m-0 font-display text-[26px] leading-[1.1] font-normal">
            {{ category.label }}
          </h2>
          <Tag variant="live">{{ category.abbr }}</Tag>
          <span
            v-if="leaders.data.value?.qualified"
            class="border-2 border-line px-2 py-0.5 font-mono text-[11px] font-bold tracking-[0.08em] text-muted uppercase"
            data-test="qualified"
            >Qualified players only</span
          >
          <span
            v-if="category.low"
            class="border-2 border-line px-2 py-0.5 font-mono text-[11px] font-bold tracking-[0.08em] text-muted uppercase"
            data-test="lower"
            >Lower is better</span
          >
        </div>
        <p class="m-0 max-w-[640px] text-base leading-[1.45] font-medium text-muted">
          {{ category.def }}
        </p>
      </div>
      <RouterLink
        :to="{ query: { ...route.query, full: full ? undefined : '1' } }"
        replace
        class="focus-ring inline-flex min-h-11 items-center text-[15px] font-bold tracking-[0.04em] whitespace-nowrap text-link uppercase no-underline"
        data-test="full"
        >{{ full ? '← Top 10 only' : 'Full leaderboard →' }}</RouterLink
      >
    </div>

    <p v-if="leaders.isLoading.value" class="m-0 p-4 text-muted md:p-[26px]" data-test="loading">
      Loading the leaders…
    </p>
    <p
      v-else-if="leaders.isError.value"
      role="alert"
      class="m-0 p-4 font-semibold text-text md:p-[26px]"
      data-test="error"
    >
      Couldn't load the leaders: {{ leaders.error.value?.message }}
    </p>
    <p v-else-if="!lead" class="m-0 p-4 text-muted md:p-[26px]" data-test="empty">No one yet.</p>
    <div
      v-else
      :class="[
        'flex flex-col gap-4 p-4 md:flex-row md:gap-8 md:px-[26px] md:pt-6 md:pb-[26px]',
        // the top 10: the spotlight matches the list's height (the design);
        // the full board is far taller, so the spotlight keeps its own height
        // at the top, readable without scrolling
        full ? 'md:items-start' : 'md:items-stretch',
      ]"
    >
      <!-- the spotlight: a plain rectangle, so a plain border -->
      <div
        class="flex flex-col justify-center gap-4 border-2 border-line bg-raised p-5 md:w-[340px] md:shrink-0"
        :data-player="lead.playerId"
        data-test="spotlight"
      >
        <Tag variant="next" class="self-start">{{ leadTag }}</Tag>
        <div class="flex items-center gap-3.5">
          <TeamBadge :abbrev="lead.teamAbbrev" :color="color(lead.teamAbbrev)" />
          <div class="flex min-w-0 flex-col gap-1">
            <RouterLink
              :to="{ name: 'player', params: { id: lead.playerId } }"
              class="focus-ring font-display text-[22px] leading-[1.15] text-text no-underline"
              >{{ lead.name }}</RouterLink
            >
            <span class="text-sm font-semibold text-muted">{{ teamName(lead.teamAbbrev) }}</span>
          </div>
        </div>
        <div class="flex flex-wrap items-baseline gap-2.5">
          <span
            class="font-display text-[56px] leading-[0.9] text-link [text-shadow:4px_4px_0_var(--shadow-ink)] md:text-[76px]"
            data-test="value"
            >{{ category.format(lead.value) }}</span
          >
          <span class="font-mono text-[13px] font-bold tracking-[0.08em] text-muted">{{
            category.abbr
          }}</span>
        </div>
        <span v-if="note" class="text-[15px] font-medium text-muted" data-test="note">{{
          note
        }}</span>
      </div>

      <ol
        :aria-label="`Ranks 2 to ${rows.length}`"
        class="m-0 flex min-w-0 flex-auto list-none flex-col p-0"
      >
        <li
          v-for="r in rest"
          :key="r.playerId"
          class="grid grid-cols-[40px_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 border-b-2 border-raised py-[9px]"
          :data-player="r.playerId"
        >
          <span class="text-center font-display text-base text-muted" data-test="rank">{{
            r.label
          }}</span>
          <span class="flex min-w-0 items-center gap-2.5">
            <TeamBadge
              :abbrev="r.teamAbbrev"
              :color="color(r.teamAbbrev)"
              size="sm"
              :title="teamName(r.teamAbbrev)"
            />
            <RouterLink
              :to="{ name: 'player', params: { id: r.playerId } }"
              class="focus-ring truncate text-[17px] font-bold text-text no-underline"
              >{{ r.name }}</RouterLink
            >
          </span>
          <span class="text-right font-display text-xl" data-test="value">{{
            category.format(r.value)
          }}</span>
          <span />
          <span aria-hidden="true" class="col-span-2 block h-1.5 border border-line bg-raised">
            <span class="block h-full bg-accent" :style="{ width: `${r.width}%` }" />
          </span>
        </li>
      </ol>
    </div>
  </Frame>
</template>
