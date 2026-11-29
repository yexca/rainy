/**
 * Queue filter (docs/architecture/contract.md §9.2): leaves the songs the playback prefs skip
 * (long songs, `long-tracks.ts`; instrumental versions, `instrumentals.ts`) out when songs are
 * queued. Pure functions without imports so they can be unit-tested (web/tests/queue-filter.test.ts).
 */

export type SkipKind = 'long' | 'instrumental'

export interface SkipRule<T> {
  kind: SkipKind
  matches(track: T): boolean
}

export interface QueueFilter<T> {
  tracks: T[]
  /** Where `keep` ended up in `tracks` (-1 without `keep`). */
  index: number
  /** How many songs each rule left out. */
  skipped: Record<SkipKind, number>
}

/**
 * Applies the rules in order to what the rules before left. A rule leaves nothing out when the
 * song at `keep` (the one the user picked) matches it, or when it would leave no song: picking a
 * long song from an album of long pieces plays on through the rest of them, and a list of only
 * instrumental versions is queued as it is. The picked song always stays.
 */
export function withoutSkipped<T>(tracks: readonly T[], rules: readonly SkipRule<T>[], keep?: number): QueueFilter<T> {
  const picked = keep !== undefined && keep >= 0 && keep < tracks.length ? keep : -1
  const skipped: Record<SkipKind, number> = { long: 0, instrumental: 0 }
  // Positions in `tracks`, so a song listed twice keeps the picked copy.
  let out = tracks.map((_, i) => i)
  for (const rule of rules) {
    if (picked >= 0 && rule.matches(tracks[picked])) continue
    const kept = out.filter((i) => !rule.matches(tracks[i]))
    if (kept.length === 0) continue
    skipped[rule.kind] += out.length - kept.length
    out = kept
  }
  return { tracks: out.map((i) => tracks[i]), index: picked < 0 ? -1 : out.indexOf(picked), skipped }
}
