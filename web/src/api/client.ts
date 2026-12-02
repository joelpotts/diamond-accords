// The REST client: typed GET/POST against the Go API (/api/v1, E0.7).
// Framework-free (no Vue imports) so it can be unit-tested on its own.

import { getAdminToken } from './adminToken'

export const API_BASE = '/api/v1'

/**
 * A failed request. `code` and `message` come from the API's error body,
 * `{"error": {"code": "not_found", "message": "..."}}`. Without one the
 * code is `http_<status>`; a request that never got a response has status 0
 * and code `network_error`.
 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export type QueryValue = string | number | boolean | null | undefined
export type QueryParams = Record<string, QueryValue | readonly QueryValue[]>

export interface RequestOptions {
  /** Send the admin bearer token (adminToken.ts). Only admin routes need it. */
  admin?: boolean
  signal?: AbortSignal
}

/**
 * buildUrl joins API_BASE, path and the query string. Empty params
 * (undefined, null, '') are skipped; arrays repeat the key.
 */
export function buildUrl(path: string, params?: QueryParams): string {
  const url = API_BASE + (path.startsWith('/') ? path : `/${path}`)
  const qs = new URLSearchParams()
  for (const [key, value] of Object.entries(params ?? {})) {
    const values: readonly QueryValue[] = Array.isArray(value) ? value : [value as QueryValue]
    for (const v of values) {
      if (v !== undefined && v !== null && v !== '') qs.append(key, String(v))
    }
  }
  const query = qs.toString()
  return query ? `${url}?${query}` : url
}

export function apiGet<T>(
  path: string,
  params?: QueryParams,
  opts: RequestOptions = {},
): Promise<T> {
  return request<T>('GET', buildUrl(path, params), undefined, opts)
}

export function apiPost<T>(path: string, body?: unknown, opts: RequestOptions = {}): Promise<T> {
  return request<T>('POST', buildUrl(path), body, opts)
}

export function apiPut<T>(path: string, body?: unknown, opts: RequestOptions = {}): Promise<T> {
  return request<T>('PUT', buildUrl(path), body, opts)
}

async function request<T>(
  method: string,
  url: string,
  body: unknown,
  opts: RequestOptions,
): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (opts.admin) {
    const token = getAdminToken()
    if (token) headers.Authorization = `Bearer ${token}`
  }

  let res: Response
  try {
    res = await fetch(url, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: opts.signal,
    })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err // let callers see their own abort
    throw new ApiError(0, 'network_error', err instanceof Error ? err.message : String(err))
  }

  if (!res.ok) throw await errorFrom(res)
  const text = await res.text()
  if (!text) return undefined as T // 204, or an empty 200
  try {
    return JSON.parse(text) as T
  } catch {
    throw new ApiError(res.status, 'invalid_response', `${method} ${url}: the response is not JSON`)
  }
}

interface ErrorBody {
  error?: { code?: unknown; message?: unknown }
}

/** errorFrom reads the API's error body, falling back to http_<status>. */
async function errorFrom(res: Response): Promise<ApiError> {
  const fallback = new ApiError(
    res.status,
    `http_${res.status}`,
    res.statusText || `HTTP ${res.status}`,
  )
  let body: ErrorBody
  try {
    body = (await res.json()) as ErrorBody
  } catch {
    return fallback // not JSON: a proxy's error page, say
  }
  const e = body?.error
  if (typeof e?.code !== 'string' || typeof e.message !== 'string') return fallback
  return new ApiError(res.status, e.code, e.message)
}
