import { onScopeDispose, ref, watch, type Ref, type WatchSource } from 'vue'

/**
 * useHighlight is true for `ms` after `trigger` changes; a change during
 * the highlight restarts it. The initial value doesn't count, so mounting
 * (or a snapshot that sets the value) doesn't flash. Used for the Live
 * Board's big plays and the play-by-play feed (E7.4).
 */
export function useHighlight(trigger: WatchSource<unknown>, ms = 3000): Readonly<Ref<boolean>> {
  const active = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  watch(trigger, (now, before) => {
    if (now === undefined || now === before) return
    clearTimeout(timer)
    active.value = true
    timer = setTimeout(() => (active.value = false), ms)
  })
  onScopeDispose(() => clearTimeout(timer))
  return active
}
