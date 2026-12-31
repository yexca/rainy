export interface CoverQueueItem {
  coverArt?: string
}

export interface CoverPrefetchState {
  queue: readonly CoverQueueItem[]
  index: number
  repeat: 'off' | 'all' | 'one'
}

export function nextCoverArt({ queue, index, repeat }: CoverPrefetchState): string {
  if (index < 0 || index >= queue.length) return ''
  const next = index + 1 < queue.length ? queue[index + 1] : repeat === 'all' && queue.length > 1 ? queue[0] : undefined
  const cover = next?.coverArt ?? ''
  return cover === (queue[index].coverArt ?? '') ? '' : cover
}
