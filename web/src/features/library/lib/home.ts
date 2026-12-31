export const PICK_MODES = ['quick', 'tryNew', 'onRepeat', 'rediscover'] as const
export type PickMode = (typeof PICK_MODES)[number]

export function availablePickModes<T>(picks: Record<PickMode, readonly T[]> | undefined): PickMode[] {
  if (!picks) return []
  return PICK_MODES.filter((mode) => picks[mode].length > 0)
}

export function resolvePickMode(selected: PickMode, available: readonly PickMode[]): PickMode | null {
  if (available.length === 0) return null
  return available.includes(selected) ? selected : available[0]
}
