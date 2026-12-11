import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CaseSensitive, Copy, Eraser, FileText, Globe, ListOrdered, Lock, Replace, TriangleAlert, Wand2 } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type ComponentProps, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { Spinner } from '@/components/spinner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Progress } from '@/components/ui/progress'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { api } from '@/lib/api/endpoints'
import type { BatchResult, ItemError, TrackTags } from '@/lib/api/types'
import { isReadonlyMessage, toastError } from '@/lib/batch'
import { queryKeys } from '@/lib/query-keys'
import { cn } from '@/lib/utils'

import { initialLyricsDraft, lyricsDirtyState, lyricsSaveSteps } from '../lib/lyrics-draft'
import { checkRows, rowsOf, sameSegments, type SegmentRow } from '../lib/segments'
import { HIDDEN_RAW_KEYS, type FieldId } from '../lib/tag-fields'
import { buildTagEdits, keepEdits, reviewTagChanges, setFieldValues, type Edits } from '../lib/tag-state'
import type { FieldValues, ToolId } from '../lib/tag-tools'
import { useTrackTags } from '../lib/use-track-tags'
import { invalidateLibrary } from '../queries'
import { EditorHeader } from './editor-header'
import { LyricsTab } from './lyrics-tab'
import { OnlineDialog, type OnlineApply } from './online-dialog'
import { RawTab } from './raw-tab'
import { SaveBar } from './save-bar'
import { SegmentsTab } from './segments-tab'
import { TagsTab } from './tags-tab'
import { ToolsDialog } from './tools-dialog'
import type { EditorTab, LyricsDraft, PendingCover } from './types'

const TOOL_ICONS = {
  autoNumber: ListOrdered,
  fromFilename: FileText,
  replace: Replace,
  case: CaseSensitive,
  copy: Copy,
  clear: Eraser,
} as const

export interface TagEditorProps {
  trackIds: readonly string[]
  /** Close immediately (after a successful save or a confirmed discard). */
  onClose: () => void
  /** Close requested by the user (asks to discard when dirty). */
  onRequestClose: () => void
  onDirtyChange: (dirty: boolean) => void
  /** Title element id for the surrounding Sheet/Drawer (a11y). */
  titleId?: string
}

export function TagEditor({ trackIds, onClose, onRequestClose, onDirtyChange }: TagEditorProps) {
  const { t } = useTranslation('manage')
  const queryClient = useQueryClient()
  const { status, items, loaded, total, failures, reload } = useTrackTags(trackIds)
  const [edits, setEdits] = useState<Edits>({})
  const [cover, setCover] = useState<PendingCover | null>(null)
  const [lyricsDraft, setLyricsDraft] = useState<LyricsDraft | null>(null)
  const [selectedTab, setTab] = useState<EditorTab>('tags')
  const [tool, setTool] = useState<ToolId | null>(null)
  const [onlineOpen, setOnlineOpen] = useState(false)
  const [saving, setSaving] = useState(false)
  // Set synchronously, so a second Ctrl+S cannot start another save before `saving` renders.
  const savingRef = useRef(false)
  const [saveErrors, setSaveErrors] = useState<ItemError[]>([])

  const single = items.length === 1 ? items[0] : undefined
  // Lyrics and songs are edited one track at a time; several tracks show Tags and Raw tags only.
  const tab: EditorTab = !single && (selectedTab === 'lyrics' || selectedTab === 'segments') ? 'tags' : selectedTab
  const lyricsInitial = useMemo(() => initialLyricsDraft(single), [single])
  const lyrics = lyricsDraft ?? lyricsInitial
  const lyricsDirty = useMemo(() => lyricsDirtyState(single, lyricsDraft), [single, lyricsDraft])

  // Songs inside the file (its cue sheet), for one track at a time.
  const singleId = single?.track.id ?? ''
  const segmentsQuery = useQuery({
    queryKey: queryKeys.segments(singleId),
    queryFn: ({ signal }) => api.tracks.segments(singleId, { signal }),
    enabled: singleId !== '',
  })
  const [segmentsDraft, setSegmentsDraft] = useState<SegmentRow[] | null>(null)
  const segmentsInitial = useMemo(() => rowsOf(segmentsQuery.data ?? []), [segmentsQuery.data])
  const segmentRows = segmentsDraft ?? segmentsInitial
  const segmentsDirty = !!single && segmentsDraft !== null && !sameSegments(segmentsDraft, segmentsQuery.data ?? [])
  const segmentCheck = useMemo(
    () => checkRows(segmentRows, Math.round((single?.track.duration ?? 0) * 1000)),
    [segmentRows, single?.track.duration],
  )
  const segmentsInvalid = segmentsDirty && segmentCheck.problems.size > 0

  const tagEdits = useMemo(() => buildTagEdits(items, edits), [items, edits])
  const changes = useMemo(() => reviewTagChanges(items, edits, HIDDEN_RAW_KEYS), [items, edits])
  const coverInvalid = cover?.kind === 'set' && !cover.embed && !cover.saveToFolder
  const invalid = coverInvalid || segmentsInvalid
  const dirty = tagEdits.length > 0 || cover !== null || lyricsDirty.any || segmentsDirty
  const fileEdits = cover || lyricsDirty.any || segmentsDirty ? 1 : 0
  const readonlyCount = items.filter((i) => !i.writable).length
  const allReadonly = items.length > 0 && readonlyCount === items.length
  const busy = saving || status === 'loading'
  const canSave = dirty && !busy && !invalid && !allReadonly
  // Files written: every track with a tag diff, plus all of them for a cover, lyrics or songs change;
  // not known here when the cover goes to the whole album.
  const fileCount =
    cover?.scope === 'album' ? null : cover || lyricsDirty.any || segmentsDirty ? items.length : tagEdits.length

  useEffect(() => onDirtyChange(dirty), [dirty, onDirtyChange])

  // Release the cover preview's object URL when it is replaced or the editor unmounts.
  const previewUrl = cover?.kind === 'set' ? cover.previewUrl : null
  useEffect(
    () => () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl)
    },
    [previewUrl],
  )

  const tagsDirty = changes.some((c) => c.field)
  const rawDirty = changes.some((c) => c.key)

  const applyTool = (values: Record<string, FieldValues>) => setEdits((current) => setFieldValues(items, current, values))

  // An online result only fills the draft; it reaches the files through the normal save.
  const applyOnline = ({ values, cover: file, lyrics: text }: OnlineApply) => {
    if (Object.keys(values).length > 0) applyTool(values)
    if (file) {
      setCover({ kind: 'set', file, previewUrl: URL.createObjectURL(file), scope: 'tracks', embed: true, saveToFolder: false })
    }
    if (text !== null && single) setLyricsDraft({ ...lyrics, [lyrics.active]: text })
  }

  const editField = (field: FieldId) => {
    setTab('tags')
    requestAnimationFrame(() => document.getElementById(`tag-field-${field}`)?.focus())
  }

  const revertAll = () => {
    setEdits({})
    setCover(null)
    setLyricsDraft(null)
    setSegmentsDraft(null)
    setSaveErrors([])
  }

  const save = async () => {
    if (!canSave || savingRef.current) return
    savingRef.current = true
    setSaving(true)
    setSaveErrors([])
    const errors: ItemError[] = []
    let failed = false
    let tagsDone = tagEdits.length === 0
    let coverDone = cover === null
    let lyricsDone = !lyricsDirty.any
    let segmentsDone = !segmentsDirty
    const ids = items.map((i) => i.track.id)
    try {
      if (!tagsDone) {
        const result = await api.manage.tags.save(tagEdits)
        errors.push(...(result.errors ?? []))
        tagsDone = true
      }
      if (cover) {
        const albumId = items[0]?.track.albumId
        const target = cover.scope === 'album' && albumId ? { albumId } : { trackIds: ids }
        let result: BatchResult
        if (cover.kind === 'set') {
          result = await api.manage.cover.set({ file: cover.file, ...target, embed: cover.embed, saveToFolder: cover.saveToFolder })
        } else {
          result = await api.manage.cover.remove({ ...target, removeFolderImage: cover.removeFolderImage })
        }
        errors.push(...(result.errors ?? []))
        coverDone = true
      }
      if (lyricsDirty.any && single) {
        for (const step of lyricsSaveSteps(single, lyrics)) {
          await api.manage.setLyrics(single.track.id, step)
        }
        lyricsDone = true
      }
      if (segmentsDirty && single) {
        await api.manage.setSegments(single.track.id, segmentCheck.segments)
        segmentsDone = true
      }
    } catch (error) {
      failed = true
      toastError(error)
    }

    void invalidateLibrary(queryClient)

    if (!failed && errors.length === 0) {
      savingRef.current = false
      setSaving(false)
      toast.success(t('editor.saved', { count: Math.max(tagEdits.length, cover ? ids.length : 0, fileEdits) }))
      onClose()
      return
    }

    // Partial success: refresh the snapshot, keep what still needs saving.
    await reload(ids)
    const failedIds = new Set(errors.map((e) => e.trackId))
    setEdits((current) => (tagsDone ? keepEdits(current, failedIds) : current))
    if (coverDone && errors.length === 0) setCover(null)
    if (lyricsDone) setLyricsDraft(null)
    if (segmentsDone) setSegmentsDraft(null)
    setSaveErrors(errors)
    savingRef.current = false
    setSaving(false)
    if (errors.length > 0) toast.error(t('batch.failed', { count: errors.length, ok: ids.length - failedIds.size }))
  }

  const onKeyDown = (e: KeyboardEvent) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      if (!e.repeat) void save()
    }
  }

  const disabled = saving || allReadonly
  const toolsDisabled = status !== 'ready' || saving || allReadonly

  return (
    <div className="flex h-full min-h-0 flex-col" onKeyDown={onKeyDown}>
      <EditorHeader
        items={items}
        edits={edits}
        trackCount={trackIds.length}
        cover={cover}
        onCoverChange={setCover}
        onFindOnline={() => setOnlineOpen(true)}
        onClose={onRequestClose}
        coverDisabled={toolsDisabled}
      />

      {status === 'loading' ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 px-8">
          <Spinner size="lg" />
          <p className="tnum text-sm text-muted-foreground">{t('editor.loading', { loaded, total })}</p>
          {total > 1 ? <Progress value={(loaded / Math.max(1, total)) * 100} className="h-1 max-w-56" /> : null}
        </div>
      ) : status === 'error' || items.length === 0 ? (
        <div className="flex flex-1 items-center justify-center">
          <ErrorState error={failures[0]?.error} onRetry={() => void reload()} size="compact" />
        </div>
      ) : (
        <Tabs value={tab} onValueChange={(v) => setTab(v as EditorTab)} className="min-h-0 flex-1 gap-0">
          <div className="hairline-b flex items-center gap-2 px-4 pb-3 sm:px-5">
            <TabsList className="scrollbar-none min-w-0 flex-1 justify-start overflow-x-auto sm:flex-none">
              <EditorTabTrigger value="tags" dirty={tagsDirty}>
                {t('tabs.tags')}
              </EditorTabTrigger>
              {single ? (
                <>
                  <EditorTabTrigger value="lyrics" dirty={lyricsDirty.any}>
                    {t('tabs.lyrics')}
                  </EditorTabTrigger>
                  <EditorTabTrigger value="segments" dirty={segmentsDirty}>
                    {t('tabs.segments')}
                  </EditorTabTrigger>
                </>
              ) : null}
              <EditorTabTrigger value="raw" dirty={rawDirty}>
                {t('tabs.raw')}
              </EditorTabTrigger>
            </TabsList>
            <div className="ml-auto flex shrink-0 items-center gap-0.5">
              <IconAction label={t('online.button')} disabled={toolsDisabled} onClick={() => setOnlineOpen(true)}>
                <Globe />
              </IconAction>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <IconAction label={t('tools.menu')} disabled={toolsDisabled}>
                    <Wand2 />
                  </IconAction>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="min-w-56 rounded-xl">
                  <DropdownMenuLabel className="text-xs text-muted-foreground">{t('tools.menuHint')}</DropdownMenuLabel>
                  {(Object.keys(TOOL_ICONS) as ToolId[]).map((id) => {
                    const Icon = TOOL_ICONS[id]
                    return (
                      <DropdownMenuItem key={id} onSelect={() => setTool(id)}>
                        <Icon />
                        {t(`tools.${id}.title`)}
                      </DropdownMenuItem>
                    )
                  })}
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pt-5 sm:px-5">
            <Notices failures={failures.length} readonly={readonlyCount} total={items.length} saveErrors={saveErrors} items={items} />
            <TabsContent value="tags">
              <TagsTab items={items} edits={edits} onEditsChange={setEdits} disabled={disabled} />
            </TabsContent>
            {single ? (
              <>
                <TabsContent value="lyrics">
                  <LyricsTab item={single} draft={lyrics} onDraftChange={setLyricsDraft} disabled={disabled} />
                </TabsContent>
                <TabsContent value="segments">
                  {segmentsQuery.isError ? (
                    <ErrorState error={segmentsQuery.error} size="compact" onRetry={() => void segmentsQuery.refetch()} />
                  ) : segmentsQuery.isPending ? (
                    <div className="grid place-items-center py-10">
                      <Spinner />
                    </div>
                  ) : (
                    <SegmentsTab
                      item={single}
                      rows={segmentRows}
                      problems={segmentsDirty ? segmentCheck.problems : new Map()}
                      onRowsChange={setSegmentsDraft}
                      disabled={disabled}
                    />
                  )}
                </TabsContent>
              </>
            ) : null}
            <TabsContent value="raw">
              <RawTab items={items} edits={edits} onEditsChange={setEdits} onEditField={editField} disabled={disabled} />
            </TabsContent>
          </div>
        </Tabs>
      )}

      <SaveBar
        changes={changes}
        cover={cover}
        lyrics={lyricsDirty}
        segments={segmentsDirty ? segmentCheck.segments.length : null}
        trackCount={items.length || trackIds.length}
        dirty={dirty}
        fileCount={fileCount}
        saving={saving}
        canSave={canSave}
        onSave={() => void save()}
        onRevertAll={revertAll}
      />

      <ToolsDialog tool={tool} items={items} edits={edits} onApply={applyTool} onClose={() => setTool(null)} />
      <OnlineDialog
        open={onlineOpen}
        items={items}
        edits={edits}
        currentLyrics={single ? lyrics[lyrics.active] : ''}
        onApply={applyOnline}
        onClose={() => setOnlineOpen(false)}
      />
    </div>
  )
}

function EditorTabTrigger({ value, dirty, children }: { value: EditorTab; dirty?: boolean; children: string }) {
  return (
    <TabsTrigger value={value} className="flex-none gap-1.5 px-3 max-sm:h-9 max-sm:px-2">
      {children}
      {dirty ? <span className="size-1.5 rounded-full bg-primary" aria-hidden /> : null}
    </TabsTrigger>
  )
}

function IconAction({ label, children, className, ...props }: { label: string; children: ReactNode } & ComponentProps<typeof Button>) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-label={label}
      title={label}
      className={cn('text-muted-foreground hover:text-foreground max-sm:size-11', className)}
      {...props}
    >
      {children}
    </Button>
  )
}

interface NoticesProps {
  failures: number
  readonly: number
  total: number
  saveErrors: ItemError[]
  items: readonly TrackTags[]
}

function Notices({ failures, readonly, total, saveErrors, items }: NoticesProps) {
  const { t } = useTranslation('manage')
  const readonlySave = saveErrors.some((e) => isReadonlyMessage(e.error))
  const names = new Map(items.map((i) => [i.track.id, i.track.path]))
  return (
    <div className={cn('grid gap-3', (failures > 0 || readonly > 0 || saveErrors.length > 0) && 'mb-4')}>
      {readonly > 0 || readonlySave ? (
        <Alert className="border-amber-500/30 bg-amber-500/5">
          <Lock />
          <AlertTitle>{readonly === total ? t('readonly.title') : t('readonly.some', { count: readonly })}</AlertTitle>
          <AlertDescription>{t('readonly.description')}</AlertDescription>
        </Alert>
      ) : null}
      {failures > 0 ? (
        <Alert>
          <TriangleAlert />
          <AlertTitle>{t('editor.loadFailed', { count: failures })}</AlertTitle>
        </Alert>
      ) : null}
      {saveErrors.length > 0 ? (
        <Alert variant="destructive">
          <TriangleAlert />
          <AlertTitle>{t('editor.saveFailed', { count: saveErrors.length })}</AlertTitle>
          <AlertDescription>
            <ul className="grid max-h-40 w-full gap-1 overflow-y-auto text-xs">
              {saveErrors.map((e, i) => (
                <li key={`${e.trackId}-${i}`} className="break-all">
                  <span className="font-mono">{e.path || names.get(e.trackId) || e.trackId}</span>: {e.error}
                </li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      ) : null}
    </div>
  )
}
