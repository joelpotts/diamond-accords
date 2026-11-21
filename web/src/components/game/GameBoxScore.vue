<script setup lang="ts">
import { computed } from 'vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import ToggleGroup from '@/components/ds/ToggleGroup.vue'
import MonoTag from '@/components/ds/MonoTag.vue'
import { boxNotes, decisionOf, type Abbrevs, type Side } from './gameSummary'
import type { BoxScoreDTO } from '@/types/api'

defineOptions({ name: 'GameBoxScore' })

// The Game page's box score (redesign): one team at a time (`team`, in the
// URL): its batters in order with AB R H RBI BB SO and the totals, the
// notes (doubles, home runs, steals, errors), then its pitcher's line with
// the decision. While the game is on, the totals read "So far".
const props = withDefaults(
  defineProps<{
    box?: BoxScoreDTO
    loading?: boolean
    abbrevs: Abbrevs
    /** the line over an unfinished box score */
    partialNote?: string
  }>(),
  { partialNote: 'In progress: updated at the end of each half-inning.' },
)
const team = defineModel<Side>('team', { required: true })

const t = computed(() => props.box?.teams[team.value])
const notes = computed(() => (t.value ? boxNotes(t.value) : []))
const options = computed(() => [
  { value: 'away' as const, label: props.abbrevs.away },
  { value: 'home' as const, label: props.abbrevs.home },
])
const BAT = [
  ['ab', 'AB', 'At-bats'],
  ['r', 'R', 'Runs'],
  ['h', 'H', 'Hits'],
  ['rbi', 'RBI', 'Runs batted in'],
  ['bb', 'BB', 'Walks'],
  ['so', 'SO', 'Strikeouts'],
] as const
const PITCH = [
  ['ip', 'IP', 'Innings pitched'],
  ['h', 'H', 'Hits allowed'],
  ['r', 'R', 'Runs allowed'],
  ['er', 'ER', 'Earned runs'],
  ['bb', 'BB', 'Walks'],
  ['so', 'SO', 'Strikeouts'],
  ['hr', 'HR', 'Home runs allowed'],
] as const

const th = 'py-3 text-center font-mono text-[11px] font-bold tracking-[0.06em] text-muted'
const num = (v: number | string) => [
  'text-center text-[15px] font-semibold',
  v === 0 ? 'text-muted' : '',
]
</script>

<template>
  <section
    aria-labelledby="box-heading"
    class="flex min-w-0 flex-col gap-3.5"
    data-test="box-score"
  >
    <SectionTitle id="box-heading" alt>
      Box score
      <template #aside>
        <ToggleGroup v-model="team" label="Team" :options="options" />
      </template>
    </SectionTitle>

    <p v-if="loading && !box" class="m-0 text-muted" data-test="box-loading">
      Loading the box score…
    </p>
    <p v-else-if="!t" class="m-0 text-muted" data-test="box-empty">
      The box score starts with the first pitch.
    </p>

    <template v-else>
      <p v-if="box?.partial" class="m-0 text-sm font-medium text-muted" data-test="box-partial">
        {{ partialNote }}
      </p>
      <div class="border-2 border-line bg-surface" :data-test="`box-${t.team.abbrev}`">
        <table class="w-full table-fixed border-collapse">
          <caption class="sr-only">
            {{
              t.team.city
            }}
            {{
              t.team.name
            }}
            batting
          </caption>
          <colgroup>
            <col />
            <col v-for="c in BAT" :key="c[0]" class="w-[30px] md:w-[38px]" />
          </colgroup>
          <thead class="bg-raised">
            <tr>
              <th
                scope="col"
                class="truncate py-3 pl-3 text-left font-mono text-[11px] font-bold tracking-[0.06em] text-muted uppercase"
              >
                {{ t.team.city }} {{ t.team.name }}
              </th>
              <th v-for="c in BAT" :key="c[0]" scope="col" :class="th">
                <abbr :title="c[2]" class="no-underline">{{ c[1] }}</abbr>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="b in t.batting"
              :key="b.player.id"
              class="h-[42px] border-t-2 border-raised"
              data-test="box-batter"
            >
              <th scope="row" class="pl-3 text-left font-normal">
                <span class="flex min-w-0 items-baseline gap-1.5">
                  <span class="truncate text-[15px] font-bold">{{ b.player.displayName }}</span>
                  <span class="font-mono text-[10px] font-bold text-muted">{{ b.pos }}</span>
                </span>
              </th>
              <td v-for="c in BAT" :key="c[0]" :class="num(b[c[0]])">{{ b[c[0]] }}</td>
            </tr>
            <tr class="h-11 border-t-2 border-line bg-raised font-display" data-test="box-totals">
              <th scope="row" class="pl-3 text-left text-sm font-normal uppercase">
                {{ box?.partial ? 'So far' : 'Totals' }}
              </th>
              <td v-for="c in BAT" :key="c[0]" class="text-center text-[15px]">
                {{ t.totals[c[0]] }}
              </td>
            </tr>
          </tbody>
        </table>
        <dl
          v-if="notes.length"
          class="m-0 flex flex-col gap-1.5 border-t-2 border-line px-3.5 py-3"
          data-test="box-notes"
        >
          <div v-for="n in notes" :key="n.label" class="flex items-baseline gap-2">
            <dt
              class="min-w-[58px] font-mono text-[11px] font-bold tracking-[0.06em] text-muted uppercase"
            >
              {{ n.label }}
            </dt>
            <dd class="m-0 text-sm leading-[1.35] font-semibold">{{ n.text }}</dd>
          </div>
        </dl>
      </div>

      <div v-if="t.pitching.length" class="border-2 border-line bg-surface">
        <table class="w-full table-fixed border-collapse">
          <caption class="sr-only">
            {{
              t.team.city
            }}
            {{
              t.team.name
            }}
            pitching
          </caption>
          <colgroup>
            <col />
            <col v-for="c in PITCH" :key="c[0]" class="w-7 md:w-[34px]" />
          </colgroup>
          <thead class="bg-raised">
            <tr>
              <th
                scope="col"
                class="py-3 pl-3 text-left font-mono text-[11px] font-bold tracking-[0.06em] text-muted"
              >
                PITCHER
              </th>
              <th v-for="c in PITCH" :key="c[0]" scope="col" :class="th">
                <abbr :title="c[2]" class="no-underline">{{ c[1] }}</abbr>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="p in t.pitching"
              :key="p.player.id"
              class="h-[46px] border-t-2 border-raised"
              data-test="box-pitcher"
            >
              <th scope="row" class="pl-3 text-left font-normal">
                <span class="flex min-w-0 items-center gap-2">
                  <span class="truncate text-[15px] font-bold">{{ p.player.displayName }}</span>
                  <MonoTag
                    v-if="decisionOf(box, p.player.id)"
                    :variant="decisionOf(box, p.player.id) === 'W' ? 'fill' : 'outline'"
                    :tone="decisionOf(box, p.player.id) === 'W' ? 'accent-2' : 'muted'"
                    data-test="decision"
                    >{{ decisionOf(box, p.player.id) }}</MonoTag
                  >
                </span>
              </th>
              <td v-for="c in PITCH" :key="c[0]" :class="num(p[c[0]])">{{ p[c[0]] }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>
