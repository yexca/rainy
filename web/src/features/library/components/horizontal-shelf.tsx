import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Children, useEffect, useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { SectionHeader } from './section-header'

const ITEM_WIDTH = {
  /** Album / playlist cards. */
  md: 'w-[calc((100%-1rem)/2.3)] sm:w-[calc((100%-2rem)/3.3)] md:w-44 lg:w-48',
  /** Artist circles. */
  sm: 'w-[calc((100%-2rem)/3.2)] sm:w-32 md:w-36 lg:w-40',
  /** Editorial feature posters ("Made for You"). */
  poster: 'w-[calc((100%-1rem)/1.32)] sm:w-64 md:w-72 lg:w-80',
  /** Wide tiles. */
  lg: 'w-[calc((100%-1rem)/1.6)] sm:w-64 md:w-72',
  /** Columns of song rows: one and a peek of the next on phones, three side by side on desktops. */
  column: 'w-[calc((100%-1rem)/1.12)] sm:w-[calc((100%-1rem)/2.1)] lg:w-[calc((100%-2.5rem)/3)]',
} as const

export interface HorizontalShelfProps {
  title: ReactNode
  /** Inline filter/mode pills rendered beside the section heading. */
  tabs?: ReactNode
  /** "See all" target. */
  to?: string
  /** Extra header controls. */
  actions?: ReactNode
  itemSize?: keyof typeof ITEM_WIDTH
  id?: string
  children: ReactNode
  className?: string
}

/**
 * A titled, horizontally scrolling row with snap points (Apple Music shelves). It bleeds to the
 * screen edges on phones; from tablets up a side with items scrolled past it fades them out (`gutter-fade-x`) and
 * hover reveals previous / next page buttons.
 */
export function HorizontalShelf({ title, tabs, to, actions, itemSize = 'md', id, children, className }: HorizontalShelfProps) {
  const { t } = useTranslation()
  const generatedId = useId()
  const headingId = id ?? generatedId
  const [scroller, setScroller] = useState<HTMLDivElement | null>(null)
  const [edges, setEdges] = useState({ start: true, end: true })

  useEffect(() => {
    if (!scroller) return
    const update = () => {
      const start = scroller.scrollLeft <= 2
      const end = scroller.scrollLeft + scroller.clientWidth >= scroller.scrollWidth - 2
      setEdges((prev) => (prev.start === start && prev.end === end ? prev : { start, end }))
    }
    const observer = new ResizeObserver(update)
    observer.observe(scroller)
    scroller.addEventListener('scroll', update, { passive: true })
    return () => {
      observer.disconnect()
      scroller.removeEventListener('scroll', update)
    }
  }, [scroller])

  const page = (direction: 1 | -1) => {
    if (!scroller) return
    scroller.scrollBy({ left: direction * scroller.clientWidth * 0.85, behavior: 'smooth' })
  }

  const arrow =
    'absolute top-[calc(50%-2.25rem)] z-10 hidden size-9 -translate-y-1/2 place-items-center rounded-full glass border border-border/60 text-foreground shadow-md transition-opacity hover:bg-background md:grid'

  return (
    <section aria-labelledby={headingId} className={cn('mt-8 first:mt-2 md:mt-10', className)}>
      <SectionHeader id={headingId} title={title} tabs={tabs} to={to} actions={actions} />
      <div className="group/shelf relative">
        <div
          ref={setScroller}
          data-more-start={edges.start ? undefined : ''}
          data-more-end={edges.end ? undefined : ''}
          className="bleed-x page-x gutter-fade-x scrollbar-none flex snap-x snap-mandatory gap-4 overflow-x-auto overscroll-x-contain pb-2 md:gap-5"
        >
          {Children.map(children, (child) =>
            child ? <div className={cn('shrink-0 snap-start', ITEM_WIDTH[itemSize])}>{child}</div> : null,
          )}
        </div>
        <button
          type="button"
          aria-label={t('library:actions.scrollBack')}
          onClick={() => page(-1)}
          className={cn(arrow, '-left-3 opacity-0 group-hover/shelf:opacity-100', edges.start && 'pointer-events-none opacity-0!')}
        >
          <ChevronLeft className="size-5" strokeWidth={2} />
        </button>
        <button
          type="button"
          aria-label={t('library:actions.scrollForward')}
          onClick={() => page(1)}
          className={cn(arrow, '-right-3 opacity-0 group-hover/shelf:opacity-100', edges.end && 'pointer-events-none opacity-0!')}
        >
          <ChevronRight className="size-5" strokeWidth={2} />
        </button>
      </div>
    </section>
  )
}
