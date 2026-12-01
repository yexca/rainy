import { ArrowUpRight } from 'lucide-react'
import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

import { isWebLink, linkClass } from '../links'

/** A link that opens in a new tab, or plain text when `href` is not an http(s) link. */
export function ExternalLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  if (!isWebLink(href)) return <span className={className}>{children}</span>
  return (
    <a href={href} target="_blank" rel="noreferrer" className={cn(linkClass, 'inline-flex items-center gap-0.5', className)}>
      {children}
      <ArrowUpRight aria-hidden className="size-3 shrink-0 text-muted-foreground" />
    </a>
  )
}
