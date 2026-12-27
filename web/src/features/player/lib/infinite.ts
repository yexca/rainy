/**
 * Infinite mode helpers (docs/architecture/contract.md §9.2): when the queue runs low, songs
 * picked by `/api/recommend/mix` are appended as `autoAdded` entries. Pure functions without
 * runtime imports so they can be unit-tested (web/tests/infinite.test.ts). Live radio and program
 * episodes are not music to continue from: they never seed a mix, and the queue is not refilled
 * while one of them plays.
 */
import type { PlayOutcome } from './play-outcome.ts'

/** The fields of a queue entry these helpers read. */
export interface QueueItem {
  id: string
  isRadio?: boolean
  /** Program episode (`Track.program`). */
  program?: boolean
  autoAdded?: boolean
}

/** Ask for more songs when this few (or fewer) are left after the current one. */
export const REFILL_THRESHOLD = 2
/** Songs per request. */
export const REFILL_SIZE = 10
/** Most recent songs sent as seeds (server limit 10). */
export const MAX_SEEDS = 5
/** Queue songs sent as "don't pick these" (server limit 1000). */
export const MAX_EXCLUDE = 500

export interface InfiniteState {
  infinite: boolean
  repeat: 'off' | 'all' | 'one'
  queue: readonly QueueItem[]
  index: number
}

/** True when infinite mode should fetch more songs now. */
export function needsRefill({ infinite, repeat, queue, index }: InfiniteState): boolean {
  if (!infinite || repeat !== 'off' || index < 0 || queue.length === 0) return false
  if (queue[index]?.isRadio || queue[index]?.program) return false
  return queue.length - 1 - index <= REFILL_THRESHOLD
}

/**
 * Seeds: the latest songs the user listened to (newest last), however far back in the queue, plus
 * the current and upcoming songs they queued themselves, so a mix follows what they chose. A song
 * they skipped is none, and a suggestion only becomes one once they listened to it, also while it
 * is the current song: after a run of skips it is one more unheard suggestion. Live radio and
 * program episodes are left out. Without seeds the server goes by the user's top artists.
 */
export function mixSeeds(
  queue: readonly QueueItem[],
  index: number,
  outcomeOf: (entry: QueueItem) => PlayOutcome | undefined,
): string[] {
  const seeds = queue.filter((t, i) => {
    if (t.isRadio || t.program) return false
    const outcome = outcomeOf(t)
    return outcome ? outcome === 'listened' : i >= index && !t.autoAdded
  })
  return dedupe(seeds.map((t) => t.id).reverse())
    .slice(0, MAX_SEEDS)
    .reverse()
}

/** Ids already in the queue, the most recent ones first when the queue is long. */
export function mixExclude(queue: readonly QueueItem[]): string[] {
  return dedupe(
    queue
      .filter((t) => !t.isRadio)
      .map((t) => t.id)
      .reverse(),
  ).slice(0, MAX_EXCLUDE)
}

/**
 * A key for the place in the queue a request is made at, so it isn't repeated there: the songs
 * around the current one. What was listened to or skipped is not part of it, so only moving on
 * or a change of the queue asks again.
 */
export function refillKey(queue: readonly QueueItem[], index: number): string {
  const around = queue.slice(Math.max(index + 1 - MAX_SEEDS, 0))
  return `${queue.length}:${index}:${around.map((t) => t.id).join(',')}`
}

/**
 * Where manually queued songs go: before the first song infinite mode added after the
 * current one (so "Add to queue" doesn't wait behind suggestions), else at the end.
 */
export function manualInsertAt(queue: readonly QueueItem[], index: number): number {
  for (let i = Math.max(index + 1, 0); i < queue.length; i++) {
    if (queue[i].autoAdded) return i
  }
  return queue.length
}

/** Entries for songs infinite mode adds; songs already in the queue are dropped. */
export function autoEntries<T extends QueueItem>(tracks: readonly T[], queue: readonly QueueItem[]): T[] {
  const have = new Set(queue.map((t) => t.id))
  const out: T[] = []
  for (const t of tracks) {
    if (have.has(t.id)) continue
    have.add(t.id)
    out.push({ ...t, autoAdded: true })
  }
  return out
}

function dedupe(ids: string[]): string[] {
  return [...new Set(ids)]
}
