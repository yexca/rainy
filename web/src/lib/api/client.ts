import type { ApiErrorBody } from './types'

export const API_BASE = '/api/v1'
// Library management and administration serve this app only and are not part of v1.
const APP_BASE = '/api'

export type ApiErrorCode =
  | 'bad_request'
  | 'unauthorized'
  | 'forbidden'
  | 'not_found'
  | 'conflict'
  | 'outdated'
  | 'readonly'
  | 'rate_limited'
  | 'internal'
  | 'not_implemented'
  | 'unavailable'
  | 'totp_required'
  | 'totp_invalid'
  | 'network'
  | 'parse'
  | (string & {})

export class ApiError extends Error {
  readonly status: number
  readonly code: ApiErrorCode
  readonly retryAfter: number | undefined

  constructor(status: number, code: ApiErrorCode, message: string, retryAfter?: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
  }

  get isClientError(): boolean {
    return this.status >= 400 && this.status < 500
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError
}

export function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
}

type UnauthorizedHandler = (error: ApiError) => void
let unauthorizedHandler: UnauthorizedHandler | null = null

export function setUnauthorizedHandler(handler: UnauthorizedHandler | null): void {
  unauthorizedHandler = handler
}

function notifyUnauthorized(error: ApiError, skip: boolean | undefined): void {
  if (!skip && error.status === 401) unauthorizedHandler?.(error)
}

export type QueryValue = string | number | boolean | null | undefined | readonly (string | number)[]
export type QueryParams = Readonly<Record<string, QueryValue>>

export function buildQuery(params?: QueryParams): string {
  if (!params) return ''
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue
    if (typeof value === 'number' && Number.isNaN(value)) continue
    if (Array.isArray(value)) {
      if (value.length === 0) continue
      search.set(key, value.join(','))
      continue
    }
    search.set(key, String(value))
  }
  const qs = search.toString()
  return qs ? `?${qs}` : ''
}

export function apiUrl(path: `/${string}`, params?: QueryParams): string {
  const base = /^\/(manage|admin)(\/|$)/.test(path) ? APP_BASE : API_BASE
  return `${base}${path}${buildQuery(params)}`
}

export function seg(value: string | number): string {
  return encodeURIComponent(String(value))
}

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface CallOptions {
  signal?: AbortSignal
  // Browsers allow at most 64 KiB of keepalive bodies.
  keepalive?: boolean
}

export interface RequestOptions extends CallOptions {
  method?: HttpMethod
  query?: QueryParams
  body?: unknown
  headers?: Record<string, string>
  skipAuthHandler?: boolean
}

function isRawBody(body: unknown): body is BodyInit {
  return (
    typeof body === 'string' ||
    body instanceof FormData ||
    body instanceof Blob ||
    body instanceof URLSearchParams ||
    body instanceof ArrayBuffer
  )
}

const STATUS_CODES: Record<number, ApiErrorCode> = {
  400: 'bad_request',
  401: 'unauthorized',
  403: 'forbidden',
  404: 'not_found',
  409: 'conflict',
  429: 'rate_limited',
  500: 'internal',
  501: 'not_implemented',
  502: 'unavailable',
  503: 'unavailable',
  504: 'unavailable',
}

function codeForStatus(status: number): ApiErrorCode {
  return STATUS_CODES[status] ?? (status >= 500 ? 'internal' : 'bad_request')
}

function isErrorBody(value: unknown): value is ApiErrorBody {
  if (typeof value !== 'object' || value === null || !('error' in value)) return false
  const err = (value as { error: unknown }).error
  return typeof err === 'object' && err !== null && 'code' in err && 'message' in err
}

function parseRetryAfter(value: string | null): number | undefined {
  return value !== null && /^\s*\d+\s*$/.test(value) ? Number(value) : undefined
}

function errorFromBody(status: number, statusText: string, text: string, retryAfter?: number): ApiError {
  if (text) {
    try {
      const parsed: unknown = JSON.parse(text)
      if (isErrorBody(parsed)) {
        return new ApiError(status, parsed.error.code || codeForStatus(status), parsed.error.message || statusText, retryAfter)
      }
    } catch {
      // not JSON (e.g. a proxy error page) — fall through
    }
  }
  const message = statusText || `Request failed with status ${status}`
  return new ApiError(status, codeForStatus(status), message, retryAfter)
}

function parseSuccess<T>(text: string, contentType: string | null): T {
  if (!text) return undefined as T
  if (contentType && !contentType.includes('json')) return text as T
  try {
    return JSON.parse(text) as T
  } catch {
    throw new ApiError(200, 'parse', 'Invalid JSON response from server')
  }
}

export async function request<T>(path: `/${string}`, options: RequestOptions = {}): Promise<T> {
  const { method = 'GET', query, body, headers, signal, keepalive, skipAuthHandler } = options

  const init: RequestInit = {
    method,
    credentials: 'same-origin',
    headers: { Accept: 'application/json', ...headers },
    signal,
    keepalive,
  }
  if (body !== undefined) {
    if (isRawBody(body)) {
      init.body = body
    } else {
      init.body = JSON.stringify(body)
      ;(init.headers as Record<string, string>)['Content-Type'] = 'application/json'
    }
  }

  let response: Response
  try {
    response = await fetch(apiUrl(path, query), init)
  } catch (error) {
    if (isAbortError(error)) throw error
    throw new ApiError(0, 'network', error instanceof Error ? error.message : 'Network error')
  }

  if (response.status === 204 || response.status === 205) return undefined as T

  let text: string
  try {
    text = await response.text()
  } catch (error) {
    if (isAbortError(error)) throw error
    throw new ApiError(response.status, 'network', 'Connection lost while reading the response')
  }

  if (!response.ok) {
    const retryAfter = parseRetryAfter(response.headers.get('Retry-After'))
    const error = errorFromBody(response.status, response.statusText, text, retryAfter)
    notifyUnauthorized(error, skipAuthHandler)
    throw error
  }
  return parseSuccess<T>(text, response.headers.get('Content-Type'))
}

// XHR: fetch reports no upload progress.

export interface UploadProgress {
  loaded: number
  total: number
  fraction: number
}

export interface UploadOptions {
  method?: 'POST' | 'PUT'
  query?: QueryParams
  signal?: AbortSignal
  onProgress?: (progress: UploadProgress) => void
}

export function upload<T>(path: `/${string}`, form: FormData, options: UploadOptions = {}): Promise<T> {
  const { method = 'POST', query, signal, onProgress } = options

  return new Promise<T>((resolve, reject) => {
    if (signal?.aborted) {
      reject(new DOMException('The upload was aborted.', 'AbortError'))
      return
    }

    const xhr = new XMLHttpRequest()
    xhr.open(method, apiUrl(path, query))
    xhr.setRequestHeader('Accept', 'application/json')

    const onAbort = () => xhr.abort()
    signal?.addEventListener('abort', onAbort, { once: true })
    const cleanup = () => signal?.removeEventListener('abort', onAbort)

    if (onProgress) {
      xhr.upload.addEventListener('progress', (event) => {
        const total = event.lengthComputable ? event.total : 0
        onProgress({ loaded: event.loaded, total, fraction: total > 0 ? event.loaded / total : 0 })
      })
    }

    xhr.addEventListener('load', () => {
      cleanup()
      const text = xhr.responseText
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve(parseSuccess<T>(xhr.status === 204 ? '' : text, xhr.getResponseHeader('Content-Type')))
        } catch (error) {
          reject(error)
        }
        return
      }
      const error = errorFromBody(xhr.status, xhr.statusText, text)
      notifyUnauthorized(error, false)
      reject(error)
    })
    xhr.addEventListener('error', () => {
      cleanup()
      reject(new ApiError(0, 'network', 'Network error during upload'))
    })
    xhr.addEventListener('abort', () => {
      cleanup()
      reject(new DOMException('The upload was aborted.', 'AbortError'))
    })

    xhr.send(form)
  })
}
