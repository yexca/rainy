export const DOCK_MODES = ['window', 'bar'] as const
export type DockMode = (typeof DOCK_MODES)[number]

export interface DockPrefs {
  mode: DockMode
  barAutoHide: boolean
  barLyrics: boolean
}

export const DEFAULT_DOCK_PREFS: DockPrefs = { mode: 'bar', barAutoHide: false, barLyrics: false }

export function sanitizeDockPrefs(input: Partial<DockPrefs> | null | undefined): DockPrefs {
  const p = input ?? {}
  return {
    mode: (DOCK_MODES as readonly string[]).includes(p.mode ?? '') ? (p.mode as DockMode) : DEFAULT_DOCK_PREFS.mode,
    barAutoHide: typeof p.barAutoHide === 'boolean' ? p.barAutoHide : DEFAULT_DOCK_PREFS.barAutoHide,
    barLyrics: typeof p.barLyrics === 'boolean' ? p.barLyrics : DEFAULT_DOCK_PREFS.barLyrics,
  }
}

export type DockAttribute = 'bar' | 'collapsed' | 'window' | 'idle'

export function dockAttribute(prefs: Pick<DockPrefs, 'mode' | 'barAutoHide'>, hasTrack: boolean): DockAttribute {
  if (prefs.mode === 'bar') return prefs.barAutoHide ? 'collapsed' : 'bar'
  return hasTrack ? prefs.mode : 'idle'
}

export function pointerRatio(clientX: number, left: number, width: number): number {
  if (!(width > 0)) return 0
  return Math.min(1, Math.max(0, (clientX - left) / width))
}

export interface ClipRect {
  top: number
  right: number
  bottom: number
  left: number
}

/** `rounded-full` computes to a huge radius, which would keep the growing layer a pill. */
export function insetClipPath(rect: ClipRect, box: ClipRect, radius = 0): string {
  const px = (n: number) => `${Math.round(n * 10) / 10}px`
  const width = Math.max(0, rect.right - rect.left)
  const height = Math.max(0, rect.bottom - rect.top)
  const round = Math.min(Math.max(0, radius), width / 2, height / 2)
  return `inset(${px(rect.top - box.top)} ${px(box.right - rect.right)} ${px(box.bottom - rect.bottom)} ${px(rect.left - box.left)} round ${px(round)})`
}

export function rectCentreIn(rect: ClipRect, box: ClipRect): { x: number; y: number } {
  const fraction = (centre: number, start: number, end: number) => (end > start ? (centre - start) / (end - start) : 0.5)
  return {
    x: fraction((rect.left + rect.right) / 2, box.left, box.right),
    y: fraction((rect.top + rect.bottom) / 2, box.top, box.bottom),
  }
}

/** The shape of `insetClipPath`, so the two interpolate. */
export const FULL_CLIP_PATH = 'inset(0px 0px 0px 0px round 0px)'
