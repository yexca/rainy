import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Command as CommandPrimitive } from 'cmdk'
import { ArrowRight, ListMusic, Search, X, type LucideIcon } from 'lucide-react'
import { useEffect, useState, useSyncExternalStore, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { create } from 'zustand'

import { CoverArt } from '@/components/cover-art'
import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { Command, CommandGroup, CommandItem, CommandList } from '@/components/ui/command'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { usePlayer } from '@/features/player/store'
import { useImeValue } from '@/hooks/use-ime-value'
import { useIsMobile } from '@/hooks/use-media-query'
import { api } from '@/lib/api/endpoints'
import { formatDuration } from '@/lib/format'
import { isImeKeyEvent } from '@/lib/ime'
import { albumPath } from '@/lib/paths'
import { queryKeys } from '@/lib/query-keys'
import { addRecentSearch } from '@/lib/recent-searches'
import { cn } from '@/lib/utils'

import { matchesText, useSpotlightActions } from './spotlight-actions'
import { SpotlightIdle } from './spotlight-idle'

const APPLE = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform)
const SHORTCUT_LABEL = APPLE ? '⌘K' : 'Ctrl K'
const SHORTCUT_KEYS = APPLE ? 'Meta+K' : 'Control+K'
const DEBOUNCE_MS = 180
const MAX_MATCHED_ACTIONS = 6
const MAX_MATCHED_PLAYLISTS = 4

function ActionRow({
  value,
  icon: Icon,
  label,
  hint,
  onSelect,
}: {
  value: string
  icon: LucideIcon
  label: ReactNode
  hint?: string
  onSelect: () => void
}) {
  return (
    <CommandItem value={value} onSelect={onSelect} className="min-h-11 gap-3 rounded-lg px-3 md:min-h-10">
      <Icon strokeWidth={1.75} aria-hidden />
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {hint ? <span className="hidden shrink-0 text-xs text-muted-foreground sm:inline">{hint}</span> : null}
    </CommandItem>
  )
}

/**
 * Spotlight body: unified live library search (songs, albums, artists, playlists) + quick
 * navigation and playback commands. `useImeValue` keeps uncommitted CJK readings out of queries.
 */
function SpotlightPalette({ onClose, fullscreen = false }: { onClose: () => void; fullscreen?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [query, setQuery] = useState('')
  const [debounced, setDebounced] = useState('')
  const ime = useImeValue(query, setQuery)

  const { data: playlists } = useQuery({
    queryKey: queryKeys.playlists,
    queryFn: ({ signal }) => api.playlists.list({ signal }),
  })

  const trimmed = query.trim()

  useEffect(() => {
    if (!trimmed) return
    const timer = window.setTimeout(() => setDebounced(trimmed), DEBOUNCE_MS)
    return () => window.clearTimeout(timer)
  }, [trimmed])

  const activeQuery = trimmed ? debounced : ''
  const search = useQuery({
    queryKey: [...queryKeys.search(activeQuery), 4, 5, 6],
    queryFn: ({ signal }) => api.search({ q: activeQuery, artists: 4, albums: 5, tracks: 6 }, { signal }),
    enabled: activeQuery.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  })

  const run = (action: () => void) => () => {
    onClose()
    action()
  }
  const player = () => usePlayer.getState()

  const {
    go,
    playback: playbackActions,
    library: libraryActions,
    manage: manageActions,
    admin: adminActions,
    settings: settingsActions,
  } = useSpotlightActions(run)

  const matchedActions = trimmed
    ? [...playbackActions, ...libraryActions, ...manageActions, ...adminActions, ...settingsActions]
        .filter((entry) => matchesText(trimmed, entry.label, entry.keywords))
        .slice(0, MAX_MATCHED_ACTIONS)
    : []

  const matchedPlaylists =
    trimmed && playlists
      ? playlists.filter((pl) => matchesText(trimmed, pl.name, [t('nav.playlists')])).slice(0, MAX_MATCHED_PLAYLISTS)
      : []

  const searching = Boolean(trimmed) && (activeQuery !== trimmed || search.isFetching)
  const media = activeQuery ? search.data : undefined
  const tracks = media?.tracks ?? []
  const albums = media?.albums ?? []
  const artists = media?.artists ?? []

  const seeAll = run(() => {
    addRecentSearch(trimmed)
    void navigate(`/search?q=${encodeURIComponent(trimmed)}`)
  })

  const input = (
    <CommandPrimitive.Input
      data-slot="command-input"
      autoComplete="off"
      autoCorrect="off"
      autoCapitalize="none"
      spellCheck={false}
      enterKeyHint="search"
      value={ime.value}
      placeholder={t(fullscreen ? 'quickActions.fieldPlaceholder' : 'quickActions.placeholder')}
      onInput={(event) => ime.change(event.currentTarget.value, event.nativeEvent)}
      {...ime.handlers}
      onKeyDown={(event) => {
        // Confirming or cancelling an IME reading must not select a row or close the dialog.
        if (isImeKeyEvent(event.nativeEvent)) {
          event.stopPropagation()
          return
        }
        // On phones the keyboard's Search key opens the full results instead of the first row.
        if (fullscreen && event.key === 'Enter') {
          event.preventDefault()
          event.stopPropagation()
          if (trimmed) seeAll()
          return
        }
        if (event.key === 'Escape' && query) {
          event.preventDefault()
          event.stopPropagation()
          setQuery('')
        }
      }}
      className={
        fullscreen
          ? 'h-9 w-full min-w-0 appearance-none rounded-[10px] bg-secondary pr-9 pl-9 text-[17px] outline-none placeholder:text-muted-foreground dark:bg-secondary/80'
          : 'flex h-full w-full min-w-0 bg-transparent text-base outline-hidden placeholder:text-muted-foreground md:text-sm'
      }
    />
  )

  return (
    <Command
      shouldFilter={false}
      loop
      className={cn(
        'bg-transparent',
        // Touch has no keyboard cursor: rows show a press state instead of cmdk's selection.
        fullscreen &&
          '[&_[cmdk-item]:not([data-chip]):active]:bg-accent [&_[cmdk-item][data-selected=true]:not([data-chip]):not(:active)]:bg-transparent',
      )}
    >
      {fullscreen ? (
        <div data-slot="command-input-wrapper" className="flex items-center gap-3 py-2 pr-3 pl-4">
          <div className="relative flex min-w-0 flex-1 items-center">
            {searching ? (
              <Spinner className="pointer-events-none absolute left-2.5 size-[18px] text-muted-foreground" />
            ) : (
              <Search
                className="pointer-events-none absolute left-2.5 size-[18px] text-muted-foreground"
                strokeWidth={2}
                aria-hidden
              />
            )}
            {input}
            {ime.value ? (
              <button
                type="button"
                aria-label={t('actions.clear')}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => setQuery('')}
                className="absolute right-0.5 grid size-8 place-items-center rounded-full"
              >
                <span className="grid size-[18px] place-items-center rounded-full bg-muted-foreground/60 text-background">
                  <X className="size-3" strokeWidth={3} aria-hidden />
                </span>
              </button>
            ) : null}
          </div>
          <button type="button" onClick={onClose} className="h-11 shrink-0 px-1 text-[17px] text-primary">
            {t('actions.cancel')}
          </button>
        </div>
      ) : (
        <div data-slot="command-input-wrapper" className="flex h-12 items-center gap-2.5 border-b px-3.5">
          <Search className="size-4 shrink-0 text-muted-foreground" strokeWidth={2} aria-hidden />
          {input}
          {searching ? <Spinner className="size-4 shrink-0 text-muted-foreground" /> : null}
          {ime.value ? (
            <button
              type="button"
              aria-label={t('actions.clear')}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => setQuery('')}
              className="-mr-1 grid size-8 shrink-0 place-items-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <X className="size-4" strokeWidth={2} aria-hidden />
            </button>
          ) : null}
        </div>
      )}

      <CommandList
        className={cn(
          'max-h-none flex-1 overscroll-contain',
          fullscreen ? 'px-2 pt-1 pb-[calc(0.5rem+var(--safe-bottom))]' : 'px-1.5 py-1.5 md:max-h-[min(36rem,70dvh)]',
        )}
      >
        {!trimmed ? (
          <SpotlightIdle fullscreen={fullscreen} playlists={playlists} onPickRecent={setQuery} run={run} go={go} />
        ) : (
          <>
            {tracks.length > 0 ? (
              <CommandGroup heading={t('quickActions.groups.songs')}>
                {tracks.map((track, idx) => (
                  <CommandItem
                    key={track.id}
                    value={`song:${track.id}`}
                    onSelect={run(() => {
                      addRecentSearch(trimmed)
                      // Played from the search: Now Playing's artwork goes back to its results.
                      player().playTracks(tracks, idx, { from: `/search?q=${encodeURIComponent(trimmed)}` })
                    })}
                    className="min-h-12 gap-3 rounded-lg px-2.5 py-1.5 md:min-h-11"
                  >
                    <CoverArt coverArt={track.coverArt} size={36} className="shrink-0" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{track.title}</span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {[track.artist, track.album].filter(Boolean).join(' · ')}
                      </span>
                    </span>
                    <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                      {formatDuration(track.duration)}
                    </span>
                  </CommandItem>
                ))}
              </CommandGroup>
            ) : null}

            {albums.length > 0 ? (
              <CommandGroup heading={t('quickActions.groups.albums')}>
                {albums.map((album) => (
                  <CommandItem
                    key={album.id}
                    value={`album:${album.id}`}
                    onSelect={run(() => {
                      addRecentSearch(trimmed)
                      void navigate(albumPath(album))
                    })}
                    className="min-h-12 gap-3 rounded-lg px-2.5 py-1.5 md:min-h-11"
                  >
                    <CoverArt coverArt={album.coverArt} size={36} className="shrink-0" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{album.name}</span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {[album.artist, album.year > 0 ? String(album.year) : ''].filter(Boolean).join(' · ')}
                      </span>
                    </span>
                  </CommandItem>
                ))}
              </CommandGroup>
            ) : null}

            {artists.length > 0 ? (
              <CommandGroup heading={t('quickActions.groups.artists')}>
                {artists.map((artist) => (
                  <CommandItem
                    key={artist.id}
                    value={`artist:${artist.id}`}
                    onSelect={run(() => {
                      addRecentSearch(trimmed)
                      void navigate(`/artists/${encodeURIComponent(artist.id)}`)
                    })}
                    className="min-h-12 gap-3 rounded-lg px-2.5 py-1.5 md:min-h-11"
                  >
                    <CoverArt coverArt={artist.coverArt} size={36} shape="circle" className="shrink-0" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{artist.name}</span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {t('count.songs', { count: artist.songCount })}
                      </span>
                    </span>
                  </CommandItem>
                ))}
              </CommandGroup>
            ) : null}

            {matchedPlaylists.length > 0 ? (
              <CommandGroup heading={t('nav.playlists')}>
                {matchedPlaylists.map((playlist) => (
                  <CommandItem
                    key={playlist.id}
                    value={`playlist:${playlist.id}`}
                    onSelect={go(`/playlists/${encodeURIComponent(playlist.id)}`)}
                    className="min-h-12 gap-3 rounded-lg px-2.5 py-1.5 md:min-h-11"
                  >
                    <CoverArt coverArt={playlist.coverArt} size={36} icon={ListMusic} className="shrink-0" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium">{playlist.name}</span>
                      <span className="block truncate text-xs text-muted-foreground">
                        {t('count.songs', { count: playlist.songCount })}
                      </span>
                    </span>
                  </CommandItem>
                ))}
              </CommandGroup>
            ) : null}

            {matchedActions.length > 0 ? (
              <CommandGroup heading={t('quickActions.groups.pages')}>
                {matchedActions.map((entry) => (
                  <ActionRow key={entry.value} {...entry} />
                ))}
              </CommandGroup>
            ) : null}

            {!searching &&
            tracks.length === 0 &&
            albums.length === 0 &&
            artists.length === 0 &&
            matchedPlaylists.length === 0 &&
            matchedActions.length === 0 ? (
              <p className="py-6 text-center text-sm text-muted-foreground">{t('quickActions.empty')}</p>
            ) : null}

            <CommandGroup>
              <CommandItem
                value={`search:all:${trimmed}`}
                onSelect={seeAll}
                className="min-h-11 gap-3 rounded-lg px-3 text-primary data-[selected=true]:text-primary md:min-h-10"
              >
                <Search className="size-4 text-primary!" strokeWidth={1.75} aria-hidden />
                <span className="min-w-0 flex-1 truncate font-medium">
                  {t('quickActions.seeAllResults', { query: trimmed })}
                </span>
                <ArrowRight className="size-4 text-primary!" strokeWidth={1.75} aria-hidden />
              </CommandItem>
            </CommandGroup>
          </>
        )}
      </CommandList>
    </Command>
  )
}

/** Whether the Spotlight palette is open: the app chrome and Home may render triggers for it. */
const usePalette = create<{ open: boolean }>()(() => ({ open: false }))

function setOpen(open: boolean) {
  usePalette.setState({ open })
}

function close() {
  setOpen(false)
}

/**
 * Spotlight search trigger: a magnifier icon in the app chrome that opens `<QuickActionsHost/>`.
 * Styles with the `field` entry show `<QuickActionsField/>` instead.
 */
export function QuickActions({ className }: { className?: string }) {
  const { t } = useTranslation()
  const open = usePalette((s) => s.open)
  const label = t('quickActions.label')

  return (
    <Button
      variant="ghost"
      size="icon"
      aria-label={label}
      aria-keyshortcuts={SHORTCUT_KEYS}
      aria-haspopup="dialog"
      title={`${label} (${SHORTCUT_LABEL})`}
      data-state={open ? 'open' : 'closed'}
      className={className}
      onClick={() => setOpen(true)}
    >
      <Search strokeWidth={1.75} />
    </Button>
  )
}

/**
 * Spotlight trigger styled as a pill search field: used in chrome (`openai`, `google-md`) and in
 * the top-right corner of Home when the active style has no search in its chrome (`apple`).
 */
export function QuickActionsField({
  appearance = 'chrome',
  className,
}: {
  appearance?: 'chrome' | 'page'
  className?: string
}) {
  const { t } = useTranslation()
  const open = usePalette((s) => s.open)
  const label = t('quickActions.label')
  const pageSurface = appearance === 'page'

  return (
    <button
      type="button"
      aria-label={label}
      aria-keyshortcuts={SHORTCUT_KEYS}
      aria-haspopup="dialog"
      title={`${label} (${SHORTCUT_LABEL})`}
      data-state={open ? 'open' : 'closed'}
      onClick={() => setOpen(true)}
      className={cn(
        'flex h-9 min-w-0 items-center gap-2 rounded-full border px-3 text-left text-[13px] outline-none transition-colors',
        pageSurface
          ? 'border-border/70 bg-secondary/70 text-muted-foreground hover:bg-secondary hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 data-[state=open]:bg-secondary'
          : 'border-sidebar-border bg-background/60 text-sidebar-foreground/70 hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring data-[state=open]:bg-sidebar-accent',
        'group-data-[collapsible=icon]:size-9 group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:px-0',
        className,
      )}
    >
      <Search className="size-4 shrink-0" strokeWidth={1.75} aria-hidden />
      <span className="min-w-0 flex-1 truncate group-data-[collapsible=icon]:hidden">
        {t('quickActions.fieldPlaceholder')}
      </span>
      <kbd
        className={cn(
          'shrink-0 rounded-md border px-1.5 font-sans text-[11px] leading-5 font-medium group-data-[collapsible=icon]:hidden',
          pageSurface ? 'border-border/80 bg-background/70 text-muted-foreground' : 'border-sidebar-border',
        )}
      >
        {SHORTCUT_LABEL}
      </kbd>
    </button>
  )
}

function subscribeVisualViewport(onChange: () => void): () => void {
  const viewport = window.visualViewport
  viewport?.addEventListener('resize', onChange)
  return () => viewport?.removeEventListener('resize', onChange)
}

/**
 * Phones: the palette as a full-screen layer with the field at the top. Its height follows the
 * visual viewport so the on-screen keyboard never covers the end of the results.
 */
function MobileSearchLayer({ label, description }: { label: string; description: string }) {
  const height = useSyncExternalStore(
    subscribeVisualViewport,
    () => window.visualViewport?.height ?? 0,
    () => 0,
  )
  return (
    <DialogContent
      showCloseButton={false}
      style={height > 0 ? { height } : undefined}
      className="top-0 left-0 flex h-dvh w-full max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-none border-0 bg-background p-0 pt-safe pr-safe pl-safe shadow-none sm:max-w-none data-[state=closed]:zoom-out-100 data-[state=closed]:slide-out-to-top-4 data-[state=open]:zoom-in-100 data-[state=open]:slide-in-from-top-4"
    >
      <DialogTitle className="sr-only">{label}</DialogTitle>
      <DialogDescription className="sr-only">{description}</DialogDescription>
      <SpotlightPalette onClose={close} fullscreen />
    </DialogContent>
  )
}

/**
 * The Spotlight search & quick-actions palette, mounted once in the app shell: `<QuickActions/>`,
 * `<QuickActionsField/>`, and Ctrl/⌘K anywhere open a centered dialog on tablets/desktops or a
 * full-screen search layer on phones.
 */
export function QuickActionsHost() {
  const { t } = useTranslation()
  const isMobile = useIsMobile()
  const open = usePalette((s) => s.open)
  const label = t('quickActions.label')

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== 'k' || !(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return
      event.preventDefault()
      setOpen(!usePalette.getState().open)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
      close()
    }
  }, [])

  if (isMobile) {
    return (
      <Dialog open={open} onOpenChange={setOpen}>
        <MobileSearchLayer label={label} description={t('quickActions.description')} />
      </Dialog>
    )
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent
        showCloseButton={false}
        className="top-[10vh] translate-y-0 gap-0 overflow-hidden rounded-2xl p-0 sm:max-w-2xl lg:max-w-3xl"
      >
        <DialogTitle className="sr-only">{label}</DialogTitle>
        <DialogDescription className="sr-only">{t('quickActions.description')}</DialogDescription>
        <SpotlightPalette onClose={close} />
      </DialogContent>
    </Dialog>
  )
}
