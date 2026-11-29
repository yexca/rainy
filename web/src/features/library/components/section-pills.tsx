import { cn } from '@/lib/utils'

/** Slim capsule pills that switch what a section shows; pass them as `SectionHeader` tabs. */
export function SectionPills<T extends string>({
  value,
  options,
  onChange,
  label,
}: {
  value: T
  options: readonly { value: T; label: string }[]
  onChange: (value: T) => void
  label: string
}) {
  return (
    <div role="tablist" aria-label={label} className="inline-flex items-center gap-0.5 rounded-full bg-muted/70 p-0.5">
      {options.map((option) => {
        const isSelected = option.value === value
        return (
          <button
            key={option.value}
            type="button"
            role="tab"
            aria-selected={isSelected}
            onClick={() => onChange(option.value)}
            className={cn(
              'relative rounded-full px-3 py-1 text-xs font-medium whitespace-nowrap transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/50',
              // Expand touch hit area to >= 44px height on mobile while keeping a slim capsule visually.
              'after:absolute after:-inset-y-2 after:inset-x-0 md:after:hidden',
              isSelected
                ? 'bg-background text-foreground shadow-2xs immersive:bg-foreground/15'
                : 'text-muted-foreground hover:text-foreground',
            )}
          >
            {option.label}
          </button>
        )
      })}
    </div>
  )
}
