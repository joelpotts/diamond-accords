<script setup lang="ts">
import TeamBadge from './TeamBadge.vue'

defineOptions({ name: 'DsTeamButton', inheritAttrs: false })

// A team badge as a toggle (FigCraft: Team button), named for the team.
// The chosen one gets a 3px accent-2 frame that follows the cut. The cut
// would clip a focus ring, so the unclipped wrapper draws it. Attributes
// (data-*, click) go to the button.
defineProps<{ abbrev: string; color?: string; name: string; pressed: boolean }>()
</script>

<template>
  <span class="focus-ring-wrap flex">
    <button
      v-bind="$attrs"
      type="button"
      :aria-label="name"
      :aria-pressed="pressed"
      :class="['flex cut-md p-[3px]', pressed ? 'bg-accent-2' : 'bg-transparent']"
    >
      <TeamBadge :abbrev="abbrev" :color="color" />
    </button>
  </span>
</template>
