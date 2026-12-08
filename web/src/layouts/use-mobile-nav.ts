import { useEffect } from 'react'
import { useLocation } from 'react-router'

import { useAuth } from '@/hooks/use-auth'
import { useIsMobile } from '@/hooks/use-media-query'
import { useRadioAvailable } from '@/hooks/use-radio-available'
import { registerSessionReset } from '@/lib/session-reset'

import { isManagePage, isTabActive, MANAGE_HOME, MANAGE_TAB, manageInHeader, mobileTabs } from './nav'

/**
 * The phone tab bar's tabs, and whether Manage sits in the header instead (`mobileTabs`). Radio
 * is only looked up on phones.
 */
export function useMobileNav() {
  const { isManager } = useAuth()
  const radio = useRadioAvailable(useIsMobile())
  const options = { isManager, radio }
  return { tabs: mobileTabs(options), manageInHeader: manageInHeader(options) }
}

/**
 * The last manager page open on this page load and for this account (path and query, without the
 * settings sheet's `settings` parameter).
 */
let lastManagePage: { pathname: string; search: string } | null = null

// Another account signing in on this tab starts from the list of sections.
registerSessionReset(() => {
  lastManagePage = null
})

function withoutSettingsSheet(search: string): string {
  const params = new URLSearchParams(search)
  params.delete('settings')
  const rest = params.toString()
  return rest ? `?${rest}` : ''
}

/**
 * Where Manage (tab or header button) leads, as on iOS: from elsewhere back to the manager page
 * last open, and on a manager page to the list of sections (`MANAGE_HOME`). Only pages the role
 * may open are remembered, so an error page or one a changed role forbids is never returned to.
 */
export function useManageLink(): string {
  const { pathname, search } = useLocation()
  const { isAdmin } = useAuth()
  const active = isTabActive(MANAGE_TAB, pathname)
  useEffect(() => {
    if (active && isManagePage(pathname, isAdmin)) lastManagePage = { pathname, search: withoutSettingsSheet(search) }
  }, [active, pathname, search, isAdmin])
  if (active || !lastManagePage || !isManagePage(lastManagePage.pathname, isAdmin)) return MANAGE_HOME
  return lastManagePage.pathname + lastManagePage.search
}
