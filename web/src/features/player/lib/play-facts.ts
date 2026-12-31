import type { PlayEnd } from '../../../lib/api/types.ts'

export interface PlayFacts {
  /** Seconds, of the pass that went furthest. */
  listened: number
  end?: PlayEnd
  /** Its turn came before the page loaded, so more of it may have been heard than `listened` says. */
  earlier?: boolean
}

const RANK: Record<PlayEnd, number> = { other: 0, next: 1, finished: 2 }

const facts = new WeakMap<object, PlayFacts>()
const endListeners = new Set<(end: PlayEnd) => void>()

function ownFacts(entry: object): PlayFacts {
  let own = facts.get(entry)
  if (!own) {
    own = { listened: 0 }
    facts.set(entry, own)
  }
  return own
}

export function factsOf(entry: object): Readonly<PlayFacts> {
  return facts.get(entry) ?? { listened: 0 }
}

export function noteListened(entry: object, seconds: number): void {
  const own = ownFacts(entry)
  own.listened = Math.max(own.listened, seconds)
}

export function noteEarlier(entry: object, seconds = 0): void {
  noteListened(entry, seconds)
  ownFacts(entry).earlier = true
}

/** `entry` is the current one. Listeners run before the end is noted, so they can tell a first end from a later one. */
export function endPlay(entry: object | undefined, end: PlayEnd): void {
  if (!entry) return
  for (const listener of endListeners) listener(end)
  const own = ownFacts(entry)
  if (!own.end || RANK[end] > RANK[own.end]) own.end = end
}

export function onPlayEnd(listener: (end: PlayEnd) => void): () => void {
  endListeners.add(listener)
  return () => endListeners.delete(listener)
}

export function inheritFacts(from: object, to: object): void {
  facts.set(to, ownFacts(from))
}
