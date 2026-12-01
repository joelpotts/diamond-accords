<script setup lang="ts">
import { computed, useAttrs } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'

defineOptions({ name: 'DsButton', inheritAttrs: false })

// Every button and button-like link of the design (FigCraft: Primary
// button, Ghost button, Text link). A RouterLink with `to`, a <button>
// without, or a plain <span> (`as="span"`) inside a card that is itself
// the link.
//   primary / secondary / raised: cut, filled with accent / accent-2 /
//     raised. Sizes are the design's Large (48px), Medium (44px) and Small
//     (padded, not a fixed height: the in-card label). The cut would clip a
//     focus ring, so an unclipped wrapper draws it (focus-ring-wrap).
//   outline: a line-bordered rectangle, text in bold caps (Box score,
//     Matchup, Top 10). `pressed` fills it with accent-2 (Showing above).
//   ghost: the quieter outlined button, muted (Show all, Hide).
//   link: bold caps in link colour, no box (Full leaderboard →).
// `class` goes on the outermost element; other attributes (data-test,
// aria-*, disabled, replace) on the link or button itself.
const props = withDefaults(
  defineProps<{
    to?: RouteLocationRaw
    as?: 'button' | 'span'
    variant?: 'primary' | 'secondary' | 'raised' | 'outline' | 'ghost' | 'link'
    size?: 'lg' | 'md' | 'sm'
    /** stretch to the container's width */
    block?: boolean
    /** outline only: the chosen state, filled with accent-2 */
    pressed?: boolean
  }>(),
  { as: 'button', variant: 'primary', size: 'md', block: false, pressed: false },
)

const attrs = useAttrs()
const outer = computed(() => attrs.class)
const rest = computed(() =>
  Object.fromEntries(Object.entries(attrs).filter(([k]) => k !== 'class')),
)

const cut = computed(() => ['primary', 'secondary', 'raised'].includes(props.variant))
const tag = computed(() => (props.to ? RouterLink : props.as))
const bind = computed(() => ({
  ...rest.value,
  ...(props.to ? { to: props.to } : props.as === 'button' ? { type: 'button' } : {}),
}))

const classes = computed(() => {
  const v = props.variant
  if (cut.value) {
    return [
      'flex items-center justify-center cut-md font-bold tracking-[0.06em] uppercase no-underline disabled:cursor-not-allowed disabled:opacity-40',
      props.size === 'lg'
        ? 'min-h-12 px-6 text-base'
        : props.size === 'md'
          ? 'min-h-11 px-4 text-[15px]'
          : 'px-4 py-2.5 text-[15px]',
      props.block ? 'w-full' : '',
      v === 'primary'
        ? 'bg-accent text-on-accent'
        : v === 'secondary'
          ? 'bg-accent-2 text-on-accent-2'
          : 'bg-raised text-text',
    ]
  }
  if (v === 'outline') {
    return [
      'focus-ring inline-flex min-h-11 items-center justify-center px-4 font-bold tracking-[0.06em] uppercase no-underline',
      props.size === 'sm' ? 'text-sm' : 'text-[15px]',
      props.block ? 'w-full' : '',
      props.pressed ? 'bg-accent-2 text-on-accent-2' : 'border-2 border-line text-text',
    ]
  }
  if (v === 'ghost') {
    return [
      'focus-ring inline-flex min-h-11 items-center justify-center border-2 border-line px-3.5 text-sm font-semibold tracking-[0.04em] text-muted uppercase no-underline',
      props.block ? 'w-full' : '',
    ]
  }
  return 'focus-ring inline-flex min-h-11 items-center bg-transparent p-0 text-[15px] font-bold tracking-[0.04em] whitespace-nowrap text-link uppercase no-underline'
})
</script>

<template>
  <span v-if="cut" :class="['focus-ring-wrap', block ? 'flex' : 'inline-flex', outer]">
    <component :is="tag" v-bind="bind" :class="classes"><slot /></component>
  </span>
  <component :is="tag" v-else v-bind="bind" :class="[classes, outer]"><slot /></component>
</template>
