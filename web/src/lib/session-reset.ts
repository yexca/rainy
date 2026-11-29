/**
 * Lightweight hook registry so feature modules (saved queue, upload queue, PiP lyrics, …)
 * can clear user-scoped state on logout, 401 expiry, or account switch without violating
 * shell-to-feature import boundaries.
 */
const handlers = new Set<() => void>()

export function registerSessionReset(fn: () => void): () => void {
  handlers.add(fn)
  return () => {
    handlers.delete(fn)
  }
}

export function runSessionReset(): void {
  for (const fn of handlers) {
    try {
      fn()
    } catch {
      // Never let one cleanup failure block clearing the remaining user state.
    }
  }
}
