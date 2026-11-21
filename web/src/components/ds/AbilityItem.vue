<script setup lang="ts">
import { computed } from 'vue'
import type { AbilitySummary } from '@/types/abilities'

defineOptions({ name: 'DsAbilityItem' })

// One ability in full (FigCraft: Ability item): a diamond marker (hollow
// and muted for a drawback), the name, a mono tag for when it applies (at
// bat, pitching, fielding, running), and what it does. `boxed` is the
// stand-alone card of the wide grid (a line-bordered rectangle, muted for a
// drawback); otherwise it is a row of a list whose box draws the rules.
const props = withDefaults(defineProps<{ ability: AbilitySummary; boxed?: boolean }>(), {
  boxed: false,
})

const OWNER: Record<string, string> = {
  batter: 'At bat',
  pitcher: 'Pitching',
  fielder: 'Fielding',
  runner: 'Baserunning',
}
const negative = computed(() => props.ability.polarity === 'negative')
const when = computed(() => (props.ability.owner ? OWNER[props.ability.owner] : undefined))
</script>

<template>
  <div
    :class="[
      'flex items-start gap-3',
      boxed
        ? ['border-2 bg-surface py-3.5 pr-3 pl-4', negative ? 'border-muted' : 'border-line']
        : 'py-3 pr-2.5 pl-3.5 md:py-3.5 md:pr-3 md:pl-[18px]',
    ]"
    :data-ability="ability.id"
    :data-polarity="ability.polarity"
  >
    <span
      aria-hidden="true"
      :class="[
        'mt-[5px] size-3 shrink-0 rotate-45',
        negative ? 'border-3 border-muted' : 'bg-accent-2',
      ]"
    />
    <div class="flex min-w-0 flex-auto flex-col gap-[5px]">
      <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1.5">
        <h3 class="m-0 font-display text-base leading-[1.2] font-normal">
          {{ ability.name }}<span v-if="negative" class="sr-only"> (drawback)</span>
        </h3>
        <span
          v-if="when || negative"
          :class="[
            'px-1.5 py-0.5 font-mono text-[10px] font-bold tracking-[0.08em] text-muted uppercase',
            negative ? 'shadow-[inset_0_0_0_2px_var(--muted)]' : 'bg-raised',
          ]"
          data-test="ability-when"
          >{{ negative ? 'Drawback' : when }}</span
        >
      </div>
      <p class="m-0 text-[15px] leading-[1.4] font-semibold">{{ ability.description }}</p>
    </div>
  </div>
</template>
