import { toast } from 'sonner'
import { create } from 'zustand'

import { registerSessionReset } from '@/lib/session-reset'

import i18n from '@/lib/i18n'

import { CanvasLyricsVideo } from './canvas-lyrics'

export type PipLyricsMode = 'document' | 'video'

interface PipLyricsState {
  mode: PipLyricsMode | null
  window: Window | null
}

export const usePipLyrics = create<PipLyricsState>()(() => ({ mode: null, window: null }))

interface DocumentPictureInPicture {
  requestWindow(options?: { width?: number; height?: number }): Promise<Window>
}

function documentPip(): DocumentPictureInPicture | undefined {
  return (window as unknown as { documentPictureInPicture?: DocumentPictureInPicture }).documentPictureInPicture
}

interface WebKitVideo extends HTMLVideoElement {
  webkitSupportsPresentationMode?: (mode: string) => boolean
  webkitSetPresentationMode?: (mode: string) => void
}

export function pipLyricsSupport(): PipLyricsMode | null {
  if (typeof window === 'undefined') return null
  if (documentPip() && !documentUnavailable) return 'document'
  return videoPipSupported() ? 'video' : null
}

function videoPipSupported(): boolean {
  if (typeof HTMLCanvasElement === 'undefined' || typeof HTMLCanvasElement.prototype.captureStream !== 'function') return false
  if (document.pictureInPictureEnabled) return true
  const video = document.createElement('video') as WebKitVideo
  return !!video.webkitSupportsPresentationMode?.('picture-in-picture')
}

let canvasVideo: CanvasLyricsVideo | null = null
let documentUnavailable = false
let stopThemeSync: (() => void) | null = null
let opening = false

export function togglePipLyrics(): void {
  if (usePipLyrics.getState().mode) {
    closePipLyrics()
    return
  }
  if (opening) return
  const mode = pipLyricsSupport()
  const fail = () => {
    opening = false
    closePipLyrics()
    toast.error(i18n.t('player:pip.failed'), {
      description: documentUnavailable ? i18n.t('player:pip.tryAgain') : undefined,
    })
  }
  if (mode === 'document') {
    opening = true
    openDocument()
      .then(() => {
        opening = false
      })
      .catch(() => {
        documentUnavailable = videoPipSupported()
        if (documentUnavailable) {
          openVideo()
            .then(() => {
              opening = false
            })
            .catch(fail)
        } else {
          fail()
        }
      })
  } else if (mode === 'video') {
    opening = true
    openVideo()
      .then(() => {
        opening = false
      })
      .catch(fail)
  }
}

export function closePipLyrics(): void {
  opening = false
  const { window: win } = usePipLyrics.getState()
  usePipLyrics.setState({ mode: null, window: null })
  stopThemeSync?.()
  stopThemeSync = null
  win?.close()
  canvasVideo?.stop()
  canvasVideo = null
}

registerSessionReset(closePipLyrics)

async function openDocument(): Promise<void> {
  const pip = await documentPip()!.requestWindow({ width: 440, height: 220 })
  if (!opening) {
    pip.close()
    return
  }
  pip.document.title = i18n.t('player:pip.title')
  copyStyles(document, pip.document)
  stopThemeSync?.()
  stopThemeSync = syncRoot(document.documentElement, pip.document.documentElement)
  pip.document.body.style.overflow = 'hidden'
  pip.addEventListener(
    'pagehide',
    () => {
      if (usePipLyrics.getState().window === pip) closePipLyrics()
    },
    { once: true },
  )
  usePipLyrics.setState({ mode: 'document', window: pip })
}

async function openVideo(): Promise<void> {
  canvasVideo?.stop()
  const next = new CanvasLyricsVideo(() => {
    if (usePipLyrics.getState().mode === 'video') closePipLyrics()
  })
  canvasVideo = next
  usePipLyrics.setState({ mode: 'video', window: null })
  await next.start()
  if (canvasVideo !== next) next.stop()
}

function copyStyles(from: Document, to: Document): void {
  for (const sheet of Array.from(from.styleSheets)) {
    try {
      const style = to.createElement('style')
      style.textContent = Array.from(sheet.cssRules, (rule) => rule.cssText).join('\n')
      to.head.append(style)
    } catch {
      // A cross-origin sheet can't be read: link it.
      if (!sheet.href) continue
      const link = to.createElement('link')
      link.rel = 'stylesheet'
      link.href = sheet.href
      to.head.append(link)
    }
  }
}

function syncRoot(from: HTMLElement, to: HTMLElement): () => void {
  const copy = () => {
    to.className = from.className
    to.lang = from.lang
    to.style.cssText = from.style.cssText
    for (const [key, value] of Object.entries(from.dataset)) to.dataset[key] = value
  }
  copy()
  const observer = new MutationObserver(copy)
  observer.observe(from, { attributes: true, attributeFilter: ['class', 'lang', 'style', 'data-style', 'data-accent'] })
  return () => observer.disconnect()
}
