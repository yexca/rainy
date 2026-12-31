const nav: Navigator | undefined = typeof navigator === 'undefined' ? undefined : navigator
const ua = nav?.userAgent ?? ''

function matches(query: string): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia(query).matches
}

// iPadOS reports itself as a Mac with touch.
export const isIOS: boolean = /iPad|iPhone|iPod/.test(ua) || (/Macintosh/.test(ua) && (nav?.maxTouchPoints ?? 0) > 1)

export const isAndroid: boolean = /Android/i.test(ua)

// Chrome, Edge and the iOS browsers name Safari in their user agent too.
export const isSafari: boolean = /^((?!chrome|chromium|android|crios|fxios|edgios|edg\/).)*safari/i.test(ua)

export const isMac: boolean = /Macintosh|Mac OS X/.test(ua) && !isIOS

export const isTouch: boolean =
  typeof window !== 'undefined' && ('ontouchstart' in window || (nav?.maxTouchPoints ?? 0) > 0)

export const isStandalone: boolean =
  matches('(display-mode: standalone)') ||
  matches('(display-mode: fullscreen)') ||
  (nav as (Navigator & { standalone?: boolean }) | undefined)?.standalone === true
