import type { TFunction } from 'i18next'

import { isApiError } from '@/lib/api/client'

const SPECIFIC_CODES: ReadonlySet<string> = new Set(['bad_request', 'conflict'])

const GENERIC_CODES: ReadonlySet<string> = new Set([
  'network',
  'unauthorized',
  'forbidden',
  'not_found',
  'rate_limited',
  'readonly',
  'internal',
  'unavailable',
  'not_implemented',
  'demo_read_only',
  'totp_invalid',
])

export function errorMessage(error: unknown, t: TFunction): string {
  if (isApiError(error)) {
    if (SPECIFIC_CODES.has(error.code) && error.message) return error.message
    if (GENERIC_CODES.has(error.code)) return t(`common:errors.${error.code}`)
    return error.message || t('common:errors.unknown')
  }
  if (error instanceof Error && error.message) return error.message
  return t('common:errors.unknown')
}

export function isNetworkError(error: unknown): boolean {
  return isApiError(error) && (error.code === 'network' || error.status === 502 || error.status === 504)
}
