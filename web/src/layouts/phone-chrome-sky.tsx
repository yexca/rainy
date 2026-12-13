import { CoverGlow } from '@/features/library/components/immersive-theme'
import { useCurrentTrack } from '@/features/player/store'

/**
 * The surface behind the phone chrome (`.chrome-sky` in index.css): the page background, or the
 * cover's colour fields in immersive mode, behind the app header, the mini player and the tab
 * bar, fading out towards the content. In immersive mode it also repaints a cover page's glow
 * (`<CoverGlow/>`, the same fixed copy as the backdrop's), so the header shows everything the
 * backdrop does. Sits over the page and under its sticky bars (z-15); the bottom part grows by
 * the mini player while a track is loaded and the mini player is shown (`miniPlayer`, default
 * true).
 */
export function PhoneChromeSky({ miniPlayer = true }: { miniPlayer?: boolean }) {
  const loaded = !!useCurrentTrack()
  return (
    <div
      aria-hidden
      data-mini={(loaded && miniPlayer) || undefined}
      className="chrome-sky pointer-events-none fixed inset-0 z-[15]"
    >
      <CoverGlow className="absolute" />
    </div>
  )
}
