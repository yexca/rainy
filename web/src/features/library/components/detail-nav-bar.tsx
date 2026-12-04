import { useEffect, useRef, useState } from 'react'

import { BackButton } from '@/components/back-button'
import { useIsMobile } from '@/hooks/use-media-query'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

export interface DetailNavBarProps {
  /** Shown once `watch` scrolls under the bar (on phones, in the app header). */
  title: string
  /** The hero title element; the bar turns into glass with a small title once it is hidden. */
  watch: HTMLElement | null
  /** Where the back button goes without history to go back through (default Home). */
  parent?: string
  /** Transparent until collapsed (for pages with an artwork backdrop). */
  className?: string
}

/**
 * Sticky top bar for detail pages (album, artist, playlist): back button and a title that fades
 * in when the hero title scrolls away. Mirrors `PageHeader`'s bar, for pages whose title lives in
 * a custom hero instead of a large title. Must be a direct child of `<Page>` (or of a wrapper
 * spanning the whole page) so it stays sticky.
 *
 * Phones draw no bar: the app header shows the back button in place of the logo and, once the
 * hero title has scrolled away, the title (`useUI.headerTitle`). An empty band keeps the hero
 * where it sits below a bar.
 */
export function DetailNavBar({ title, watch, parent, className }: DetailNavBarProps) {
  const isMobile = useIsMobile()
  const barRef = useRef<HTMLDivElement>(null)
  const [collapsed, setCollapsed] = useState(false)
  const setHeaderTitle = useUI((s) => s.setHeaderTitle)

  useEffect(() => {
    const bar = barRef.current
    if (!bar || !watch || typeof IntersectionObserver === 'undefined') return
    // The bar's bottom edge: it sticks below the app header (`--app-header-h`).
    const edge = (Number.parseFloat(getComputedStyle(bar).top) || 0) + bar.offsetHeight
    const observer = new IntersectionObserver(
      ([entry]) => setCollapsed(!entry.isIntersecting && entry.boundingClientRect.top < edge),
      { rootMargin: `-${edge}px 0px 0px 0px`, threshold: 0 },
    )
    observer.observe(watch)
    return () => observer.disconnect()
  }, [watch, isMobile])

  useEffect(() => {
    if (!isMobile) return
    setHeaderTitle({ title, shown: collapsed, back: { fallback: parent } })
    return () => setHeaderTitle(null)
  }, [isMobile, title, collapsed, parent, setHeaderTitle])

  useEffect(() => {
    if (!title) return
    const previous = document.title
    document.title = `${title} · Rainy`
    return () => {
      document.title = previous
    }
  }, [title])

  if (isMobile) {
    return (
      <>
        {/* Where a bar would stick: the hero title is collapsed once it has scrolled above this line. */}
        <div ref={barRef} aria-hidden className="sticky top-(--app-header-h) h-0" />
        <div aria-hidden className="h-11" />
      </>
    )
  }

  return (
    <div
      ref={barRef}
      className={cn(
        'ui-chrome bleed-x page-x sticky top-(--app-header-h) z-30',
        collapsed && 'glass-bar',
        className,
      )}
    >
      <div className="flex h-12 min-w-0 items-center gap-1">
        <BackButton target={{ fallback: parent }} />
        <span
          aria-hidden={!collapsed}
          className={cn(
            'truncate text-sm font-semibold transition-opacity duration-200',
            collapsed ? 'opacity-100' : 'opacity-0',
          )}
        >
          {title}
        </span>
      </div>
    </div>
  )
}
