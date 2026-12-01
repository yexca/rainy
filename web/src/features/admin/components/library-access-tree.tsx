import { useQuery } from '@tanstack/react-query'
import { ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { adminKeys } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'
import type { FolderEntry, LibraryInfo } from '@/lib/api/types'
import { cn } from '@/lib/utils'

import { folderState, hasGrantBelow, libraryState, setFolder, setLibrary, type Grants } from '../lib/library-grants'

interface LibraryAccessTreeProps {
  libraries: readonly LibraryInfo[]
  value: Grants
  onChange: (grants: Grants) => void
  invalid?: boolean
}

/**
 * Every library as the root of its folder tree, loaded as it is expanded. Checking a library grants it whole;
 * checking a folder grants it and everything below, and leaves its library half checked.
 */
export function LibraryAccessTree({ libraries, value, onChange, invalid }: LibraryAccessTreeProps) {
  const { t } = useTranslation('admin')
  return (
    <div role="group" aria-label={t('users.access.legend')} className="grid gap-0.5">
      {libraries.map((library) => (
        <LibraryNode
          key={library.id}
          library={library}
          value={value}
          onChange={onChange}
          invalid={invalid}
          defaultOpen={libraries.length === 1 || hasGrantBelow(value, library.id, '')}
        />
      ))}
    </div>
  )
}

function LibraryNode({
  library,
  value,
  onChange,
  invalid,
  defaultOpen,
}: Omit<LibraryAccessTreeProps, 'libraries'> & { library: LibraryInfo; defaultOpen: boolean }) {
  const { t } = useTranslation('admin')
  const [open, setOpen] = useState(defaultOpen)
  const id = `grant-${library.id}`
  return (
    <div role="group" aria-label={t('users.access.folders', { name: library.name })} className="grid">
      <div className="flex min-h-11 items-center gap-1 rounded-lg pe-3 hover:bg-accent/40">
        <ExpandButton open={open} name={library.name} onToggle={() => setOpen((v) => !v)} />
        <Checkbox
          id={id}
          checked={libraryState(value, library.id)}
          aria-invalid={invalid}
          onCheckedChange={(on) => onChange(setLibrary(value, library.id, on === true))}
        />
        <label htmlFor={id} className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center ps-2 text-sm font-medium">
          <span className="min-w-0 truncate">{library.name}</span>
        </label>
      </div>
      {open ? (
        <FolderChildren
          libraryId={library.id}
          dir=""
          depth={1}
          value={value}
          onToggle={(path, on) => onChange(setFolder(value, library.id, path, on))}
        />
      ) : null}
    </div>
  )
}

function ExpandButton({ open, name, onToggle }: { open: boolean; name: string; onToggle: () => void }) {
  const { t } = useTranslation('admin')
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className="size-11 shrink-0"
      aria-expanded={open}
      aria-label={t(open ? 'users.access.collapse' : 'users.access.expand', { name })}
      onClick={onToggle}
    >
      <ChevronRight className={cn('transition-transform', open && 'rotate-90')} />
    </Button>
  )
}

interface ChildrenProps {
  libraryId: number
  dir: string
  depth: number
  value: Grants
  onToggle: (path: string, on: boolean) => void
}

const indent = (depth: number) => ({ paddingInlineStart: `${depth * 1.25}rem` })

function FolderChildren({ libraryId, dir, depth, value, onToggle }: ChildrenProps) {
  const { t } = useTranslation('admin')
  const listing = useQuery({
    queryKey: [...adminKeys.libraryFolders, libraryId, dir],
    queryFn: ({ signal }) => api.manage.folders.list({ libraryId, dir }, { signal }),
    select: (l) => l.folders,
  })
  const message = { paddingInlineStart: `${depth * 1.25 + 0.75}rem` }
  if (listing.isPending) {
    return (
      <div className="flex min-h-11 items-center" style={message}>
        <Spinner size="sm" />
      </div>
    )
  }
  if (listing.isError) {
    return (
      <p className="py-2 text-sm text-muted-foreground" style={message}>
        {t('users.access.foldersError')}
      </p>
    )
  }
  if (listing.data.length === 0) {
    return depth === 1 ? (
      <p className="py-2 text-sm text-muted-foreground" style={message}>
        {t('users.access.noFolders')}
      </p>
    ) : null
  }
  return listing.data.map((entry) => (
    <FolderRow key={entry.path} libraryId={libraryId} entry={entry} depth={depth} value={value} onToggle={onToggle} />
  ))
}

function FolderRow({
  libraryId,
  entry,
  depth,
  value,
  onToggle,
}: Omit<ChildrenProps, 'dir'> & { entry: FolderEntry }) {
  const [open, setOpen] = useState(() => entry.hasSubfolders && hasGrantBelow(value, libraryId, entry.path))
  const state = folderState(value, libraryId, entry.path)
  const id = `grant-${libraryId}-${entry.path}`
  return (
    <>
      <div className="flex min-h-11 items-center gap-1 rounded-lg pe-3 hover:bg-accent/40" style={indent(depth)}>
        {entry.hasSubfolders ? (
          <ExpandButton open={open} name={entry.name} onToggle={() => setOpen((v) => !v)} />
        ) : (
          <span className="size-11 shrink-0" aria-hidden />
        )}
        <Checkbox
          id={id}
          checked={state !== 'none'}
          disabled={state === 'implied'}
          onCheckedChange={(on) => onToggle(entry.path, on === true)}
        />
        <label htmlFor={id} className="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-2 ps-2 text-sm">
          <span className="min-w-0 flex-1 truncate">{entry.name}</span>
          <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{entry.trackCount}</span>
        </label>
      </div>
      {open ? (
        <FolderChildren libraryId={libraryId} dir={entry.path} depth={depth + 1} value={value} onToggle={onToggle} />
      ) : null}
    </>
  )
}
