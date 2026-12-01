/**
 * Which cover to fetch ahead of the next track change (`engine/cover-prefetch.ts`). Pure, without
 * imports, so it can be unit-tested (web/tests/cover-prefetch.test.ts).
 */

/** The fields of a queue entry this reads. */
export interface CoverQueueItem {
  coverArt?: string
}

export interface CoverPrefetchState {
  queue: readonly CoverQueueItem[]
  index: number
  repeat: 'off' | 'all' | 'one'
}

/**
 * Cover id of the entry "next" would play: the following one, or the first with repeat all
 * (repeat one still lets "next" move on). `''` when there is none, it has no cover, or it shows
 * the cover already on screen.
 */
export function nextCoverArt({ queue, index, repeat }: CoverPrefetchState): string {
  if (index < 0 || index >= queue.length) return ''
  const next = index + 1 < queue.length ? queue[index + 1] : repeat === 'all' && queue.length > 1 ? queue[0] : undefined
  const cover = next?.coverArt ?? ''
  return cover === (queue[index].coverArt ?? '') ? '' : cover
}
