import type { AuthStatus } from '@/lib/api/types'
import { authQueryKey, queryClient } from '@/lib/query-client'

export function isDemo(): boolean {
  return queryClient.getQueryData<AuthStatus>(authQueryKey)?.demo ?? false
}

const NOTICE_KEY = 'rainy.demoNotice'
// Bump when the notice says something new, so returning visitors read it again.
const NOTICE_VERSION = '1'
let acceptedHere = false

export function demoNoticeAccepted(): boolean {
  if (acceptedHere) return true
  try {
    return localStorage.getItem(NOTICE_KEY) === NOTICE_VERSION
  } catch {
    return false
  }
}

export function acceptDemoNotice(remember = true): void {
  acceptedHere = true
  if (!remember) return
  try {
    localStorage.setItem(NOTICE_KEY, NOTICE_VERSION)
  } catch {
    // Storage refused (private mode): the notice shows again in the next visit.
  }
}
