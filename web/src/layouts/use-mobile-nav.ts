import { useEffect } from 'react'
import { useLocation } from 'react-router'

import { useAuth } from '@/hooks/use-auth'
import { useIsMobile } from '@/hooks/use-media-query'
import { useRadioAvailable } from '@/hooks/use-radio-available'
import { registerSessionReset } from '@/lib/session-reset'

import { isManagePage, isTabActive, MANAGE_HOME, MANAGE_TAB, manageInHeader, mobileTabs } from './nav'

export function useMobileNav() {
  const { isManager } = useAuth()
  const radio = useRadioAvailable(useIsMobile())
  const options = { isManager, radio }
  return { tabs: mobileTabs(options), manageInHeader: manageInHeader(options) }
}

let lastManagePage: { pathname: string; search: string } | null = null

registerSessionReset(() => {
  lastManagePage = null
})

function withoutSettingsSheet(search: string): string {
  const params = new URLSearchParams(search)
  params.delete('settings')
  const rest = params.toString()
  return rest ? `?${rest}` : ''
}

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
