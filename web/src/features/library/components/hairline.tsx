import type { CSSProperties } from 'react'

import { cn } from '@/lib/utils'

// For virtualized rows, where the `:last-child` rule of `hairline-inset` can't tell the last row.
// The parent must be `relative`.
export function Hairline({ inset = '0px', className }: { inset?: string; className?: string }) {
  return (
    <span
      aria-hidden
      style={{ left: inset } as CSSProperties}
      className={cn(
        'pointer-events-none absolute right-0 bottom-0 h-px origin-bottom bg-border [@media(min-resolution:2dppx)]:scale-y-50',
        className,
      )}
    />
  )
}
