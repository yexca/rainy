import { useQuery } from '@tanstack/react-query'
import { Search, SearchX } from 'lucide-react'
import { useEffect, useState, type MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { RecentChipRemove, recentChipClass } from '@/components/recent-search-chip'
import { Button } from '@/components/ui/button'
import { usePlayer } from '@/features/player/store'
import { useIsMobile } from '@/hooks/use-media-query'
import type { Track } from '@/lib/api/types'
import { addRecentSearch, clearRecentSearches, removeRecentSearch, useRecentSearches } from '@/lib/recent-searches'
import { cn } from '@/lib/utils'

import { AlbumCard } from '../components/album-card'
import { ArtistCard } from '../components/artist-card'
import { HorizontalShelf } from '../components/horizontal-shelf'
import { SearchField } from '../components/search-field'
import { SectionHeader } from '../components/section-header'
import { TrackList, TrackListSkeleton } from '../components/track-list'
import { searchQuery } from '../lib/queries'

const DEBOUNCE_MS = 250
const SONGS_COLLAPSED = 8

export default function SearchPage() {
  const { t } = useTranslation('library')
  const isMobile = useIsMobile()
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const [input, setInput] = useState(q)
  // URL → field (back / forward, links). Updates we make ourselves set `syncedQ` first.
  const [syncedQ, setSyncedQ] = useState(q)
  if (q !== syncedQ) {
    setSyncedQ(q)
    setInput(q)
  }

  useEffect(() => {
    const next = input.trim()
    if (next === q.trim()) return
    const timer = window.setTimeout(() => {
      setSyncedQ(next)
      setParams(next ? { q: next } : {}, { replace: true })
    }, DEBOUNCE_MS)
    return () => window.clearTimeout(timer)
  }, [input, q, setParams])

  const term = q.trim()
  const results = useQuery(searchQuery({ q: term, artists: 12, albums: 18, tracks: 50 }))
  const data = term ? results.data : undefined
  const stale = results.isPlaceholderData

  const remember = () => addRecentSearch(term)
  // Clicking anything in the results (open, play, menus) remembers the search.
  const onResultsClick = (event: MouseEvent) => {
    if ((event.target as HTMLElement).closest('a,button')) remember()
  }

  const setQuery = (value: string) => {
    setInput(value)
    setSyncedQ(value.trim())
    setParams(value.trim() ? { q: value.trim() } : {}, { replace: true })
  }

  return (
    <Page>
      <PageHeader title={t('common:nav.search')} back>
        <SearchField
          value={input}
          onChange={setInput}
          onSubmit={(value) => {
            setQuery(value)
            addRecentSearch(value)
          }}
          onCancel={() => setQuery('')}
          placeholder={t('search.placeholder')}
          autoFocus={!isMobile && !q}
          className="mb-5 max-w-2xl md:mb-6"
        />
      </PageHeader>

      {!term ? (
        <SearchIdle onPick={(value) => setQuery(value)} />
      ) : results.isPending ? (
        <TrackListSkeleton rows={8} />
      ) : results.isError && !data ? (
        <ErrorState error={results.error} onRetry={() => void results.refetch()} retrying={results.isFetching} />
      ) : data && data.artists.length + data.albums.length + data.tracks.length === 0 ? (
        <EmptyState
          icon={SearchX}
          art="lost"
          title={t('search.noResultsTitle', { query: term })}
          description={t('search.noResultsDescription')}
        />
      ) : data ? (
        <div
          onClickCapture={onResultsClick}
          className={cn('transition-opacity duration-150', stale && 'opacity-60')}
          aria-busy={stale}
        >
          {data.artists.length > 0 ? (
            <HorizontalShelf title={t('search.artists')} itemSize="sm">
              {data.artists.map((artist) => (
                <ArtistCard key={artist.id} artist={artist} />
              ))}
            </HorizontalShelf>
          ) : null}
          {data.tracks.length > 0 ? <SongResults key={term} tracks={data.tracks} /> : null}
          {data.albums.length > 0 ? (
            <HorizontalShelf title={t('search.albums')}>
              {data.albums.map((album) => (
                <AlbumCard key={album.id} album={album} subtitle="artistYear" />
              ))}
            </HorizontalShelf>
          ) : null}
        </div>
      ) : null}
    </Page>
  )
}

function SongResults({ tracks }: { tracks: Track[] }) {
  const { t } = useTranslation('library')
  const [expanded, setExpanded] = useState(false)
  const shown = expanded ? tracks : tracks.slice(0, SONGS_COLLAPSED)
  return (
    <section className="mt-8 first:mt-2 md:mt-10">
      <SectionHeader
        title={t('search.songs')}
        actions={
          tracks.length > SONGS_COLLAPSED ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setExpanded((v) => !v)}
              className="text-primary hover:bg-primary/10 hover:text-primary"
            >
              {expanded ? t('actions.showLess') : t('actions.showAll', { count: tracks.length })}
            </Button>
          ) : null
        }
      />
      {/* The queue is every matching song, not only the visible ones. */}
      <TrackList
        tracks={shown}
        showHeader={false}
        onPlay={(index) => usePlayer.getState().playTracks(tracks, index)}
      />
    </section>
  )
}

function SearchIdle({ onPick }: { onPick: (value: string) => void }) {
  const { t } = useTranslation('library')
  const recent = useRecentSearches()

  if (recent.length === 0) {
    return <EmptyState icon={Search} size="compact" title={t('search.idleTitle')} description={t('search.idleHint')} />
  }

  return (
    <section className="mb-8">
      <SectionHeader
        title={t('search.recent')}
        actions={
          <Button
            variant="ghost"
            size="sm"
            onClick={clearRecentSearches}
            className="text-primary hover:bg-primary/10 hover:text-primary"
          >
            {t('common:actions.clear')}
          </Button>
        }
      />
      <ul className="flex flex-wrap gap-2 pt-1">
        {recent.map((term) => (
          <li key={term} className={cn(recentChipClass, 'pointer-fine:hover:bg-accent')}>
            {/* The pick button's overlay makes the whole chip clickable; remove sits above it. */}
            <button
              type="button"
              onClick={() => onPick(term)}
              className="min-w-0 truncate outline-none after:absolute after:inset-0 after:rounded-full focus-visible:after:ring-2 focus-visible:after:ring-ring/50"
            >
              {term}
            </button>
            <RecentChipRemove label={t('search.removeRecent', { term })} onRemove={() => removeRecentSearch(term)} />
          </li>
        ))}
      </ul>
    </section>
  )
}
