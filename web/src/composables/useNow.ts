import { onScopeDispose, readonly, shallowRef, type Ref } from 'vue'

// One shared clock: every user reads the same ref, ticked by one interval
// that runs only while someone uses it. Components that show it re-render
// each tick; nothing else does.

const now = shallowRef(Date.now())
let users = 0
let timer: ReturnType<typeof setInterval> | undefined

/** useNow returns the current time (ms), updated every second. */
export function useNow(): Readonly<Ref<number>> {
  if (users++ === 0) {
    now.value = Date.now()
    timer = setInterval(() => (now.value = Date.now()), 1000)
  }
  onScopeDispose(() => {
    if (--users === 0) clearInterval(timer)
  })
  return readonly(now)
}
