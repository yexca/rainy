import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'

import { useIsMobile } from '@/hooks/use-media-query'

import { MANAGE_HOME, navItemActive, type NavSection } from './nav'

/**
 * `PageHeader` props shared by every page of a manager section: the title is the section's name
 * (it stays put while switching tabs), the document title the open tab's, and phones get a back
 * button to the Manage list (`MANAGE_HOME`).
 */
export function useSectionHeader(section: NavSection): { title: string; documentTitle: string; back: string | undefined } {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const isMobile = useIsMobile()
  const title = t(section.labelKey)
  const tab = section.tabs.find((item) => navItemActive(item, pathname))
  return { title, documentTitle: tab ? t(tab.labelKey) : title, back: isMobile ? MANAGE_HOME : undefined }
}
