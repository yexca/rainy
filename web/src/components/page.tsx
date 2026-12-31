import type { ComponentProps } from 'react'

import { cn } from '@/lib/utils'

export interface PageProps extends ComponentProps<'div'> {
  centered?: boolean
}

export function Page({ centered = false, className, ...props }: PageProps) {
  const inner = <div className={cn('page-x page-pad w-full', centered && 'page-centered', className)} {...props} />
  return centered ? <div className="page-frame w-full">{inner}</div> : inner
}
