<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import AbilityTag from '@/components/ds/AbilityTag.vue'
import Tag from '@/components/ds/Tag.vue'
import GearRarityBadge from '@/components/gear/GearRarityBadge.vue'
import { teamAbilitySummary as ability } from '@/components/team/teamAbility'
import { changeLine, gearLine, HOPPER_SKIPS_ITEM, rarePieceLine, teamName } from '@/offseason/copy'
import type { GearChangeDTO, RevealChangeDTO, SettlementDTO, TeamAbilityDTO } from '@/types/api'
import { splitGear } from './reveal'

defineOptions({ name: 'RevealEntryBody' })

// What one team got in a Reveal (E23.1; shared with the Team page's
// History tab, E23.3), in this order: its Custom and Prototype gear (a
// rarity tag and the special line), the item, the Settlement, its Standard
// gear, then its team ability. skipsItem: the Hopper took the team, so it
// got no item.
const props = defineProps<{
  item: RevealChangeDTO | null
  settlement: SettlementDTO | null
  gear: GearChangeDTO[]
  teamAbility: TeamAbilityDTO | null
  skipsItem?: boolean
}>()

const gear = computed(() => splitGear(props.gear))
</script>

<template>
  <ul v-if="gear.rare.length" class="m-0 flex list-none flex-col gap-2 p-0">
    <li
      v-for="g in gear.rare"
      :key="g.serial + g.kind"
      class="flex flex-col items-start gap-1"
      data-test="rare-gear"
    >
      <GearRarityBadge :rarity="g.rarity" />
      <span class="font-semibold">
        <RouterLink
          :to="{ name: 'gear', params: { serial: g.serial } }"
          class="focus-ring text-text no-underline hover:underline"
          >{{ rarePieceLine(g) }}</RouterLink
        >
      </span>
    </li>
  </ul>

  <p v-if="!item && skipsItem" class="m-0 font-semibold" data-test="hopper-skips">
    {{ HOPPER_SKIPS_ITEM }}
  </p>
  <div v-else-if="item" class="flex flex-col gap-1.5" data-test="item">
    <span class="label-mono text-muted">Item</span>
    <span class="text-lg font-bold">{{ item.name }}</span>
    <span class="text-[15px] text-muted">{{ item.description }}</span>
    <span class="text-[15px] font-medium" data-test="drawn-from"
      >Drawn from: {{ item.drawnFrom.join(', ') }}.</span
    >
    <span v-if="item.fallbackFrom" class="text-[15px] text-muted"
      >In place of {{ item.fallbackFrom }}.</span
    >
    <ul class="m-0 flex list-none flex-col gap-1 p-0">
      <li v-for="(c, k) in item.changes" :key="k" data-test="change">
        {{ changeLine(c) }}
      </li>
    </ul>
  </div>

  <div v-if="settlement" class="flex flex-col gap-1.5" data-test="settlement">
    <span class="label-mono text-muted">Settlement</span>
    <span class="font-semibold"
      >{{ settlement.stakes }} against the {{ teamName(settlement.defendant) }}</span
    >
    <p v-if="settlement.skipped" class="m-0 font-semibold">{{ HOPPER_SKIPS_ITEM }}</p>
    <template v-else>
      <span v-if="settlement.name" class="text-lg font-bold">{{ settlement.name }}</span>
      <span v-if="settlement.description" class="text-[15px] text-muted">{{
        settlement.description
      }}</span>
      <ul v-if="settlement.changes.length" class="m-0 flex list-none flex-col gap-1 p-0">
        <li v-for="(c, k) in settlement.changes" :key="k" data-test="change">
          {{ changeLine(c) }}
        </li>
      </ul>
      <span v-if="settlement.teamAbility" class="flex flex-wrap items-center gap-2">
        <Tag variant="quiet" size="sm">{{ settlement.teamAbility.family }}</Tag>
        <AbilityTag :ability="ability(settlement.teamAbility)" />
      </span>
    </template>
  </div>

  <ul v-if="gear.standard.length" class="m-0 flex list-none flex-col gap-1 p-0">
    <li v-for="g in gear.standard" :key="g.serial + g.kind" data-test="gear">
      <RouterLink
        :to="{ name: 'gear', params: { serial: g.serial } }"
        class="focus-ring text-text no-underline hover:underline"
        >{{ gearLine(g) }}</RouterLink
      >
    </li>
  </ul>

  <div v-if="teamAbility" class="flex flex-col gap-1.5" data-test="team-ability">
    <span class="label-mono text-muted">Next season</span>
    <span class="flex flex-wrap items-center gap-2">
      <Tag variant="quiet" size="sm">{{ teamAbility.family }}</Tag>
      <AbilityTag :ability="ability(teamAbility)" />
    </span>
  </div>
</template>
