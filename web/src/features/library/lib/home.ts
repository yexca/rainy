/**
 * Pure helpers for the Home page: picking the active song-pick mode. Kept free of path aliases
 * so `node --test` imports it directly.
 */

export const PICK_MODES = ['quick', 'tryNew', 'onRepeat', 'rediscover'] as const
export type PickMode = (typeof PICK_MODES)[number]

/** Non-empty song-pick modes in display order. */
export function availablePickModes<T>(picks: Record<PickMode, readonly T[]> | undefined): PickMode[] {
  if (!picks) return []
  return PICK_MODES.filter((mode) => picks[mode].length > 0)
}

/** Active song-pick mode: `selected` while it has songs, else the first non-empty mode. */
export function resolvePickMode(selected: PickMode, available: readonly PickMode[]): PickMode | null {
  if (available.length === 0) return null
  return available.includes(selected) ? selected : available[0]
}
