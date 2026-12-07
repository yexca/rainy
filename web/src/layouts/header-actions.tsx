import { Monitor, Moon, Palette, Settings, Sun } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { create } from 'zustand'

import { Segmented } from '@/components/segmented'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { AccentPicker, StylePicker } from '@/features/settings/components/appearance-section'
import { useIsMobile } from '@/hooks/use-media-query'
import { useTheme } from '@/hooks/use-theme'
import { LANGUAGES, currentLanguage, setLanguage } from '@/lib/i18n'
import { STYLE_CHROME, type QuickActionsEntry, type Style, type Theme } from '@/lib/theme'
import { cn } from '@/lib/utils'

import { MANAGE_TAB, isTabActive } from './nav'
import { QuickActions } from './quick-actions'
import { useManageLink, useMobileNav } from './use-mobile-nav'
import { UserMenu } from './user-menu'

/**
 * Icon buttons inside the quick-control tray: 36px, round, muted until hovered or open. On phones
 * they sit edge to edge and an invisible layer stretches each one to the header's 44px height.
 */
const TRAY_BUTTON_CLASS =
  'relative size-9 max-md:after:absolute max-md:after:inset-x-0 max-md:after:-inset-y-1 rounded-full text-sidebar-foreground/70 hover:bg-sidebar-accent hover:text-sidebar-foreground data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-foreground'

/**
 * Whether the Appearance panel is open. The header and the sidebar each have a button for it;
 * the one in the current chrome layout (`active`) shows the panel.
 */
const usePanel = create<{ open: boolean }>()(() => ({ open: false }))

function setPanel(open: boolean) {
  usePanel.setState({ open })
}

/** `beside`: the panel opens to the right of the sidebar instead of below the header. */
function AppearanceMenu({ active, beside = false }: { active: boolean; beside?: boolean }) {
  const { t, i18n } = useTranslation()
  const isMobile = useIsMobile()
  const { theme, setTheme, style, setStyle, accent, savedAccent, setAccent } = useTheme()
  // Reading i18n.language re-renders the picker when the language changes.
  const language = i18n.language ? currentLanguage() : 'en'
  const open = usePanel((s) => s.open) && active
  const label = t('theme.label')

  const themes: { value: Theme; label: string; icon: ReactNode }[] = [
    { value: 'light', label: t('theme.light'), icon: <Sun className="size-3.5" aria-hidden /> },
    { value: 'dark', label: t('theme.dark'), icon: <Moon className="size-3.5" aria-hidden /> },
    { value: 'system', label: t('theme.system'), icon: <Monitor className="size-3.5" aria-hidden /> },
  ]

  const onStyle = (next: Style) => {
    // A style with another chrome layout moves this button away (tablets and desktops): the panel
    // closes with it instead of following the chrome.
    if (!isMobile && STYLE_CHROME[next] !== STYLE_CHROME[style]) setPanel(false)
    setStyle(next)
  }

  return (
    <Popover open={open} onOpenChange={setPanel}>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={label} title={label} className={TRAY_BUTTON_CLASS}>
          <Palette strokeWidth={1.75} />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        side={beside ? 'right' : 'bottom'}
        align="end"
        sideOffset={beside ? 12 : 8}
        className="max-h-(--radix-popover-content-available-height) w-auto overflow-y-auto rounded-xl p-0"
      >
        <div className="border-b px-4 py-3 text-sm font-semibold">{label}</div>
        <div className="grid gap-4 p-4">
          <Segmented label={t('theme.label')} value={theme} onChange={setTheme} options={themes} />
          <div className="grid gap-1.5">
            <span className="text-xs font-medium text-muted-foreground">{t('style.label')}</span>
            <StylePicker value={style} accent={savedAccent} onChange={onStyle} />
          </div>
          <div className="grid gap-1.5">
            <span className="text-xs font-medium text-muted-foreground">{t('accent.label')}</span>
            <AccentPicker value={accent} style={style} onChange={setAccent} />
          </div>
          <div className="grid gap-1.5">
            <span className="text-xs font-medium text-muted-foreground">{t('language.label')}</span>
            <Segmented
              label={t('language.label')}
              value={language}
              onChange={(lng) => void setLanguage(lng)}
              options={LANGUAGES.map((l) => ({ value: l.code, label: <span lang={l.htmlLang}>{l.label}</span> }))}
            />
          </div>
        </div>
        <div className="border-t p-1.5">
          <Link
            to="/settings/appearance"
            onClick={() => setPanel(false)}
            className="flex h-9 items-center gap-2.5 rounded-md px-2.5 text-sm outline-none transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
          >
            <Settings className="size-4 text-muted-foreground" aria-hidden />
            {t('theme.allSettings')}
          </Link>
        </div>
      </PopoverContent>
    </Popover>
  )
}

/** Phones: Manage, while Radio has its place in the tab bar (`useMobileNav`). */
function ManageButton() {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const active = isTabActive(MANAGE_TAB, pathname)
  const label = t(MANAGE_TAB.labelKey)
  const to = useManageLink()

  return (
    <Button
      asChild
      variant="ghost"
      size="icon"
      className={cn(TRAY_BUTTON_CLASS, active && 'text-primary hover:text-primary')}
    >
      <Link to={to} aria-label={label} title={label} aria-current={active ? 'page' : undefined}>
        <MANAGE_TAB.icon strokeWidth={active ? 2.1 : 1.75} />
      </Link>
    </Button>
  )
}

/**
 * Right side of the app header: a bordered tray of quick controls (Quick actions, the Ctrl/⌘K
 * command palette; appearance: theme, style, colour (immersive mode is its cover swatch) and language), a divider, then the account
 * button with the user's name and role. Phones set the controls edge to edge (36px wide, 44px
 * tall touch targets) without the tray outline and the divider, show the account as an avatar and, for managers while Radio is in
 * the tab bar, lead with Manage.
 *
 * `quickActions`: the tray holds the search icon only for `icon` (`field` is in the middle of the
 * header). `active`: the header is the chrome in use (its Appearance panel may show).
 */
export function HeaderActions({ active, quickActions = 'icon' }: { active: boolean; quickActions?: QuickActionsEntry }) {
  const isMobile = useIsMobile()
  const { manageInHeader } = useMobileNav()

  if (isMobile) {
    return (
      <div className="ml-auto flex shrink-0 items-center">
        {manageInHeader ? <ManageButton /> : null}
        <QuickActions className={TRAY_BUTTON_CLASS} />
        <AppearanceMenu active={active} />
        <UserMenu variant="avatar" className={TRAY_BUTTON_CLASS} />
      </div>
    )
  }

  return (
    <div className="ml-auto flex shrink-0 items-center gap-2">
      <div className="flex items-center gap-0.5 rounded-full border border-sidebar-border bg-background/60 p-0.5">
        {quickActions === 'icon' ? <QuickActions className={TRAY_BUTTON_CLASS} /> : null}
        <AppearanceMenu active={active} />
      </div>
      <span aria-hidden className="h-5 w-px bg-sidebar-border" />
      <UserMenu variant="header" />
    </div>
  )
}

/**
 * The same controls at the bottom of the sidebar, for styles without an app header (`sidebar`
 * chrome): the account row (avatar, name and role; its menu opens upwards) with the appearance
 * button and, for the `icon` entry, Quick actions beside it. On the icon rail they stack, the
 * avatar at the bottom.
 *
 * `active`: the sidebar is the chrome in use (its Appearance panel may show).
 */
export function SidebarActions({ active, quickActions = 'icon' }: { active: boolean; quickActions?: QuickActionsEntry }) {
  return (
    <div className="flex items-center gap-1 group-data-[collapsible=icon]:flex-col-reverse">
      <UserMenu variant="sidebar" className="flex-1 group-data-[collapsible=icon]:flex-none" />
      <div className="flex shrink-0 items-center gap-0.5 group-data-[collapsible=icon]:flex-col">
        {quickActions === 'icon' ? <QuickActions className={TRAY_BUTTON_CLASS} /> : null}
        <AppearanceMenu active={active} beside />
      </div>
    </div>
  )
}
