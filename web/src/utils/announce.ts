// The viewer's "announce new plays" preference for screen readers, shared
// by the Live Board ticker and the play-by-play feed (E7.4). Stored in
// localStorage as `a11y.announce` ("off" when muted).

import { ref, watch } from 'vue'

const KEY = 'a11y.announce'

function load(): boolean {
  try {
    return localStorage.getItem(KEY) !== 'off'
  } catch {
    return true
  }
}

/** announceEnabled is shared: every component sees the same preference. */
export const announceEnabled = ref(load())

watch(announceEnabled, (on) => {
  try {
    localStorage.setItem(KEY, on ? 'on' : 'off')
  } catch {
    // not remembered
  }
})
