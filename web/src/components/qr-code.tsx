import type { QRPicture } from '@/lib/api/types'
import { cn } from '@/lib/utils'

/**
 * A QR code the server drew as one SVG path (`QRPicture`). It is always dark on white, in
 * either theme, so every scanner reads it.
 */
export function QrCode({ picture, label, className }: { picture: QRPicture; label: string; className?: string }) {
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${picture.size} ${picture.size}`}
      shapeRendering="crispEdges"
      className={cn('aspect-square rounded-lg bg-white', className)}
    >
      <path d={picture.path} fill="#000" />
    </svg>
  )
}
