export function radioAvailable(
  radios: readonly unknown[] | undefined,
  programs: readonly unknown[] | undefined,
): boolean | null {
  if ((radios?.length ?? 0) > 0 || (programs?.length ?? 0) > 0) return true
  return radios !== undefined && programs !== undefined ? false : null
}
