<script setup lang="ts">
import { computed } from 'vue'
import { auditTime } from '@/utils/format'
import { LEDGER_SEALED, sealedLine } from '@/offseason/copy'

defineOptions({ name: 'SealedNotice' })

// E17.3: what a page shows where a season's sealed numbers would be. Static
// text in a bordered block: the lore label, then what is sealed and, while
// the planned Audit is ahead, when it opens. Whether something is sealed is
// the API's answer (`sealed`/`statsSealed`); unsealsAt is only shown.
const props = withDefaults(
  defineProps<{
    what?: string
    /** `what` is singular: "is sealed" */
    singular?: boolean
    /** the planned Audit, RFC3339 */
    unsealsAt?: string
    /** the time to compare unsealsAt with (tests) */
    now?: number
  }>(),
  {
    what: "This season's numbers",
    singular: false,
    unsealsAt: undefined,
    now: undefined,
  },
)

const opens = computed(() => {
  if (!props.unsealsAt) return ''
  const at = Date.parse(props.unsealsAt)
  return at > (props.now ?? Date.now()) ? auditTime(props.unsealsAt) : ''
})
const line = computed(() => sealedLine(props.what, opens.value, props.singular))
</script>

<template>
  <div
    role="note"
    class="flex flex-col gap-1.5 border-2 border-line bg-raised px-4 py-3.5"
    data-test="sealed"
  >
    <span class="label-mono">{{ LEDGER_SEALED }}</span>
    <p class="m-0 text-base font-semibold text-text">{{ line }}</p>
  </div>
</template>
