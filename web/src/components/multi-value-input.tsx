import { X } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { chipFieldKey, commitText, parseValues, startEdit } from '@/lib/multi-value'
import { cn } from '@/lib/utils'

export interface MultiValueInputProps {
  id?: string
  /** The values in order. */
  values: readonly string[]
  onChange: (values: string[]) => void
  placeholder?: string
  /** Placeholder of the text field once there is at least one value. */
  addPlaceholder?: string
  /** Offered as completions. */
  suggestions?: readonly string[]
  /**
   * Also split new text on commas and `、` (genres, member names; tag artist names may contain
   * them). A value being edited from its chip keeps its commas.
   */
  splitComma?: boolean
  disabled?: boolean
  autoFocus?: boolean
}

/**
 * Multi-value editor: every value is a chip, so the field shows that it holds several values
 * without a caption. Typing `;` (or `,` with `splitComma`, or Enter, or leaving the field) adds a
 * chip, and pasted text splits the same way; a click on a chip takes it back into the text field
 * for editing, where commas stay part of the value, and committing puts it back in its place (the
 * first artist stays first); Backspace on an empty field removes the last one.
 */
export function MultiValueInput({
  id,
  values,
  onChange,
  placeholder,
  addPlaceholder,
  suggestions,
  splitComma = false,
  disabled,
  autoFocus,
}: MultiValueInputProps) {
  const { t } = useTranslation()
  const listId = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const composing = useRef(false)
  const [text, setText] = useState('')
  /** Where the text goes back when it came from a chip (`null`: new values go last). */
  const [editAt, setEditAt] = useState<number | null>(null)
  // A value being edited from its chip keeps its commas (`Artist, With Comma`).
  const commaSplits = splitComma && editAt === null
  const separator = commaSplits ? /[;,；，、]$/ : /[;；]$/

  const commit = (raw: string) => {
    const next = commitText(values, raw, splitComma, editAt)
    if (next.length !== values.length) onChange(next)
    setText('')
    setEditAt(null)
  }

  const remove = (index: number) => {
    onChange(values.filter((_, i) => i !== index))
    if (editAt !== null && index < editAt) setEditAt(editAt - 1)
  }

  const edit = (index: number) => {
    // What was being typed stays as its own value rather than being lost.
    const next = startEdit(values, index, parseValues(text, commaSplits), editAt)
    onChange(next.values)
    setText(next.text)
    setEditAt(next.at)
    inputRef.current?.focus()
  }

  return (
    <div
      className={cn(
        'flex min-h-9 w-full flex-wrap items-center gap-1.5 rounded-md border border-input bg-transparent px-2 py-1.5 shadow-xs transition-[color,box-shadow] dark:bg-input/30',
        'focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50',
        disabled && 'pointer-events-none opacity-50',
      )}
    >
      {values.map((v, i) => (
        <span
          key={`${v}-${i}`}
          className="inline-flex h-6 min-w-0 max-w-full items-center rounded-full bg-secondary text-xs font-medium text-secondary-foreground"
        >
          <button
            type="button"
            onClick={() => edit(i)}
            aria-label={t('common:values.edit', { value: v })}
            className="min-w-0 truncate rounded-full py-0.5 pl-2.5 hover:text-foreground"
          >
            {v}
          </button>
          <button
            type="button"
            onClick={() => remove(i)}
            aria-label={t('common:values.remove', { value: v })}
            className="mr-0.5 grid size-5 shrink-0 place-items-center rounded-full text-muted-foreground hover:bg-background/80 hover:text-foreground"
          >
            <X className="size-3" />
          </button>
        </span>
      ))}
      <input
        ref={inputRef}
        id={id}
        value={text}
        list={suggestions ? listId : undefined}
        disabled={disabled}
        autoFocus={autoFocus}
        autoComplete="off"
        spellCheck={false}
        placeholder={values.length === 0 ? placeholder : addPlaceholder}
        onCompositionStart={() => (composing.current = true)}
        onCompositionEnd={(e) => {
          composing.current = false
          const v = e.currentTarget.value
          if (separator.test(v)) commit(v)
          else setText(v)
        }}
        onChange={(e) => {
          const v = e.target.value
          if (!composing.current && !(e.nativeEvent as InputEvent).isComposing && separator.test(v)) commit(v)
          else setText(v)
        }}
        onPaste={(e) => {
          // A pasted list (one per line, or separated) becomes chips at once; a single value is
          // pasted as text to keep editing.
          const pasted = e.clipboardData.getData('text')
          const lines = pasted.split(/\r?\n/)
          if (lines.length < 2 && parseValues(pasted, commaSplits).length < 2) return
          e.preventDefault()
          commit(text + lines.join(';'))
        }}
        onKeyDown={(e) => {
          const action = chipFieldKey(e.nativeEvent, { text, hasValues: values.length > 0, composing: composing.current })
          if (action === 'commit') {
            e.preventDefault()
            commit(text)
          } else if (action === 'remove-last') {
            remove(values.length - 1)
          }
        }}
        onBlur={() => commit(text)}
        className="h-6 min-w-24 flex-1 bg-transparent px-1 text-base outline-none placeholder:text-muted-foreground md:text-sm"
      />
      {suggestions ? (
        <datalist id={listId}>
          {suggestions.map((s) => (
            <option key={s} value={s} />
          ))}
        </datalist>
      ) : null}
    </div>
  )
}
