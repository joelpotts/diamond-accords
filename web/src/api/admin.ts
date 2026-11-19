// Admin API calls (E7.7). Every call sends the admin bearer token; the
// server enforces it, the UI only collects it.

import { ApiError, apiGet, apiPost } from './client'
import type { ExhibitionRequest, ExhibitionResponse } from '@/types/api'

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
