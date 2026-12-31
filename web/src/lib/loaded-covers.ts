export interface CoverSource {
  src: string
  srcSet: string
}

export interface LoadedCover extends CoverSource {
  px: number
}

const MAX_COVERS = 500

const byCover = new Map<string, LoadedCover[]>()

const same = (a: CoverSource, b: CoverSource) => a.src === b.src && a.srcSet === b.srcSet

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

export function coverStandIn(coverArt: string, image: CoverSource): LoadedCover | null {
  const sizes = byCover.get(coverArt)
  if (!sizes || sizes.some((loaded) => same(loaded, image))) return null
  let best: LoadedCover | null = null
  for (const loaded of sizes) {
    if (loaded.src !== image.src && (!best || loaded.px > best.px)) best = loaded
  }
  return best
}
