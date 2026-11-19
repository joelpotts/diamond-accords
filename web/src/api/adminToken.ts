// The admin bearer token, kept for this browser tab only (sessionStorage).
// Real admin authentication is E14.5. Storage can throw (private mode,
// blocked site data), so every access is guarded: without storage the
// token simply isn't remembered.

const KEY = 'baseball-sim.adminToken'

export function getAdminToken(): string | null {
  try {
    return sessionStorage.getItem(KEY)
  } catch {
    return null
  }
}

export function setAdminToken(token: string): void {
  try {
    sessionStorage.setItem(KEY, token)
  } catch {
    // not remembered
  }
}

export function clearAdminToken(): void {
  try {
    sessionStorage.removeItem(KEY)
  } catch {
    // nothing to clear
  }
}
