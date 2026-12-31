import { useEffect, useRef, type RefObject } from 'react'

// Radix gives focus back to a dialog's trigger, and a dialog opened by state has none.
export function useReturnFocus(panel: RefObject<HTMLElement | null>) {
  const openers = useRef<HTMLElement[]>([])
  const stopRef = useRef<(() => void) | null>(null)
  useEffect(() => () => stopRef.current?.(), [])

  return {
    remember() {
      openers.current = []
      const note = (target: EventTarget | null) => {
        if (target instanceof HTMLElement && target !== document.body && !panel.current?.contains(target)) openers.current.push(target)
      }
      note(document.activeElement)
      // A menu whose item opened the dialog goes away and only then focuses its own trigger. The dialog takes the focus back
      // before the trigger has it, so the trigger is only seen as the target of the focus that leaves the dialog.
      const onFocusIn = (event: FocusEvent) => note(event.target)
      const onFocusOut = (event: FocusEvent) => note(event.relatedTarget)
      document.addEventListener('focusin', onFocusIn)
      document.addEventListener('focusout', onFocusOut)
      stopRef.current?.()
      stopRef.current = () => {
        document.removeEventListener('focusin', onFocusIn)
        document.removeEventListener('focusout', onFocusOut)
      }
    },
    restore(event: Event) {
      stopRef.current?.()
      if (event.defaultPrevented) return
      event.preventDefault()
      for (const opener of openers.current.reverse()) {
        opener.focus({ preventScroll: true })
        if (document.activeElement === opener) break
      }
      openers.current = []
    },
  }
}
