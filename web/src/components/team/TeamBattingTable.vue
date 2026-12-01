<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import type { LineupEntryDTO, SeasonBattingDTO } from '@/types/api'
import NumberChip from '@/components/ds/NumberChip.vue'
import { BAT_COLS, batCells, type BatKey } from './teamSummary'

defineOptions({ name: 'TeamBattingTable' })

// The team's season batting on the Team page's Stats tab (redesign), in
// batting order with the team's totals last. Large screens get the table
// (it scrolls inside its box if it must); phones get a row per player with
// AVG and OPS that opens to the rest. One row open at a time.
// totals is absent while the season is sealed (E17.1): the row shows "—".
const props = defineProps<{ lineup: readonly LineupEntryDTO[]; totals?: SeasonBattingDTO }>()

const rows = computed(() => [
  ...[...props.lineup]
    .sort((a, b) => a.slot - b.slot)
    .map((e) => ({
      key: e.player.id,
      order: String(e.slot),
      name: e.player.displayName,
      pos: e.position,
      id: e.player.id as string | undefined,
      cells: batCells(e.batting),
      total: false,
    })),
  {
    key: 'totals',
    order: 'Σ',
    name: 'Team totals',
    pos: '',
    id: undefined,
    cells: batCells(props.totals),
    total: true,
  },
])
const RATES: readonly BatKey[] = ['avg', 'obp', 'ops']

const open = ref<string | null>(null)
const toggle = (k: string) => (open.value = open.value === k ? null : k)
</script>

<template>
  <div class="border-2 border-line bg-surface">
    <!-- Large screens: the table -->
    <div class="hidden overflow-x-auto lg:block">
      <table class="w-full min-w-[1000px] table-fixed border-collapse" data-test="team-batting">
        <caption class="sr-only">
          Season batting, in batting order
        </caption>
        <colgroup>
          <col class="w-[76px]" />
          <col />
          <col
            v-for="c in BAT_COLS"
            :key="c.key"
            :class="RATES.includes(c.key) ? 'w-[100px]' : 'w-20'"
          />
          <col class="w-5" />
        </colgroup>
        <thead>
          <tr class="bg-raised">
            <th
              scope="col"
              class="py-3 pl-5 text-center align-bottom text-sm leading-tight font-bold"
            >
              Order
            </th>
            <th
              scope="col"
              class="px-2 py-3 text-left align-bottom text-sm leading-tight font-bold"
            >
              Player
            </th>
            <th v-for="c in BAT_COLS" :key="c.key" scope="col" class="px-1 py-3 align-bottom">
              <span class="flex flex-col items-center gap-1">
                <span class="text-sm leading-[1.15] font-bold">{{ c.full }}</span>
                <abbr
                  :title="c.full"
                  class="font-mono text-[11px] font-bold tracking-[0.1em] text-muted no-underline"
                  >{{ c.abbr }}</abbr
                >
              </span>
            </th>
            <th scope="col"><span class="sr-only">End</span></th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in rows"
            :key="r.key"
            :class="['h-[52px] border-t-2', r.total ? 'border-line bg-raised' : 'border-raised']"
            :data-test="r.total ? 'team-totals' : 'team-batting-row'"
          >
            <td class="pl-5 text-center font-display text-[15px] text-muted">
              {{ r.total ? '' : r.order }}
            </td>
            <th scope="row" class="truncate px-2 text-left text-base font-bold">
              <RouterLink
                v-if="r.id"
                :to="{ name: 'player', params: { id: r.id } }"
                class="focus-ring text-text no-underline"
                >{{ r.name }} · {{ r.pos }}</RouterLink
              >
              <template v-else>{{ r.name }}</template>
            </th>
            <td
              v-for="c in BAT_COLS"
              :key="c.key"
              :class="[
                'text-center',
                RATES.includes(c.key) ? 'font-display text-base' : 'text-[17px] font-semibold',
              ]"
              :data-col="c.key"
            >
              {{ r.cells[c.key] }}
            </td>
            <td />
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Phones and tablets: a row per player, opening to the rest -->
    <ol class="m-0 list-none p-0 lg:hidden" aria-label="Season batting">
      <li
        v-for="(r, i) in rows"
        :key="r.key"
        :class="[i ? 'border-t-2' : '', r.total ? 'border-line bg-raised' : 'border-raised']"
        :data-stat-row="r.key"
      >
        <button
          type="button"
          :aria-expanded="open === r.key"
          :aria-controls="`bat-${r.key}`"
          class="focus-ring flex min-h-[60px] w-full items-center gap-2.5 px-3 py-2.5 text-left text-text"
          @click="toggle(r.key)"
        >
          <NumberChip :size="28" :tone="r.total ? 'inverse' : 'accent-2'">{{ r.order }}</NumberChip>
          <span class="min-w-0 flex-1 truncate text-base leading-[1.2] font-bold">{{
            r.name
          }}</span>
          <span class="flex flex-col items-end">
            <span class="font-display text-lg leading-none">{{ r.cells.avg }}</span>
            <span class="font-mono text-[9px] font-bold tracking-[0.1em] text-muted">AVG</span>
          </span>
          <span class="flex w-[50px] flex-col items-end">
            <span class="font-display text-lg leading-none">{{ r.cells.ops }}</span>
            <span class="font-mono text-[9px] font-bold tracking-[0.1em] text-muted">OPS</span>
          </span>
          <span
            aria-hidden="true"
            :class="[
              'w-3.5 text-center font-display text-xl text-muted',
              open === r.key ? 'rotate-90' : '',
            ]"
            >›</span
          >
        </button>
        <dl
          v-if="open === r.key"
          :id="`bat-${r.key}`"
          class="m-0 grid grid-cols-3 gap-x-2.5 gap-y-3 border-t-2 border-dashed border-line bg-raised px-3.5 pt-3 pb-4"
          data-test="stat-details"
        >
          <div v-for="c in BAT_COLS" :key="c.key" class="flex flex-col gap-1">
            <dt class="text-xs leading-[1.2] font-semibold text-muted">{{ c.full }}</dt>
            <dd class="m-0 font-display text-lg leading-none">{{ r.cells[c.key] }}</dd>
          </div>
        </dl>
      </li>
    </ol>
  </div>
</template>
