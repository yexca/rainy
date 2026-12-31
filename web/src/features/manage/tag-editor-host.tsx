import { RotateCw, TriangleAlert } from 'lucide-react'
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ComponentType, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { Drawer, DrawerContent, DrawerDescription, DrawerTitle } from '@/components/ui/drawer'
import { Sheet, SheetContent, SheetDescription, SheetTitle } from '@/components/ui/sheet'
import { useIsMobile } from '@/hooks/use-media-query'
import { useUI } from '@/stores/ui'

import { HeaderFrame } from './tag-editor/header-frame'
import type { TagEditorProps } from './tag-editor/tag-editor'

export function TagEditorHost() {
  const { t } = useTranslation('manage')
  const { open, trackIds } = useUI((s) => s.tagEditor)
  const close = useUI((s) => s.closeTagEditor)
  const isMobile = useIsMobile()
  const dirtyRef = useRef(false)
  const [confirmDiscard, setConfirmDiscard] = useState(false)

  const [editor, setEditor] = useState<{ Component: ComponentType<TagEditorProps> } | null>(null)
  const [loadFailed, setLoadFailed] = useState(false)

  const [session, setSession] = useState(0)
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (open) {
      setSession((s) => s + 1)
      setLoadFailed(false)
    }
  }

  useEffect(() => {
    if (!open || editor || loadFailed) return
    let ignore = false
    import('./tag-editor/tag-editor').then(
      (module) => {
        if (!ignore) setEditor({ Component: module.TagEditor })
      },
      () => {
        if (!ignore) setLoadFailed(true)
      },
    )
    return () => {
      ignore = true
    }
  }, [open, editor, loadFailed])

  // The placeholder got the sheet's initial focus: hand it to the editor that replaces it.
  const contentRef = useRef<HTMLDivElement>(null)
  const heldFocus = useRef(false)
  useLayoutEffect(() => {
    if (editor && heldFocus.current) contentRef.current?.querySelector<HTMLElement>('button:not(:disabled)')?.focus()
    heldFocus.current = false
  }, [editor])

  const onDirtyChange = useCallback((dirty: boolean) => {
    dirtyRef.current = dirty
  }, [])

  const forceClose = useCallback(() => {
    dirtyRef.current = false
    close()
  }, [close])

  const requestClose = useCallback(() => {
    if (dirtyRef.current) setConfirmDiscard(true)
    else close()
  }, [close])

  const content =
    trackIds.length > 0 ? (
      <div ref={contentRef} className="contents">
        {editor ? (
          <editor.Component
            key={session}
            trackIds={trackIds}
            onClose={forceClose}
            onRequestClose={requestClose}
            onDirtyChange={onDirtyChange}
          />
        ) : (
          <EditorPlaceholder failed={loadFailed} onRetry={() => setLoadFailed(false)} onClose={requestClose} heldFocus={heldFocus} />
        )}
      </div>
    ) : null

  const description = t('common:tagEditor.selected', { count: trackIds.length })

  return (
    <>
      {isMobile ? (
        <Drawer open={open} onOpenChange={(next) => (next ? undefined : requestClose())} handleOnly repositionInputs={false}>
          <DrawerContent
            className="h-[calc(100dvh-var(--safe-top)-0.5rem)] data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:max-h-none data-[vaul-drawer-direction=bottom]:rounded-t-2xl [&>div:first-child]:mt-2 [&>div:first-child]:h-1.5 [&>div:first-child]:w-10"
          >
            <DrawerTitle className="sr-only">{t('common:tagEditor.title')}</DrawerTitle>
            <DrawerDescription className="sr-only">{description}</DrawerDescription>
            {content}
          </DrawerContent>
        </Drawer>
      ) : (
        <Sheet open={open} onOpenChange={(next) => (next ? undefined : requestClose())}>
          <SheetContent side="right" showCloseButton={false} className="w-full gap-0 p-0 sm:max-w-[560px]">
            <SheetTitle className="sr-only">{t('common:tagEditor.title')}</SheetTitle>
            <SheetDescription className="sr-only">{description}</SheetDescription>
            {content}
          </SheetContent>
        </Sheet>
      )}
      <ConfirmDialog
        open={confirmDiscard}
        onOpenChange={setConfirmDiscard}
        title={t('editor.discardTitle')}
        description={t('editor.discardDescription')}
        confirmLabel={t('editor.discard')}
        destructive
        onConfirm={forceClose}
      />
    </>
  )
}

interface EditorPlaceholderProps {
  failed: boolean
  onRetry: () => void
  onClose: () => void
  heldFocus: RefObject<boolean>
}

function EditorPlaceholder({ failed, onRetry, onClose, heldFocus }: EditorPlaceholderProps) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const root = ref.current
    return () => {
      heldFocus.current = !!document.activeElement?.closest('[role="dialog"]')?.contains(root)
    }
  }, [heldFocus])

  return (
    <div ref={ref} className="flex h-full min-h-0 flex-col">
      <HeaderFrame title={t('tagEditor.title')} onClose={onClose} />
      <div role={failed ? 'alert' : undefined} className="flex min-h-0 flex-1 flex-col items-center justify-center overflow-y-auto px-8">
        {failed ? (
          <EmptyState
            icon={TriangleAlert}
            size="compact"
            title={t('errors.chunkTitle')}
            description={t('errors.chunkDescription')}
            action={
              <>
                <Button variant="outline" className="max-sm:h-11" onClick={onRetry}>
                  <RotateCw aria-hidden />
                  {t('actions.retry')}
                </Button>
                <Button variant="ghost" className="max-sm:h-11" onClick={() => window.location.reload()}>
                  {t('actions.reload')}
                </Button>
              </>
            }
          />
        ) : (
          <Spinner size="lg" />
        )}
      </div>
    </div>
  )
}
