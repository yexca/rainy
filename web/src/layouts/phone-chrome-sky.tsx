import { CoverGlow } from '@/features/library/components/immersive-theme'
import { useCurrentTrack } from '@/features/player/store'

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
