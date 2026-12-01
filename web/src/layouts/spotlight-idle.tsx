import { ListMusic, Pause, Play, Radio, SkipBack, SkipForward, type LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CoverArt } from '@/components/cover-art'
import { RecentChipRemove, recentChipClass } from '@/components/recent-search-chip'
import { CommandGroup, CommandItem } from '@/components/ui/command'
import { useCurrentTrack, usePlayer } from '@/features/player/store'
import type { Playlist } from '@/lib/api/types'
import { keepButtonKeys } from '@/lib/command-keys'
import { clearRecentSearches, removeRecentSearch, useRecentSearches } from '@/lib/recent-searches'
import { cn } from '@/lib/utils'

import { LIBRARY_NAV, type NavItem } from './nav'

const MAX_IDLE_PLAYLISTS = 6

/** Library destinations shown as tiles: the sidebar's library pages plus all playlists. */
const BROWSE: readonly NavItem[] = [...LIBRARY_NAV, { to: '/playlists', labelKey: 'nav.playlists', icon: ListMusic }]

/** cmdk lays a group's items out through `[cmdk-group-items]`. */
const wrapItems =
  '[&_[cmdk-group-items]]:flex [&_[cmdk-group-items]]:flex-wrap [&_[cmdk-group-items]]:gap-2 [&_[cmdk-group-items]]:px-2 [&_[cmdk-group-items]]:pt-2 [&_[cmdk-group-items]]:pb-2'
const gridItems = '[&_[cmdk-group-items]]:grid [&_[cmdk-group-items]]:gap-1.5 [&_[cmdk-group-items]]:px-1 [&_[cmdk-group-items]]:pb-1'

interface SpotlightIdleProps {
  /** Phones: history and the playing track only; the tab bar covers navigation. */
  fullscreen: boolean
  playlists: readonly Playlist[] | undefined
  onPickRecent: (term: string) => void
  /** Wraps an action so the palette closes first. */
  run: (action: () => void) => () => void
  go: (to: string) => () => void
}

/**
 * What the Spotlight palette shows before anything is typed: recent searches as chips, the
 * playing track as a card with transport controls, library tiles, and playlist cards. Every
 * page and command still matches a query.
 */
export function SpotlightIdle({ fullscreen, playlists, onPickRecent, run, go }: SpotlightIdleProps) {
  const { t } = useTranslation()
  const recent = useRecentSearches()

  return (
    <>
      {recent.length > 0 ? (
        <CommandGroup
          heading={
            <span className="flex items-center justify-between">
              <span>{t('quickActions.recent')}</span>
              <button
                type="button"
                onMouseDown={(event) => event.preventDefault()}
                onKeyDown={keepButtonKeys}
                onClick={clearRecentSearches}
                className="rounded px-1.5 py-0.5 text-[11px] font-medium text-primary hover:bg-primary/10 pointer-coarse:-my-2 pointer-coarse:px-2 pointer-coarse:py-2.5 pointer-coarse:text-[13px]"
              >
                {t('actions.clear')}
              </button>
            </span>
          }
          className={wrapItems}
        >
          {recent.map((term) => (
            <CommandItem
              key={term}
              data-chip=""
              value={`recent:${term}`}
              onSelect={() => onPickRecent(term)}
              className={cn(recentChipClass, 'data-[selected=true]:bg-secondary pointer-fine:data-[selected=true]:bg-accent')}
            >
              <span className="min-w-0 truncate">{term}</span>
              <RecentChipRemove
                label={t('quickActions.removeRecent', { term })}
                onRemove={() => removeRecentSearch(term)}
              />
            </CommandItem>
          ))}
        </CommandGroup>
      ) : null}

      <NowPlayingCard run={run} />

      {fullscreen ? null : (
        <>
          <CommandGroup heading={t('nav.library')} className={cn(gridItems, '[&_[cmdk-group-items]]:grid-cols-4')}>
            {BROWSE.map((item) => (
              <CommandItem
                key={item.to}
                value={`page:${item.to}`}
                onSelect={go(item.to)}
                className="h-10 gap-2.5 rounded-lg bg-secondary/50 px-3 font-medium"
              >
                <item.icon className="text-primary" strokeWidth={1.75} aria-hidden />
                <span className="min-w-0 truncate">{t(item.labelKey)}</span>
              </CommandItem>
            ))}
          </CommandGroup>

          {playlists?.length ? (
            <CommandGroup heading={t('nav.playlists')} className={cn(gridItems, '[&_[cmdk-group-items]]:grid-cols-3')}>
              {playlists.slice(0, MAX_IDLE_PLAYLISTS).map((playlist) => (
                <CommandItem
                  key={playlist.id}
                  value={`playlist:${playlist.id}`}
                  onSelect={go(`/playlists/${encodeURIComponent(playlist.id)}`)}
                  className="gap-2.5 rounded-lg p-1.5"
                >
                  <CoverArt coverArt={playlist.coverArt} size={40} icon={ListMusic} className="shrink-0" />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium">{playlist.name}</span>
                    <span className="block truncate text-xs text-muted-foreground">
                      {t('count.songs', { count: playlist.songCount })}
                    </span>
                  </span>
                </CommandItem>
              ))}
            </CommandGroup>
          ) : null}
        </>
      )}
    </>
  )
}

/** The playing track: the card opens Now Playing; its buttons control playback in place. */
function NowPlayingCard({ run }: { run: (action: () => void) => () => void }) {
  const { t } = useTranslation()
  const track = useCurrentTrack()
  const isPlaying = usePlayer((s) => s.isPlaying)
  if (!track) return null
  const player = () => usePlayer.getState()

  return (
    <CommandGroup heading={t('quickActions.groups.playback')} className="[&_[cmdk-group-items]]:px-1 [&_[cmdk-group-items]]:pb-1">
      <CommandItem
        value="player:now-playing"
        onSelect={run(() => player().setNowPlayingOpen(true))}
        className="gap-3 rounded-xl bg-secondary/50 p-2 pr-1.5"
      >
        <CoverArt coverArt={track.coverArt} size={48} icon={track.isRadio ? Radio : undefined} className="shrink-0" />
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">{track.title}</span>
          <span className="block truncate text-xs text-muted-foreground">{track.artist}</span>
        </span>
        <span className="flex shrink-0 items-center">
          <ControlButton icon={SkipBack} label={t('quickActions.previous')} onPress={() => player().prev()} />
          <ControlButton
            icon={isPlaying ? Pause : Play}
            label={isPlaying ? t('quickActions.pause') : t('quickActions.play')}
            onPress={() => player().togglePlay()}
            primary
          />
          <ControlButton icon={SkipForward} label={t('quickActions.next')} onPress={() => player().next()} />
        </span>
      </CommandItem>
    </CommandGroup>
  )
}

function ControlButton({
  icon: Icon,
  label,
  onPress,
  primary,
}: {
  icon: LucideIcon
  label: string
  onPress: () => void
  primary?: boolean
}) {
  return (
    <button
      type="button"
      aria-label={label}
      onMouseDown={(event) => event.preventDefault()}
      onKeyDown={keepButtonKeys}
      onClick={(event) => {
        event.stopPropagation()
        onPress()
      }}
      className={cn(
        'grid size-9 place-items-center rounded-full text-foreground hover:bg-background/70 pointer-coarse:size-11',
        primary && 'size-10 pointer-coarse:size-11',
      )}
    >
      <Icon className={cn('fill-current text-current', primary ? 'size-5' : 'size-4')} strokeWidth={1.5} aria-hidden />
    </button>
  )
}
