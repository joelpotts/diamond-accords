<script setup lang="ts">
import Frame from '@/components/ds/Frame.vue'
import PositionTag from '@/components/ds/PositionTag.vue'
import SectionTitle from '@/components/ds/SectionTitle.vue'
import Tag from '@/components/ds/Tag.vue'
import { fromHopperLine, newFacesLine, THIRD_CROWN } from '@/offseason/copy'
import type { RevealHopperDTO } from '@/types/api'
import PlayerLink from './PlayerLink.vue'
import TeamLine from './TeamLine.vue'

defineOptions({ name: 'OffseasonHopper' })

// The Reveal's Hopper reset (E23.1), shown last: the nine who left and the
// nine who arrived, with a line for each player back from the Hopper. It
// never says why.
defineProps<{ hopper: RevealHopperDTO }>()
</script>

<template>
  <section aria-labelledby="hopper-heading" class="flex flex-col gap-4" data-test="hopper">
    <SectionTitle id="hopper-heading">The Hopper</SectionTitle>
    <Frame highlight fill-class="flex flex-col gap-5 p-4 md:p-6">
      <div class="flex flex-col gap-2">
        <TeamLine :team="hopper.team" size="md" />
        <p class="m-0 text-lg font-bold" data-test="third-crown">{{ THIRD_CROWN }}</p>
        <p class="m-0 font-medium" data-test="new-faces">
          {{ newFacesLine(hopper.team, hopper.arrived.filter((a) => a.fromHopper).length) }}
        </p>
      </div>
      <div class="grid gap-6 md:grid-cols-2">
        <div class="flex flex-col gap-2">
          <h3 class="label-mono m-0 text-muted">Left</h3>
          <ul class="m-0 flex list-none flex-col gap-2 p-0">
            <li
              v-for="d in hopper.departed"
              :key="d.player.id"
              class="flex items-center gap-2.5"
              data-test="departed"
            >
              <PositionTag size="sm">{{ d.position }}</PositionTag>
              <PlayerLink :player="d.player" />
            </li>
          </ul>
        </div>
        <div class="flex flex-col gap-2">
          <h3 class="label-mono m-0 text-muted">Arrived</h3>
          <ul class="m-0 flex list-none flex-col gap-2 p-0">
            <li
              v-for="a in hopper.arrived"
              :key="a.player.id"
              class="flex flex-col gap-1"
              data-test="arrived"
            >
              <span class="flex flex-wrap items-center gap-2.5">
                <PositionTag size="sm">{{ a.position }}</PositionTag>
                <PlayerLink :player="a.player" />
                <Tag v-if="a.fromHopper" variant="next" size="sm">From the Hopper</Tag>
              </span>
              <span
                v-if="a.fromHopper && a.lastTeam && a.lastSeasonNumber"
                class="text-[15px] font-medium"
                data-test="from-hopper"
                >{{ fromHopperLine(a.player, a.lastTeam, a.lastSeasonNumber) }}</span
              >
            </li>
          </ul>
        </div>
      </div>
    </Frame>
  </section>
</template>
