<script setup lang="ts" generic="T extends string | number">
defineOptions({ name: 'DsSelectField', inheritAttrs: false })

// The design's Select field (FigCraft: Select field, Select): a mono caps
// label beside a select on raised with a 2px line border (a plain
// rectangle, so a plain border). The options go in the default slot.
// `hideLabel: 'mobile'` keeps the label for screen readers but hides it on
// phones, and `compact: 'mobile'` is the Select's Compact size there (the
// header's Theme picker). Attributes (data-test, aria-*) go to the select.
withDefaults(
  defineProps<{
    label: string
    hideLabel?: 'mobile' | 'never'
    compact?: 'mobile' | 'never'
    /** classes for the select (e.g. a max width) */
    selectClass?: string
  }>(),
  { hideLabel: 'never', compact: 'never', selectClass: '' },
)
const model = defineModel<T>({ required: true })

// A number model reads the option back as a number.
function pick(e: Event): void {
  const v = (e.target as HTMLSelectElement).value
  model.value = (typeof model.value === 'number' ? Number(v) : v) as T
}
</script>

<template>
  <label
    class="flex items-center gap-2.5 font-mono text-xs font-bold tracking-widest text-muted uppercase"
  >
    <span :class="hideLabel === 'mobile' ? 'sr-only md:not-sr-only' : ''">{{ label }}</span>
    <select
      v-bind="$attrs"
      :value="model"
      :class="[
        'focus-ring h-11 border-2 border-line bg-raised font-body font-semibold tracking-normal text-text normal-case',
        compact === 'mobile' ? 'px-2 text-sm md:px-3 md:text-[15px]' : 'px-3 text-[15px]',
        selectClass,
      ]"
      @change="pick"
    >
      <slot />
    </select>
  </label>
</template>
