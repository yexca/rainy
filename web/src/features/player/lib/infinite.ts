import type { MixInput } from '../../../lib/api/types.ts'
import type { PlayOutcome } from './play-outcome.ts'

export interface QueueItem {
  id: string
  isRadio?: boolean
  program?: boolean
  autoAdded?: boolean
}

export const REFILL_THRESHOLD = 2
export const REFILL_SIZE = 10
export const MAX_SEEDS = 5
const MAX_SEEDS_BESIDE = 2
export const MAX_EXCLUDE = 500

export interface SimilarTo {
  id: string
  title: string
}

export interface InfiniteState {
  infinite: boolean
  similarTo?: SimilarTo | null
  repeat: 'off' | 'all' | 'one'
  queue: readonly QueueItem[]
  index: number
}

export function keepsGoing({ infinite, similarTo }: Pick<InfiniteState, 'infinite' | 'similarTo'>): boolean {
  return infinite || !!similarTo
}

export function needsRefill(state: InfiniteState): boolean {
  const { repeat, queue, index } = state
  if (!keepsGoing(state) || repeat !== 'off' || index < 0 || queue.length === 0) return false
  if (queue[index]?.isRadio || queue[index]?.program) return false
  return queue.length - 1 - index <= REFILL_THRESHOLD
}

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

export function mixRequest(
  { queue, index, similarTo }: Pick<InfiniteState, 'queue' | 'index' | 'similarTo'>,
  outcomeOf: (entry: QueueItem) => PlayOutcome | undefined,
): MixInput {
  const request = { exclude: mixExclude(queue), limit: REFILL_SIZE }
  if (!similarTo) return { seeds: mixSeeds(queue, index, outcomeOf), ...request }
  const from = Math.max(0, queue.slice(0, index + 1).findLastIndex((t) => t.id === similarTo.id))
  const since = mixSeeds(queue.slice(from), index - from, outcomeOf).filter((id) => id !== similarTo.id)
  return { seeds: [similarTo.id, ...since.slice(-MAX_SEEDS_BESIDE)], ...request, similar: true }
}

export function mixExclude(queue: readonly QueueItem[]): string[] {
  return dedupe(
    queue
      .filter((t) => !t.isRadio)
      .map((t) => t.id)
      .reverse(),
  ).slice(0, MAX_EXCLUDE)
}

export function refillKey(queue: readonly QueueItem[], index: number): string {
  const around = queue.slice(Math.max(index + 1 - MAX_SEEDS, 0))
  return `${queue.length}:${index}:${around.map((t) => t.id).join(',')}`
}

export function manualInsertAt(queue: readonly QueueItem[], index: number): number {
  for (let i = Math.max(index + 1, 0); i < queue.length; i++) {
    if (queue[i].autoAdded) return i
  }
  return queue.length
}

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
