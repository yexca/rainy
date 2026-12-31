export type SkipKind = 'long' | 'instrumental'

export interface SkipRule<T> {
  kind: SkipKind
  matches(track: T): boolean
}

export interface QueueFilter<T> {
  tracks: T[]
  index: number
  skipped: Record<SkipKind, number>
}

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

export function withSkippedBack<T>(queue: readonly T[], all: readonly T[], skipped: ReadonlySet<T>, current?: T): T[] {
  const out = queue.slice()
  const present = new Set(out)
  if (!all.some((t) => !skipped.has(t) && present.has(t))) return out
  const restored = (t: T) => skipped.has(t) && !present.has(t)
  const back = placeSkipped(out, all, skipped, present)
  const at = current === undefined ? -1 : back.indexOf(current)
  if (at <= 0) return back
  const behind = back.slice(0, at).filter(restored)
  if (behind.length === 0) return back
  const moved = new Set(behind)
  const rest = back.filter((t) => !moved.has(t))
  const after = rest.indexOf(current as T) + 1
  return [...rest.slice(0, after), ...behind, ...rest.slice(after)]
}

function placeSkipped<T>(queue: readonly T[], all: readonly T[], skipped: ReadonlySet<T>, inQueue: ReadonlySet<T>): T[] {
  const out = queue.slice()
  const present = new Set(inQueue)
  let anchor: T | undefined
  const leading: T[] = []
  for (const t of all) {
    if (present.has(t)) {
      if (leading.length > 0) out.splice(out.indexOf(t), 0, ...leading.splice(0))
      anchor = t
    } else if (skipped.has(t)) {
      if (anchor === undefined) {
        leading.push(t)
        continue
      }
      out.splice(out.indexOf(anchor) + 1, 0, t)
      present.add(t)
      anchor = t
    }
  }
  return out
}
