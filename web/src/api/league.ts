// The league pages' REST reads (E12.3, over E12.6's endpoints). Plain
// functions, so they can be tested without Vue; the views wrap them in
// TanStack queries keyed by qk.*.

import { apiGet } from './client'
import type {
  GearDTO,
  GearPageDTO,
  GrievancesDTO,
  HeadToHeadDTO,
  LeadersDTO,
  OffseasonDTO,
  PlayerDetailDTO,
  HistoryDTO,
  PlayerHistoryDTO,
  PublicCycleDTO,
  TeamDetailDTO,
  TeamHistoryDTO,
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

/** getHeadToHead reads every pair of teams' record this season (E17.2). */
export function getHeadToHead(seasonId: string): Promise<HeadToHeadDTO> {
  return apiGet<HeadToHeadDTO>(`${seasonPath(seasonId)}/head-to-head`)
}

/** getGrievances reads a season's Grievances and their series (E21.1). */
export function getGrievances(seasonId: string): Promise<GrievancesDTO> {
  return apiGet<GrievancesDTO>(`${seasonPath(seasonId)}/grievances`)
}

/** getLeaders reads the top limit players by stat. */
export function getLeaders(seasonId: string, stat: string, limit = 10): Promise<LeadersDTO> {
  return apiGet<LeadersDTO>(`${seasonPath(seasonId)}/leaders`, { stat, limit })
}

/** getTeams lists every team. */
export function getTeams(): Promise<TeamsResponse> {
  return apiGet<TeamsResponse>('/teams')
}

/** getTeam reads a team: lineup with season lines, record and totals. */
export function getTeam(id: string, season?: string): Promise<TeamDetailDTO> {
  return apiGet<TeamDetailDTO>(`/teams/${encodeURIComponent(id)}`, { season })
}

/** getPlayer reads a player with a page of their game log. */
export function getPlayer(
  id: string,
  params: { season?: string; gameLogLimit?: number; gameLogOffset?: number } = {},
): Promise<PlayerDetailDTO> {
  return apiGet<PlayerDetailDTO>(`/players/${encodeURIComponent(id)}`, { ...params })
}

/** getGear reads a piece of gear and its history (E20.3). */
export function getGear(serial: string): Promise<GearPageDTO> {
  return apiGet<GearPageDTO>(`/gear/${encodeURIComponent(serial)}`)
}

/** getLostAndFound reads a page of the Lost & Found, by serial (E20.3). */
export function getLostAndFound(limit = 50, offset = 0): Promise<Page<GearDTO>> {
  return apiGet<Page<GearDTO>>('/gear/lost-and-found', { limit, offset })
}

/** getHistory reads the History page: the audited seasons, teams, records and the Hopper (E23.2). */
export function getHistory(): Promise<HistoryDTO> {
  return apiGet<HistoryDTO>('/history')
}

/** getTeamHistory reads a team's offseason history, newest first (E23.3). */
export function getTeamHistory(id: string): Promise<TeamHistoryDTO> {
  return apiGet<TeamHistoryDTO>(`/teams/${encodeURIComponent(id)}/history`)
}

/** getPlayerHistory reads a player's offseason history, oldest first (E23.3). */
export function getPlayerHistory(id: string): Promise<PlayerHistoryDTO> {
  return apiGet<PlayerHistoryDTO>(`/players/${encodeURIComponent(id)}/history`)
}

/** getCycle reads where the weekly cycle is (E23.1). */
export function getCycle(): Promise<PublicCycleDTO> {
  return apiGet<PublicCycleDTO>('/cycle')
}

/** getOffseason reads a season's Audit and Reveal (E18.4, E19.6; E23.1). */
export function getOffseason(seasonId: string): Promise<OffseasonDTO> {
  return apiGet<OffseasonDTO>(`${seasonPath(seasonId)}/offseason`)
}

/** How long each read stays fresh before a refetch (E12.3). */
export const STALE = {
  schedule: 30_000,
  standings: 60_000,
  leaders: 5 * 60_000,
  seasons: 60_000,
  team: 30_000,
  player: 30_000,
  /** gear only changes during the Reveal (E20.3) */
  gear: 60_000,
  /** the cycle's state, so the pages switch when a step publishes (E23.1) */
  cycle: 15_000,
  /** an Audit and a Reveal never change once published */
  offseason: 60_000,
  /** the History page and a team's or player's history change only at an Audit or Reveal (E23.2, E23.3) */
  history: 5 * 60_000,
} as const
