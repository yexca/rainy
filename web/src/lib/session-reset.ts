const handlers = new Set<() => void>()

export function registerSessionReset(fn: () => void): () => void {
  handlers.add(fn)
  return () => {
    handlers.delete(fn)
  }
}

const farewells = new Set<() => Promise<void>>()

/** Runs while the session still works; the sign-out waits for it. */
export function registerBeforeSignOut(fn: () => Promise<void>): () => void {
  farewells.add(fn)
  return () => {
    farewells.delete(fn)
  }
}

export async function runBeforeSignOut(): Promise<void> {
  await Promise.allSettled([...farewells].map((fn) => fn()))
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
