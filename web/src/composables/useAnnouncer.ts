import { onScopeDispose, ref, watch } from 'vue'
import { announceEnabled } from '@/utils/announce'

/**
 * useAnnouncer collects messages for a screen reader's polite live region
 * and posts them together after a short pause, so a burst of plays is one
 * announcement. Nothing is said while announcements are muted (the shared
 * a11y.announce preference); muting also clears what's showing.
 */
export function useAnnouncer(debounceMs = 400) {
  const message = ref('')
  let pending: string[] = []
  let timer: ReturnType<typeof setTimeout> | undefined

  function say(text: string): void {
    if (!announceEnabled.value || !text) return
    pending.push(text)
    clearTimeout(timer)
    timer = setTimeout(() => {
      message.value = pending.join(' ')
      pending = []
    }, debounceMs)
  }

  watch(announceEnabled, (on) => {
    if (on) return
    clearTimeout(timer)
    pending = []
    message.value = ''
  })
  onScopeDispose(() => clearTimeout(timer))

  return { message, say }
}
