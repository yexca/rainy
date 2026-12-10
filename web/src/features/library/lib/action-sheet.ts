import type { ReactNode } from 'react'
import { create } from 'zustand'

import type { PopupSurfaceColors } from '@/hooks/use-popup-surface'

/** What the phone action sheet shows: the menu's name, header and action list. */
export interface ActionSheetContent {
  label: string
  header?: ReactNode
  body: ReactNode
  /** The opener's popup surface (Now Playing colours), or `null` for the page theme. */
  surface: PopupSurfaceColors | null
}

interface ActionSheetState {
  /** The menu that opened the sheet (its `useId`); kept through the exit animation. */
  owner: string | null
  open: boolean
  content: ActionSheetContent | null
  /** Where focus returns once the sheet has closed, if it is still in the page. */
  trigger: HTMLElement | null
  show: (owner: string, content: ActionSheetContent, trigger: HTMLElement | null) => void
  /** The open menu's latest render; ignored from any other menu. */
  update: (owner: string, content: ActionSheetContent) => void
  close: () => void
}

/**
 * The one phone action sheet (`<ActionSheetHost/>`). Menus only open it, so a sheet outlives
 * the row that opened it, such as a virtual list row unmounted while the sheet is up.
 */
export const useActionSheet = create<ActionSheetState>()((set) => ({
  owner: null,
  open: false,
  content: null,
  trigger: null,
  show: (owner, content, trigger) => set({ owner, open: true, content, trigger }),
  update: (owner, content) => set((s) => (s.open && s.owner === owner ? { content } : s)),
  close: () => set((s) => (s.open ? { open: false } : s)),
}))
