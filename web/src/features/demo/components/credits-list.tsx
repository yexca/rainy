import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { DemoCredits, DemoLink } from '@/lib/api/types'
import { cn } from '@/lib/utils'

import { ExternalLink } from './external-link'

function Heading({ children }: { children: ReactNode }) {
  return <h3 className="text-xs leading-6 font-medium tracking-[0.08em] text-muted-foreground uppercase">{children}</h3>
}

/** The license as a small outlined tag, linked to its text when it has one. */
function LicenseTag({ license }: { license: DemoLink }) {
  return (
    <span className="inline-flex rounded-md border px-1.5 py-px text-xs leading-5">
      <ExternalLink href={license.url} className="font-normal no-underline">
        {license.name}
      </ExternalLink>
    </span>
  )
}

/** License tag, then the source links. */
function Attribution({ license, sources }: { license: DemoLink; sources: DemoLink[] }) {
  const { t } = useTranslation('demo')
  return (
    <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[13px]">
      <LicenseTag license={license} />
      {sources.length > 0 ? (
        <span className="flex flex-wrap items-center gap-x-1.5">
          <span className="text-muted-foreground">{t('credits.sources')}</span>
          {sources.map((s, i) => (
            <ExternalLink key={`${s.url}-${i}`} href={s.url}>
              {s.name}
            </ExternalLink>
          ))}
        </span>
      ) : null}
    </div>
  )
}

/** The demo library's credits from credits.json: albums, other pictures, and how the files were changed. */
export function CreditsList({ credits, className }: { credits: DemoCredits; className?: string }) {
  const { t } = useTranslation('demo')
  return (
    <div className={cn('grid gap-6', className)}>
      <section>
        <Heading>{t('credits.albums')}</Heading>
        <ul className="divide-y">
          {credits.albums.map((album, i) => (
            <li key={`${album.artist}/${album.title}/${i}`} className="py-3">
              <p className="text-[15px] font-medium md:text-sm">{album.title}</p>
              <p className="text-sm text-muted-foreground md:text-[13px]">
                {[album.artist, album.year || null, album.tracks ? t('credits.tracks', { count: album.tracks }) : null]
                  .filter(Boolean)
                  .join(' · ')}
              </p>
              <Attribution license={album.license} sources={album.sources} />
              {album.note ? <p className="mt-1.5 text-xs leading-5 text-muted-foreground">{album.note}</p> : null}
            </li>
          ))}
        </ul>
      </section>
      {credits.images.length > 0 ? (
        <section>
          <Heading>{t('credits.images')}</Heading>
          <ul className="divide-y">
            {credits.images.map((image, i) => (
              <li key={`${image.subject}/${i}`} className="py-3">
                <p className="text-[15px] font-medium md:text-sm">{image.subject}</p>
                {image.author ? (
                  <p className="text-sm text-muted-foreground md:text-[13px]">{t('credits.photo', { author: image.author })}</p>
                ) : null}
                <Attribution license={image.license} sources={image.sources} />
                {image.note ? <p className="mt-1.5 text-xs leading-5 text-muted-foreground">{image.note}</p> : null}
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      {credits.changes ? (
        <section>
          <Heading>{t('credits.changes')}</Heading>
          <p className="mt-1 text-sm leading-relaxed whitespace-pre-line text-muted-foreground md:text-[13px]">{credits.changes}</p>
        </section>
      ) : null}
    </div>
  )
}
