import { Globe } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

/** Services an opt-in feature makes the server contact (docs/privacy.md); names in `common:outbound.services`. */
export type OutboundService =
  | 'netease'
  | 'qqmusic'
  | 'kugou'
  | 'kuwo'
  | 'migu'
  | 'itunes'
  | 'musicbrainz'
  | 'youtube'
  | 'bilibili'
  | 'soundcloud'
  | 'github'
  | 'lastfm'
  | 'listenbrainz'

/**
 * What switching on an outbound feature means, below its switch: one short line saying when the
 * server makes contact, then the services it contacts as chips (docs/development/design.md, Principles).
 */
export function OutboundNotice({ when, services, className }: { when: ReactNode; services: readonly OutboundService[]; className?: string }) {
  const { t } = useTranslation()
  return (
    <div className={cn('grid gap-1.5 text-xs text-muted-foreground', className)}>
      <p className="flex items-start gap-1.5">
        <Globe className="mt-px size-3.5 shrink-0" strokeWidth={1.75} aria-hidden />
        <span className="min-w-0 text-pretty">{when}</span>
      </p>
      {services.length > 0 ? (
        <ul className="flex flex-wrap gap-1 pl-5" aria-label={t('outbound.contacts')}>
          {services.map((service) => (
            <li key={service} className="rounded-md bg-muted px-1.5 py-0.5 text-[11px] leading-4 font-medium">
              {t(`outbound.services.${service}`)}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
