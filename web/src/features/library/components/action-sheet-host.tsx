import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Drawer, DrawerContent, DrawerDescription, DrawerTitle } from '@/components/ui/drawer'
import { useIsMobile } from '@/hooks/use-media-query'
import { PopupSurfaceContext } from '@/hooks/use-popup-surface'

import { useActionSheet } from '../lib/action-sheet'
import { ActionMenuContext, type ActionMenuContextValue } from '../lib/actions'

/**
 * The phone action sheet every `<ActionMenu>` opens (bottom vaul Drawer). Mounted once by
 * `<AddToPlaylistHost/>`, so the sheet stays up when the row that opened it unmounts, such as a
 * virtual list row leaving the rendered range.
 *
 * It opens from the store, not a `DrawerTrigger`: vaul then leaves `<body>` alone, whereas a
 * trigger-opened drawer in Safari pins the body with `position: fixed`, which reports the window
 * scrolled to the top to the page virtualizer and to scroll restoration.
 */
export function ActionSheetHost() {
  const { t } = useTranslation()
  const isMobile = useIsMobile()
  const open = useActionSheet((s) => s.open)
  const owner = useActionSheet((s) => s.owner)
  const content = useActionSheet((s) => s.content)
  const close = useActionSheet((s) => s.close)
  const context = useMemo<ActionMenuContextValue>(() => ({ kind: 'sheet', close }), [close])

  // Wider than a phone, the menus are dropdowns.
  useEffect(() => {
    if (!isMobile) close()
  }, [isMobile, close])

  return (
    <Drawer open={open && content !== null} onOpenChange={(next) => (next ? undefined : close())}>
      {content ? (
        <PopupSurfaceContext value={content.surface}>
          <DrawerContent
            className="ui-chrome max-h-[88dvh] rounded-t-2xl border-none bg-background pb-[calc(var(--safe-bottom)+0.75rem)]"
            onCloseAutoFocus={(event) => {
              // Back to the "…" button, unless its row is gone; the page must not scroll to it.
              event.preventDefault()
              const trigger = useActionSheet.getState().trigger
              if (trigger?.isConnected) trigger.focus({ preventScroll: true })
            }}
          >
            <DrawerTitle className="sr-only">{content.label}</DrawerTitle>
            <DrawerDescription className="sr-only">{content.label}</DrawerDescription>
            {/* A new menu's actions start fresh even while the last sheet is still sliding out. */}
            <div key={owner} className="min-h-0 overflow-y-auto overscroll-contain pt-2">
              {content.header ? <div className="px-5 pt-2 pb-4">{content.header}</div> : null}
              <ActionMenuContext.Provider value={context}>{content.body}</ActionMenuContext.Provider>
              <div className="px-3 pt-3">
                <button
                  type="button"
                  onClick={close}
                  className="h-[52px] w-full rounded-2xl bg-muted/70 text-[17px] font-semibold text-primary transition-colors active:bg-foreground/10 dark:bg-muted/50"
                >
                  {t('common:actions.cancel')}
                </button>
              </div>
            </div>
          </DrawerContent>
        </PopupSurfaceContext>
      ) : null}
    </Drawer>
  )
}
