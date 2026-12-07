import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'

import { navItemActive, TRACKS_SECTION } from '@/layouts/nav'
import { cn } from '@/lib/utils'

/**
 * The Tracks page's two views, the track list (`/manage`) and the folders on disk
 * (`/manage/folders`), as an icon segmented control in the page header. Each view is its own route.
 */
export function TracksViewSwitch({ className }: { className?: string }) {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  return (
    <nav
      aria-label={t(TRACKS_SECTION.labelKey)}
      className={cn('inline-flex h-11 shrink-0 items-center rounded-xl bg-muted p-1 sm:h-9 sm:rounded-lg sm:p-[3px]', className)}
    >
      {TRACKS_SECTION.tabs.map((view) => {
        const active = navItemActive(view, pathname)
        const label = t(view.labelKey)
        return (
          <Link
            key={view.to}
            to={view.to}
            aria-label={label}
            title={label}
            aria-current={active ? 'page' : undefined}
            className={cn(
              'grid h-full w-11 place-items-center rounded-lg transition-all outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 sm:w-10 sm:rounded-md',
              active ? 'bg-background text-foreground shadow-sm dark:bg-input/30' : 'text-foreground/60 hover:text-foreground',
            )}
          >
            <view.icon className="size-[18px]" strokeWidth={1.75} aria-hidden />
          </Link>
        )
      })}
    </nav>
  )
}
