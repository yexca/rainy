export type PlayOutcome = 'listened' | 'skipped'

const LISTEN_SECONDS = 30

const outcomes = new WeakMap<object, PlayOutcome>()
const skipListeners = new Set<(entry: object) => void>()

export function outcomeOf(entry: object): PlayOutcome | undefined {
  return outcomes.get(entry)
}

export function markListened(entry: object | undefined): void {
  if (entry) outcomes.set(entry, 'listened')
}

export function noteListening(entry: { duration: number } | undefined, seconds: number): void {
  if (!entry) return
  const enough = entry.duration > 0 ? Math.min(entry.duration / 2, LISTEN_SECONDS) : LISTEN_SECONDS
  if (seconds >= enough) markListened(entry)
}

export function markSkipped(entry: object | undefined): void {
  if (!entry || outcomes.has(entry)) return
  outcomes.set(entry, 'skipped')
  for (const listener of skipListeners) listener(entry)
}

export function onSkipped(listener: (entry: object) => void): () => void {
  skipListeners.add(listener)
  return () => skipListeners.delete(listener)
}

export function inheritOutcome(from: object, to: object): void {
  const outcome = outcomes.get(from)
  if (outcome) outcomes.set(to, outcome)
}
