import { ChevronDown, ChevronUp, Pin } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useRef, useState, type FocusEvent, type PointerEvent as ReactPointerEvent, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { usePlayerDock } from '../dock'
import { dockAttribute } from '../lib/dock'
import { useCurrentTrack, usePlayer } from '../store'
import { NowPlayingPopups } from './now-playing-background'
import { PlayerBar } from './player-bar'
import { PlayerWindow } from './player-window'

const HIDE_DELAY = 500

const BAR_SPRING = { type: 'spring', stiffness: 380, damping: 36 } as const
const BAR_OUT_Y = 120

const HANDLE_BUTTON =
  'relative grid h-full w-9 place-items-center transition-colors outline-none hover:text-foreground focus-visible:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 before:absolute before:-top-3 before:bottom-0 before:content-[""]'

export function PlayerDock() {
  const track = useCurrentTrack()
  const mode = usePlayerDock((s) => s.mode)
  const barAutoHide = usePlayerDock((s) => s.barAutoHide)
  const nowPlayingOpen = usePlayer((s) => s.nowPlayingOpen)
  const attribute = dockAttribute({ mode, barAutoHide }, !!track)

  useEffect(() => {
    const root = document.documentElement
    root.dataset.playerDock = attribute
    return () => {
      delete root.dataset.playerDock
    }
  }, [attribute])

  return (
    <AnimatePresence initial={false}>
      {mode === 'bar' ? (
        <BarSlot key="bar" autoHide={barAutoHide} />
      ) : track && !nowPlayingOpen ? (
        <NowPlayingPopups key="window" coverArt={track.coverArt}>
          <PlayerWindow track={track} />
        </NowPlayingPopups>
      ) : null}
    </AnimatePresence>
  )
}

function useSidebarGapWidth(): number {
  const [width, setWidth] = useState(0)
  useEffect(() => {
    const gap = document.querySelector<HTMLElement>('[data-slot="sidebar-gap"]')
    if (!gap) return
    const measure = () => setWidth(gap.getBoundingClientRect().width)
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(gap)
    return () => observer.disconnect()
  }, [])
  return width
}

function usePublishBarInset(slotRef: RefObject<HTMLDivElement | null>) {
  useEffect(() => {
    const slot = slotRef.current
    const pill = slot?.querySelector<HTMLElement>('[role="region"]')
    if (!slot || !pill) return
    const root = document.documentElement
    const measure = () => {
      const inset = slot.getBoundingClientRect().right - pill.getBoundingClientRect().right
      root.style.setProperty('--playerbar-inset-right', `${Math.max(0, Math.round(inset))}px`)
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(slot)
    observer.observe(pill)
    return () => {
      observer.disconnect()
      root.style.removeProperty('--playerbar-inset-right')
    }
  }, [slotRef])
}

function BarSlot({ autoHide }: { autoHide: boolean }) {
  const { t } = useTranslation('player')
  const setBarAutoHide = usePlayerDock((s) => s.setBarAutoHide)
  const sidebarWidth = useSidebarGapWidth()
  const slotRef = useRef<HTMLDivElement>(null)
  usePublishBarInset(slotRef)
  const menuOpen = useRef(false)
  const hideTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const [peek, setPeek] = useState(false)
  const hidden = autoHide && !peek

  useEffect(() => () => clearTimeout(hideTimer.current), [])

  useEffect(() => {
    if (!autoHide || !peek) return
    const onPointerDown = (event: PointerEvent) => {
      if (menuOpen.current || (event.target instanceof Node && slotRef.current?.contains(event.target))) return
      setPeek(false)
    }
    document.addEventListener('pointerdown', onPointerDown, true)
    return () => document.removeEventListener('pointerdown', onPointerDown, true)
  }, [autoHide, peek])

  const show = () => {
    clearTimeout(hideTimer.current)
    setPeek(true)
  }

  const scheduleHide = () => {
    clearTimeout(hideTimer.current)
    hideTimer.current = setTimeout(() => {
      const slot = slotRef.current
      if (slot && (menuOpen.current || slot.matches(':hover') || slot.querySelector(':focus-visible'))) return
      setPeek(false)
    }, HIDE_DELAY)
  }

  const onPointerEnter = (event: ReactPointerEvent) => {
    if (event.pointerType !== 'touch') show()
  }

  const onPointerLeave = (event: ReactPointerEvent) => {
    if (event.pointerType !== 'touch') scheduleHide()
  }

  const onFocus = (event: FocusEvent) => {
    if (event.target instanceof Element && event.target.matches(':focus-visible')) show()
  }

  const onMenuOpenChange = (open: boolean) => {
    menuOpen.current = open
    if (open) show()
    else scheduleHide()
  }

  const toggleBar = () => {
    if (hidden) {
      show()
      return
    }
    clearTimeout(hideTimer.current)
    setPeek(false)
    if (!autoHide) setBarAutoHide(true)
  }

  const togglePin = () => {
    clearTimeout(hideTimer.current)
    setPeek(!autoHide)
    setBarAutoHide(!autoHide)
  }

  const barLabel = hidden ? t('dock.showBar') : t('dock.hideBar')
  const pinLabel = autoHide ? t('dock.pinBar') : t('dock.unpinBar')

  return (
    <motion.div
      ref={slotRef}
      data-slot="player-bar"
      className="pointer-events-none fixed right-(--player-panel-w,0px) bottom-0 z-40 transition-[right] duration-200 ease-out"
      style={{ left: sidebarWidth }}
      initial={{ y: BAR_OUT_Y, opacity: 0 }}
      animate={{ y: 0, opacity: 1, transition: { ...BAR_SPRING, delay: 0.08 } }}
      exit={{ y: BAR_OUT_Y, opacity: 0, transition: { ...BAR_SPRING, opacity: { duration: 0.2 } } }}
      onPointerEnter={autoHide ? onPointerEnter : undefined}
      onPointerLeave={autoHide ? onPointerLeave : undefined}
      onFocus={autoHide ? onFocus : undefined}
      onBlur={autoHide ? scheduleHide : undefined}
    >
      {autoHide ? <div aria-hidden className="pointer-events-auto absolute inset-x-0 bottom-0 h-1.5" /> : null}
      <div
        className={cn(
          'group/dock relative pr-[calc(var(--playerbar-gap)+var(--safe-right))] pb-[calc(var(--playerbar-gap)+var(--safe-bottom))] pl-[calc(var(--playerbar-gap)+var(--safe-left))] transition-transform duration-300 ease-out motion-reduce:transition-none [&>*]:pointer-events-auto',
          hidden && 'translate-y-full',
        )}
      >
        <div
          className={cn(
            'glass absolute bottom-full left-1/2 flex h-6 -translate-x-1/2 rounded-t-lg border border-b-0 border-border/60 text-muted-foreground transition-opacity',
            autoHide
              ? 'opacity-100'
              : 'opacity-0 group-hover/dock:opacity-100 has-[:focus-visible]:opacity-100 [@media(hover:none)]:opacity-100',
          )}
        >
          <button
            type="button"
            onClick={toggleBar}
            aria-label={barLabel}
            title={barLabel}
            className={cn(HANDLE_BUTTON, 'rounded-tl-lg before:right-0 before:-left-3')}
          >
            {hidden ? <ChevronUp className="size-4" strokeWidth={2} /> : <ChevronDown className="size-4" strokeWidth={2} />}
          </button>
          <button
            type="button"
            onClick={togglePin}
            aria-label={pinLabel}
            title={pinLabel}
            className={cn(HANDLE_BUTTON, 'rounded-tr-lg before:-right-3 before:left-0', !autoHide && 'text-foreground')}
          >
            <Pin className={cn('size-3.5 transition-transform', autoHide ? 'rotate-45' : 'fill-current')} strokeWidth={2} />
          </button>
        </div>
        <PlayerBar onMenuOpenChange={onMenuOpenChange} />
      </div>
    </motion.div>
  )
}
