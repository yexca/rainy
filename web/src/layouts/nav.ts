import {
  Activity,
  AudioLines,
  ChartColumn,
  ClipboardCheck,
  Contact,
  Disc3,
  FolderTree,
  Globe,
  HardDrive,
  History,
  House,
  Info,
  LibraryBig,
  Link2,
  List,
  ListMusic,
  MicVocal,
  Music,
  Plus,
  Radio,
  Settings,
  ShieldCheck,
  SlidersHorizontal,
  Star,
  Stethoscope,
  Trash2,
  Upload,
  Users,
  UsersRound,
  Wrench,
  type LucideIcon,
} from 'lucide-react'

/** Downloads waiting for review (Add › Review). */
export const REVIEW_PATH = '/manage/review'

/** Phones: the list of manager sections the Manage tab opens; section pages go back to it. */
export const MANAGE_HOME = '/manage/sections'

export interface NavItem {
  to: string
  /** i18n key in the `common` namespace. */
  labelKey: string
  icon: LucideIcon
  /** Active only on an exact match. */
  end?: boolean
}

export const LIBRARY_NAV: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.home', icon: House, end: true },
  { to: '/albums', labelKey: 'nav.albums', icon: Disc3 },
  { to: '/artists', labelKey: 'nav.artists', icon: MicVocal },
  { to: '/songs', labelKey: 'nav.songs', icon: Music },
  { to: '/favorites', labelKey: 'nav.favorites', icon: Star },
  { to: '/listening', labelKey: 'nav.listening', icon: ChartColumn },
  { to: '/radio', labelKey: 'nav.radio', icon: Radio },
]

/** Pinned below the scrolling sidebar groups. */
export const FOOTER_NAV: readonly NavItem[] = [
  { to: '/settings', labelKey: 'nav.settings', icon: Settings },
  { to: '/about', labelKey: 'nav.about', icon: Info },
]

/**
 * A manager entry: one sidebar item whose pages are route tabs in each page header
 * (`SectionTabs`; Tracks switches its two views with an icon control instead). The item links to
 * the first tab and stays active on every tab; the page title is the section's name.
 */
export interface NavSection {
  /** i18n key in the `common` namespace. */
  labelKey: string
  icon: LucideIcon
  tabs: readonly NavItem[]
}

/**
 * Tracks: the library's tracks, seen as a list (the track table + tag editor) or as folders on
 * disk. The two are views of one page, switched by an icon control in its header
 * (`TracksViewSwitch`) rather than tabs; the sidebar entry is active on both.
 */
export const TRACKS_SECTION: NavSection = {
  labelKey: 'nav.tracks',
  icon: AudioLines,
  tabs: [
    { to: '/manage', labelKey: 'nav.trackList', icon: List, end: true },
    { to: '/manage/folders', labelKey: 'nav.folders', icon: FolderTree },
  ],
}

/**
 * Add: the ways music comes in (upload from this device; YouTube / bilibili / SoundCloud links;
 * online search) and the downloads waiting for review. Review always has its tab; the number
 * waiting is its badge and the sidebar entry's (`stagingCountQuery`).
 */
export const ADD_SECTION: NavSection = {
  labelKey: 'nav.add',
  icon: Plus,
  tabs: [
    { to: '/manage/upload', labelKey: 'nav.upload', icon: Upload },
    { to: '/manage/links', labelKey: 'nav.links', icon: Link2 },
    { to: '/manage/online', labelKey: 'nav.online', icon: Globe },
    { to: REVIEW_PATH, labelKey: 'nav.review', icon: ClipboardCheck },
  ],
}

/** Maintenance: the rarer library tools. */
export const MAINTENANCE_SECTION: NavSection = {
  labelKey: 'nav.maintenance',
  icon: Wrench,
  tabs: [
    { to: '/manage/groups', labelKey: 'nav.groups', icon: UsersRound },
    { to: '/manage/names', labelKey: 'nav.names', icon: Contact },
    { to: '/manage/doctor', labelKey: 'nav.doctor', icon: Stethoscope },
    { to: '/manage/trash', labelKey: 'nav.trash', icon: Trash2 },
    { to: '/manage/history', labelKey: 'nav.history', icon: History },
  ],
}

/**
 * Administration (admins only). Settings is one page; the settings of one feature live beside it
 * (scanning on Libraries, link downloads and online music in Add, artist splitting in Groups).
 */
export const ADMIN_SECTION: NavSection = {
  labelKey: 'nav.admin',
  icon: ShieldCheck,
  tabs: [
    { to: '/admin/libraries', labelKey: 'nav.libraries', icon: HardDrive },
    { to: '/admin/users', labelKey: 'nav.users', icon: Users },
    { to: '/admin/settings', labelKey: 'nav.serverSettings', icon: SlidersHorizontal },
    { to: '/admin/status', labelKey: 'nav.status', icon: Activity },
  ],
}

/** The manager sections a role sees, in sidebar order (the phone Manage list shows the same). */
export function manageSections(isAdmin: boolean): readonly NavSection[] {
  return isAdmin
    ? [TRACKS_SECTION, ADD_SECTION, MAINTENANCE_SECTION, ADMIN_SECTION]
    : [TRACKS_SECTION, ADD_SECTION, MAINTENANCE_SECTION]
}

/**
 * Whether `pathname` is a manager page the role may open: the list of sections or a page of one
 * of its sections (not a mistyped or forbidden path, which would show an error page).
 */
export function isManagePage(pathname: string, isAdmin: boolean): boolean {
  return pathname === MANAGE_HOME || manageSections(isAdmin).some((section) => isSectionPath(section, pathname))
}

/** Whether `pathname` is `item`'s page (or below it, unless `end`). */
export function navItemActive(item: NavItem, pathname: string): boolean {
  return pathMatches(pathname, item.to, item.end)
}

/** Whether `pathname` is one of the section's tabs. */
export function isSectionPath(section: NavSection, pathname: string): boolean {
  return section.tabs.some((tab) => navItemActive(tab, pathname))
}

export interface TabItem extends NavItem {
  /** Path prefixes that mark this tab active. */
  match: readonly string[]
}

/**
 * Phones have no sidebar: Manage opens the list of manager sections (`MANAGE_HOME`) and is active
 * on every manager page. It is a tab, or a header button while Radio takes its place in the tab bar.
 */
export const MANAGE_TAB: TabItem = {
  to: MANAGE_HOME,
  labelKey: 'nav.manage',
  icon: Wrench,
  match: ['/manage', '/admin'],
}

const LIBRARY_PAGES = ['/library', '/albums', '/artists', '/songs', '/favorites', '/listening', '/settings', '/about']

/**
 * Mobile bottom tab bar: Home, Library, Playlists and, for managers, Manage. Once Radio has a
 * station or a program show (`radio`), it gets a tab after Library and Manage moves to the header
 * (`manageInHeader`), so the bar keeps four tabs.
 */
export function mobileTabs({ isManager, radio }: { isManager: boolean; radio: boolean }): TabItem[] {
  return [
    { to: '/', labelKey: 'nav.home', icon: House, end: true, match: ['/'] },
    {
      to: '/library',
      labelKey: 'nav.library',
      icon: LibraryBig,
      match: radio ? LIBRARY_PAGES : [...LIBRARY_PAGES, '/radio'],
    },
    ...(radio ? [{ to: '/radio', labelKey: 'nav.radio', icon: Radio, match: ['/radio'] }] : []),
    { to: '/playlists', labelKey: 'nav.playlists', icon: ListMusic, match: ['/playlists'] },
    ...(isManager && !radio ? [MANAGE_TAB] : []),
  ]
}

/** Whether Manage sits in the phone header instead of the tab bar (see `mobileTabs`). */
export function manageInHeader({ isManager, radio }: { isManager: boolean; radio: boolean }): boolean {
  return isManager && radio
}

/** Whether `pathname` is `prefix` or below it (`/albums` matches `/albums/1`, not `/albumsx`). */
export function pathMatches(pathname: string, prefix: string, end = false): boolean {
  if (prefix === '/') return pathname === '/'
  if (end) return pathname === prefix || pathname === `${prefix}/`
  return pathname === prefix || pathname.startsWith(`${prefix}/`)
}

export function isTabActive(tab: TabItem, pathname: string): boolean {
  return tab.match.some((prefix) => pathMatches(pathname, prefix, prefix === '/'))
}
