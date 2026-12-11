import { Plus, RotateCcw, Trash2, Undo2, X } from 'lucide-react'
import { useMemo, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { TrackTags } from '@/lib/api/types'
import { cn } from '@/lib/utils'

import { FIELD_OF_KEY, HIDDEN_RAW_KEYS, MULTI_SEPARATOR, TAG_KEY_PATTERN, normalizeTagKey, type FieldId } from '../lib/tag-fields'
import { revertKeys, setRawKey, summarizeRawKeys, type Edits, type RawKeySummary } from '../lib/tag-state'

export interface RawTabProps {
  items: readonly TrackTags[]
  edits: Edits
  onEditsChange: (edits: Edits) => void
  /** Switch to the Tags tab at the field that edits a mapped key. */
  onEditField: (field: FieldId) => void
  disabled?: boolean
}

/** Shown on hover or keyboard focus of the row; always on touch screens. */
const REVEAL = 'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 [@media(hover:none)]:opacity-100'

/**
 * Every tag key as stored in the files (incl. custom keys). Keys a Tags-tab field edits are shown
 * read-only with a link there; the others are edited in place, removed (undoable until saved), or
 * added at the bottom.
 */
export function RawTab({ items, edits, onEditsChange, onEditField, disabled }: RawTabProps) {
  const { t } = useTranslation('manage')
  const rows = summarizeRawKeys(items, edits, HIDDEN_RAW_KEYS)
  // Keys whose values differ between the loaded tracks (before any edit).
  const originallyMixed = useMemo(
    () => new Set(summarizeRawKeys(items, {}, HIDDEN_RAW_KEYS).filter((r) => r.mixed).map((r) => r.key)),
    [items],
  )
  const [newKey, setNewKey] = useState('')
  const [newValue, setNewValue] = useState('')
  const key = normalizeTagKey(newKey)
  const mappedTo = FIELD_OF_KEY.get(key)
  const keyInvalid = !!newKey && (!TAG_KEY_PATTERN.test(key) || HIDDEN_RAW_KEYS.has(key))
  const exists = rows.some((r) => r.key === key && (r.values.length > 0 || r.mixed))
  const canAdd = !!key && !keyInvalid && !mappedTo && !!newValue.trim()

  const add = (e: FormEvent) => {
    e.preventDefault()
    if (!canAdd) return
    onEditsChange(setRawKey(items, edits, key, [newValue.trim()]))
    setNewKey('')
    setNewValue('')
  }

  return (
    <div className="grid gap-4 pb-4">
      {rows.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">{t('raw.empty')}</p>
      ) : (
        <ul className="divide-y overflow-hidden rounded-lg border">
          {rows.map((row) => {
            const field = FIELD_OF_KEY.get(row.key)
            return field ? (
              <MappedRow key={row.key} row={row} onEdit={() => onEditField(field)} />
            ) : (
              <RawRow
                key={row.key}
                row={row}
                disabled={disabled}
                onChange={(values) =>
                  // Emptying the input of a key whose tracks disagree restores their own values (like
                  // the Tags tab); removing the key everywhere is the explicit remove button.
                  onEditsChange(
                    originallyMixed.has(row.key) && values.length > 0 && values.every((v) => v.trim() === '')
                      ? revertKeys(edits, [row.key])
                      : setRawKey(items, edits, row.key, values),
                  )
                }
                onRevert={() => onEditsChange(revertKeys(edits, [row.key]))}
              />
            )
          })}
        </ul>
      )}

      <form onSubmit={add} className="grid gap-2 rounded-lg border border-dashed p-2.5">
        <div className="grid gap-2 sm:grid-cols-[11rem_minmax(0,1fr)_auto]">
          <Input
            value={newKey}
            onChange={(e) => setNewKey(e.target.value)}
            placeholder={t('raw.keyPlaceholder')}
            aria-label={t('raw.key')}
            aria-invalid={keyInvalid || !!mappedTo || undefined}
            autoCapitalize="characters"
            autoComplete="off"
            spellCheck={false}
            className="font-mono text-[13px] uppercase"
            disabled={disabled}
          />
          <Input
            value={newValue}
            onChange={(e) => setNewValue(e.target.value)}
            placeholder={t('raw.valuePlaceholder')}
            aria-label={t('raw.value')}
            autoComplete="off"
            disabled={disabled}
          />
          <Button type="submit" variant="secondary" className="max-sm:h-11" disabled={disabled || !canAdd}>
            <Plus />
            {exists ? t('raw.replace') : t('common:actions.add')}
          </Button>
        </div>
        {keyInvalid ? <p className="text-xs text-destructive">{t('raw.invalidKey')}</p> : null}
        {mappedTo ? (
          <p className="text-xs text-muted-foreground">
            {t('raw.mappedKey', { field: t(`fields.${mappedTo}`) })}{' '}
            <button type="button" className="font-medium text-primary underline-offset-2 hover:underline" onClick={() => onEditField(mappedTo)}>
              {t('raw.editInTags')}
            </button>
          </p>
        ) : null}
      </form>
    </div>
  )
}

const ROW = 'group grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1.5 py-2 pr-2 pl-3 sm:min-h-12 sm:grid-cols-[11rem_minmax(0,1fr)_auto]'

function KeyCell({ row, removed }: { row: RawKeySummary; removed?: boolean }) {
  const { t } = useTranslation('manage')
  return (
    <div className="order-1 flex min-w-0 items-center gap-1.5">
      <span className={cn('min-w-0 font-mono text-xs break-all text-foreground/80', removed && 'text-muted-foreground line-through')}>
        {row.key}
      </span>
      {row.dirty ? <span className="size-1.5 shrink-0 rounded-full bg-primary" aria-hidden /> : null}
      {row.partial ? (
        <Badge variant="outline" className="h-5 text-[10px]">
          {t('raw.partial')}
        </Badge>
      ) : null}
    </div>
  )
}

/** A key a Tags-tab field edits: read-only here. */
function MappedRow({ row, onEdit }: { row: RawKeySummary; onEdit: () => void }) {
  const { t } = useTranslation('manage')
  const text = row.values.filter(Boolean).join(MULTI_SEPARATOR)
  return (
    <li className={ROW}>
      <KeyCell row={row} />
      <p
        className={cn(
          'order-3 col-span-2 min-w-0 truncate text-sm sm:order-2 sm:col-span-1',
          (row.mixed || !text) && 'text-muted-foreground italic',
        )}
        title={text || undefined}
      >
        {row.mixed ? t('editor.multipleValues') : text || '—'}
      </p>
      <Button type="button" variant="ghost" size="xs" className="order-2 h-7 text-xs text-primary max-sm:h-9 sm:order-3" onClick={onEdit}>
        {t('raw.editInTags')}
      </Button>
    </li>
  )
}

interface RawRowProps {
  row: RawKeySummary
  disabled?: boolean
  onChange: (values: string[]) => void
  onRevert: () => void
}

function RawRow({ row, disabled, onChange, onRevert }: RawRowProps) {
  const { t } = useTranslation('manage')
  // Removed: no values left (typing an empty value keeps `['']`, so the input stays while editing).
  const removed = !row.mixed && row.values.length === 0
  // Always show at least one input so a cleared value can be typed again.
  const inputs = row.values.length > 0 ? row.values : ['']

  const setAt = (index: number, value: string) => {
    const next = [...inputs]
    next[index] = value
    onChange(next)
  }

  const iconButton = 'text-muted-foreground max-sm:size-10'

  return (
    <li className={ROW}>
      <KeyCell row={row} removed={removed} />
      <div className="order-3 col-span-2 grid min-w-0 gap-1.5 sm:order-2 sm:col-span-1">
        {removed ? (
          <p className="text-sm text-destructive">{t('raw.deleted')}</p>
        ) : (
          inputs.map((value, i) => (
            <div key={i} className="flex items-center gap-1">
              <Input
                value={value}
                onChange={(e) => setAt(i, e.target.value)}
                placeholder={row.mixed ? t('editor.multipleValues') : undefined}
                aria-label={t('raw.valueOf', { key: row.key })}
                autoComplete="off"
                disabled={disabled}
                className={cn('h-8 text-[13px] max-sm:h-9', row.mixed && 'placeholder:italic', row.dirty && 'border-primary/60')}
              />
              {inputs.length > 1 ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className={iconButton}
                  aria-label={t('raw.removeValue')}
                  disabled={disabled}
                  onClick={() => onChange(inputs.filter((_, j) => j !== i))}
                >
                  <X />
                </Button>
              ) : null}
            </div>
          ))
        )}
      </div>
      <div className="order-2 flex items-center sm:order-3">
        {removed ? (
          <Button type="button" variant="ghost" size="icon-sm" className={iconButton} onClick={onRevert} aria-label={t('raw.undoDelete', { key: row.key })} title={t('raw.undoDelete', { key: row.key })}>
            <Undo2 />
          </Button>
        ) : (
          <>
            {row.dirty && !row.added ? (
              <Button type="button" variant="ghost" size="icon-sm" className={iconButton} onClick={onRevert} aria-label={t('raw.revertKey', { key: row.key })} title={t('raw.revertKey', { key: row.key })}>
                <RotateCcw />
              </Button>
            ) : null}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className={cn(iconButton, REVEAL)}
              disabled={disabled || row.mixed}
              onClick={() => onChange([...inputs, ''])}
              aria-label={t('raw.addValueTo', { key: row.key })}
              title={t('raw.addValueTo', { key: row.key })}
            >
              <Plus />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className={cn(iconButton, 'hover:text-destructive', REVEAL)}
              disabled={disabled}
              // A key added in this session simply goes away again.
              onClick={() => (row.added ? onRevert() : onChange([]))}
              aria-label={t('raw.deleteKeyOf', { key: row.key })}
              title={t('raw.deleteKeyOf', { key: row.key })}
            >
              <Trash2 />
            </Button>
          </>
        )}
      </div>
    </li>
  )
}
