import { X } from 'lucide-react'

import { keepButtonKeys } from '@/lib/command-keys'

/**
 * Recent-search chip surface, shared by the Spotlight palette and the Search page. Touch keeps an
 * inline remove button (`RecentChipRemove`); a mouse shows it as a corner badge on hover.
 */
export const recentChipClass =
  'group/chip relative flex h-9 max-w-full items-center gap-0.5 rounded-full bg-secondary py-0 pr-1 pl-3.5 text-sm pointer-coarse:active:bg-accent pointer-fine:h-8 pointer-fine:px-3 pointer-fine:text-[13px]'

export function RecentChipRemove({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <button
      type="button"
      aria-label={label}
      onMouseDown={(event) => event.preventDefault()}
      onKeyDown={keepButtonKeys}
      onClick={(event) => {
        event.stopPropagation()
        onRemove()
      }}
      className="z-10 grid shrink-0 place-items-center rounded-full pointer-coarse:relative pointer-coarse:size-6 pointer-coarse:text-muted-foreground pointer-coarse:after:absolute pointer-coarse:after:-inset-2 pointer-fine:absolute pointer-fine:-top-1.5 pointer-fine:-right-1 pointer-fine:size-[18px] pointer-fine:bg-muted-foreground pointer-fine:text-background pointer-fine:opacity-0 pointer-fine:shadow-sm pointer-fine:transition-opacity pointer-fine:group-hover/chip:opacity-100 pointer-fine:hover:bg-foreground pointer-fine:focus-visible:opacity-100"
    >
      <X className="size-3 text-current pointer-fine:size-2.5" strokeWidth={2.5} aria-hidden />
    </button>
  )
}
