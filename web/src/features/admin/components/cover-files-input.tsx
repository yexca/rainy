import { DndContext, KeyboardSensor, PointerSensor, closestCenter, useSensor, useSensors, type DragEndEvent } from '@dnd-kit/core'
import { SortableContext, arrayMove, rectSortingStrategy, sortableKeyboardCoordinates, useSortable } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { X } from 'lucide-react'
import { useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { chipFieldKey } from '@/lib/multi-value'
import { cn } from '@/lib/utils'

/** The patterns of `coverArtFiles` (comma-separated, by priority), trimmed and without repeats. */
function patternsOf(value: string): string[] {
  return [...new Set(value.split(',').map((p) => p.trim()).filter(Boolean))]
}

/**
 * Admin › Settings › Cover image files: the folder image patterns as chips whose order is their
 * priority. Drag a chip (or focus it, Space, then the arrow keys) to reorder, × removes it, and
 * the field after the chips adds patterns (Enter or a comma). The value stays the comma-separated
 * setting.
 */
export function CoverFilesInput({
  id,
  value,
  onChange,
  invalid,
}: {
  id?: string
  value: string
  onChange: (value: string) => void
  invalid?: boolean
}) {
  const { t } = useTranslation('admin')
  const patterns = patternsOf(value)
  const [draft, setDraft] = useState('')
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  const set = (next: string[]) => onChange(next.join(','))
  const commit = () => {
    const added = draft.split(',').map((p) => p.trim()).filter((p) => p && !patterns.includes(p))
    if (added.length > 0) set([...patterns, ...new Set(added)])
    setDraft('')
  }
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    const action = chipFieldKey(event.nativeEvent, { text: draft, hasValues: patterns.length > 0, commitKeys: [','] })
    if (action === 'commit') {
      event.preventDefault()
      commit()
    } else if (action === 'remove-last') {
      set(patterns.slice(0, -1))
    }
  }
  const onDragEnd = ({ active, over }: DragEndEvent) => {
    if (!over || active.id === over.id) return
    const from = patterns.indexOf(String(active.id))
    const to = patterns.indexOf(String(over.id))
    if (from >= 0 && to >= 0) set(arrayMove(patterns, from, to))
  }

  return (
    <div
      className={cn(
        'flex min-h-9 flex-wrap items-center gap-1.5 rounded-md border border-input bg-transparent p-1 shadow-xs transition-[color,box-shadow] focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50 dark:bg-input/30',
        invalid && 'border-destructive ring-destructive/20 dark:ring-destructive/40',
      )}
    >
      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
        <SortableContext items={patterns} strategy={rectSortingStrategy}>
          <ol className="contents" aria-label={t('settings.coverFiles.order')}>
            {patterns.map((pattern, index) => (
              <PatternChip key={pattern} pattern={pattern} index={index} onRemove={() => set(patterns.filter((p) => p !== pattern))} />
            ))}
          </ol>
        </SortableContext>
      </DndContext>
      <input
        id={id}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        onKeyDown={onKeyDown}
        onBlur={commit}
        placeholder={t('settings.coverFiles.add')}
        aria-label={t('settings.coverFiles.add')}
        aria-invalid={invalid || undefined}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        className="h-11 min-w-28 flex-1 bg-transparent px-1.5 font-mono text-base outline-none md:text-sm placeholder:font-sans placeholder:text-muted-foreground md:h-7"
      />
    </div>
  )
}

function PatternChip({ pattern, index, onRemove }: { pattern: string; index: number; onRemove: () => void }) {
  const { t } = useTranslation('admin')
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({ id: pattern })
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={cn(
        'flex h-11 items-center rounded-md bg-muted text-sm md:h-7',
        isDragging && 'z-10 shadow-md ring-1 ring-border',
      )}
    >
      <button
        type="button"
        ref={setActivatorNodeRef}
        {...attributes}
        {...listeners}
        aria-label={t('settings.coverFiles.move', { pattern, position: index + 1 })}
        className="flex h-full cursor-grab touch-none items-center gap-1.5 rounded-l-md pr-1 pl-2 outline-none focus-visible:ring-2 focus-visible:ring-ring/50 active:cursor-grabbing"
      >
        <span className="tnum text-[11px] text-muted-foreground" aria-hidden>
          {index + 1}
        </span>
        <span className="font-mono">{pattern}</span>
      </button>
      <button
        type="button"
        onClick={onRemove}
        aria-label={t('settings.coverFiles.remove', { pattern })}
        className="grid h-full w-8 place-items-center rounded-r-md text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 md:w-6"
      >
        <X className="size-3.5" aria-hidden />
      </button>
    </li>
  )
}
