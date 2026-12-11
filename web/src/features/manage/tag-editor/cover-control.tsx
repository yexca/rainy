import { Globe, ImageOff, ImagePlus, Trash2, Undo2 } from 'lucide-react'
import { useRef, useState, type ClipboardEvent, type ComponentProps, type DragEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CoverArt } from '@/components/cover-art'
import { Segmented } from '@/components/segmented'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { api } from '@/lib/api/endpoints'
import type { TrackTags } from '@/lib/api/types'
import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

import type { CoverScope, PendingCover } from './types'

const MAX_IMAGE_BYTES = 20 * 1024 * 1024

export interface CoverControlProps {
  items: readonly TrackTags[]
  pending: PendingCover | null
  onPendingChange: (pending: PendingCover | null) => void
  onFindOnline: () => void
  disabled?: boolean
}

/** Pick the first image file from a drop / paste / file input. */
function firstImage(files: FileList | readonly File[] | null | undefined): File | null {
  if (!files) return null
  for (const file of Array.from(files)) if (file.type.startsWith('image/')) return file
  return null
}

/**
 * The header cover is the cover control: a click opens its menu (choose, find online, remove,
 * apply to the tracks or the whole album, where to save), and an image dropped on it replaces it.
 * Nothing is written until the editor saves.
 */
export function CoverControl({ items, pending, onPendingChange, onFindOnline, disabled }: CoverControlProps) {
  const { t } = useTranslation('manage')
  const inputRef = useRef<HTMLInputElement>(null)
  const [open, setOpen] = useState(false)
  const [dragging, setDragging] = useState(false)
  const [pictureFailed, setPictureFailed] = useState(false)
  // Remember the scope choice even before an image is picked.
  const [idleScope, setIdleScope] = useState<CoverScope>('tracks')

  const first = items[0]
  const albumId = first?.track.albumId ?? ''
  const sameAlbum = !!albumId && items.every((i) => i.track.albumId === albumId)
  const withPicture = items.filter((i) => i.pictures.length > 0).length
  const scope: CoverScope = pending?.scope ?? idleScope

  const choose = (file: File | null) => {
    if (!file) {
      toast.error(t('cover.notImage'))
      return
    }
    if (file.size > MAX_IMAGE_BYTES) {
      toast.error(t('cover.tooLarge', { size: formatBytes(MAX_IMAGE_BYTES) }))
      return
    }
    // The editor revokes replaced preview URLs.
    onPendingChange({
      kind: 'set',
      file,
      previewUrl: URL.createObjectURL(file),
      scope,
      embed: pending?.kind === 'set' ? pending.embed : true,
      saveToFolder: pending?.kind === 'set' ? pending.saveToFolder : false,
    })
    setOpen(true)
  }

  const onDrop = (e: DragEvent) => {
    e.preventDefault()
    setDragging(false)
    if (!disabled) choose(firstImage(e.dataTransfer.files))
  }

  const onPaste = (e: ClipboardEvent) => {
    if (disabled) return
    const file = firstImage(
      Array.from(e.clipboardData.items).flatMap((i) => {
        const f = i.kind === 'file' ? i.getAsFile() : null
        return f ? [f] : []
      }),
    )
    if (file) {
      e.preventDefault()
      choose(file)
    }
  }

  const setScope = (next: CoverScope) => {
    setIdleScope(next)
    if (pending) onPendingChange({ ...pending, scope: next })
  }

  let preview: ReactNode
  if (pending?.kind === 'set') {
    preview = <img src={pending.previewUrl} alt="" className="size-full object-cover" />
  } else if (pending?.kind === 'remove') {
    preview = (
      <span className="grid size-full place-items-center bg-muted text-muted-foreground">
        <ImageOff className="size-7" strokeWidth={1.5} />
      </span>
    )
  } else if (first && first.pictures.length > 0 && !pictureFailed) {
    preview = (
      <img
        src={api.manage.pictureUrl(first.track.id, first.track.updatedAt)}
        alt=""
        className="size-full object-cover"
        onError={() => setPictureFailed(true)}
      />
    )
  } else {
    preview = <CoverArt coverArt={first?.track.coverArt} size={88} flat rounded="none" fluid className="size-full" />
  }

  return (
    <>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <button
            type="button"
            disabled={disabled}
            aria-label={t('cover.change')}
            onDragOver={(e) => {
              e.preventDefault()
              if (!disabled) setDragging(true)
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={onDrop}
            className={cn(
              'group relative size-20 shrink-0 overflow-hidden rounded-lg bg-muted shadow-sm ring-1 ring-black/5 outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-default sm:size-22 dark:ring-white/10',
              dragging && 'ring-2 ring-primary',
            )}
          >
            {preview}
            <span
              aria-hidden
              className={cn(
                'absolute inset-0 grid place-items-center bg-black/45 text-white opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 group-disabled:hidden',
                dragging && 'opacity-100',
              )}
            >
              <ImagePlus className="size-6" strokeWidth={1.75} />
            </span>
            {pending ? (
              <span className="absolute bottom-1.5 left-1.5 rounded-full bg-primary px-1.5 text-[11px] leading-5 font-semibold text-primary-foreground">
                {pending.kind === 'set' ? t('cover.pendingSet') : t('cover.pendingRemove')}
              </span>
            ) : null}
          </button>
        </PopoverTrigger>
        <PopoverContent align="start" className="w-[min(20rem,calc(100vw-2rem))] p-1.5" onPaste={onPaste}>
          <MenuButton
            icon={<ImagePlus />}
            title={t('cover.dropHint')}
            onClick={() => {
              setOpen(false)
              inputRef.current?.click()
            }}
          >
            {t('cover.choose')}
          </MenuButton>
          <MenuButton
            icon={<Globe />}
            onClick={() => {
              setOpen(false)
              onFindOnline()
            }}
          >
            {t('cover.findOnline')}
          </MenuButton>
          {pending?.kind !== 'remove' ? (
            <MenuButton
              icon={<Trash2 />}
              destructive
              disabled={withPicture === 0 && scope === 'tracks'}
              onClick={() => onPendingChange({ kind: 'remove', scope, removeFolderImage: false })}
            >
              {t('cover.remove')}
            </MenuButton>
          ) : null}

          <div className="mx-1 my-1.5 h-px bg-border" />
          <div className="grid gap-2 px-1.5 pt-1 pb-1.5">
            <p className="text-xs font-medium text-muted-foreground">{t('cover.applyTo')}</p>
            <Segmented
              label={t('cover.applyTo')}
              value={scope}
              onChange={setScope}
              className="sm:w-full"
              options={[
                { value: 'tracks', label: t('cover.scopeTracks', { count: items.length }) },
                { value: 'album', label: t('cover.scopeAlbumShort'), disabled: !sameAlbum },
              ]}
            />
            {pending?.kind === 'set' ? (
              <div className="mt-1 grid gap-2">
                <p className="text-xs break-all text-muted-foreground">
                  {pending.file.name} · {formatBytes(pending.file.size)}
                </p>
                <CheckRow checked={pending.embed} onChange={(v) => onPendingChange({ ...pending, embed: v })}>
                  {t('cover.embed')}
                </CheckRow>
                <CheckRow checked={pending.saveToFolder} onChange={(v) => onPendingChange({ ...pending, saveToFolder: v })}>
                  {t('cover.saveToFolder')}
                </CheckRow>
                {!pending.embed && !pending.saveToFolder ? (
                  <p className="text-xs text-destructive">{t('cover.nothingSelected')}</p>
                ) : null}
              </div>
            ) : null}
            {pending?.kind === 'remove' ? (
              <CheckRow
                checked={pending.removeFolderImage}
                onChange={(v) => onPendingChange({ ...pending, removeFolderImage: v })}
              >
                {t('cover.removeFolderImage')}
              </CheckRow>
            ) : null}
          </div>

          {pending ? (
            <>
              <div className="mx-1 my-1.5 h-px bg-border" />
              <MenuButton icon={<Undo2 />} onClick={() => onPendingChange(null)}>
                {t('cover.undo')}
              </MenuButton>
            </>
          ) : null}
        </PopoverContent>
      </Popover>
      <input
        ref={inputRef}
        type="file"
        accept="image/jpeg,image/png,image/webp,image/gif"
        className="hidden"
        onChange={(e) => {
          choose(firstImage(e.target.files))
          e.target.value = ''
        }}
      />
    </>
  )
}

function MenuButton({
  icon,
  children,
  destructive,
  ...props
}: { icon: ReactNode; children: ReactNode; destructive?: boolean } & Omit<ComponentProps<'button'>, 'children'>) {
  return (
    <button
      type="button"
      {...props}
      className={cn(
        'flex min-h-9 w-full items-center gap-2.5 rounded-md px-2.5 text-left text-sm outline-none hover:bg-accent focus-visible:bg-accent focus-visible:ring-2 focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 max-sm:min-h-11 [&_svg]:size-4 [&_svg]:shrink-0',
        destructive ? 'text-destructive [&_svg]:text-destructive' : '[&_svg]:text-muted-foreground',
      )}
    >
      {icon}
      {children}
    </button>
  )
}

function CheckRow({ checked, onChange, children }: { checked: boolean; onChange: (checked: boolean) => void; children: ReactNode }) {
  return (
    <Label className="flex min-h-7 items-center gap-2.5 text-[13px] leading-snug font-normal max-sm:min-h-10">
      <Checkbox checked={checked} onCheckedChange={(v) => onChange(v === true)} />
      {children}
    </Label>
  )
}
