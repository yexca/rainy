import { X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { MascotArt, type MascotPose } from '@/components/mascot'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

import { useMascotDuck } from '../hooks/use-mascot-duck'
import { useCurrentTrack, usePlayer } from '../store'

/** Paused this long, she dozes off. */
const SLEEP_AFTER_MS = 2 * 60_000
const BUBBLE_MS = 4_000
const POSES: MascotPose[] = ['idle', 'listening', 'sleeping']

/**
 * The mascot in the bottom-right corner (tablet and desktop; docs/development/design.md#mascot).
 * She listens while music plays, waves when paused and dozes off after a while. Clicking her
 * shows a short line; the × hides her (Settings › Mascot brings her back).
 *
 * Sits on top of the player chrome: on the floating bottom bar near its right end (`--player-clearance`,
 * `--playerbar-inset-right`),
 * and beside the floating window (`--mascot-right`, index.css). While shown she publishes
 * `<html data-mascot-companion>`, which reserves her height (`--mascot-reserve`) at the end of
 * pages and under sticky action bars; only her outline (`mascot-hit`) takes clicks, and the ×
 * only while it shows (she is hovered or it has focus). Where a control of the page would end up
 * under her she ducks behind the chrome until it is clear (`useMascotDuck`); keyboard focus brings
 * her up.
 */
export function MascotCompanion() {
  const { t } = useTranslation()
  const setCompanion = useUI((s) => s.setMascotCompanion)
  const isPlaying = usePlayer((s) => s.isPlaying)
  const track = useCurrentTrack()
  const [sleepy, setSleepy] = useState(false)
  const [line, setLine] = useState<string | null>(null)
  const bubbleTimer = useRef<number | undefined>(undefined)
  const placeRef = useRef<HTMLDivElement>(null)
  const ducked = useMascotDuck(placeRef)

  useEffect(() => {
    if (isPlaying) return
    const id = window.setTimeout(() => setSleepy(true), SLEEP_AFTER_MS)
    return () => {
      window.clearTimeout(id)
      setSleepy(false)
    }
  }, [isPlaying])

  useEffect(() => () => window.clearTimeout(bubbleTimer.current), [])

  useEffect(() => {
    const root = document.documentElement
    root.dataset.mascotCompanion = ''
    return () => {
      delete root.dataset.mascotCompanion
    }
  }, [])

  const pose: MascotPose = isPlaying ? 'listening' : sleepy ? 'sleeping' : 'idle'

  const speak = () => {
    let next: string
    if (isPlaying && track) next = t('mascot.lines.playing', { title: track.title })
    else if (sleepy) next = t('mascot.lines.sleeping')
    else {
      const idle = t('mascot.lines.idle', { returnObjects: true }) as string[]
      next = idle[Math.floor(Math.random() * idle.length)]
    }
    setLine(next)
    window.clearTimeout(bubbleTimer.current)
    bubbleTimer.current = window.setTimeout(() => setLine(null), BUBBLE_MS)
  }

  const hide = () => {
    setCompanion(false)
    toast(t('mascot.hidden'))
  }

  return (
    // Clipped below her feet (3px left for the focus ring), so she ducks behind the glass bar unseen.
    <div
      ref={placeRef}
      data-slot="mascot-companion"
      data-ducked={ducked || undefined}
      className="group pointer-events-none fixed right-(--mascot-right) bottom-(--player-clearance) z-30 transition-[bottom,right] duration-300 ease-out [clip-path:inset(-12rem_-12rem_-3px)] xl:right-[calc(var(--mascot-right)+var(--player-panel-w,0px))]"
    >
      {line && !ducked ? (
        <p
          role="status"
          className="absolute right-3 bottom-full mb-1 w-max max-w-56 rounded-2xl rounded-br-sm border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-lg animate-in fade-in slide-in-from-bottom-1"
        >
          {line}
        </p>
      ) : null}
      <div
        className={cn(
          'transition-transform duration-300 ease-out motion-reduce:transition-none',
          ducked ? 'translate-y-[calc(100%+4px)] has-focus-visible:translate-y-0' : '[&>.mascot-hit]:pointer-events-auto',
        )}
      >
        <button
          type="button"
          onClick={speak}
          aria-label={t('mascot.companionLabel')}
          className="mascot-hit relative block h-28 w-[7.25rem] rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-ring lg:h-32 lg:w-[8.25rem]"
        >
          {POSES.map((p) => (
            <MascotArt
              key={p}
              pose={p}
              className={cn(
                'absolute right-0 bottom-0 h-full origin-bottom transition-opacity duration-500',
                p === pose ? 'opacity-100' : 'opacity-0',
                p === 'listening' && 'motion-safe:animate-mascot-sway',
              )}
            />
          ))}
        </button>
        <button
          type="button"
          onClick={hide}
          aria-label={t('mascot.hide')}
          title={t('mascot.hide')}
          className="pointer-events-none absolute top-0 left-0 grid size-7 place-items-center rounded-full border bg-background/90 text-muted-foreground opacity-0 shadow-sm backdrop-blur transition-opacity group-hover:pointer-events-auto group-hover:opacity-100 hover:text-foreground focus-visible:pointer-events-auto focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <X className="size-3.5" aria-hidden />
        </button>
      </div>
    </div>
  )
}
