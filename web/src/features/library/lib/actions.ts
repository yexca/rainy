import type { LucideIcon } from 'lucide-react'
import { createContext, useContext } from 'react'

export interface ActionItem {
  key: string
  label: string
  icon: LucideIcon
  onSelect?: () => void
  href?: string
  download?: boolean
  destructive?: boolean
  disabled?: boolean
  // Two overlays open at once fight over focus and pointer events.
  deferred?: boolean
}

export type ActionGroups = ActionItem[][]

export type ActionMenuKind = 'dropdown' | 'context' | 'sheet'

export interface ActionMenuContextValue {
  kind: ActionMenuKind
  close: () => void
}

export const ActionMenuContext = createContext<ActionMenuContextValue>({ kind: 'dropdown', close: () => {} })

export function useActionMenu(): ActionMenuContextValue {
  return useContext(ActionMenuContext)
}
