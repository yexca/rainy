import { useEffect, useRef, useState } from 'react'

import { BackButton } from '@/components/back-button'
import { useIsMobile } from '@/hooks/use-media-query'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

export interface DetailNavBarProps {
  title: string
  watch: HTMLElement | null
  parent?: string
  className?: string
}

// Must be a direct child of <Page> (or of a wrapper spanning the whole page) to stay sticky.
export function DetailNavBar({ title, watch, parent, className }: DetailNavBarProps) {
  const isMobile = useIsMobile()
  const barRef = useRef<HTMLDivElement>(null)
  const [collapsed, setCollapsed] = useState(false)
  const setHeaderTitle = useUI((s) => s.setHeaderTitle)

  useEffect(() => {
    const bar = barRef.current
    if (!bar || !watch || typeof IntersectionObserver === 'undefined') return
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
