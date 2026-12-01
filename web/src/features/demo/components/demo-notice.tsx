import { LockKeyhole, Mail, Music, Server, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { contactHref, isWebLink, linkClass } from '../links'

/** One point of the notice: an icon, a short title and a sentence or two. */
export function NoticePoint({ icon: Icon, title, children }: { icon: LucideIcon; title: string; children: ReactNode }) {
  return (
    <li className="flex gap-3">
      <span aria-hidden className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-full bg-primary/10 text-primary">
        <Icon className="size-4" />
      </span>
      <div className="min-w-0">
        <p className="text-[15px] font-semibold md:text-sm">{title}</p>
        <p className="mt-0.5 text-sm leading-relaxed text-muted-foreground [overflow-wrap:anywhere] md:text-[13px]">{children}</p>
      </div>
    </li>
  )
}

/**
 * What every demo visitor reads: Rainy is software and this site only demonstrates it, the
 * music is openly licensed, nothing is saved, and whom to contact about copyright (when the
 * server names someone). `children` are further points.
 */
export function DemoNotice({ contact, className, children }: { contact: string; className?: string; children?: ReactNode }) {
  const { t } = useTranslation('demo')
  return (
    <ul className={cn('grid gap-4', className)}>
      <NoticePoint icon={Server} title={t('notice.softwareTitle')}>
        {t('notice.software')}
      </NoticePoint>
      <NoticePoint icon={Music} title={t('notice.musicTitle')}>
        {t('notice.music')}
      </NoticePoint>
      <NoticePoint icon={LockKeyhole} title={t('notice.readOnlyTitle')}>
        {t('notice.readOnly')}
      </NoticePoint>
      {contact ? (
        <NoticePoint icon={Mail} title={t('notice.contactTitle')}>
          <Trans
            t={t}
            i18nKey="notice.contact"
            values={{ contact }}
            components={{
              link: isWebLink(contact) ? (
                <a href={contactHref(contact)} target="_blank" rel="noreferrer" className={linkClass} />
              ) : (
                <a href={contactHref(contact)} className={linkClass} />
              ),
            }}
          />
        </NoticePoint>
      ) : null}
      {children}
    </ul>
  )
}
