import { ChevronDown, RotateCcw } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { MultiValueInput } from '@/components/multi-value-input'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Switch } from '@/components/ui/switch'
import type { TrackTags } from '@/lib/api/types'
import { cn } from '@/lib/utils'

import { FIELD_BY_ID, MULTI_SEPARATOR, splitMulti, type FieldDef, type FieldId } from '../lib/tag-fields'
import { changeField, fieldChoices, revertKeys, setField, summarizeField, type Edits } from '../lib/tag-state'
import { DraftInput, DraftTextarea } from './draft-input'
import { GenreInput } from './genre-input'

export interface FieldProps {
  items: readonly TrackTags[]
  edits: Edits
  onEditsChange: (edits: Edits) => void
  disabled?: boolean
}

const dirtyInput = 'border-primary/60'
const mixedInput = 'placeholder:italic placeholder:text-muted-foreground/80'

/** Label line: name, unsaved dot, the "N values" picker for differing tracks, and revert. */
function FieldLabel({
  htmlFor,
  label,
  dirty,
  onRevert,
  picker,
}: {
  htmlFor?: string
  label: string
  dirty: boolean
  onRevert: () => void
  picker?: ReactNode
}) {
  const { t } = useTranslation('manage')
  const revertLabel = t('editor.revertField', { field: label })
  return (
    <div className="flex h-6 items-center gap-1.5">
      {htmlFor ? (
        <Label htmlFor={htmlFor} className="min-w-0 truncate text-[13px] font-medium text-foreground/75">
          {label}
        </Label>
      ) : (
        <span className="min-w-0 truncate text-[13px] font-medium text-foreground/75">{label}</span>
      )}
      {dirty ? <span className="size-1.5 shrink-0 rounded-full bg-primary" aria-hidden /> : null}
      <span className="ml-auto flex items-center gap-0.5">
        {picker}
        {dirty ? (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            className="text-muted-foreground max-sm:size-9"
            onClick={onRevert}
            aria-label={revertLabel}
            title={revertLabel}
          >
            <RotateCcw />
          </Button>
        ) : null}
      </span>
    </div>
  )
}

/** "N values" menu: each value the tracks hold, with its track count; picking one writes it to all. */
function ChoicePicker({ items, edits, onEditsChange, def, label, disabled }: FieldProps & { def: FieldDef; label: string }) {
  const { t } = useTranslation('manage')
  const [open, setOpen] = useState(false)
  const choices = fieldChoices(items, edits, def)
  if (!choices || choices.length < 2) return null
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="xs"
          disabled={disabled}
          className="h-6 gap-0.5 px-1.5 text-xs text-muted-foreground max-sm:h-9"
          aria-label={t('editor.choicesOf', { count: choices.length, field: label })}
        >
          {t('editor.choices', { count: choices.length })}
          <ChevronDown className="size-3.5" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-[min(18rem,calc(100vw-2rem))] p-1.5">
        <p className="px-2 pt-1 pb-1.5 text-xs text-muted-foreground">{t('editor.useForAll', { count: items.length })}</p>
        {choices.map((choice) => (
          <button
            key={choice.value}
            type="button"
            className="flex min-h-9 w-full items-center gap-3 rounded-md px-2 text-left text-sm outline-none hover:bg-accent focus-visible:bg-accent focus-visible:ring-2 focus-visible:ring-ring/50 max-sm:min-h-11"
            onClick={() => {
              onEditsChange(setField(items, edits, def, choice.value))
              setOpen(false)
            }}
          >
            <span className={cn('min-w-0 flex-1 truncate', !choice.value && 'text-muted-foreground italic')}>
              {choice.value || t('tools.empty')}
            </span>
            <span className="tnum shrink-0 text-xs text-muted-foreground">{t('editor.trackCount', { count: choice.count })}</span>
          </button>
        ))}
      </PopoverContent>
    </Popover>
  )
}

/** One logical field: label line and the matching control. With several tracks, differing values stay unless edited. */
export function FieldRow({ id, className, hint, ...props }: FieldProps & { id: FieldId; className?: string; hint?: ReactNode }) {
  const { t } = useTranslation('manage')
  const { items, edits, onEditsChange, disabled } = props
  const def = FIELD_BY_ID[id]
  const summary = summarizeField(items, edits, def)
  const inputId = `tag-field-${id}`
  const label = t(`fields.${id}`)
  const placeholder = summary.mixed ? t('editor.multipleValues') : undefined
  const onChange = (value: string) => onEditsChange(changeField(items, edits, def, value))

  let control: ReactNode
  switch (def.kind) {
    case 'bool':
      control = (
        <div className="flex h-9 items-center gap-3">
          <Switch id={inputId} checked={summary.value === '1'} disabled={disabled} onCheckedChange={(on) => onChange(on ? '1' : '')} />
          {summary.mixed ? <span className="text-sm text-muted-foreground italic">{t('editor.multipleValues')}</span> : null}
        </div>
      )
      break
    case 'genre':
      control = <GenreInput id={inputId} value={summary.value} onChange={onChange} placeholder={placeholder} disabled={disabled} />
      break
    case 'multi':
      control = (
        <MultiValueInput
          id={inputId}
          values={splitMulti(summary.value)}
          onChange={(values) => onChange(values.join(MULTI_SEPARATOR))}
          placeholder={placeholder}
          addPlaceholder={t('editor.addValue')}
          disabled={disabled}
        />
      )
      break
    case 'textarea':
      control = (
        <DraftTextarea
          id={inputId}
          value={summary.value}
          onValueChange={onChange}
          placeholder={placeholder}
          disabled={disabled}
          rows={2}
          className={cn('max-h-48 min-h-16', summary.mixed && mixedInput, summary.dirty && dirtyInput)}
        />
      )
      break
    default:
      control = (
        <DraftInput
          id={inputId}
          value={summary.value}
          onValueChange={onChange}
          placeholder={placeholder}
          disabled={disabled}
          inputMode={def.kind === 'number' ? 'numeric' : undefined}
          autoComplete="off"
          spellCheck={def.kind === 'text'}
          className={cn(def.kind === 'number' && 'tnum', summary.mixed && mixedInput, summary.dirty && dirtyInput)}
        />
      )
  }

  return (
    <div className={cn('grid min-w-0 content-start gap-1.5', className)}>
      <FieldLabel
        htmlFor={def.kind === 'multi' || def.kind === 'genre' ? undefined : inputId}
        label={label}
        dirty={summary.dirty}
        onRevert={() => onEditsChange(revertKeys(edits, def.keys))}
        picker={summary.mixed ? <ChoicePicker {...props} def={def} label={label} /> : null}
      />
      {control}
      {hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
    </div>
  )
}

/** `[n] / [total]` for track or disc numbers. */
export function PairRow({ kind, ...props }: FieldProps & { kind: 'track' | 'disc' }) {
  const { t } = useTranslation('manage')
  const { items, edits, onEditsChange, disabled } = props
  const numberDef = FIELD_BY_ID[kind === 'track' ? 'trackNumber' : 'discNumber']
  const totalDef = FIELD_BY_ID[kind === 'track' ? 'trackTotal' : 'discTotal']
  const num = summarizeField(items, edits, numberDef)
  const total = summarizeField(items, edits, totalDef)
  const label = t(`editor.${kind}`)

  const input = (def: FieldDef, summary: typeof num, placeholder: string) => (
    <DraftInput
      // The Raw tags tab focuses a field by this id.
      id={`tag-field-${def.id}`}
      value={summary.value}
      onValueChange={(value) => onEditsChange(changeField(items, edits, def, value))}
      placeholder={summary.mixed ? t('editor.mixedShort') : placeholder}
      aria-label={t(`fields.${def.id}`)}
      disabled={disabled}
      inputMode="numeric"
      autoComplete="off"
      className={cn('tnum text-center', summary.mixed && mixedInput, summary.dirty && dirtyInput)}
    />
  )

  return (
    <div className="grid min-w-0 content-start gap-1.5">
      <FieldLabel
        label={label}
        dirty={num.dirty || total.dirty}
        onRevert={() => onEditsChange(revertKeys(edits, numberDef.keys))}
        picker={num.mixed ? <ChoicePicker {...props} def={numberDef} label={t(`fields.${numberDef.id}`)} /> : null}
      />
      <div className="flex items-center gap-2">
        {input(numberDef, num, '—')}
        <span aria-hidden className="text-muted-foreground">
          /
        </span>
        {input(totalDef, total, t('editor.total'))}
      </div>
    </div>
  )
}
