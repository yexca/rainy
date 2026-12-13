import {
  CheckSquare,
  FolderSync,
  Image as ImageIcon,
  LibraryBig,
  MoreHorizontal,
  PencilLine,
  RefreshCw,
  Tags,
  Trash2,
  X,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { ProgramStatus } from '../lib/program-folders'
import type { FolderSelection } from '../lib/use-folder-selection'
import type { BatchDialogState } from './batch-dialogs'
import { ProgramFolderMenuItem } from './program-folder'

export interface FolderActionsMenuProps {
  isMobile: boolean
  /** Folder path; the program-folder item is left out at the root. */
  dir: string
  writable: boolean
  managerLink: string
  rescanning: boolean
  onRescan: () => void
  program: ProgramStatus
  programPending: boolean
  onToggleProgram: (mark: boolean) => void
  /** The open folder's playable tracks, in order. */
  trackIds: readonly string[]
  selection: FolderSelection
  onEditTags: (ids: string[]) => void
  onDialog: (dialog: BatchDialogState) => void
}

/** The Folders bar's Actions menu: rescan, open in the manager, program folder, and the track actions. */
export function FolderActionsMenu({
  isMobile,
  dir,
  writable,
  managerLink,
  rescanning,
  onRescan,
  program,
  programPending,
  onToggleProgram,
  trackIds,
  selection,
  onEditTags,
  onDialog,
}: FolderActionsMenuProps) {
  const { t } = useTranslation('manage')
  const { selectedIds } = selection
  // With nothing checked, the track actions apply to the whole folder.
  const targetIds = selectedIds.length > 0 ? selectedIds : [...trackIds]
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size={isMobile ? 'icon' : 'sm'}
          className={cn(isMobile ? 'size-11' : 'h-8 gap-1.5 px-2.5 text-xs')}
          aria-label={t('folders.actions')}
        >
          {rescanning ? <RefreshCw className="size-4 animate-spin" /> : <MoreHorizontal className="size-4" />}
          {isMobile ? null : <span>{t('folders.actions')}</span>}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-56 rounded-xl">
        <DropdownMenuItem onSelect={onRescan} disabled={rescanning}>
          <FolderSync />
          {t('folders.rescan')}
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link to={managerLink}>
            <LibraryBig />
            {t('folders.openInManager')}
          </Link>
        </DropdownMenuItem>
        {dir ? <ProgramFolderMenuItem status={program} disabled={programPending} onToggle={onToggleProgram} /> : null}
        {trackIds.length > 0 ? (
          <>
            <DropdownMenuSeparator />
            {!selection.allSelected ? (
              <DropdownMenuItem onSelect={selection.toggleAll}>
                <CheckSquare />
                {t('folders.selectAllInFolder')}
              </DropdownMenuItem>
            ) : null}
            <DropdownMenuItem onSelect={() => onEditTags(targetIds)}>
              <Tags />
              {selectedIds.length > 0
                ? t('folders.editSelected', { count: selectedIds.length })
                : t('folders.editAll', { count: trackIds.length })}
            </DropdownMenuItem>
            {writable ? (
              <>
                <DropdownMenuItem onSelect={() => onDialog({ kind: 'cover', trackIds: targetIds })}>
                  <ImageIcon />
                  {t('actions.cover')}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => onDialog({ kind: 'rename', trackIds: targetIds })}>
                  <PencilLine />
                  {t('actions.rename')}
                </DropdownMenuItem>
              </>
            ) : null}
            {writable && selectedIds.length > 0 ? (
              <DropdownMenuItem variant="destructive" onSelect={() => onDialog({ kind: 'delete', trackIds: selectedIds })}>
                <Trash2 />
                {t('actions.delete')}
              </DropdownMenuItem>
            ) : null}
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export interface FolderSelectionBarProps {
  selection: FolderSelection
  writable: boolean
  onEditTags: (ids: string[]) => void
  onDialog: (dialog: BatchDialogState) => void
}

/** The tinted bar above a folder's contents while some of its tracks are checked. */
export function FolderSelectionBar({ selection, writable, onEditTags, onDialog }: FolderSelectionBarProps) {
  const { t } = useTranslation('manage')
  const { selectedIds } = selection
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-primary/8 px-2.5 py-1.5">
      <div className="flex items-center gap-2 text-xs font-medium">
        <Checkbox
          checked={selection.allSelected ? true : selection.someSelected ? 'indeterminate' : false}
          onCheckedChange={selection.toggleAll}
          aria-label={t('folders.selectAllInFolder')}
        />
        <span className="tnum">
          {t('selection.count', {
            count: selectedIds.length,
            formatted: formatNumber(selectedIds.length),
          })}
        </span>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-7 text-muted-foreground hover:text-foreground"
          aria-label={t('selection.deselectAll')}
          title={t('selection.deselectAll')}
          onClick={selection.clear}
        >
          <X className="size-3.5" />
        </Button>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        <Button
          type="button"
          size="sm"
          variant="secondary"
          className="h-8 gap-1.5 px-2.5 text-xs"
          onClick={() => onEditTags(selectedIds)}
        >
          <Tags className="size-3.5" />
          <span>{t('actions.editTags')}</span>
        </Button>
        {writable ? (
          <>
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-8 gap-1.5 px-2.5 text-xs"
              onClick={() => onDialog({ kind: 'rename', trackIds: selectedIds })}
            >
              <PencilLine className="size-3.5" />
              <span>{t('actions.renameShort')}</span>
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-8 gap-1.5 px-2.5 text-xs text-destructive hover:text-destructive"
              onClick={() => onDialog({ kind: 'delete', trackIds: selectedIds })}
            >
              <Trash2 className="size-3.5" />
              <span>{t('actions.delete')}</span>
            </Button>
          </>
        ) : null}
      </div>
    </div>
  )
}
