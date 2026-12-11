/**
 * Covers this page has already loaded, by cover-art id and size, so a `<CoverArt/>` that mounts
 * again (a player surface opened or re-laid out) shows its cover at once instead of fading it in,
 * and one that needs a size not loaded yet starts from another size of the same cover
 * (docs/architecture/contract.md §9.3). The browser's memory cache holds the images; this only
 * remembers which ones it has. No `@/` imports: the tests load it directly.
 */

export interface CoverSource {
  src: string
  srcSet: string
}

export interface LoadedCover extends CoverSource {
  /** Snapped size of the 1x candidate (`snapCoverSize`). */
  px: number
}

/** Covers remembered at most; the least recently loaded are forgotten first. */
const MAX_COVERS = 500

const byCover = new Map<string, LoadedCover[]>()

const same = (a: CoverSource, b: CoverSource) => a.src === b.src && a.srcSet === b.srcSet

/** Records that `image`, `px` wide, of `coverArt` has loaded. */
export function rememberCover(coverArt: string, px: number, image: CoverSource): void {
  if (!coverArt || !image.src) return
  const sizes = (byCover.get(coverArt) ?? []).filter((loaded) => !same(loaded, image))
  sizes.push({ src: image.src, srcSet: image.srcSet, px })
  byCover.delete(coverArt)
  byCover.set(coverArt, sizes)
  while (byCover.size > MAX_COVERS) {
    const oldest = byCover.keys().next().value
    if (oldest === undefined) break
    byCover.delete(oldest)
  }
}

/** Forgets `image` of `coverArt` (it failed to load). */
export function forgetCover(coverArt: string, image: CoverSource): void {
  const sizes = byCover.get(coverArt)
  if (!sizes) return
  const rest = sizes.filter((loaded) => !same(loaded, image))
  if (rest.length) byCover.set(coverArt, rest)
  else byCover.delete(coverArt)
}

export function isCoverLoaded(coverArt: string, image: CoverSource): boolean {
  return byCover.get(coverArt)?.some((loaded) => same(loaded, image)) ?? false
}

/**
 * The loaded size of `coverArt` to show while `image` loads: the largest one with another `src`,
 * or `null` when `image` itself has loaded or no other size has.
 */
export function coverStandIn(coverArt: string, image: CoverSource): LoadedCover | null {
  const sizes = byCover.get(coverArt)
  if (!sizes || sizes.some((loaded) => same(loaded, image))) return null
  let best: LoadedCover | null = null
  for (const loaded of sizes) {
    if (loaded.src !== image.src && (!best || loaded.px > best.px)) best = loaded
  }
  return best
}
