import { cn } from '@/lib/utils'

export const linkClass = cn(
  'rounded-sm font-medium text-foreground underline decoration-border underline-offset-4 transition-colors hover:decoration-foreground',
  'outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
)

/** The server checks credits.json too; this keeps other schemes out of an `href`. */
export function isWebLink(url: string): boolean {
  return /^https?:\/\//i.test(url)
}

export function contactHref(contact: string): string {
  return isWebLink(contact) ? contact : `mailto:${contact}`
}
