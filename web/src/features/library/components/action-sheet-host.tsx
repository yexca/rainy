import { useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Drawer, DrawerContent, DrawerDescription, DrawerTitle } from '@/components/ui/drawer'
import { useIsMobile } from '@/hooks/use-media-query'
import { PopupSurfaceContext } from '@/hooks/use-popup-surface'

import { useActionSheet } from '../lib/action-sheet'
import { ActionMenuContext, type ActionMenuContextValue } from '../lib/actions'

// Opened from the store, not a `DrawerTrigger`: with a trigger, vaul in Safari pins <body> with `position: fixed`,
// and the virtualizer and scroll restoration then read a window scrolled to the top.
export function ActionSheetHost() {
  const { t } = useTranslation()
  const isMobile = useIsMobile()
  const open = useActionSheet((s) => s.open)
  const owner = useActionSheet((s) => s.owner)
  const content = useActionSheet((s) => s.content)
  const close = useActionSheet((s) => s.close)
  const context = useMemo<ActionMenuContextValue>(() => ({ kind: 'sheet', close }), [close])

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
              // The page must not scroll to the "…" button.
              event.preventDefault()
              const trigger = useActionSheet.getState().trigger
              if (trigger?.isConnected) trigger.focus({ preventScroll: true })
            }}
          >
            <DrawerTitle className="sr-only">{content.label}</DrawerTitle>
            <DrawerDescription className="sr-only">{content.label}</DrawerDescription>
            {/* Keyed, so a new menu's actions start fresh while the last sheet is still sliding out. */}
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
