import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { ChevronRight, MicVocal, Users } from 'lucide-react'
import { useCallback, useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'

import { CoverArt } from '@/components/cover-art'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useIsMobile } from '@/hooks/use-media-query'
import { usePageVirtualizer } from '@/hooks/use-page-virtualizer'
import type { ArtistIndexParams, ArtistSort, SortOrder } from '@/lib/api/endpoints'
import type { Artist } from '@/lib/api/types'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { ArtistCard, ArtistCardSkeleton } from '../components/artist-card'
import { CardGrid } from '../components/card-grid'
import { Hairline } from '../components/hairline'
import { IndexRail } from '../components/index-rail'
import { FilterChip, ListFilter, ListToolbar, SortMenu, type SortOption } from '../components/list-toolbar'
import { artistRange, buildArtistRows, indexSections, type ArtistSection } from '../lib/artist-rows'
import { ARTIST_CAPTION_HEIGHT } from '../lib/layout'
import { artistIndexQuery, artistsInfiniteQuery, useFlattenedPages } from '../lib/queries'
import { useArtistPages } from '../lib/use-artist-pages'
import { useElementGeometry } from '../lib/use-element-geometry'

const SORTS: readonly ArtistSort[] = ['name', 'albumCount', 'songCount', 'recent', 'frequent', 'played']
const DEFAULT_ORDER: Partial<Record<ArtistSort, SortOrder>> = {
  albumCount: 'desc',
  songCount: 'desc',
  recent: 'desc',
  frequent: 'desc',
  played: 'desc',
}
const LETTERS = ['#', ...'ABCDEFGHIJKLMNOPQRSTUVWXYZ'] as const
/**
 * Desktop grids only split into letter sections (with the A–Z rail) for larger libraries: with
 * a handful of artists, one-card rows under every letter look broken.
 */
const GROUP_MIN_DESKTOP = 24
/** Space kept above a jumped-to section (sticky nav bar + breathing room; plus the app header from tablets up). */
const JUMP_PADDING = 64
const JUMP_PADDING_HEADER = 112
/** Other sorts load their next page once the visible artists come this close to the loaded end. */
const LOAD_AHEAD = 40

function isArtistSort(value: string | null): value is ArtistSort {
  return !!value && (SORTS as readonly string[]).includes(value)
}

export default function ArtistsPage() {
  const { t } = useTranslation('library')
  const isMobile = useIsMobile()
  const [params, setParams] = useSearchParams()
  const sortParam = params.get('sort')
  const sort: ArtistSort = isArtistSort(sortParam) ? sortParam : 'name'
  const orderParam = params.get('order')
  const order: SortOrder = orderParam === 'asc' || orderParam === 'desc' ? orderParam : (DEFAULT_ORDER[sort] ?? 'asc')
  const all = params.get('all') === '1'
  const text = params.get('q')?.trim() ?? ''

  const update = useCallback(
    (patch: Record<string, string | null>) => {
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          for (const [key, value] of Object.entries(patch)) {
            if (value === null) next.delete(key)
            else next.set(key, value)
          }
          return next
        },
        { replace: true },
      )
    },
    [setParams],
  )

  const setText = useCallback((value: string) => update({ q: value || null }), [update])

  // Sorted by name, the server's A–Z index lays out every letter and only the pages around the
  // visible rows load; other sorts, and any sort with filter text (a short list without letter
  // sections), load page after page as the list nears its end.
  const byName = sort === 'name' && !text
  const filters = useMemo<ArtistIndexParams>(() => ({ order, all: all || undefined }), [order, all])
  const indexQuery = useQuery({ ...artistIndexQuery(filters), enabled: byName })
  const letters = indexQuery.data
  const indexTotal = useMemo(() => letters?.reduce((n, l) => n + l.count, 0), [letters])
  const namePages = useArtistPages(filters, indexTotal, byName)

  const listQuery = useInfiniteQuery({
    ...artistsInfiniteQuery({ sort, order, all: all || undefined, q: text || undefined }),
    enabled: !byName,
  })
  // While a new filter text loads, the previous results stay on screen (dimmed).
  const stale = listQuery.isPlaceholderData
  const { items, total: listTotal } = useFlattenedPages(listQuery.data, listQuery.hasNextPage)
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = listQuery
  const loadNear = useCallback(
    (_from: number, to: number) => {
      if (to >= items.length - LOAD_AHEAD && hasNextPage && !isFetchingNextPage && !stale) void fetchNextPage()
    },
    [items.length, hasNextPage, isFetchingNextPage, fetchNextPage, stale],
  )
  const itemAt = useCallback((index: number) => items[index], [items])

  const query = byName ? indexQuery : listQuery
  const total = byName ? (indexTotal ?? 0) : listTotal
  const grouped = byName && (isMobile || total >= GROUP_MIN_DESKTOP)
  const sections = useMemo<ArtistSection[]>(() => {
    if (byName) return indexSections(letters ?? [], grouped)
    return items.length > 0 ? [{ letter: null, start: 0, count: items.length }] : []
  }, [byName, letters, grouped, items.length])

  const sortOptions = useMemo<SortOption<ArtistSort>[]>(
    () => SORTS.map((value) => ({ value, label: t(`sort.artist.${value}`) })),
    [t],
  )

  return (
    <Page>
      <PageHeader
        title={t('common:nav.artists')}
        back={isMobile}
        subtitle={query.data ? t('artists.count', { count: total, formatted: formatNumber(total) }) : undefined}
      />
      <ListToolbar filter={<ListFilter value={text} onChange={setText} label={t('filter.artists')} />}>
        <SortMenu
          options={sortOptions}
          value={sort}
          onChange={(value) => update({ sort: value === 'name' ? null : value, order: null })}
          order={order}
          onOrderChange={(value) => update({ order: value })}
        />
        <FilterChip
          active={all}
          onToggle={() => update({ all: all ? null : '1' })}
          icon={<Users className="size-3.5" strokeWidth={1.75} aria-hidden />}
        >
          {t('artists.includeTrackArtists')}
        </FilterChip>
      </ListToolbar>

      {query.isPending ? (
        isMobile ? (
          <div aria-hidden>
            {Array.from({ length: 10 }, (_, i) => (
              <div key={i} className="h-[60px]">
                <ArtistRowSkeleton />
              </div>
            ))}
          </div>
        ) : (
          <CardGrid density="artists">
            {Array.from({ length: 12 }, (_, i) => (
              <ArtistCardSkeleton key={i} />
            ))}
          </CardGrid>
        )
      ) : query.isError && sections.length === 0 ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} retrying={query.isFetching} />
      ) : sections.length === 0 ? (
        text ? (
          <EmptyState
            icon={MicVocal}
            art="empty"
            title={t('artists.emptyFilteredTitle')}
            description={t('artists.emptyFilteredDescription')}
            action={
              <Button variant="outline" onClick={() => update({ q: null })}>
                {t('filter.reset')}
              </Button>
            }
          />
        ) : (
          <EmptyState icon={MicVocal} art="empty" title={t('artists.emptyTitle')} description={t('artists.emptyDescription')} />
        )
      ) : (
        <ArtistsList
          sections={sections}
          artistAt={byName ? namePages.artistAt : itemAt}
          grouped={grouped}
          mobile={isMobile}
          onVisible={byName ? namePages.setVisible : loadNear}
          className={cn('transition-opacity', stale && 'opacity-60')}
        />
      )}
    </Page>
  )
}

function ArtistsList({
  sections,
  artistAt,
  grouped,
  mobile,
  onVisible,
  className,
}: {
  sections: readonly ArtistSection[]
  /** The artist at a list index; `undefined` draws a placeholder until its page arrives. */
  artistAt: (index: number) => Artist | undefined
  grouped: boolean
  mobile: boolean
  /** Called with the list indexes of the first and last artists in (or near) view. */
  onVisible: (from: number, to: number) => void
  className?: string
}) {
  const [ref, geometry] = useElementGeometry<HTMLDivElement>()
  const gap = 24
  const minWidth = 150
  const width = geometry.width || 900
  const columns = mobile ? 1 : Math.max(2, Math.floor((width + gap) / (minWidth + gap)))
  const cardWidth = mobile ? 0 : (width - gap * (columns - 1)) / columns
  const cardRowHeight = Math.round(cardWidth + ARTIST_CAPTION_HEIGHT + 28)
  const headerHeight = mobile ? 32 : 52
  const itemHeight = 60

  const { rows, letterRows } = useMemo(() => buildArtistRows(sections, columns, mobile), [sections, columns, mobile])
  const total = sections.reduce((n, s) => n + s.count, 0)

  const virtualizer = usePageVirtualizer({
    count: rows.length,
    estimateSize: (i) => {
      const row = rows[i]
      if (row?.type === 'header') return headerHeight
      if (row?.type === 'cards') return cardRowHeight
      return itemHeight
    },
    overscan: mobile ? 12 : 3,
    scrollMargin: geometry.top,
    scrollPaddingStart: mobile ? JUMP_PADDING : JUMP_PADDING_HEADER,
  })
  const virtualItems = virtualizer.getVirtualItems()
  const firstRow = virtualItems.length > 0 ? virtualItems[0].index : -1
  const lastRow = virtualItems.length > 0 ? virtualItems[virtualItems.length - 1].index : -1

  useEffect(() => {
    const range = artistRange(rows, firstRow, lastRow)
    if (range) onVisible(range[0], range[1])
  }, [rows, firstRow, lastRow, onVisible])

  useEffect(() => {
    virtualizer.measure()
  }, [virtualizer, cardRowHeight, columns, mobile])

  // Every letter has its rows from the index, so a jump lands on rows whose page then loads.
  const jump = (letter: string) => {
    const index = letterRows.get(letter)
    if (index !== undefined) virtualizer.scrollToIndex(index, { align: 'start' })
  }

  const showRail = grouped && letterRows.size > 1 && total > 20

  return (
    <div className={cn('relative', showRail && 'pr-5 md:pr-8', className)}>
      <div ref={ref} className="relative w-full" style={{ height: virtualizer.getTotalSize() }}>
        {virtualItems.map((item) => {
          const row = rows[item.index]
          if (!row) return null
          const style = { height: item.size, transform: `translateY(${item.start - virtualizer.options.scrollMargin}px)` }
          if (row.type === 'header') {
            return (
              <div
                key={item.key}
                className={cn(
                  'absolute inset-x-0 top-0 flex items-end',
                  mobile ? 'pb-1 text-[15px] font-semibold text-muted-foreground' : 'pb-3 text-xl font-semibold',
                )}
                style={style}
                id={`artists-${row.letter}`}
              >
                {row.letter}
              </div>
            )
          }
          if (row.type === 'cards') {
            return (
              <div
                key={item.key}
                className="absolute inset-x-0 top-0 grid"
                style={{
                  ...style,
                  height: item.size - 28,
                  gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`,
                  columnGap: gap,
                }}
              >
                {Array.from({ length: row.end - row.start }, (_, i) => {
                  const artist = artistAt(row.start + i)
                  return artist ? (
                    <ArtistCard key={artist.id} artist={artist} sizeHint={cardWidth} />
                  ) : (
                    <ArtistCardSkeleton key={`s:${row.start + i}`} />
                  )
                })}
              </div>
            )
          }
          const artist = artistAt(row.index)
          return (
            <div key={item.key} className="absolute inset-x-0 top-0" style={style}>
              {artist ? <ArtistRow artist={artist} last={row.last} /> : <ArtistRowSkeleton />}
            </div>
          )
        })}
      </div>
      {showRail ? (
        <IndexRail
          letters={LETTERS}
          available={new Set(letterRows.keys())}
          onJump={jump}
          className="fixed top-1/2 right-[calc(var(--safe-right)+2px)] z-20 -translate-y-1/2 md:right-[calc(var(--safe-right)+10px)]"
        />
      ) : null}
    </div>
  )
}

function ArtistRowSkeleton() {
  return (
    <div className="flex h-full items-center gap-3" aria-hidden>
      <Skeleton className="size-11 rounded-full" />
      <Skeleton className="h-4 w-1/2" />
    </div>
  )
}

function ArtistRow({ artist, last }: { artist: Artist; last: boolean }) {
  const { t } = useTranslation()
  return (
    <Link
      to={`/artists/${artist.id}`}
      className="relative flex h-full items-center gap-3 transition-colors outline-none active:bg-accent/70"
    >
      <CoverArt coverArt={artist.coverArt} size={44} shape="circle" icon={MicVocal} />
      <span className="min-w-0 flex-1">
        <span className="block truncate text-[17px] leading-snug">{artist.name}</span>
        <span className="block truncate text-[13px] text-muted-foreground">
          {artist.albumCount > 0
            ? t('common:count.albums', { count: artist.albumCount })
            : t('common:count.songs', { count: artist.songCount })}
        </span>
      </span>
      <ChevronRight className="size-4 shrink-0 text-muted-foreground/60" aria-hidden />
      {last ? null : <Hairline inset="56px" />}
    </Link>
  )
}
