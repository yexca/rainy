import { useCurrentTrack } from '@/features/player/store'

/**
 * The surface behind the phone chrome (`.chrome-sky` in index.css): the page background, or the
 * cover's colour fields in immersive mode, behind the app header, the mini player and the tab
 * bar, fading out towards the content. Sits over the page and under its sticky bars (z-15); the
 * bottom part grows by the mini player while a track is loaded.
 */
export function PhoneChromeSky() {
  const loaded = !!useCurrentTrack()
  return <div aria-hidden data-mini={loaded || undefined} className="chrome-sky pointer-events-none fixed inset-0 z-[15]" />
}
