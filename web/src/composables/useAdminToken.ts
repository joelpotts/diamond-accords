// The admin token as reactive state, shared by the admin page's parts. It
// lives in sessionStorage (adminToken.ts) for this tab only: never in
// localStorage, never logged.

import { computed, ref } from 'vue'
import { clearAdminToken, getAdminToken, setAdminToken } from '@/api/adminToken'

const token = ref<string | null>(getAdminToken())
/** set when the server refused the token, so the gate can say so */
const rejected = ref(false)

export function useAdminToken() {
  return {
    hasToken: computed(() => !!token.value),
    rejected,
    save(value: string) {
      setAdminToken(value)
      token.value = value
      rejected.value = false
    },
    forget() {
      clearAdminToken()
      token.value = null
    },
    /** reject forgets the token and shows "Token rejected" on the gate */
    reject() {
      clearAdminToken()
      token.value = null
      rejected.value = true
    },
  }
}

/** For tests: start from what's in storage again. */
export function resetAdminTokenState(): void {
  token.value = getAdminToken()
  rejected.value = false
}
