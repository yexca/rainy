import { Plus } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { FIELD_BY_ID, OPTIONAL_FIELDS, type FieldId } from '../lib/tag-fields'
import { summarizeField } from '../lib/tag-state'
import { FieldRow, PairRow, type FieldProps } from './field-row'
import { FileInfo } from './file-info'
import { TrackList } from './track-list'

const DATE_RE = /^\d{4}(-\d{2}(-\d{2})?)?$/
/** Short optional fields sit two to a row. */
const HALF_WIDTH: ReadonlySet<FieldId> = new Set(['bpm', 'compilation'])

function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="grid gap-4">
      <h3 id={id} className="text-xs font-semibold tracking-wide text-muted-foreground">
        {title}
      </h3>
      {children}
    </section>
  )
}

/**
 * The common fields. One track: title, artists, the album group, and the optional fields that
 * hold a value. Several tracks: only what they share (title and track number live in the track
 * list below), with an "N values" picker where they disagree.
 */
export function TagsTab(props: FieldProps) {
  const { t } = useTranslation('manage')
  const { items, edits } = props
  const batch = items.length > 1
  const [revealed, setRevealed] = useState<ReadonlySet<FieldId>>(new Set())

  const optional = OPTIONAL_FIELDS.map((id) => {
    const s = summarizeField(items, edits, FIELD_BY_ID[id])
    return { id, visible: revealed.has(id) || s.mixed || s.dirty || s.value !== '' }
  })
  const visible = optional.filter((o) => o.visible).map((o) => o.id)
  const hidden = optional.filter((o) => !o.visible).map((o) => o.id)

  const reveal = (id: FieldId) => {
    setRevealed((current) => new Set(current).add(id))
    requestAnimationFrame(() => document.getElementById(`tag-field-${id}`)?.focus())
  }

  const date = summarizeField(items, edits, FIELD_BY_ID.date)
  const dateHint = date.value && !DATE_RE.test(date.value) ? <span className="text-destructive">{t('editor.dateHint')}</span> : undefined

  return (
    <div className="grid gap-7 pb-4">
      <div className="grid gap-4">
        {batch ? null : <FieldRow {...props} id="title" />}
        <FieldRow {...props} id="artist" />
      </div>

      <Section title={t('fields.album')}>
        <FieldRow {...props} id="album" />
        <FieldRow {...props} id="albumArtist" />
        <div className="grid grid-cols-2 gap-3">
          {batch ? <FieldRow {...props} id="trackTotal" /> : <PairRow {...props} kind="track" />}
          <PairRow {...props} kind="disc" />
        </div>
        <div className="grid gap-4 sm:grid-cols-2 sm:gap-3">
          <FieldRow {...props} id="date" hint={dateHint} />
          <FieldRow {...props} id="genre" />
        </div>
      </Section>

      {visible.length > 0 || hidden.length > 0 ? (
        <Section title={t('editor.sectionMore')}>
          {visible.length > 0 ? (
            <div className="grid grid-cols-2 gap-x-3 gap-y-4">
              {visible.map((id) => (
                <FieldRow key={id} {...props} id={id} className={HALF_WIDTH.has(id) ? undefined : 'col-span-2'} />
              ))}
            </div>
          ) : null}
          {hidden.length > 0 ? (
            <div className="flex flex-wrap gap-2">
              {hidden.map((id) => (
                <button
                  key={id}
                  type="button"
                  disabled={props.disabled}
                  onClick={() => reveal(id)}
                  aria-label={t('editor.addField', { field: t(`fields.${id}`) })}
                  className="inline-flex h-8 items-center gap-1 rounded-full border border-dashed px-3 text-[13px] text-muted-foreground outline-none hover:border-primary hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-50 max-sm:h-11 max-sm:px-4"
                >
                  <Plus className="size-3.5" />
                  {t(`fields.${id}`)}
                </button>
              ))}
            </div>
          ) : null}
        </Section>
      ) : null}

      {batch ? (
        <Section title={t('editor.sectionTracks')}>
          <TrackList {...props} />
        </Section>
      ) : null}

      <FileInfo items={items} />
    </div>
  )
}
