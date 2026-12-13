/**
 * State of the Folders view: the tracks checked in the open folder (shift-click selects a range in
 * folder order) and two on/off preferences kept in localStorage.
 */
import { useMemo, useState } from 'react'

const EMPTY: ReadonlySet<string> = new Set()

interface SelectionState {
  /** `libraryId:dir` of the folder the ids belong to; another folder starts with nothing selected. */
  key: string
  ids: ReadonlySet<string>
  anchorId: string | null
}

export interface FolderSelection {
  /** Checked ids of the open folder. */
  selected: ReadonlySet<string>
  /** Checked ids in folder order. */
  selectedIds: string[]
  allSelected: boolean
  someSelected: boolean
  toggle: (id: string, shiftKey: boolean) => void
  toggleAll: () => void
  clear: () => void
  /** Start `key` (the folder being opened) with nothing selected. */
  reset: (key: string) => void
}

/** Selection of `trackIds` (the open folder's playable tracks, in order) for the folder `folderKey`. */
export function useFolderSelection(folderKey: string, trackIds: readonly string[]): FolderSelection {
  const [state, setState] = useState<SelectionState>({ key: folderKey, ids: EMPTY, anchorId: null })
  const selected = state.key === folderKey ? state.ids : EMPTY
  const selectedIds = useMemo(() => trackIds.filter((id) => selected.has(id)), [trackIds, selected])
  const allSelected = trackIds.length > 0 && selectedIds.length === trackIds.length

  const toggle = (id: string, shiftKey: boolean) => {
    setState((prev) => {
      const currentIds = prev.key === folderKey ? prev.ids : EMPTY
      const anchor = prev.key === folderKey ? prev.anchorId : null
      const next = new Set(currentIds)

      if (shiftKey && anchor && anchor !== id) {
        const start = trackIds.indexOf(anchor)
        const end = trackIds.indexOf(id)
        if (start >= 0 && end >= 0) {
          const [lo, hi] = start < end ? [start, end] : [end, start]
          const shouldSelect = !currentIds.has(id)
          for (let i = lo; i <= hi; i++) {
            if (shouldSelect) next.add(trackIds[i])
            else next.delete(trackIds[i])
          }
          return { key: folderKey, ids: next, anchorId: id }
        }
      }

      if (next.has(id)) next.delete(id)
      else next.add(id)
      return { key: folderKey, ids: next, anchorId: id }
    })
  }

  const toggleAll = () => {
    if (trackIds.length === 0) return
    setState({ key: folderKey, ids: allSelected ? EMPTY : new Set(trackIds), anchorId: null })
  }

  return {
    selected,
    selectedIds,
    allSelected,
    someSelected: selectedIds.length > 0 && !allSelected,
    toggle,
    toggleAll,
    clear: () => setState({ key: folderKey, ids: EMPTY, anchorId: null }),
    reset: (key) => setState({ key, ids: EMPTY, anchorId: null }),
  }
}

function readStoredFlag(key: string): boolean {
  try {
    return window.localStorage.getItem(key) === '1'
  } catch {
    return false
  }
}

function writeStoredFlag(key: string, enabled: boolean): void {
  try {
    if (enabled) window.localStorage.setItem(key, '1')
    else window.localStorage.removeItem(key)
  } catch {
    // Ignore storage quota or privacy-mode failures.
  }
}

/** An on/off preference remembered in localStorage under `key`, and a toggle that saves it. */
export function useStoredFlag(key: string): [boolean, () => void] {
  const [enabled, setEnabled] = useState(() => readStoredFlag(key))
  const toggle = () => {
    setEnabled((prev) => {
      const next = !prev
      writeStoredFlag(key, next)
      return next
    })
  }
  return [enabled, toggle]
}
