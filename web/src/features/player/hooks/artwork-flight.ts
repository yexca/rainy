/**
 * Shared artwork flight between the docked player (bottom bar, floating window) and full-screen
 * Now Playing (docs/architecture/contract.md §9.4): while the stage grows out of the dock or
 * shrinks back into it, a copy of the cover flies between the two artworks above everything,
 * with both real ones hidden until it lands.
 *
 * Not a shared `layoutId`: the stage's artwork sits inside its clipped, zooming layer, which
 * would cut a projected flight off, and `layoutId` already moves it for the stage's queue card.
 * The copy follows both ends' live positions each frame, so it lands where the zooming content
 * puts the artwork. Callers skip it under reduced motion.
 */
import { animate } from 'motion/react'

/** Where a player artwork sits; marks its container with `data-player-artwork`. */
export type ArtworkSurface = 'bar' | 'window' | 'stage'

interface Flight {
  stop(): void
}

let current: Flight | null = null

const angles = new Map<ArtworkSurface, () => number>()

/**
 * Lets the flight read how far `surface`'s picture is turned, in degrees (the stage's record);
 * returns the unregister. Read from the caller, not the page: an animation library measuring
 * layout can reset the picture's transform for a moment.
 */
export function registerArtworkAngle(surface: ArtworkSurface, angle: () => number): () => void {
  angles.set(surface, angle)
  return () => {
    if (angles.get(surface) === angle) angles.delete(surface)
  }
}

function angleOf(surface: ArtworkSurface): number {
  return angles.get(surface)?.() ?? 0
}

/**
 * The picture in `surface`'s artwork, when it is in view: the stage's `data-player-artwork-face`
 * (the box of the cover, or of the record with its disc art, which does not turn), else the cover
 * (`<CoverArt/>`, `data-slot="cover-art"`).
 */
function coverIn(surface: ArtworkSurface): HTMLElement | null {
  const marker = document.querySelector<HTMLElement>(`[data-player-artwork="${surface}"]`)
  const cover = marker?.matches('[data-slot="cover-art"]')
    ? marker
    : marker?.querySelector<HTMLElement>('[data-player-artwork-face], [data-slot="cover-art"]')
  const rect = cover?.getBoundingClientRect()
  // A bar hidden below the viewport (auto-hide) has nothing to fly from.
  if (!cover || !rect || rect.width === 0 || rect.bottom <= 0 || rect.top >= window.innerHeight) return null
  return cover
}

function showsImage(cover: HTMLElement): boolean {
  return Array.from(cover.querySelectorAll('img')).some((img) => img.complete && img.naturalWidth > 0)
}

function radiusOf(element: HTMLElement): number {
  return Number.parseFloat(getComputedStyle(element).borderTopLeftRadius) || 0
}

/**
 * Flies the artwork from `from` to `to` over `duration` seconds with `ease`, replacing a flight
 * still in progress. Does nothing unless both artworks are on screen.
 */
export function flyArtwork(from: ArtworkSurface, to: ArtworkSurface, duration: number, ease: readonly number[]): void {
  current?.stop()
  const source = coverIn(from)
  const target = coverIn(to)
  if (!source || !target) return

  // Copy the larger loaded cover, so a 34px thumbnail is not stretched to the stage's size.
  const ends = [source, target].sort((a, b) => b.getBoundingClientRect().width - a.getBoundingClientRect().width)
  const copy = (ends.find(showsImage) ?? source).cloneNode(true) as HTMLElement
  copy.removeAttribute('data-slot')
  // The ghost gives the size and corners: no pause scale, and no radius transition lagging behind.
  Object.assign(copy.style, { width: '100%', height: '100%', borderRadius: 'inherit', boxShadow: 'none', transform: 'none', transition: 'none' })
  // The record's picture turns from where it is to the other end's angle, the shorter way.
  const spin = copy.querySelector<HTMLElement>('[data-player-artwork-spin]')
  const fromAngle = angleOf(from)

  const ghost = document.createElement('div')
  ghost.setAttribute('aria-hidden', 'true')
  ghost.style.cssText = 'position:fixed;left:0;top:0;z-index:60;overflow:hidden;pointer-events:none;will-change:transform'
  ghost.append(copy)
  document.body.append(ghost)

  const hidden = [source, target]
  const visibility = hidden.map((element) => element.style.visibility)
  for (const element of hidden) element.style.visibility = 'hidden'

  const radii = [radiusOf(source), radiusOf(target)]
  let rects = [source.getBoundingClientRect(), target.getBoundingClientRect()]
  const place = (progress: number) => {
    // Live ends (the stage's content zooms); an end that left the page keeps its last place.
    rects = [source, target].map((element, i) => (element.isConnected ? element.getBoundingClientRect() : rects[i]))
    const [a, b] = rects
    const mix = (x: number, y: number) => x + (y - x) * progress
    const width = mix(a.width, b.width)
    const height = mix(a.height, b.height)
    // The shadow grows with the cover: none on the bar's thumbnail, the stage's at full size.
    const depth = Math.min(1, Math.max(0, (width - 48) / 240))
    ghost.style.transform = `translate(${mix(a.left, b.left)}px, ${mix(a.top, b.top)}px)`
    ghost.style.width = `${width}px`
    ghost.style.height = `${height}px`
    ghost.style.borderRadius = `${mix(radii[0], radii[1])}px`
    ghost.style.boxShadow = `0 ${28 * depth}px ${60 * depth}px -12px rgba(0, 0, 0, ${0.6 * depth})`
    if (spin) {
      const turn = ((((angleOf(to) - fromAngle) % 360) + 540) % 360) - 180
      spin.style.transform = `rotate(${fromAngle + turn * progress}deg)`
    }
  }
  place(0)

  const flight: Flight = {
    stop() {
      controls.stop()
      ghost.remove()
      hidden.forEach((element, i) => (element.style.visibility = visibility[i]))
      if (current === flight) current = null
    },
  }
  const controls = animate(0, 1, {
    duration,
    ease: [...ease] as [number, number, number, number],
    onUpdate: place,
    onComplete: () => flight.stop(),
  })
  current = flight
}
