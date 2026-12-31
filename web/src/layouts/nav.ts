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

export const REVIEW_PATH = '/manage/review'

export const MANAGE_HOME = '/manage/sections'

export interface NavItem {
  to: string
  labelKey: string
  icon: LucideIcon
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

export const FOOTER_NAV: readonly NavItem[] = [
  { to: '/settings', labelKey: 'nav.settings', icon: Settings },
  { to: '/about', labelKey: 'nav.about', icon: Info },
]

export interface NavSection {
  labelKey: string
  icon: LucideIcon
  tabs: readonly NavItem[]
}

export const TRACKS_SECTION: NavSection = {
  labelKey: 'nav.tracks',
  icon: AudioLines,
  tabs: [
    { to: '/manage', labelKey: 'nav.trackList', icon: List, end: true },
    { to: '/manage/folders', labelKey: 'nav.folders', icon: FolderTree },
  ],
}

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

export function manageSections(isAdmin: boolean): readonly NavSection[] {
  return isAdmin
    ? [TRACKS_SECTION, ADD_SECTION, MAINTENANCE_SECTION, ADMIN_SECTION]
    : [TRACKS_SECTION, ADD_SECTION, MAINTENANCE_SECTION]
}

export function isManagePage(pathname: string, isAdmin: boolean): boolean {
  return pathname === MANAGE_HOME || manageSections(isAdmin).some((section) => isSectionPath(section, pathname))
}

export function navItemActive(item: NavItem, pathname: string): boolean {
  return pathMatches(pathname, item.to, item.end)
}

export function isSectionPath(section: NavSection, pathname: string): boolean {
  return section.tabs.some((tab) => navItemActive(tab, pathname))
}

export interface TabItem extends NavItem {
  match: readonly string[]
}

export const MANAGE_TAB: TabItem = {
  to: MANAGE_HOME,
  labelKey: 'nav.manage',
  icon: Wrench,
  match: ['/manage', '/admin'],
}

const LIBRARY_PAGES = ['/library', '/albums', '/artists', '/songs', '/favorites', '/listening', '/settings', '/about']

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

export function manageInHeader({ isManager, radio }: { isManager: boolean; radio: boolean }): boolean {
  return isManager && radio
}

export function pathMatches(pathname: string, prefix: string, end = false): boolean {
  if (prefix === '/') return pathname === '/'
  if (end) return pathname === prefix || pathname === `${prefix}/`
  return pathname === prefix || pathname.startsWith(`${prefix}/`)
}

export function isTabActive(tab: TabItem, pathname: string): boolean {
  return tab.match.some((prefix) => pathMatches(pathname, prefix, prefix === '/'))
}
