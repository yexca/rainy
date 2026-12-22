/**
 * Wording of the library doctor's findings. The server describes an issue in English and carries
 * the same facts as codes (docs/architecture/contract.md §8, `Issue`); this picks the
 * translation and its values from the codes.
 */
import type { Issue } from '../../../lib/api/types.ts'

import { FIELDS, type FieldId } from './tag-fields.ts'

/** A tag key the doctor names: a field of the tag editor, or the raw key when the editor has none. */
export type IssueField = { id: FieldId } | { key: string }

/** A key under `manage:doctor.message` and the values it takes (`fields` is worded by the caller). */
export interface IssueMessage {
  key: string
  values?: Record<string, string | number>
  fields?: IssueField[]
}

function issueField(tagKey: string): IssueField {
  const field = FIELDS.find((f) => f.keys.includes(tagKey))
  return field ? { id: field.id } : { key: tagKey }
}

export function issueMessage(issue: Issue): IssueMessage {
  const [first] = issue.tracks
  const count = issue.tracks.length
  const fields = (issue.fields ?? []).map(issueField)
  switch (issue.type) {
    case 'missing_tags':
      return fields.length > 0 ? { key: 'missing_tags', fields } : { key: 'incomplete' }
    case 'encoding':
      return { key: 'encoding', values: { encoding: issue.encoding ?? '' }, fields }
    case 'no_cover':
      return { key: 'no_cover', values: { album: issue.album?.name ?? first?.album ?? '' } }
    case 'missing_files':
      return { key: 'missing_files', values: { path: first?.path ?? '' } }
    case 'duplicates':
      return { key: 'duplicates', values: { count, title: first?.title ?? '', artist: first?.artist ?? '' } }
    case 'album_duplicates':
      if (issue.shared === 'title') return { key: 'sharedTitle', values: { count, title: first?.title ?? '' } }
      if (issue.shared !== 'number') return { key: 'sharedEither', values: { count } }
      return (first?.discNumber ?? 0) > 0
        ? { key: 'sharedDiscTrack', values: { count, disc: first.discNumber, track: first.trackNumber } }
        : { key: 'sharedTrack', values: { count, track: first?.trackNumber ?? 0 } }
  }
}
