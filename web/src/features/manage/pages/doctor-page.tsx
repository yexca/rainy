import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CircleCheck,
  Copy,
  DiscAlbum,
  FileQuestion,
  ImageOff,
  ImagePlus,
  Languages,
  Link2,
  MoreHorizontal,
  RefreshCw,
  Stethoscope,
  Tags,
  Trash2,
  type LucideIcon,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CoverArt } from '@/components/cover-art'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { PageLoader, Spinner } from '@/components/spinner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { useMascotArt } from '@/hooks/use-mascot-art'
import { MAINTENANCE_SECTION } from '@/layouts/nav'
import { SectionTabs } from '@/layouts/section-tabs'
import { useSectionHeader } from '@/layouts/use-section-header'
import { api } from '@/lib/api/endpoints'
import type { Issue, IssueReport, IssueType, Track } from '@/lib/api/types'
import { toastError } from '@/lib/batch'
import { formatBytes, formatDuration, formatList, formatNumber, formatRelative } from '@/lib/format'
import { albumPath } from '@/lib/paths'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

import { BatchDialogs, type BatchDialogState } from '../components/batch-dialogs'
import { RelinkDialog } from '../components/relink-dialog'
import { issueMessage } from '../lib/issues'
import { invalidateLibrary, manageKeys } from '../queries'

const ISSUE_TYPES: readonly IssueType[] = ['missing_tags', 'no_cover', 'duplicates', 'album_duplicates', 'missing_files', 'encoding']
const ICONS: Record<IssueType, LucideIcon> = {
  missing_tags: Tags,
  no_cover: ImageOff,
  duplicates: Copy,
  album_duplicates: DiscAlbum,
  missing_files: FileQuestion,
  encoding: Languages,
}
const PAGE = 30

export default function DoctorPage() {
  const { t } = useTranslation('manage')
  const header = useSectionHeader(MAINTENANCE_SECTION)
  const [searchParams, setSearchParams] = useSearchParams()
  const typeParam = searchParams.get('type')
  const type = ISSUE_TYPES.includes(typeParam as IssueType) ? (typeParam as IssueType) : null

  const queryClient = useQueryClient()
  // The last check's report: reading it never checks, so it is cheap to refetch on library
  // events. It is read again on every visit, so a check started in another tab or before
  // leaving the page shows as running; while one runs it is polled until the check ends.
  const summary = useQuery({
    queryKey: manageKeys.issuesSummary,
    queryFn: ({ signal }) => api.manage.issues.summary({ signal }),
    refetchOnMount: 'always',
    refetchInterval: (query) => (query.state.data?.running ? 1500 : false),
  })
  const check = useMutation({
    mutationFn: () => api.manage.issues.check(),
    // The check outlives this page: mark it running in the cached report, so the page shows it
    // (and polls) after leaving and coming back, before the summary is read again.
    onMutate: async () => {
      await queryClient.cancelQueries({ queryKey: manageKeys.issuesSummary })
      queryClient.setQueryData<IssueReport>(manageKeys.issuesSummary, (old) => ({
        checkedAt: old?.checkedAt ?? null,
        counts: old?.counts ?? null,
        running: true,
      }))
    },
    onSuccess: (report) => queryClient.setQueryData(manageKeys.issuesSummary, report),
    onError: (error) => {
      toastError(error)
      void summary.refetch()
    },
  })
  const report = summary.data
  // A newer check (from here, another tab or another manager) replaces every list.
  const checkedAt = report?.checkedAt
  const listedCheck = useRef(checkedAt)
  useEffect(() => {
    const previous = listedCheck.current
    listedCheck.current = checkedAt
    if (typeof previous === 'number' && checkedAt !== previous) {
      void queryClient.invalidateQueries({ queryKey: manageKeys.issueLists })
    }
  }, [checkedAt, queryClient])
  const counts = report?.counts ?? null
  const checking = check.isPending || report?.running === true
  // A list of issues is only there after a check; before the first one the page offers it.
  const awaitingFirst = report !== undefined && counts === null

  const select = (next: IssueType) =>
    setSearchParams(
      (prev) => {
        const sp = new URLSearchParams(prev)
        sp.set('type', next)
        return sp
      },
      { replace: true },
    )

  const totalIssues = counts ? ISSUE_TYPES.reduce((n, k) => n + (counts[k] ?? 0), 0) : 0
  const countOf = (k: IssueType) => counts?.[k] ?? 0
  // While loading every check is a card; afterwards only checks with issues stay cards and the
  // healthy ones shrink to a row of chips.
  const flagged = counts ? ISSUE_TYPES.filter((k) => countOf(k) > 0) : ISSUE_TYPES
  const healthy = counts ? ISSUE_TYPES.filter((k) => countOf(k) === 0) : []
  // Without an explicit choice the first check with issues is open.
  const active = counts ? (type ?? flagged[0] ?? null) : null

  let subtitle: string | undefined
  if (counts && report?.checkedAt) {
    const found = totalIssues === 0 ? t('doctor.healthy') : t('doctor.issueCount', { count: totalIssues })
    subtitle = `${found} · ${t('doctor.checkedAt', { time: formatRelative(report.checkedAt) })}`
  }

  return (
    <Page centered>
      <PageHeader
        {...header}
        subtitle={subtitle}
        actions={
          awaitingFirst && !checking ? null : (
            <Button variant="outline" onClick={() => check.mutate()} disabled={checking || summary.isPending}>
              <RefreshCw className={cn(checking && 'animate-spin')} />
              {t('common:actions.refresh')}
            </Button>
          )
        }
      >
        <SectionTabs section={MAINTENANCE_SECTION} />
      </PageHeader>

      {summary.isError ? (
        <ErrorState error={summary.error} onRetry={() => void summary.refetch()} />
      ) : awaitingFirst ? (
        checking ? (
          <EmptyState art="scanning" icon={Stethoscope} title={t('doctor.checking')} action={<Spinner />} />
        ) : (
          <EmptyState
            icon={Stethoscope}
            title={t('doctor.notChecked')}
            action={
              <Button onClick={() => check.mutate()}>
                <Stethoscope />
                {t('doctor.check')}
              </Button>
            }
          />
        )
      ) : (
        <div className="grid gap-8">
          {flagged.length > 0 || healthy.length > 0 ? (
            <div className="grid gap-3">
              {flagged.length > 0 ? (
                <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,10rem),1fr))] gap-3">
                  {flagged.map((k) => {
                    const Icon = ICONS[k]
                    const pressed = active === k
                    return (
                      <button
                        key={k}
                        type="button"
                        onClick={() => select(k)}
                        aria-pressed={pressed}
                        className={cn(
                          'flex flex-col gap-3 rounded-xl border p-4 text-left transition-[background-color,border-color,transform] hover:bg-accent/40 active:scale-[0.98]',
                          pressed && 'border-primary/60 bg-primary/5 ring-1 ring-primary/30',
                        )}
                      >
                        <span className="flex items-center justify-between">
                          <span className="grid size-9 place-items-center rounded-lg bg-amber-500/12 text-amber-600 dark:text-amber-400">
                            <Icon className="size-[18px]" strokeWidth={1.75} />
                          </span>
                          {summary.isPending ? (
                            <Skeleton className="h-7 w-10" />
                          ) : (
                            <span className="tnum text-2xl font-semibold tracking-tight">{formatNumber(countOf(k))}</span>
                          )}
                        </span>
                        <span className="text-sm font-medium">{t(`doctor.types.${k}.title`)}</span>
                      </button>
                    )
                  })}
                </div>
              ) : null}
              {healthy.length > 0 ? (
                <ul className="flex flex-wrap gap-2">
                  {healthy.map((k) => (
                    <li
                      key={k}
                      className={cn(
                        'inline-flex h-7 items-center gap-1.5 rounded-full bg-emerald-500/10 pr-3 pl-2 text-xs font-medium text-emerald-700 dark:text-emerald-400',
                        active === k && 'ring-1 ring-emerald-500/40',
                      )}
                    >
                      <CircleCheck className="size-3.5" strokeWidth={2} aria-hidden />
                      {t(`doctor.types.${k}.title`)}
                    </li>
                  ))}
                </ul>
              ) : null}
            </div>
          ) : null}

          {active ? (
            <IssueList key={active} type={active} count={countOf(active)} />
          ) : counts && totalIssues === 0 ? (
            <HealthyState />
          ) : null}
        </div>
      )}
    </Page>
  )
}

function HealthyState() {
  const { t } = useTranslation('manage')
  const showArt = useMascotArt()
  return <EmptyState icon={CircleCheck} art="happy" size={showArt ? 'default' : 'compact'} title={t('doctor.none')} />
}

function IssueList({ type, count }: { type: IssueType; count: number }) {
  const { t } = useTranslation('manage')
  const showArt = useMascotArt()
  const queryClient = useQueryClient()
  const openTagEditor = useUI((s) => s.openTagEditor)
  const [dialog, setDialog] = useState<BatchDialogState | null>(null)
  const [purgeAll, setPurgeAll] = useState(false)
  const [purgeIds, setPurgeIds] = useState<string[] | null>(null)
  const [relinking, setRelinking] = useState<Track | null>(null)

  const issues = useInfiniteQuery({
    queryKey: manageKeys.issues(type),
    queryFn: async ({ pageParam, signal }) => {
      const page = await api.manage.issues.list({ type, offset: pageParam, limit: PAGE }, { signal })
      // Listing drops issues fixed since the check; keep this check's card count in step.
      queryClient.setQueryData<IssueReport>(manageKeys.issuesSummary, (prev) =>
        prev?.counts && prev.counts[type] !== page.total ? { ...prev, counts: { ...prev.counts, [type]: page.total } } : prev,
      )
      return page
    },
    initialPageParam: 0,
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.items.length, 0)
      return loaded < last.total && last.items.length > 0 ? loaded : undefined
    },
  })

  const purge = useMutation({
    mutationFn: (trackIds?: string[]) => api.manage.missing.purge(trackIds),
    onSuccess: (res) => {
      toast.success(t('doctor.purged', { count: res.purged }))
      void invalidateLibrary(queryClient)
    },
    onError: toastError,
  })

  const all = issues.data?.pages.flatMap((p) => p.items) ?? []
  const allTrackIds = [...new Set(all.flatMap((i) => i.tracks.map((tr) => tr.id)))]
  const Icon = ICONS[type]

  let bulk = null
  if (all.length > 0) {
    if (type === 'missing_files') {
      bulk = (
        <Button variant="destructive" onClick={() => setPurgeAll(true)}>
          <Trash2 />
          {t('doctor.purgeAll')}
        </Button>
      )
    } else if (type === 'encoding') {
      bulk = (
        // Empty track ids = every flagged track, including pages not loaded yet.
        <Button onClick={() => setDialog({ kind: 'encoding', trackIds: [] })}>
          <Languages />
          {t('doctor.fixAll')}
        </Button>
      )
    } else if (type === 'no_cover') {
      bulk = (
        <Button variant="outline" onClick={() => setDialog({ kind: 'cover', trackIds: allTrackIds })}>
          <ImageOff />
          {t('doctor.coverShown', { count: allTrackIds.length })}
        </Button>
      )
    } else if (type === 'missing_tags') {
      bulk = (
        <Button variant="outline" onClick={() => openTagEditor(allTrackIds)}>
          <Tags />
          {t('doctor.editShown', { count: allTrackIds.length })}
        </Button>
      )
    }
  }

  return (
    <section className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-xl font-semibold tracking-tight">{t(`doctor.types.${type}.title`)}</h2>
          <p className="text-sm text-muted-foreground">{t(`doctor.types.${type}.help`)}</p>
        </div>
        {bulk}
      </div>

      {issues.isPending ? (
        <PageLoader className="min-h-40" />
      ) : issues.isError ? (
        <ErrorState error={issues.error} onRetry={() => void issues.refetch()} size="compact" />
      ) : all.length === 0 ? (
        <EmptyState icon={CircleCheck} art="happy" size={showArt ? 'default' : 'compact'} title={t('doctor.none')} />
      ) : (
        <>
          <ul className="grid gap-3">
            {all.map((issue) => (
              <IssueCard
                key={issue.key}
                issue={issue}
                icon={Icon}
                onEdit={(ids) => openTagEditor(ids)}
                onDialog={setDialog}
                onPurge={setPurgeIds}
                onRelink={setRelinking}
                purging={purge.isPending}
              />
            ))}
          </ul>
          {issues.hasNextPage ? (
            <Button variant="outline" className="justify-self-center" onClick={() => void issues.fetchNextPage()} disabled={issues.isFetchingNextPage}>
              {issues.isFetchingNextPage ? <Spinner size="sm" /> : null}
              {t('doctor.loadMore', { count: Math.max(0, count - all.length) })}
            </Button>
          ) : null}
        </>
      )}

      <BatchDialogs dialog={dialog} onClose={() => setDialog(null)} />
      <RelinkDialog track={relinking} onOpenChange={(open) => (open ? undefined : setRelinking(null))} />
      <ConfirmDialog
        open={purgeAll}
        onOpenChange={setPurgeAll}
        title={t('doctor.purgeAllTitle')}
        description={t('doctor.purgeAllDescription', { count })}
        confirmLabel={t('doctor.purgeAll')}
        destructive
        onConfirm={() => purge.mutateAsync(undefined)}
      />
      <ConfirmDialog
        open={purgeIds !== null}
        onOpenChange={(open) => (open ? undefined : setPurgeIds(null))}
        title={t('doctor.purgeTitle', { count: purgeIds?.length ?? 0 })}
        description={t('doctor.purgeAllDescription', { count: purgeIds?.length ?? 0 })}
        confirmLabel={t('doctor.purge')}
        destructive
        onConfirm={() => purge.mutateAsync(purgeIds ?? [])}
      />
    </section>
  )
}

interface CardAction {
  icon: LucideIcon
  label: string
  run: () => void
  destructive?: boolean
  disabled?: boolean
}

interface IssueCardProps {
  issue: Issue
  icon: LucideIcon
  onEdit: (ids: string[]) => void
  onDialog: (dialog: BatchDialogState) => void
  onPurge: (ids: string[]) => void
  onRelink: (track: Track) => void
  purging: boolean
}

function IssueCard({ issue, icon: Icon, onEdit, onDialog, onPurge, onRelink, purging }: IssueCardProps) {
  const { t } = useTranslation('manage')
  const ids = issue.tracks.map((tr) => tr.id)
  const { key, values, fields } = issueMessage(issue)
  const message = t(`doctor.message.${key}`, {
    ...values,
    ...(fields ? { fields: formatList(fields.map((f) => ('id' in f ? t(`fields.${f.id}`) : f.key))) } : {}),
  })
  const edit = { icon: Tags, label: t('actions.editTags'), run: () => onEdit(ids) }
  // One labelled fix per card; whatever else applies goes under More.
  const primary: CardAction =
    issue.type === 'missing_files'
      ? { icon: Link2, label: t('relink.action'), run: () => onRelink(issue.tracks[0]) }
      : issue.type === 'encoding'
        ? { icon: Languages, label: t('actions.fixEncoding'), run: () => onDialog({ kind: 'encoding', trackIds: ids }) }
        : issue.type === 'no_cover'
          ? { icon: ImagePlus, label: t('actions.cover'), run: () => onDialog({ kind: 'cover', trackIds: ids }) }
          : edit
  const more: CardAction[] =
    issue.type === 'missing_files'
      ? [{ icon: Trash2, label: t('doctor.purge'), run: () => onPurge(ids), destructive: true, disabled: purging }]
      : primary === edit
        ? []
        : [edit]
  return (
    <li className="overflow-hidden rounded-xl border">
      <div className="flex flex-wrap items-start gap-x-3 gap-y-2 p-3 sm:flex-nowrap sm:p-4">
        {issue.album ? (
          <CoverArt coverArt={issue.album.coverArt} size={44} />
        ) : (
          <span className="grid size-11 shrink-0 place-items-center rounded-md bg-muted text-muted-foreground">
            <Icon className="size-5" strokeWidth={1.75} />
          </span>
        )}
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium">
            {issue.album ? (
              <Link to={albumPath(issue.album)} className="hover:underline">
                {issue.album.name}
              </Link>
            ) : (
              message
            )}
          </p>
          <p className="text-xs text-muted-foreground">{issue.album ? message : t('common:count.tracks', { count: issue.tracks.length })}</p>
          {issue.hasUserData ? (
            <Badge variant="secondary" className="mt-1.5">
              {t('doctor.hasUserData')}
            </Badge>
          ) : null}
        </div>
        {/* Phones: the actions get their own line under the text (past the 44 px cover), labels kept. */}
        <div className="flex shrink-0 items-center gap-1 max-sm:w-full max-sm:pl-14">
          <Button variant="outline" size="sm" className="max-sm:h-10" onClick={primary.run}>
            <primary.icon />
            {primary.label}
          </Button>
          {more.length > 0 ? (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="size-8 text-muted-foreground max-sm:size-10"
                  aria-label={t('common:actions.more')}
                  title={t('common:actions.more')}
                >
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="min-w-44 rounded-xl">
                {more.map((action) => (
                  <DropdownMenuItem
                    key={action.label}
                    variant={action.destructive ? 'destructive' : 'default'}
                    disabled={action.disabled}
                    onSelect={action.run}
                  >
                    <action.icon />
                    {action.label}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}
        </div>
      </div>
      <ul className="border-t bg-muted/30">
        {issue.tracks.slice(0, 20).map((track) => (
          <IssueTrack
            key={track.id}
            track={track}
            showDelete={issue.type === 'duplicates' || issue.type === 'album_duplicates'}
            showNumber={issue.type === 'album_duplicates'}
            onDelete={() => onDialog({ kind: 'delete', trackIds: [track.id] })}
            onEdit={() => onEdit([track.id])}
          />
        ))}
        {issue.tracks.length > 20 ? (
          <li className="px-4 py-2 text-xs text-muted-foreground">{t('doctor.moreTracks', { count: issue.tracks.length - 20 })}</li>
        ) : null}
      </ul>
    </li>
  )
}

interface IssueTrackProps {
  track: Track
  showDelete: boolean
  showNumber?: boolean
  onDelete: () => void
  onEdit: () => void
}

function IssueTrack({ track, showDelete, showNumber, onDelete, onEdit }: IssueTrackProps) {
  const { t } = useTranslation('manage')
  return (
    <li className="flex items-center gap-3 border-b px-3 py-2 last:border-b-0 sm:px-4">
      {showNumber ? (
        <span className="tnum w-8 shrink-0 text-right text-xs text-muted-foreground">
          {track.trackNumber > 0 ? (track.discNumber > 0 ? `${track.discNumber}-${track.trackNumber}` : track.trackNumber) : '–'}
        </span>
      ) : null}
      <button type="button" onClick={onEdit} className="grid min-w-0 flex-1 text-left" disabled={track.missing}>
        <span className="truncate text-[13px]">
          {track.title}
          {track.artist ? <span className="text-muted-foreground"> — {track.artist}</span> : null}
        </span>
        <span className="truncate font-mono text-[11px] text-muted-foreground" title={track.path}>
          {track.path}
        </span>
      </button>
      <span className="tnum hidden shrink-0 text-right text-xs text-muted-foreground sm:block">
        {track.suffix.toUpperCase()} · {formatDuration(track.duration)} · {formatBytes(track.size)}
      </span>
      {showDelete ? (
        <Button variant="ghost" size="icon-sm" className="text-muted-foreground hover:text-destructive" aria-label={t('actions.delete')} onClick={onDelete}>
          <Trash2 />
        </Button>
      ) : null}
    </li>
  )
}
