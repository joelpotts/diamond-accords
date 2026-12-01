<script setup lang="ts" generic="T extends string">
defineOptions({ name: 'DsToggleGroup' })

// A row of cut buttons where one is chosen (league tabs, batting/pitching):
// aria-pressed buttons in a labelled group. The chosen one fills with
// accent; on phones the buttons share the width. `dense` narrows the side
// padding on phones (8px), for three tabs or long labels on one line.
withDefaults(
  defineProps<{
    label: string
    options: readonly { value: T; label: string }[]
    dense?: boolean
  }>(),
  { dense: false },
)
const model = defineModel<T>({ required: true })
</script>

<template>
  <div role="group" :aria-label="label" class="flex gap-2">
    <!-- the unclipped wrapper draws the focus ring the cut would clip -->
    <span v-for="o in options" :key="o.value" class="focus-ring-wrap flex flex-1 md:flex-none">
      <button
        type="button"
        :aria-pressed="model === o.value"
        :data-value="o.value"
        :class="[
          'min-h-11 flex-1 cut-md text-[15px] font-bold tracking-[0.06em] uppercase',
          dense ? 'px-2 whitespace-nowrap md:px-5' : 'px-5',
          model === o.value ? 'bg-accent text-on-accent' : 'bg-raised text-muted',
        ]"
        @click="model = o.value"
      >
        {{ o.label }}
      </button>
    </span>
  </div>
</template>
