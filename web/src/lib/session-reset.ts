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
