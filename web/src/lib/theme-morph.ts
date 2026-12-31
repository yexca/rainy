export const MORPH_MS = 700
const EASING = 'cubic-bezier(0.4, 0, 0.2, 1)'
const MOTION =
  '[data-chrome-motion],[data-vaul-drawer],[data-vaul-overlay],[data-sonner-toast],.transition-transform,.transition-opacity'
const HOLD_CSS = `html *:not(${MOTION}),html *:not(${MOTION})::before,html *:not(${MOTION})::after{transition:none!important}`

const registered = new Set<string>()
let hold: HTMLStyleElement | null = null
let timer: ReturnType<typeof setTimeout> | undefined

export function registerColorTokens(names: Iterable<string>): boolean {
  if (typeof CSS === 'undefined' || typeof CSS.registerProperty !== 'function') return false
  for (const name of names) {
    if (registered.has(name)) continue
    registered.add(name)
    try {
      CSS.registerProperty({ name, syntax: '<color>', inherits: true, initialValue: 'transparent' })
    } catch {
      // Already registered (a hot reload): it keeps working as a colour.
    }
  }
  return true
}

export function morphColors(names: readonly string[], paint: () => void): boolean {
  if (
    document.visibilityState !== 'visible' ||
    window.matchMedia('(prefers-reduced-motion: reduce)').matches ||
    !registerColorTokens(names)
  ) {
    return false
  }
  const root = document.documentElement
  if (!hold) {
    hold = document.createElement('style')
    hold.textContent = HOLD_CSS
    document.head.appendChild(hold)
  }
  root.style.transition = names.map((name) => `${name} ${MORPH_MS}ms ${EASING}`).join(', ')
  paint()
  clearTimeout(timer)
  timer = setTimeout(stopMorph, MORPH_MS + 50)
  return true
}

export function stopMorph(): void {
  clearTimeout(timer)
  timer = undefined
  document.documentElement.style.removeProperty('transition')
  hold?.remove()
  hold = null
}
