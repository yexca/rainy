import { useEffect, useRef, useState, type ReactNode } from 'react'

import { BackButton } from '@/components/back-button'
import { useIsMobile } from '@/hooks/use-media-query'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

export interface PageHeaderProps {
  /** Page title (also used for the collapsed bar and `document.title`). */
  title: string
  /**
   * Sits on the title's baseline, to its right, and moves to the next line when it does not fit
   * there; the header keeps its height when it is absent or loads later (counts).
   */
  subtitle?: ReactNode
  /** Primary actions: right of the title on desktop, below it on mobile. */
  actions?: ReactNode
  /** Compact control aligned inline to the right of the heading on mobile. */
  titleAction?: ReactNode
  /** Compact icon buttons in the top bar; on phones (no top bar) they sit beside the large title. */
  navActions?: ReactNode
  /**
   * Back button: `true` = history back (falls back to Home), a string = link target. On phones it
   * takes the logo's place in the app header.
   */
  back?: boolean | string
  /**
   * `false`: no top bar of its own on tablets and desktops either. The collapsed title shows in
   * the app header instead (styles without an app header show none), so `back` and `navActions`
   * have nowhere to go there.
   */
  bar?: boolean
  /** Extra content below the title block (tabs, filters, search field…). */
  children?: ReactNode
  /**
   * Set `document.title` to "<title> · Rainy" (default true); a string names the document instead
   * (a manager section's open tab, while the page title is the section).
   */
  documentTitle?: boolean | string
  className?: string
}

/**
 * Page title block.
 *
 * - Mobile: iOS large title (34/41 bold) and no top bar of its own, so a phone shows one header:
 *   once the title scrolls away, the app header shows it after the logo, like Home's greeting;
 *   with `back`, the back button takes the logo's place and the title follows it.
 * - Desktop: `text-3xl` title with subtitle + actions; on scroll the bar shows the title with
 *   the subtitle beside it.
 * - `bar={false}`: the bar is left out on every screen and the app header shows the title on
 *   scroll.
 *
 * Must be rendered directly inside a `.page-x` container (`<Page>`): the sticky bar bleeds to the
 * edges and, rendered beside the `<header>`, sticks for as long as that container scrolls.
 * Collapsing uses an IntersectionObserver on the large title (no scroll listeners).
 */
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
  // Phones keep the app header on screen and draw no second bar: the back button and the small
  // title go there.
  const ownBar = bar && !isMobile
  const barRef = useRef<HTMLDivElement>(null)
  const titleRef = useRef<HTMLHeadingElement>(null)
  const [collapsed, setCollapsed] = useState(false)
  const setHeaderTitle = useUI((s) => s.setHeaderTitle)

  useEffect(() => {
    const bar = barRef.current
    const heading = titleRef.current
    if (!bar || !heading || typeof IntersectionObserver === 'undefined') return
    // The bar's bottom edge: it sticks below the app header (`--app-header-h`).
    const edge = (Number.parseFloat(getComputedStyle(bar).top) || 0) + bar.offsetHeight
    const observer = new IntersectionObserver(
      ([entry]) => {
        // Collapsed once the large title is fully hidden under the bar (and not below the fold).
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

  // The bar is the header's sibling, not its child: a sticky element only sticks inside its
  // parent, so inside the short <header> it would scroll away with the title. Here its parent is
  // the <Page>, so it stays pinned for the whole page.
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
            // Without a bar the title keeps the place it has below one.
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
