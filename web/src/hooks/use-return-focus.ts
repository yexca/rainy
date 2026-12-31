import { useRef, type FocusEvent, type FocusEventHandler } from 'react'

interface PanelFocusProps {
  onFocus?: FocusEventHandler<HTMLDivElement>
  onBlur?: FocusEventHandler<HTMLDivElement>
  onCloseAutoFocus?: (event: Event) => void
}

// A layer is appended to <body> when it opens, so the layers above a panel come after it.
function isBehind(panel: HTMLElement, target: EventTarget | null): target is HTMLElement {
  return target instanceof HTMLElement && (panel.compareDocumentPosition(target) & Node.DOCUMENT_POSITION_PRECEDING) !== 0
}

// Giving the focus back to a text field would bring up the on-screen keyboard, so the dialog around it takes the focus.
function opensKeyboard(element: HTMLElement): boolean {
  return element.matches(':read-write') && window.matchMedia('(pointer: coarse)').matches
}

// Radix gives focus back to a panel's trigger, and a panel opened by state has none.
export function useReturnFocus({ onFocus, onBlur, onCloseAutoFocus }: PanelFocusProps): Required<PanelFocusProps> {
  const openers = useRef<HTMLElement[]>([])

  return {
    onFocus(event: FocusEvent<HTMLDivElement>) {
      onFocus?.(event)
      const panel = event.currentTarget
      const from = event.relatedTarget
      // React's `autoFocus` skips `onOpenAutoFocus`, so the opener is read from the first focus that enters the panel.
      if (!panel.contains(event.target) || !(from instanceof HTMLElement) || panel.contains(from)) return
      if (openers.current.length === 0 || isBehind(panel, from)) openers.current.push(from)
    },
    onBlur(event: FocusEvent<HTMLDivElement>) {
      onBlur?.(event)
      const panel = event.currentTarget
      const to = event.relatedTarget
      if (!panel.contains(event.target) || !isBehind(panel, to)) return
      // A menu whose item opened the panel goes away and only then focuses its own trigger. Radix does not hold the
      // focus of an `autoFocus` field, and it selects the text of the others.
      openers.current.push(to)
      event.target.focus({ preventScroll: true })
    },
    onCloseAutoFocus(event: Event) {
      onCloseAutoFocus?.(event)
      const candidates = openers.current.reverse()
      openers.current = []
      if (event.defaultPrevented) return
      for (const opener of candidates) {
        const target = opensKeyboard(opener) ? opener.closest<HTMLElement>('[role="dialog"]') : opener
        target?.focus({ preventScroll: true })
        if (!target || document.activeElement !== target) continue
        event.preventDefault()
        return
      }
    },
  }
}
