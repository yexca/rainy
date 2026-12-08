import { CircleAlert, CircleCheck, FileAudio, FolderUp, RotateCw, Tags, Upload, X } from 'lucide-react'
import { useEffect, useMemo, useRef, useState, type CSSProperties, type DragEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { toast } from 'sonner'

import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { usePageVirtualizer } from '@/hooks/use-page-virtualizer'
import { toastError } from '@/lib/batch'
import { formatBytes, formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'
import { ADD_SECTION } from '@/layouts/nav'
import { useSectionHeader } from '@/layouts/use-section-header'

import { AddBar } from '../components/add-bar'
import { AddTabs } from '../components/add-tabs'
import { useDestination, useDestinationTarget } from '../lib/destination'
import { filesFromDataTransfer, filesFromInput, isUploadable, type PickedFile } from '../lib/upload-files'
import { useUploadQueue, type UploadEntry } from '../lib/upload-queue'
import { useScrollMargin } from '../lib/use-scroll-margin'

/** Add › Upload: files and folders from this device. Links have a tab of their own (Add › Links). */
export default function UploadPage() {
  const { t } = useTranslation('manage')
  const header = useSectionHeader(ADD_SECTION)
  const [searchParams] = useSearchParams()
  const add = useUploadQueue((s) => s.add)
  const target = useDestinationTarget()
  const [dragging, setDragging] = useState(false)
  const filesRef = useRef<HTMLInputElement>(null)
  const folderRef = useRef<HTMLInputElement>(null)
  const dragDepth = useRef(0)

  // "Upload into this folder" links from the folder browser (?libraryId=…&dir=…).
  useEffect(() => {
    const lib = Number.parseInt(searchParams.get('libraryId') ?? '', 10)
    const dir = searchParams.get('dir')
    if (Number.isFinite(lib)) useDestination.getState().setLibraryId(lib)
    if (dir !== null || Number.isFinite(lib)) useDestination.getState().setDir(dir ?? '')
  }, [searchParams])

  const enqueue = (files: PickedFile[]) => {
    if (files.length === 0) return
    if (!target.libraryId) {
      toast.error(t('upload.noLibrary'))
      return
    }
    if (target.invalidDir) {
      toast.error(t('upload.invalidDir'))
      return
    }
    const skipped = files.filter((f) => !isUploadable(f.path)).length
    if (skipped === files.length) {
      toast.error(t('upload.nothingToUpload'), { description: t('upload.audioOnly') })
      return
    }
    add(files, { libraryId: target.libraryId, dir: target.dir })
    toast(t('upload.queued', { count: files.length - skipped }), {
      description: skipped > 0 ? t('upload.skippedCount', { count: skipped }) : undefined,
    })
  }

  const onDrop = async (e: DragEvent) => {
    e.preventDefault()
    dragDepth.current = 0
    setDragging(false)
    try {
      enqueue(await filesFromDataTransfer(e.dataTransfer))
    } catch (error) {
      toastError(error)
    }
  }

  return (
    <Page centered>
      <PageHeader {...header}>
        <AddTabs />
      </PageHeader>

      <div className="grid gap-6">
        <AddBar />

        <section
          onDragEnter={(e) => {
            e.preventDefault()
            dragDepth.current++
            setDragging(true)
          }}
          onDragOver={(e) => e.preventDefault()}
          onDragLeave={() => {
            dragDepth.current = Math.max(0, dragDepth.current - 1)
            if (dragDepth.current === 0) setDragging(false)
          }}
          onDrop={(e) => void onDrop(e)}
          className={cn(
            'flex flex-col items-center gap-4 rounded-2xl border-2 border-dashed px-6 py-10 text-center transition-colors sm:py-14',
            dragging ? 'border-primary bg-primary/5' : 'border-border',
          )}
        >
          <div className="grid size-14 place-items-center rounded-2xl bg-primary/10 text-primary">
            <Upload className="size-6" strokeWidth={1.75} />
          </div>
          <p className="text-base font-semibold">{t('upload.dropTitle')}</p>
          <div className="flex flex-wrap justify-center gap-2">
            <Button onClick={() => filesRef.current?.click()} className="max-sm:h-11">
              <FileAudio />
              {t('upload.chooseFiles')}
            </Button>
            <Button variant="outline" onClick={() => folderRef.current?.click()} className="max-sm:h-11">
              <FolderUp />
              {t('upload.chooseFolder')}
            </Button>
          </div>
          <input
            ref={filesRef}
            type="file"
            multiple
            accept="audio/*,.flac,.ape,.wv,.mpc,.dsf,.dff,.tta,.opus,.m4a,.m4b,.wma,.aif,.aiff,.spx"
            className="hidden"
            onChange={(e) => {
              enqueue(filesFromInput(e.target.files))
              e.target.value = ''
            }}
          />
          <input
            ref={(el) => {
              folderRef.current = el
              el?.setAttribute('webkitdirectory', '')
            }}
            type="file"
            multiple
            className="hidden"
            onChange={(e) => {
              enqueue(filesFromInput(e.target.files))
              e.target.value = ''
            }}
          />
        </section>

        <UploadQueue />
      </div>
    </Page>
  )
}

function UploadQueue() {
  const { t } = useTranslation('manage')
  const queued = useUploadQueue((s) => s.entries)
  // Newest batch first; the files of one batch keep the order they upload in.
  const entries = useMemo(() => queued.toSorted((a, b) => b.batch - a.batch), [queued])
  const { cancelAll, retryFailed, clearFinished } = useUploadQueue.getState()
  const [listRef, scrollMargin] = useScrollMargin<HTMLUListElement>()
  const virtualizer = usePageVirtualizer({ count: entries.length, estimateSize: () => 56, overscan: 10, scrollMargin })

  const activeCount = entries.filter((e) => e.status === 'queued' || e.status === 'uploading').length

  if (entries.length === 0) return null

  const relevant = entries
  const done = relevant.filter((e) => e.status === 'done').length
  const failed = relevant.filter((e) => e.status === 'error' || e.status === 'canceled').length
  const totalBytes = relevant.reduce((sum, e) => sum + e.size, 0)
  const loadedBytes = relevant.reduce((sum, e) => sum + (e.status === 'done' ? e.size : e.status === 'uploading' ? e.loaded : 0), 0)

  return (
    <section className="grid gap-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <div className="min-w-0 flex-1">
          <h2 className="text-sm font-semibold">{t('upload.queue')}</h2>
          <p className="tnum text-xs text-muted-foreground">
            {t('upload.progress', { done: formatNumber(done), total: formatNumber(relevant.length) })} ·{' '}
            {formatBytes(loadedBytes)} / {formatBytes(totalBytes)}
          </p>
        </div>
        <div className="flex flex-wrap gap-1">
          {failed > 0 ? (
            <Button variant="ghost" size="sm" onClick={retryFailed}>
              <RotateCw />
              {t('upload.retryFailed')}
            </Button>
          ) : null}
          {activeCount > 0 ? (
            <Button variant="ghost" size="sm" onClick={cancelAll}>
              <X />
              {t('upload.cancelAll')}
            </Button>
          ) : null}
          {entries.length > activeCount ? (
            <Button variant="ghost" size="sm" onClick={clearFinished}>
              {t('upload.clearFinished')}
            </Button>
          ) : null}
        </div>
      </div>
      {activeCount > 0 ? <Progress value={totalBytes > 0 ? (loadedBytes / totalBytes) * 100 : 0} className="h-1" /> : null}
      <ul ref={listRef} className="relative rounded-xl border" style={{ height: virtualizer.getTotalSize() }}>
        {virtualizer.getVirtualItems().map((item) => (
          <UploadRow
            key={entries[item.index].id}
            entry={entries[item.index]}
            style={{ height: item.size, transform: `translateY(${item.start - scrollMargin}px)` }}
          />
        ))}
      </ul>
    </section>
  )
}

function UploadRow({ entry, style }: { entry: UploadEntry; style: CSSProperties }) {
  const { t } = useTranslation('manage')
  const openTagEditor = useUI((s) => s.openTagEditor)
  const { cancel, retry, remove } = useUploadQueue.getState()
  const fraction = entry.size > 0 ? entry.loaded / entry.size : 0
  const untagged = entry.status === 'done' && entry.untagged.length > 0

  return (
    <li className="absolute inset-x-0 top-0 flex items-center gap-3 border-b px-3 last:border-b-0" style={style}>
      <FileAudio className="size-5 shrink-0 text-muted-foreground" strokeWidth={1.75} />
      <div className="grid min-w-0 flex-1 gap-1">
        <p className="truncate text-sm" title={entry.path}>
          {entry.path}
        </p>
        {entry.status === 'uploading' ? (
          <Progress value={fraction * 100} className="h-1" />
        ) : (
          <p
            className={cn(
              'truncate text-xs',
              entry.status === 'error' ? 'text-destructive' : untagged ? 'text-amber-600 dark:text-amber-400' : 'text-muted-foreground',
            )}
            title={entry.error}
          >
            {formatBytes(entry.size)} ·{' '}
            {entry.status === 'error'
              ? entry.error || t('upload.status.error')
              : untagged
                ? t('untagged.uploaded')
                : t(`upload.status.${entry.status}`)}
          </p>
        )}
      </div>
      {entry.status === 'done' ? (
        <>
          {untagged ? (
            <Button variant="outline" size="sm" className="shrink-0 max-sm:h-10" onClick={() => openTagEditor(entry.untagged)}>
              <Tags />
              {t('untagged.fill')}
            </Button>
          ) : entry.trackIds.length > 0 ? (
            <Button variant="ghost" size="icon-sm" aria-label={t('actions.editTags')} onClick={() => openTagEditor(entry.trackIds)}>
              <Tags />
            </Button>
          ) : null}
          <CircleCheck className="size-5 shrink-0 text-emerald-500" aria-label={t('upload.status.done')} />
        </>
      ) : null}
      {entry.status === 'error' || entry.status === 'canceled' ? (
        <>
          <CircleAlert className="size-4 shrink-0 text-destructive" aria-hidden />
          <Button variant="ghost" size="icon-sm" aria-label={t('upload.retry')} onClick={() => retry(entry.id)}>
            <RotateCw />
          </Button>
        </>
      ) : null}
      {entry.status === 'queued' || entry.status === 'uploading' ? (
        <Button variant="ghost" size="icon-sm" aria-label={t('common:actions.cancel')} onClick={() => cancel(entry.id)}>
          <X />
        </Button>
      ) : (
        <Button variant="ghost" size="icon-sm" className="text-muted-foreground" aria-label={t('upload.removeEntry')} onClick={() => remove(entry.id)}>
          <X />
        </Button>
      )}
    </li>
  )
}
