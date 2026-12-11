/**
 * Global UI state (docs/architecture/contract.md §9.2): cross-feature dialog openers and shell preferences.
 *
 *   const openTagEditor = useUI((s) => s.openTagEditor)
 *   openTagEditor(tracks.map((t) => t.id))
 *
 * The shell mounts the hosts that react to it: `<TagEditorHost/>`, `<AddToPlaylistHost/>` and
 * `<SegmentsHost/>` (mounted by `<AddToPlaylistHost/>`).
 */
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

  /** The songs inside one track's file (`<SegmentsHost/>`). */
  segments: { open: boolean; track: Track | null }
  openSegments: (track: Track) => void
  closeSegments: () => void

  /**
   * The title of a page without a top bar of its own (`PageHeader bar={false}`, and every page on
   * phones), for the app header; `shown` once the page's title has scrolled away.
   */
  headerTitle: HeaderTitle | null
  setHeaderTitle: (headerTitle: HeaderTitle | null) => void

  /**
   * Phones: a page bar covers the tab bar (the manager's selection actions), so the shell hides
   * the mini player above it until the bar goes.
   */
  miniPlayerHidden: boolean
  setMiniPlayerHidden: (hidden: boolean) => void

  /** Desktop sidebar expanded (persisted). Tablets always show the icon rail. */
  sidebarOpen: boolean
  setSidebarOpen: (open: boolean) => void

  /** Mascot illustrations on empty, error and sign-in screens (persisted). */
  mascotArt: boolean
  setMascotArt: (on: boolean) => void
  /** Mascot companion in the bottom-right corner on tablets and desktops (persisted). */
  mascotCompanion: boolean
  setMascotCompanion: (on: boolean) => void

  /**
   * Whether Radio had a station or a program show when last looked up (persisted), so phones lay
   * out the tab bar for it before the lists load (`useRadioAvailable`).
   */
  radioTab: boolean
  setRadioTab: (radioTab: boolean) => void
}

export interface HeaderTitle {
  title: string
  shown: boolean
  /** Phones: the app header puts a back button in place of the logo. */
  back?: BackTarget
}

/** Where a back button goes: `to`, else history back, else `fallback` (default Home). */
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
