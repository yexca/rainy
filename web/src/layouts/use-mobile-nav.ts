import { useEffect } from 'react'
import { useLocation } from 'react-router'

import { useAuth } from '@/hooks/use-auth'
import { useIsMobile } from '@/hooks/use-media-query'
import { useRadioAvailable } from '@/hooks/use-radio-available'

import { isTabActive, MANAGE_HOME, MANAGE_TAB, manageInHeader, mobileTabs } from './nav'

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

/** The last manager page open on this page load (path and query). */
let lastManagePage: string | null = null

/**
 * Where Manage (tab or header button) leads, as on iOS: from elsewhere back to the manager page
 * last open, and on a manager page to the list of sections (`MANAGE_HOME`).
 */
export function useManageLink(): string {
  const { pathname, search } = useLocation()
  const active = isTabActive(MANAGE_TAB, pathname)
  useEffect(() => {
    if (active) lastManagePage = pathname + search
  }, [active, pathname, search])
  return active ? MANAGE_HOME : (lastManagePage ?? MANAGE_HOME)
}
