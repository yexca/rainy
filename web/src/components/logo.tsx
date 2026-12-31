import type { ImgHTMLAttributes } from 'react'

import iconUrl from '@/assets/brand/rainy-icon.webp'
import { cn } from '@/lib/utils'

export interface LogoProps extends Omit<ImgHTMLAttributes<HTMLImageElement>, 'src' | 'alt' | 'width' | 'height' | 'title'> {
  size?: number
  title?: string
}

export function Logo({ size = 32, title, className, ...props }: LogoProps) {
  return (
    <img
      src={iconUrl}
      width={size}
      height={size}
      alt={title ?? ''}
      aria-hidden={title ? undefined : true}
      title={title}
      draggable={false}
      decoding="async"
      className={cn('shrink-0 select-none', className)}
      {...props}
    />
  )
}

export function BrandLogo({ size = 28, className }: { size?: number; className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-2', className)}>
      <Logo size={size} />
      <span className="text-[17px] font-semibold tracking-tight">Rainy</span>
    </span>
  )
}
