import { useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { Outlet } from 'react-router'

import { AppToaster } from '@/components/app-toaster'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { AddToPlaylistHost } from '@/features/library/components/add-to-playlist-host'
import { CoverGlow, ImmersiveTheme, NowPlayingTint } from '@/features/library/components/immersive-theme'
import { TagEditorHost } from '@/features/manage/tag-editor-host'
import { AudioEngine } from '@/features/player/components/audio-engine'
import { MascotCompanion } from '@/features/player/components/mascot-companion'
import { MiniPlayer } from '@/features/player/components/mini-player'
import { NowPlayingSheet } from '@/features/player/components/now-playing-sheet'
import { PlayerDock } from '@/features/player/components/player-dock'
import { useIsDesktop, useIsMobile } from '@/hooks/use-media-query'
import { useServerEvents } from '@/hooks/use-server-events'
import { useTheme } from '@/hooks/use-theme'
import { STYLE_CHROME, STYLE_QUICK_ACTIONS, STYLE_RAIL } from '@/lib/theme'
import { useUI } from '@/stores/ui'

import { AppHeader } from './app-header'
import { AppSidebar } from './app-sidebar'
import { MobileTabBar } from './mobile-tab-bar'
import { NavigationProgress } from './navigation-progress'
import { PhoneChromeSky } from './phone-chrome-sky'
import { QuickActionsHost } from './quick-actions'

const SIDEBAR_STYLE = { '--sidebar-width': '13rem', '--sidebar-width-icon': '3.25rem' } as CSSProperties
const LABEL_RAIL_STYLE = { ...SIDEBAR_STYLE, '--sidebar-width-icon': '5rem' } as CSSProperties

// The slots must not have a transform or filter, which would tie `position: fixed` content to them.
export function AppShell() {
  useServerEvents()
  const { t } = useTranslation()
  const isMobile = useIsMobile()
  const isDesktop = useIsDesktop()
  const sidebarOpen = useUI((s) => s.sidebarOpen)
  const setSidebarOpen = useUI((s) => s.setSidebarOpen)
  const mascotCompanion = useUI((s) => s.mascotCompanion)
  const miniPlayerHidden = useUI((s) => s.miniPlayerHidden)
  const [tabletOpen, setTabletOpen] = useState(false)
  const { style } = useTheme()
  const sidebarChrome = !isMobile && STYLE_CHROME[style] === 'sidebar'
  const quickActions = isMobile ? 'icon' : STYLE_QUICK_ACTIONS[style]
  const labelRail = STYLE_RAIL[style] === 'labels'

  return (
    <>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-[70] focus:rounded-lg focus:bg-background focus:px-3 focus:py-2 focus:text-sm focus:shadow-lg"
      >
        {t('a11y.skipToContent')}
      </a>
      <NavigationProgress />

      <SidebarProvider
        open={isDesktop ? sidebarOpen : tabletOpen}
        onOpenChange={isDesktop ? setSidebarOpen : setTabletOpen}
        style={labelRail ? LABEL_RAIL_STYLE : SIDEBAR_STYLE}
      >
        <AppHeader hidden={sidebarChrome} quickActions={quickActions} />
        {isMobile ? null : (
          <AppSidebar
            standalone={sidebarChrome}
            quickActions={quickActions}
            labelRail={labelRail}
            className="top-(--app-header-h) bottom-(--player-reserve) h-auto transition-[top,bottom] duration-300 ease-out"
          />
        )}
        <SidebarInset
          id="main"
          tabIndex={-1}
          data-chrome-motion
          className="min-w-0 pt-(--app-header-h) outline-none transition-[padding] duration-200 xl:pr-(--player-panel-w,0px)"
        >
          <Outlet />
        </SidebarInset>
      </SidebarProvider>

      {isMobile ? (
        <>
          <CoverGlow className="fixed -z-[5]" />
          <PhoneChromeSky miniPlayer={!miniPlayerHidden} />
          <NowPlayingTint />
          <div
            data-slot="mini-player"
            hidden={miniPlayerHidden}
            className="fixed inset-x-2 bottom-[calc(var(--tabbar-h)+var(--safe-bottom)+8px)] z-40"
          >
            <MiniPlayer />
          </div>
          <MobileTabBar />
        </>
      ) : (
        <>
          <PlayerDock />
          {mascotCompanion ? <MascotCompanion /> : null}
        </>
      )}

      <AudioEngine />
      <QuickActionsHost />
      <ImmersiveTheme />
      <NowPlayingSheet />
      <TagEditorHost />
      <AddToPlaylistHost />
      <AppToaster />
    </>
  )
}
