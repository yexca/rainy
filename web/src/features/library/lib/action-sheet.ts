import type { ReactNode } from 'react'
import { create } from 'zustand'

import type { PopupSurfaceColors } from '@/hooks/use-popup-surface'

export interface ActionSheetContent {
  label: string
  header?: ReactNode
  body: ReactNode
  surface: PopupSurfaceColors | null
}

interface ActionSheetState {
  owner: string | null
  open: boolean
  content: ActionSheetContent | null
  trigger: HTMLElement | null
  show: (owner: string, content: ActionSheetContent, trigger: HTMLElement | null) => void
  update: (owner: string, content: ActionSheetContent) => void
  close: () => void
}

export const useActionSheet = create<ActionSheetState>()((set) => ({
  owner: null,
  open: false,
  content: null,
  trigger: null,
  show: (owner, content, trigger) => set({ owner, open: true, content, trigger }),
  update: (owner, content) => set((s) => (s.open && s.owner === owner ? { content } : s)),
  close: () => set((s) => (s.open ? { open: false } : s)),
}))
