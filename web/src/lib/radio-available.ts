/**
 * Whether Radio has anything to show, from its two lists (`@/lib/radio-queries`): `true` once
 * either has an item, `false` once both have loaded empty, `null` while that is still unknown.
 */
export function radioAvailable(
  radios: readonly unknown[] | undefined,
  programs: readonly unknown[] | undefined,
): boolean | null {
  if ((radios?.length ?? 0) > 0 || (programs?.length ?? 0) > 0) return true
  return radios !== undefined && programs !== undefined ? false : null
}
