import { RotateCcw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import type { TrackTags } from '@/lib/api/types'
import { cn } from '@/lib/utils'

import { FIELD_BY_ID, type FieldId } from '../lib/tag-fields'
import { setFieldValues, trackField } from '../lib/tag-state'
import { DraftInput } from './draft-input'
import type { FieldProps } from './field-row'

const PAGE = 50
const ROW_FIELDS = ['trackNumber', 'title', 'discNumber'] as const satisfies readonly FieldId[]
const COLUMNS = 'grid grid-cols-[3.25rem_minmax(0,1fr)_3rem_2rem] items-center gap-2 sm:grid-cols-[3.5rem_minmax(0,1fr)_3.5rem_2rem]'

function stem(item: TrackTags): string {
  return (item.file.path || item.track.path).split('/').pop()?.replace(/\.[^.]+$/, '') ?? ''
}

/**
 * Several tracks: each track's number, title and disc, editable in place. Tool results (auto
 * number, tags from file name) show up here as they land in the draft.
 */
export function TrackList({ items, edits, onEditsChange, disabled }: FieldProps) {
  const { t } = useTranslation('manage')
  const [shown, setShown] = useState(PAGE)

  return (
    <div className="grid gap-1.5">
      <div aria-hidden className={cn(COLUMNS, 'px-0.5 text-xs font-medium text-muted-foreground')}>
        <span className="text-center">#</span>
        <span>{t('fields.title')}</span>
        <span className="text-center">{t('editor.disc')}</span>
      </div>
      {items.slice(0, shown).map((item, i) => (
        <TrackRow
          key={item.track.id}
          item={item}
          items={items}
          edits={edits}
          onEditsChange={onEditsChange}
          disabled={disabled}
          first={i === 0}
        />
      ))}
      {items.length > shown ? (
        <Button variant="outline" className="mt-1 max-sm:h-11" onClick={() => setShown((n) => n + PAGE)}>
          {t('file.showMore', { count: items.length - shown })}
        </Button>
      ) : null}
    </div>
  )
}

/** `first`: the top row's number and title cells carry the field ids the Raw tags tab focuses. */
function TrackRow({ item, items, edits, onEditsChange, disabled, first }: FieldProps & { item: TrackTags; first: boolean }) {
  const { t } = useTranslation('manage')
  const id = item.track.id
  const [num, title, disc] = ROW_FIELDS.map((f) => trackField(item, edits, FIELD_BY_ID[f]))
  const name = title.value || stem(item)
  const dirty = num.dirty || title.dirty || disc.dirty

  const set = (field: FieldId, value: string) => onEditsChange(setFieldValues(items, edits, { [id]: { [field]: value } }))
  // Back to the file's own values; a shared total edited above stays.
  const revert = () =>
    onEditsChange(
      setFieldValues(items, edits, { [id]: Object.fromEntries(ROW_FIELDS.map((f) => [f, FIELD_BY_ID[f].get(item.tags)])) }),
    )

  const cell = (field: FieldId, state: typeof num, label: string, extra?: { placeholder?: string; numeric?: boolean }) => (
    <DraftInput
      // The disc number has its own shared field above.
      id={first && field !== 'discNumber' ? `tag-field-${field}` : undefined}
      value={state.value}
      onValueChange={(value) => set(field, value)}
      aria-label={label}
      placeholder={extra?.placeholder}
      disabled={disabled}
      autoComplete="off"
      inputMode={extra?.numeric ? 'numeric' : undefined}
      spellCheck={!extra?.numeric}
      className={cn('px-2', extra?.numeric && 'tnum text-center', state.dirty && 'border-primary/60')}
    />
  )

  return (
    <div className={COLUMNS}>
      {cell('trackNumber', num, t('editor.trackNumberOf', { name }), { numeric: true })}
      {cell('title', title, t('editor.titleOf', { name }), { placeholder: stem(item) })}
      {cell('discNumber', disc, t('editor.discOf', { name }), { numeric: true })}
      {dirty ? (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="text-muted-foreground"
          onClick={revert}
          disabled={disabled}
          aria-label={t('editor.revertTrack', { name })}
          title={t('editor.revertTrack', { name })}
        >
          <RotateCcw />
        </Button>
      ) : (
        <span />
      )}
    </div>
  )
}
