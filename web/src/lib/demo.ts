import type { AuthStatus } from '@/lib/api/types'
import { authQueryKey, queryClient } from '@/lib/query-client'

/**
 * Whether the server is a read-only demo (`RAINY_MODE=demo`), from the cached auth status.
 * Background saves (queue, scrobbles, bookmarks) check it so they never send a write the
 * server would refuse. Components use `useAuth().isDemo` instead.
 */
export function isDemo(): boolean {
  return queryClient.getQueryData<AuthStatus>(authQueryKey)?.demo ?? false
}

const NOTICE_KEY = 'rainy.demoNotice'
/** Bump when the welcome notice says something new, so returning visitors read it again. */
const NOTICE_VERSION = '1'
// Kept in memory too, so a browser that refuses storage is not sent back to /welcome forever.
let acceptedHere = false

/** Whether this browser has read the demo welcome notice (`/welcome`). */
export function demoNoticeAccepted(): boolean {
  if (acceptedHere) return true
  try {
    return localStorage.getItem(NOTICE_KEY) === NOTICE_VERSION
  } catch {
    return false
  }
}

/**
 * Records that the visitor read the demo welcome notice. `remember: false` lets this page load
 * in without remembering it (the notice could not be shown in full), so the next visit shows it
 * again.
 */
export function acceptDemoNotice(remember = true): void {
  acceptedHere = true
  if (!remember) return
  try {
    localStorage.setItem(NOTICE_KEY, NOTICE_VERSION)
  } catch {
    // Storage refused (private mode): the notice shows again in the next visit.
  }
}
