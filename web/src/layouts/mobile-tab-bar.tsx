import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'

import { cn } from '@/lib/utils'

import { isTabActive, MANAGE_TAB } from './nav'
import { useManageLink, useMobileNav } from './use-mobile-nav'

/**
 * iOS-style bottom tab bar (phones), safe-area aware. It draws no surface or hairline:
 * `<PhoneChromeSky/>` paints the page background (the cover's colour fields in immersive mode)
 * behind it.
 */
export function MobileTabBar() {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const { tabs } = useMobileNav()
  const manageLink = useManageLink()

  return (
    <nav
      aria-label={t('nav.main')}
      className="ui-chrome fixed inset-x-0 bottom-0 z-40 pb-safe pl-safe pr-safe"
    >
      <ul className="mx-auto flex h-(--tabbar-h) max-w-lg items-stretch">
        {tabs.map((tab) => {
          const active = isTabActive(tab, pathname)
          return (
            <li key={tab.to} className="flex flex-1">
              <Link
                to={tab === MANAGE_TAB ? manageLink : tab.to}
                aria-current={active ? 'page' : undefined}
                className={cn(
                  'flex flex-1 flex-col items-center justify-center gap-0.5 pt-1 text-[10px] font-medium tracking-wide transition-[color,transform] duration-150 active:scale-[0.94]',
                  'outline-none focus-visible:text-foreground',
                  active ? 'text-primary' : 'text-muted-foreground',
                )}
              >
                <tab.icon className="size-6" strokeWidth={active ? 2.1 : 1.75} aria-hidden />
                <span>{t(tab.labelKey)}</span>
              </Link>
            </li>
          )
        })}
      </ul>
    </nav>
  )
}
