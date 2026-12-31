import type { NextInput, PlayOrigin } from '../../../lib/api/types.ts'
import { factsOf } from './play-facts.ts'
import { playOrigin } from './play-source.ts'

export interface QueueItem {
  id: string
  isRadio?: boolean
  program?: boolean
  autoAdded?: boolean
  origin?: PlayOrigin
}

export const REFILL_THRESHOLD = 2
export const REFILL_SIZE = 10
const KEY_SONGS = 5
/** The server's limit. */
export const MAX_QUEUE = 500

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

export function nextInput(
  { queue, index, similarTo }: Pick<InfiniteState, 'queue' | 'index' | 'similarTo'>,
  filter: NextInput['filter'],
): NextInput {
  const songs = queue.map((entry, at) => ({ entry, at })).filter(({ entry }) => !entry.isRadio)
  const sent = songs.slice(-MAX_QUEUE)
  return {
    queue: sent.map(({ entry }) => {
      const { listened, end, earlier } = factsOf(entry)
      return { trackId: entry.id, origin: playOrigin(entry), listened: earlier && listened === 0 ? undefined : listened, end }
    }),
    current: sent.findIndex(({ at }) => at === index),
    similarTo: similarTo?.id ?? null,
    limit: REFILL_SIZE,
    filter,
  }
}

export function refillKey(queue: readonly QueueItem[], index: number): string {
  const around = queue.slice(Math.max(index + 1 - KEY_SONGS, 0))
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
