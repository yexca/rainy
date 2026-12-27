/**
 * What became of a queue entry (docs/architecture/contract.md §9.2): the listener listened to it, or skipped it
 * early. It decides whether the entry seeds infinite mode's mixes (`lib/infinite.ts`), and a skip is
 * reported to the server (`engine/scrobbler.ts`). Kept in memory with the entry, so a new queue
 * starts without any.
 */
export type PlayOutcome = 'listened' | 'skipped'

/**
 * Moving on after this much real listening (seconds), or after half of a song shorter than twice
 * that, is no early skip.
 */
const LISTEN_SECONDS = 30

const outcomes = new WeakMap<object, PlayOutcome>()
const skipListeners = new Set<(entry: object) => void>()

/** `undefined`: not reached yet, passed over, or left without the listener's doing. */
export function outcomeOf(entry: object): PlayOutcome | undefined {
  return outcomes.get(entry)
}

/** The entry was listened to; this stands, also after an earlier skip. */
export function markListened(entry: object | undefined): void {
  if (entry) outcomes.set(entry, 'listened')
}

/** The entry has been playing for `seconds` so far: once that is enough, it was listened to. */
export function noteListening(entry: { duration: number } | undefined, seconds: number): void {
  if (!entry) return
  const enough = entry.duration > 0 ? Math.min(entry.duration / 2, LISTEN_SECONDS) : LISTEN_SECONDS
  if (seconds >= enough) markListened(entry)
}

/** The listener moved on from the entry: a skip, unless they had listened to it. */
export function markSkipped(entry: object | undefined): void {
  if (!entry || outcomes.has(entry)) return
  outcomes.set(entry, 'skipped')
  for (const listener of skipListeners) listener(entry)
}

/** Calls `listener` with each entry as it is skipped, at most once per entry. Returns the unsubscribe. */
export function onSkipped(listener: (entry: object) => void): () => void {
  skipListeners.add(listener)
  return () => skipListeners.delete(listener)
}

/** `to` replaces `from` in the queue as the same entry. */
export function inheritOutcome(from: object, to: object): void {
  const outcome = outcomes.get(from)
  if (outcome) outcomes.set(to, outcome)
}
