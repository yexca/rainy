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
/** A rail with labels under its icons (`STYLE_RAIL`) is 80px wide. */
const LABEL_RAIL_STYLE = { ...SIDEBAR_STYLE, '--sidebar-width-icon': '5rem' } as CSSProperties

/**
 * Signed-in layout (docs/architecture/contract.md §9.3).
 *
 * - Every width: `<AppHeader/>` across the top (logo, quick controls, account menu;
 *   `--app-header-h`), with the content (and from 768px the sidebar) below it.
 * - Styles with the `sidebar` chrome (`STYLE_CHROME`: apple, openai), ≥ 768px: no header; the
 *   sidebar reaches the top and holds the logo, the quick controls and, at its bottom, the
 *   account menu. `--app-header-h` shrinks to the safe area, and switching styles slides the
 *   header out and folds those blocks in (elements marked `data-chrome-motion`).
 * - `STYLE_QUICK_ACTIONS`, ≥ 768px: `field` (openai, google-md) makes Quick actions a search-like
 *   field (middle of the header, or under the logo in the sidebar) instead of the search icon;
 *   `none` (apple) leaves it out of the chrome (Home's field and Ctrl/⌘K still open it).
 * - `STYLE_RAIL` `labels` (google-md): the collapsed sidebar is an 80px rail with a label under
 *   each icon.
 * - ≥ 1024px: expandable sidebar (state persisted) + content + bottom player bar.
 * - 768–1023px: icon sidebar (expandable for the session) + player bar.
 * - < 768px: no sidebar (the header drops its toggle); bottom tab bar with a floating mini
 *   player above it. The header and tab bar draw no surface of their own: `<PhoneChromeSky/>`
 *   paints the page background (the cover's colour fields in immersive mode) behind them and the
 *   mini player, and `<NowPlayingTint/>` gives the mini player the playing cover's colour. A
 *   cover page's artwork glow is part of the backdrop (`<CoverGlow/>`, also repainted by the
 *   chrome surface).
 *
 * The document is the scroll container (native iOS behaviour; use `useWindowVirtualizer`).
 * Player chrome:
 * - `<PlayerDock/>` (≥ 768px) positions itself: the bottom bar (`--playerbar-h` + safe area,
 *   optionally auto-hiding) or a floating window in the bottom-right corner.
 *   It publishes `<html data-player-dock>`; the sidebar, `.page-pad` and toasts read the space it
 *   reserves from `--player-reserve` / `--player-clearance` (index.css).
 * - `<MascotCompanion/>` (≥ 768px, Settings › Mascot) sits on top of that chrome in the
 *   bottom-right corner (`--player-clearance`, `--mascot-right`).
 * - `<MiniPlayer/>` renders inside a `fixed` slot 8px above the tab bar with 8px side margins
 *   and owns its height (`h-(--miniplayer-h)`); it may render nothing when idle. The slot is
 *   hidden while a page bar covers the tab bar (`useUI.miniPlayerHidden`).
 * Slots have no transform/filter, so `position: fixed` descendants stay viewport-relative.
 * `<ImmersiveTheme/>` colours the whole app with the current cover while immersive mode is on,
 * and draws the cover's colour fields behind the sidebar, the header and the page.
 * `<QuickActionsHost/>` is the command palette behind the chrome's Quick actions buttons.
 */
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
  // Phones have no sidebar, so they keep the header whatever the style.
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
          {/* Over the colour fields (-z-10), under the page. */}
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
