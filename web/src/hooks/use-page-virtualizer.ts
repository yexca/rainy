import { observeWindowOffset, useWindowVirtualizer, type Virtualizer } from '@tanstack/react-virtual'

type ObserveOffset = Parameters<typeof observeWindowOffset>[1]

/**
 * `useWindowVirtualizer` for a list in the page (the document scrolls). Use it instead of the
 * TanStack hook.
 *
 * A window virtualizer renders from the scroll offset it reads while rendering, and when it
 * attaches it scrolls the window to that offset. Rendered for a new location, it reads the
 * previous page's offset, so it would undo the scroll to the top or to the restored position
 * (RootLayout's ScrollRestoration, whose layout effect runs before the page's). Reporting the
 * window's offset as it attaches makes it start from where the window is.
 */
export function usePageVirtualizer<T extends Element>(options: Parameters<typeof useWindowVirtualizer<T>>[0]) {
  return useWindowVirtualizer<T>({ observeElementOffset: observeCurrentWindowOffset, ...options })
}

function observeCurrentWindowOffset<T extends Element>(instance: Virtualizer<Window, T>, cb: ObserveOffset) {
  cb(window.scrollY, false)
  return observeWindowOffset(instance, cb)
}
