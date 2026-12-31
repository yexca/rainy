import { create } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'

import type { Track } from '@/lib/api/types'

export interface TrackSelectionDialog {
  open: boolean
  trackIds: string[]
}

export interface UIState {
  tagEditor: TrackSelectionDialog
  openTagEditor: (trackIds: string[]) => void
  closeTagEditor: () => void

  addToPlaylist: TrackSelectionDialog
  openAddToPlaylist: (trackIds: string[]) => void
  closeAddToPlaylist: () => void

  segments: { open: boolean; track: Track | null }
  openSegments: (track: Track) => void
  closeSegments: () => void

  headerTitle: HeaderTitle | null
  setHeaderTitle: (headerTitle: HeaderTitle | null) => void

  miniPlayerHidden: boolean
  setMiniPlayerHidden: (hidden: boolean) => void

  sidebarOpen: boolean
  setSidebarOpen: (open: boolean) => void

  mascotArt: boolean
  setMascotArt: (on: boolean) => void
  mascotCompanion: boolean
  setMascotCompanion: (on: boolean) => void

  radioTab: boolean
  setRadioTab: (radioTab: boolean) => void
}

export interface HeaderTitle {
  title: string
  shown: boolean
  back?: BackTarget
}

export interface BackTarget {
  to?: string
  fallback?: string
}

const closed: TrackSelectionDialog = { open: false, trackIds: [] }

export const useUI = create<UIState>()(
  persist(
    (set) => ({
      tagEditor: closed,
      openTagEditor: (trackIds) => set({ tagEditor: { open: trackIds.length > 0, trackIds: [...trackIds] } }),
      // Keep the ids while the close animation runs.
      closeTagEditor: () => set((s) => ({ tagEditor: { ...s.tagEditor, open: false } })),

      addToPlaylist: closed,
      openAddToPlaylist: (trackIds) =>
        set({ addToPlaylist: { open: trackIds.length > 0, trackIds: [...trackIds] } }),
      closeAddToPlaylist: () => set((s) => ({ addToPlaylist: { ...s.addToPlaylist, open: false } })),

      segments: { open: false, track: null },
      openSegments: (track) => set({ segments: { open: true, track } }),
      closeSegments: () => set((s) => ({ segments: { ...s.segments, open: false } })),

      headerTitle: null,
      setHeaderTitle: (headerTitle) => set({ headerTitle }),

      miniPlayerHidden: false,
      setMiniPlayerHidden: (miniPlayerHidden) => set({ miniPlayerHidden }),

      sidebarOpen: true,
      setSidebarOpen: (sidebarOpen) => set({ sidebarOpen }),

      mascotArt: true,
      setMascotArt: (mascotArt) => set({ mascotArt }),
      mascotCompanion: true,
      setMascotCompanion: (mascotCompanion) => set({ mascotCompanion }),

      radioTab: false,
      setRadioTab: (radioTab) => set((s) => (s.radioTab === radioTab ? s : { radioTab })),
    }),
    {
      name: 'rainy.ui',
      version: 1,
      storage: createJSONStorage(() => localStorage),
      partialize: (s) => ({
        sidebarOpen: s.sidebarOpen,
        mascotArt: s.mascotArt,
        mascotCompanion: s.mascotCompanion,
        radioTab: s.radioTab,
      }),
    },
  ),
)
