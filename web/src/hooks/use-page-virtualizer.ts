import { observeWindowOffset, useWindowVirtualizer, type Virtualizer } from '@tanstack/react-virtual'

type ObserveOffset = Parameters<typeof observeWindowOffset>[1]

export function usePageVirtualizer<T extends Element>(options: Parameters<typeof useWindowVirtualizer<T>>[0]) {
  return useWindowVirtualizer<T>({ observeElementOffset: observeCurrentWindowOffset, ...options })
}

function observeCurrentWindowOffset<T extends Element>(instance: Virtualizer<Window, T>, cb: ObserveOffset) {
  cb(window.scrollY, false)
  return observeWindowOffset(instance, cb)
}
