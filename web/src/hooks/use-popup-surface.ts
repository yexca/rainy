import { createContext, useContext, type CSSProperties } from 'react'

/** The two colours of a surface that paints its own background (the Now Playing cover gradient). */
export interface PopupSurfaceColors {
  top: string
  bottom: string
}

/**
 * Popups opened inside a surface that paints its own background (full-screen Now Playing, the
 * floating window) take that surface's colours instead of the page theme: menus, popovers,
 * selects and action sheets become dark glass in its colours with white text
 * (`[data-surface="player"]` in index.css). Context reaches the popups through their portals.
 * Dialogs reset it to `null`: they belong to the page.
 */
export const PopupSurfaceContext = createContext<PopupSurfaceColors | null>(null)

export interface PopupSurfaceProps {
  'data-surface'?: 'player'
  /** `dark`, so the popup's contents use their dark variants. */
  className?: string
  style?: CSSProperties
}

/** Props for a popup's content element, merged with its own `style`: inside a surface, its colours. */
export function usePopupSurface(style?: CSSProperties): PopupSurfaceProps {
  const colors = useContext(PopupSurfaceContext)
  if (!colors) return { style }
  return {
    'data-surface': 'player',
    className: 'dark',
    style: { '--surface-top': colors.top, '--surface-bottom': colors.bottom, ...style } as CSSProperties,
  }
}
