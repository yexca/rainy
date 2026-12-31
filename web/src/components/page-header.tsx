import { useEffect, useRef, useState, type ReactNode } from 'react'

import { BackButton } from '@/components/back-button'
import { useIsMobile } from '@/hooks/use-media-query'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

export interface PageHeaderProps {
  title: string
  subtitle?: ReactNode
  actions?: ReactNode
  titleAction?: ReactNode
  navActions?: ReactNode
  back?: boolean | string
  bar?: boolean
  children?: ReactNode
  documentTitle?: boolean | string
  className?: string
}

export function PageHeader({
  title,
  subtitle,
  actions,
  titleAction,
  navActions,
  back,
  bar = true,
  children,
  documentTitle = true,
  className,
}: PageHeaderProps) {
  const isMobile = useIsMobile()
  const ownBar = bar && !isMobile
  const barRef = useRef<HTMLDivElement>(null)
  const titleRef = useRef<HTMLHeadingElement>(null)
  const [collapsed, setCollapsed] = useState(false)
  const setHeaderTitle = useUI((s) => s.setHeaderTitle)

  useEffect(() => {
    const bar = barRef.current
    const heading = titleRef.current
    if (!bar || !heading || typeof IntersectionObserver === 'undefined') return
    const edge = (Number.parseFloat(getComputedStyle(bar).top) || 0) + bar.offsetHeight
    const observer = new IntersectionObserver(
      ([entry]) => {
        setCollapsed(!entry.isIntersecting && entry.boundingClientRect.top < edge)
      },
      { rootMargin: `-${edge}px 0px 0px 0px`, threshold: 0 },
    )
    observer.observe(heading)
    return () => observer.disconnect()
  }, [isMobile, ownBar])

  useEffect(() => {
    if (ownBar) return
    const target = isMobile && back ? (typeof back === 'string' ? { to: back } : {}) : undefined
    setHeaderTitle({ title, shown: collapsed, back: target })
    return () => setHeaderTitle(null)
  }, [ownBar, isMobile, back, title, collapsed, setHeaderTitle])

  const docTitle = typeof documentTitle === 'string' ? documentTitle : documentTitle ? title : null
  useEffect(() => {
    if (docTitle === null) return
    const previous = document.title
    document.title = docTitle ? `${docTitle} · Rainy` : 'Rainy'
    return () => {
      document.title = previous
    }
  }, [docTitle])

  const headingAction =
    isMobile && navActions ? (
      <div className="flex items-center gap-1">
        {titleAction}
        {navActions}
      </div>
    ) : (
      titleAction
    )

  return (
    <>
      {ownBar ? (
        <div
          ref={barRef}
          className={cn('ui-chrome bleed-x page-x sticky top-(--app-header-h) z-30', collapsed && 'glass-bar')}
        >
          <div className="flex h-(--page-bar-h) items-center gap-1">
            <div className="flex min-w-0 flex-1 items-center gap-1">
              {back ? <BackButton target={typeof back === 'string' ? { to: back } : {}} /> : null}
              <span
                aria-hidden={!collapsed}
                className={cn(
                  'flex min-w-0 items-baseline gap-2 transition-opacity duration-200',
                  collapsed ? 'opacity-100' : 'opacity-0',
                )}
              >
                <span className="truncate text-sm font-semibold">{title}</span>
                {subtitle ? <span className="tnum shrink-0 text-xs text-muted-foreground">{subtitle}</span> : null}
              </span>
            </div>
            {navActions ? <div className="flex shrink-0 items-center gap-1">{navActions}</div> : null}
          </div>
        </div>
      ) : (
        // Where a bar would stick: the title is collapsed once it has scrolled above this line.
        <div ref={barRef} aria-hidden className="sticky top-(--app-header-h) h-0" />
      )}

      <header className={className}>
        <div
          className={cn(
            'pb-4 md:flex md:items-end md:justify-between md:gap-6 md:pb-6',
            ownBar ? 'pt-1 md:pt-2' : 'pt-12 md:pt-14',
          )}
        >
          <div className={cn('min-w-0', headingAction && 'flex items-center justify-between gap-3 md:block')}>
            <div className="flex min-w-0 flex-wrap items-baseline gap-x-3">
              <h1
                ref={titleRef}
                className="min-w-0 text-[34px] leading-[41px] font-bold tracking-tight text-balance break-words md:text-3xl"
              >
                {title}
              </h1>
              {subtitle ? <div className="tnum min-w-0 text-[15px] text-muted-foreground md:text-sm">{subtitle}</div> : null}
            </div>
            {headingAction ? <div className="shrink-0 md:hidden">{headingAction}</div> : null}
          </div>
          {actions ? <div className="mt-4 flex flex-wrap items-center gap-2 md:mt-0 md:shrink-0">{actions}</div> : null}
        </div>

        {children}
      </header>
    </>
  )
}
