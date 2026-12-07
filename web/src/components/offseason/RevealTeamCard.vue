<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import Frame from '@/components/ds/Frame.vue'
import AbilityTag from '@/components/ds/AbilityTag.vue'
import Tag from '@/components/ds/Tag.vue'
import GearRarityBadge from '@/components/gear/GearRarityBadge.vue'
import { changeLine, gearLine, HOPPER_SKIPS_ITEM, rarePieceLine, teamName } from '@/offseason/copy'
import type { RevealTeamDTO, TeamAbilityDTO } from '@/types/api'
import type { AbilitySummary } from '@/types/abilities'
import TeamLine from './TeamLine.vue'
import { splitGear } from './reveal'

defineOptions({ name: 'RevealTeamCard' })

// One team in Sunday's Reveal (E23.1), in this order: its Custom and
// Prototype gear (a rarity tag and the special line), the drawn item, the
// Settlement, its Standard gear, then its team ability. A team the Hopper
// takes gets no item.
const props = defineProps<{ entry: RevealTeamDTO }>()

const gear = computed(() => splitGear(props.entry.gear))
const ability = (a: TeamAbilityDTO): AbilitySummary => ({
  id: a.id,
  name: a.name,
  description: a.description,
  polarity: 'positive',
})
const settlement = computed(() => props.entry.settlement)
</script>

<template>
  <Frame
    as="article"
    :highlight="entry.rank === 1"
    fill-class="flex flex-col gap-4 p-4"
    :data-reveal="entry.team.id"
  >
    <div class="flex items-center gap-3">
      <span class="font-mono text-lg font-bold">#{{ entry.rank }}</span>
      <TeamLine :team="entry.team" size="md" />
    </div>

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

    <p v-if="!entry.item" class="m-0 font-semibold" data-test="hopper-skips">
      {{ HOPPER_SKIPS_ITEM }}
    </p>
    <div v-else class="flex flex-col gap-1.5" data-test="item">
      <span class="label-mono text-muted">Item</span>
      <span class="text-lg font-bold">{{ entry.item.name }}</span>
      <span class="text-[15px] text-muted">{{ entry.item.description }}</span>
      <span class="text-[15px] font-medium" data-test="drawn-from"
        >Drawn from: {{ entry.item.drawnFrom.join(', ') }}.</span
      >
      <span v-if="entry.item.fallbackFrom" class="text-[15px] text-muted"
        >In place of {{ entry.item.fallbackFrom }}.</span
      >
      <ul class="m-0 flex list-none flex-col gap-1 p-0">
        <li v-for="(c, k) in entry.item.changes" :key="k" data-test="change">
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

    <div v-if="entry.teamAbility" class="flex flex-col gap-1.5" data-test="team-ability">
      <span class="label-mono text-muted">Next season</span>
      <span class="flex flex-wrap items-center gap-2">
        <Tag variant="quiet" size="sm">{{ entry.teamAbility.family }}</Tag>
        <AbilityTag :ability="ability(entry.teamAbility)" />
      </span>
    </div>
  </Frame>
</template>
