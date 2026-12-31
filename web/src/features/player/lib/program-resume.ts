export const RESUME_MIN_SECONDS = 5
export const FINISHED_MARGIN_SECONDS = 30
export const SAVE_INTERVAL_MS = 15_000

export function isFinished(position: number, duration: number): boolean {
  return duration > 0 && position >= duration - FINISHED_MARGIN_SECONDS
}

export function resumeAt(bookmarkMs: number | undefined, duration: number): number {
  if (bookmarkMs === undefined || !Number.isFinite(bookmarkMs)) return 0
  const position = bookmarkMs / 1000
  if (position <= RESUME_MIN_SECONDS || isFinished(position, duration)) return 0
  return position
}

export type BookmarkAction = { kind: 'save'; positionMs: number } | { kind: 'clear' }

export function bookmarkAction(position: number, duration: number): BookmarkAction {
  if (!Number.isFinite(position) || position <= RESUME_MIN_SECONDS || isFinished(position, duration)) {
    return { kind: 'clear' }
  }
  return { kind: 'save', positionMs: Math.round(position * 1000) }
}

export function sameAction(last: BookmarkAction | null, next: BookmarkAction): boolean {
  if (!last || last.kind !== next.kind) return false
  return next.kind === 'clear' || Math.abs((last as { positionMs: number }).positionMs - next.positionMs) < 1000
}

export function saveDue(now: number, lastSaveAt: number): boolean {
  return now - lastSaveAt >= SAVE_INTERVAL_MS
}
