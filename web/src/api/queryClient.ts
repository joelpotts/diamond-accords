// TanStack Query setup: REST data is cached here (live game state lives
// in Pinia stores, fed by SSE).

import { QueryClient, type VueQueryPluginOptions } from '@tanstack/vue-query'
import { ApiError } from './client'

/** Retry once, but never a 4xx: asking again won't change the answer. */
export function shouldRetry(failureCount: number, error: unknown): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
  return failureCount < 1
}

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: { staleTime: 30_000, retry: shouldRetry, refetchOnWindowFocus: false },
      mutations: { retry: false },
    },
  })
}

export function vueQueryOptions(): VueQueryPluginOptions {
  return { queryClient: createQueryClient() }
}

/**
 * Query keys, one place for all of them. Keys nest, so invalidating
 * qk.game(id) also invalidates qk.boxscore(id).
 */
export const qk = {
  teams: () => ['teams'] as const,
  team: (id: string) => ['teams', id] as const,
  player: (id: string) => ['players', id] as const,
  history: () => ['history'] as const,
  teamHistory: (id: string) => ['teams', id, 'history'] as const,
  playerHistory: (id: string) => ['players', id, 'history'] as const,
  gear: (serial: string) => ['gear', serial] as const,
  lostAndFound: (offset: number) => ['gear', 'lost-and-found', offset] as const,
  liveGames: () => ['games', 'live'] as const,
  game: (id: string) => ['games', id] as const,
  boxscore: (id: string) => ['games', id, 'boxscore'] as const,
  gameEvents: (id: string, after = 0) => ['games', id, 'events', after] as const,
  schedule: (seasonId: string, params: object = {}) => ['schedule', seasonId, params] as const,
  standings: (seasonId: string) => ['standings', seasonId] as const,
  headToHead: (seasonId: string) => ['headToHead', seasonId] as const,
  grievances: (seasonId: string) => ['grievances', seasonId] as const,
  leaders: (seasonId: string, stat: string, limit = 10) =>
    ['leaders', seasonId, stat, limit] as const,
  runners: () => ['admin', 'runners'] as const,
  seasons: () => ['seasons'] as const,
  season: (id: string) => ['seasons', id] as const,
  seasonStatus: (id: string) => ['admin', 'seasons', id, 'status'] as const,
  seal: (id: string) => ['admin', 'seasons', id, 'seal'] as const,
  failedGames: (seasonId: string) => ['admin', 'games', 'failed', seasonId] as const,
  cycle: () => ['admin', 'cycle'] as const,
  /** GET /cycle, the public read (E23.1) */
  publicCycle: () => ['cycle'] as const,
  offseason: (seasonId: string) => ['offseason', seasonId] as const,
}
