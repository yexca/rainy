/** Page and playback commands of the Spotlight palette (`quick-actions.tsx`). */
import { defaultFilter } from 'cmdk'
import {
  AppWindow,
  AudioWaveform,
  Download,
  ListMusic,
  Paintbrush,
  Pause,
  Play,
  Plus,
  Shuffle,
  SkipBack,
  SkipForward,
  UserRound,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import { usePlayer } from '@/features/player/store'
import { useAuth } from '@/hooks/use-auth'

import {
  ADD_SECTION,
  ADMIN_SECTION,
  FOOTER_NAV,
  LIBRARY_NAV,
  MAINTENANCE_SECTION,
  TRACKS_SECTION,
  type NavItem,
} from './nav'

/** Personal settings tabs (`/settings/:tab`), direct palette destinations. */
const SETTINGS_TABS: readonly NavItem[] = [
  { to: '/settings', labelKey: 'nav.account', icon: UserRound },
  { to: '/settings/appearance', labelKey: 'nav.appearance', icon: Paintbrush },
  { to: '/settings/playback', labelKey: 'nav.playback', icon: Play },
  { to: '/settings/apps', labelKey: 'nav.apps', icon: AppWindow },
  { to: '/settings/scrobbling', labelKey: 'nav.scrobbling', icon: AudioWaveform },
]

/**
 * Administrators: feature settings that open in a settings sheet beside the feature
 * (`?settings=1`), not on Admin › Settings.
 */
const FEATURE_SETTINGS: readonly NavItem[] = [
  { to: '/manage/links?settings=1', labelKey: 'nav.ytdlp', icon: Download },
  { to: '/manage/online?settings=1', labelKey: 'nav.sources', icon: ListMusic },
]

export interface ActionEntry {
  value: string
  icon: LucideIcon
  label: string
  hint?: string
  group: string
  keywords: string[]
  onSelect: () => void
}

/** Substring match first (reliable for CJK), then cmdk's fuzzy score for Latin abbreviations. */
export function matchesText(query: string, primary: string, keywords: readonly string[] = []): boolean {
  const q = query.toLowerCase()
  if (primary.toLowerCase().includes(q)) return true
  if (keywords.some((k) => k.toLowerCase().includes(q))) return true
  return defaultFilter(primary, query, [...keywords]) > 0
}

/** The palette's commands, matched against a query; `run` wraps each action so the palette closes first. */
export function useSpotlightActions(run: (action: () => void) => () => void) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { isManager, isAdmin } = useAuth()
  const hasTrack = usePlayer((s) => s.index >= 0)
  const isPlaying = usePlayer((s) => s.isPlaying)
  const shuffle = usePlayer((s) => s.shuffle)

  const go = (to: string) => run(() => void navigate(to))
  const player = () => usePlayer.getState()

  const navEntries = (items: readonly NavItem[], group: string): ActionEntry[] =>
    items.map((item) => {
      const label = t(item.labelKey)
      return {
        value: `page:${item.to}`,
        icon: item.icon,
        label,
        hint: item.to,
        group,
        keywords: [group, item.to],
        onSelect: go(item.to),
      }
    })

  const groups = {
    playback: t('quickActions.groups.playback'),
    library: t('nav.library'),
    manage: t('quickActions.groups.manage'),
    admin: t('nav.admin'),
    settings: t('nav.settings'),
  }

  const playback: ActionEntry[] = hasTrack
    ? [
        {
          value: 'player:toggle',
          icon: isPlaying ? Pause : Play,
          label: isPlaying ? t('quickActions.pause') : t('quickActions.play'),
          hint: t('quickActions.keys.space'),
          group: groups.playback,
          keywords: [groups.playback],
          onSelect: run(() => player().togglePlay()),
        },
        {
          value: 'player:next',
          icon: SkipForward,
          label: t('quickActions.next'),
          hint: 'Shift →',
          group: groups.playback,
          keywords: [groups.playback],
          onSelect: run(() => player().next()),
        },
        {
          value: 'player:prev',
          icon: SkipBack,
          label: t('quickActions.previous'),
          hint: 'Shift ←',
          group: groups.playback,
          keywords: [groups.playback],
          onSelect: run(() => player().prev()),
        },
        {
          value: 'player:shuffle',
          icon: Shuffle,
          label: shuffle ? t('quickActions.shuffleOff') : t('quickActions.shuffleOn'),
          group: groups.playback,
          keywords: [groups.playback],
          onSelect: run(() => player().toggleShuffle()),
        },
        {
          value: 'player:now-playing',
          icon: AudioWaveform,
          label: t('quickActions.nowPlaying'),
          group: groups.playback,
          keywords: [groups.playback],
          onSelect: run(() => player().setNowPlayingOpen(true)),
        },
      ]
    : []

  const library: ActionEntry[] = [
    ...navEntries(LIBRARY_NAV, groups.library),
    {
      value: 'page:/playlists',
      icon: ListMusic,
      label: t('nav.allPlaylists'),
      hint: '/playlists',
      group: groups.library,
      keywords: [t('nav.playlists'), '/playlists'],
      onSelect: go('/playlists'),
    },
    {
      value: 'action:new-playlist',
      icon: Plus,
      label: t('nav.newPlaylist'),
      group: groups.library,
      keywords: [t('nav.playlists')],
      onSelect: go('/playlists?new=1'),
    },
  ]

  const manage = isManager
    ? navEntries([TRACKS_SECTION, ADD_SECTION, MAINTENANCE_SECTION].flatMap((section) => section.tabs), groups.manage)
    : []
  const admin = isAdmin ? navEntries([...ADMIN_SECTION.tabs, ...FEATURE_SETTINGS], groups.admin) : []
  const settings = navEntries([...SETTINGS_TABS, ...FOOTER_NAV.filter((item) => item.to !== '/settings')], groups.settings)

  return { go, playback, library, manage, admin, settings }
}
