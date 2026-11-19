// The league pages' REST reads (E12.3, over E12.6's endpoints). Plain
// functions, so they can be tested without Vue; the views wrap them in
// TanStack queries keyed by qk.*.

import { apiGet } from './client'
import type {
  LeadersDTO,
  Page,
  ScheduleGameDTO,
  SeasonDetailDTO,
  SeasonsResponse,
  StandingsDTO,
  TeamsResponse,
} from '@/types/api'

const seasonPath = (id: string) => `/seasons/${encodeURIComponent(id)}`

/** getSeasons lists every season. */
export function getSeasons(): Promise<SeasonsResponse> {
  return apiGet<SeasonsResponse>('/seasons')
}

/** getSeason reads one season, with its game-days. */
export function getSeason(id: string): Promise<SeasonDetailDTO> {
  return apiGet<SeasonDetailDTO>(seasonPath(id))
}

/** A schedule filter: one game-day, or one team's games a page at a time. */
export interface ScheduleParams {
  gameDay?: number
  team?: string
  limit?: number
  offset?: number
}

/** getSchedule reads a season's games, in schedule order. */
export function getSchedule(
  seasonId: string,
  params: ScheduleParams = {},
): Promise<Page<ScheduleGameDTO>> {
  return apiGet<Page<ScheduleGameDTO>>(`${seasonPath(seasonId)}/schedule`, { ...params })
}

/** getStandings reads a season's standings, grouped and ordered by the server. */
export function getStandings(seasonId: string): Promise<StandingsDTO> {
  return apiGet<StandingsDTO>(`${seasonPath(seasonId)}/standings`)
}

/** getLeaders reads the top limit players by stat. */
export function getLeaders(seasonId: string, stat: string, limit = 10): Promise<LeadersDTO> {
  return apiGet<LeadersDTO>(`${seasonPath(seasonId)}/leaders`, { stat, limit })
}

/** getTeams lists every team. */
export function getTeams(): Promise<TeamsResponse> {
  return apiGet<TeamsResponse>('/teams')
}

/** How long each read stays fresh before a refetch (E12.3). */
export const STALE = {
  schedule: 30_000,
  standings: 60_000,
  leaders: 5 * 60_000,
  seasons: 60_000,
} as const
