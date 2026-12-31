import { createContext, useContext, type CSSProperties } from 'react'

export interface PopupSurfaceColors {
  top: string
  bottom: string
}

export const PopupSurfaceContext = createContext<PopupSurfaceColors | null>(null)

export interface PopupSurfaceProps {
  'data-surface'?: 'player'
  className?: string
  style?: CSSProperties
}

export function usePopupSurface(style?: CSSProperties): PopupSurfaceProps {
  const colors = useContext(PopupSurfaceContext)
  if (!colors) return { style }
  return {
    'data-surface': 'player',
    className: 'dark',
    style: { '--surface-top': colors.top, '--surface-bottom': colors.bottom, ...style } as CSSProperties,
  }
}
