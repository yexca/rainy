import { PanelLeft } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { BackButton } from '@/components/back-button'
import { Logo } from '@/components/logo'
import { Button } from '@/components/ui/button'
import { useSidebar } from '@/components/ui/sidebar'
import { useIsMobile } from '@/hooks/use-media-query'
import type { QuickActionsEntry } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

import { HeaderActions } from './header-actions'
import { QuickActionsField } from './quick-actions'

export function SidebarToggle() {
  const { t } = useTranslation()
  const { toggleSidebar } = useSidebar()
  const label = t('nav.toggleSidebar')

  return (
    <Button
      variant="ghost"
      size="icon"
      onClick={toggleSidebar}
      aria-label={label}
      title={label}
      className="size-9 shrink-0 text-sidebar-foreground/70 hover:bg-sidebar-accent"
    >
      <PanelLeft strokeWidth={1.75} />
    </Button>
  )
}

export function Brand({ className }: { className?: string }) {
  return (
    <Link
      to="/"
      className={cn(
        'flex min-w-0 items-center gap-2 rounded-lg px-1.5 py-1 outline-none focus-visible:ring-2 focus-visible:ring-sidebar-ring',
        className,
      )}
    >
      <Logo size={26} />
      <span className="truncate text-[17px] font-semibold tracking-tight">Rainy</span>
    </Link>
  )
}

export function AppHeader({
  hidden = false,
  quickActions = 'icon',
  className,
}: {
  hidden?: boolean
  quickActions?: QuickActionsEntry
  className?: string
}) {
  const field = quickActions === 'field'
  const isMobile = useIsMobile()
  const headerTitle = useUI((s) => s.headerTitle)
  const back = isMobile ? headerTitle?.back : undefined

  return (
    <header
      data-chrome-motion
      inert={hidden}
      aria-hidden={hidden || undefined}
      className={cn(
        'ui-chrome fixed inset-x-0 top-0 z-40 h-[calc(3rem+var(--safe-top))] pt-safe transition-transform duration-300 ease-out',
        isMobile ? null : 'chrome-bar border-b border-sidebar-border text-sidebar-foreground',
        hidden && '-translate-y-12',
        className,
      )}
    >
      <div
        data-chrome-motion
        className={cn(
          'flex h-full items-center gap-1 pr-[calc(0.75rem+var(--safe-right))] transition-[visibility] duration-300',
          isMobile ? 'pl-[calc(0.75rem+var(--safe-left))]' : 'pl-[calc(0.5rem+var(--safe-left))]',
          hidden && 'invisible',
        )}
      >
        {isMobile ? null : <SidebarToggle />}
        {back ? <BackButton target={back} /> : <Brand className="-ml-1.5 shrink-0 md:ml-0" />}
        {headerTitle ? (
          <div
            aria-hidden={!headerTitle.shown}
            className={cn(
              'flex min-w-0 items-center gap-2 transition-opacity duration-200 md:gap-3 md:pl-1.5',
              headerTitle.shown ? 'opacity-100' : 'opacity-0',
            )}
          >
            {back ? (
              <span className="truncate text-[17px] font-semibold">{headerTitle.title}</span>
            ) : (
              <>
                <span aria-hidden className="h-5 w-px shrink-0 bg-border md:bg-sidebar-border" />
                <span className="truncate text-sm font-semibold">{headerTitle.title}</span>
              </>
            )}
          </div>
        ) : null}
        {field ? (
          <div className="flex min-w-0 flex-1 justify-center px-4">
            <QuickActionsField className="w-full max-w-md" />
          </div>
        ) : null}
        <HeaderActions active={!hidden} quickActions={quickActions} />
      </div>
    </header>
  )
}
