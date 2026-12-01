import { cn } from '@/lib/utils'

export const linkClass = cn(
  'rounded-sm font-medium text-foreground underline decoration-border underline-offset-4 transition-colors hover:decoration-foreground',
  'outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
)

/** Only http(s) links become `<a>`: the server checks credits.json, and this keeps it so. */
export function isWebLink(url: string): boolean {
  return /^https?:\/\//i.test(url)
}

/** The `href` of a demo contact: its http(s) link, or a `mailto:` link for an email address. */
export function contactHref(contact: string): string {
  return isWebLink(contact) ? contact : `mailto:${contact}`
}
