import { useAuth } from '@/hooks/use-auth'
import { useIsMobile } from '@/hooks/use-media-query'
import { useRadioAvailable } from '@/hooks/use-radio-available'

import { manageInHeader, mobileTabs } from './nav'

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
