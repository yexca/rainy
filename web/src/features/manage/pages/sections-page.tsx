import { useQuery } from '@tanstack/react-query'
import { ChevronRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { useAuth } from '@/hooks/use-auth'
import { ADD_SECTION, ADMIN_SECTION, MAINTENANCE_SECTION, TRACKS_SECTION, type NavSection } from '@/layouts/nav'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { stagingCountQuery, trackCountQuery } from '../queries'

/**
 * The Manage tab on phones (`/manage/sections`): the manager sections the user's role can see, as
 * grouped rows (library work, then administration), each with its live count where one is at hand.
 * Every section page has a back button to this list.
 */
export default function SectionsPage() {
  const { t } = useTranslation()
  const { isAdmin } = useAuth()
  const tracks = useQuery(trackCountQuery).data
  const waiting = useQuery(stagingCountQuery).data ?? 0

  return (
    <Page centered>
      <PageHeader title={t('nav.manage')} />
      <nav aria-label={t('nav.manage')} className="grid gap-8">
        <SectionGroup>
          <SectionRow section={TRACKS_SECTION} value={tracks === undefined ? undefined : formatNumber(tracks)} />
          <SectionRow
            section={ADD_SECTION}
            badge={waiting > 0 ? waiting : undefined}
            badgeLabel={t('nav.waitingReview', { count: waiting })}
          />
          <SectionRow section={MAINTENANCE_SECTION} />
        </SectionGroup>
        {isAdmin ? (
          <SectionGroup>
            <SectionRow section={ADMIN_SECTION} />
          </SectionGroup>
        ) : null}
      </nav>
    </Page>
  )
}

function SectionGroup({ children }: { children: ReactNode }) {
  return <ul className="bleed-x md:mx-0 md:grid md:grid-cols-2 md:gap-2 lg:grid-cols-4">{children}</ul>
}

function SectionRow({
  section,
  value,
  badge,
  badgeLabel,
}: {
  section: NavSection
  value?: string
  badge?: number
  badgeLabel?: string
}) {
  const { t } = useTranslation()
  return (
    <li className="hairline-inset page-x [--hairline-inset:calc(var(--page-px)+var(--safe-left)+2.5rem)] md:px-0 md:after:hidden">
      <Link
        to={section.tabs[0].to}
        className={cn(
          'flex h-12 items-center gap-4 text-[17px] transition-colors outline-none active:bg-accent/60',
          'md:h-14 md:rounded-xl md:bg-muted/60 md:px-4 md:text-[15px] md:font-medium md:hover:bg-accent md:focus-visible:ring-[3px] md:focus-visible:ring-ring/50',
        )}
      >
        <section.icon className="size-6 shrink-0 text-primary md:size-5" strokeWidth={1.75} aria-hidden />
        <span className="flex-1">{t(section.labelKey)}</span>
        {value !== undefined ? <span className="tnum text-[15px] text-muted-foreground md:font-normal">{value}</span> : null}
        {badge !== undefined ? (
          <>
            <span
              aria-hidden
              className="tnum grid h-[22px] min-w-[22px] place-items-center rounded-full bg-primary px-1.5 text-[13px] leading-none font-semibold text-primary-foreground"
            >
              {badge}
            </span>
            <span className="sr-only">{badgeLabel}</span>
          </>
        ) : null}
        <ChevronRight className="size-4 text-muted-foreground/60" aria-hidden />
      </Link>
    </li>
  )
}
