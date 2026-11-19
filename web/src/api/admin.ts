// Admin API calls (E7.7). Every call sends the admin bearer token; the
// server enforces it, the UI only collects it.

import { ApiError, apiGet, apiPost } from './client'
import type {
  ExhibitionRequest,
  ExhibitionResponse,
  FailedGamesResponse,
  FastForwardDTO,
  SeasonControlDTO,
  SeasonCreateRequest,
  SeasonCreatedDTO,
  SeasonStatusDTO,
  StartedResponse,
} from '@/types/api'

/** startExhibition starts an ad-hoc game (POST /admin/exhibition, E3.5). */
export function startExhibition(req: ExhibitionRequest): Promise<ExhibitionResponse> {
  return apiPost<ExhibitionResponse>('/admin/exhibition', req, { admin: true })
}

/** checkAdminToken asks GET /admin/ping whether the saved token works. */
export function checkAdminToken(): Promise<{ ok: boolean }> {
  return apiGet<{ ok: boolean }>('/admin/ping', undefined, { admin: true })
}

/** isTokenRejected: the server refused the token (401 or 403). */
export function isTokenRejected(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 401 || err.status === 403)
}

// ---------------------------------------------------------------- seasons (E11.7)

/** createSeason creates a season from the default config with req's changes. */
export function createSeason(req: SeasonCreateRequest): Promise<SeasonCreatedDTO> {
  return apiPost<SeasonCreatedDTO>('/admin/seasons', req, { admin: true })
}

export type SeasonAction = 'start' | 'pause' | 'resume'

/** seasonAction starts, pauses or resumes a season. */
export function seasonAction(id: string, action: SeasonAction): Promise<SeasonControlDTO> {
  return apiPost<SeasonControlDTO>(
    `/admin/seasons/${encodeURIComponent(id)}/${action}`,
    undefined,
    {
      admin: true,
    },
  )
}

/** setSeasonPace sets a season's pace multiplier (0: fast mode). */
export function setSeasonPace(id: string, paceMultiplier: number): Promise<SeasonControlDTO> {
  return apiPost<SeasonControlDTO>(
    `/admin/seasons/${encodeURIComponent(id)}/speed`,
    { paceMultiplier },
    { admin: true },
  )
}

/** fastForwardSeason runs games through throughGameDay (0: all) in fast mode. */
export function fastForwardSeason(id: string, throughGameDay = 0): Promise<FastForwardDTO> {
  return apiPost<FastForwardDTO>(
    `/admin/seasons/${encodeURIComponent(id)}/fast-forward`,
    { throughGameDay },
    { admin: true },
  )
}

/** getSeasonStatus reads a season's progress. */
export function getSeasonStatus(id: string): Promise<SeasonStatusDTO> {
  return apiGet<SeasonStatusDTO>(`/admin/seasons/${encodeURIComponent(id)}/status`, undefined, {
    admin: true,
  })
}

/** listFailedGames lists the games that broke (one season's, or all). */
export function listFailedGames(seasonId?: string): Promise<FailedGamesResponse> {
  return apiGet<FailedGamesResponse>(
    '/admin/games',
    { status: 'failed', seasonId },
    { admin: true },
  )
}

/** replayGame plays a failed game again from the start (E3.5). */
export function replayGame(id: string): Promise<StartedResponse> {
  return apiPost<StartedResponse>(`/admin/games/${encodeURIComponent(id)}/replay`, undefined, {
    admin: true,
  })
}
