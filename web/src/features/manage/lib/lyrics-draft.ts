// Relative `.ts` import and no runtime imports, so node --test (tests/lyrics-draft.test.ts) can load it.
import type { LyricsPriority, TrackTags } from '../../../lib/api/types.ts'

export type LyricsTarget = 'embedded' | 'lrc'

/** Dual-source draft kept by the tag editor's Lyrics tab. */
export interface LyricsDraft {
  active: LyricsTarget
  embedded: string
  lrc: string
}

export interface LyricsDirtyState {
  embedded: boolean
  lrc: boolean
  any: boolean
}

export interface LyricsResolution {
  priority: LyricsPriority
  hasEmbedded: boolean
  hasLrc: boolean
  bothExist: boolean
  /** Which source plays when the draft is saved (`null` when both are empty). */
  effective: LyricsTarget | null
  /** True when the user is viewing the lower-priority source while both have lyrics. */
  shadowed: boolean
  /** Basename of the audio file (embedded) or sidecar `.lrc` file. */
  audioFile: string
  lrcFile: string
  effectiveFile: string
}

export interface LyricsSaveStep {
  target: LyricsTarget
  text: string
}

type TrackLyricsInfo = Pick<TrackTags, 'lyrics' | 'lrc' | 'lrcFile' | 'lrcShared' | 'lyricsPriority'> & {
  file: Pick<TrackTags['file'], 'path'>
}

function normalizePriority(priority: string | undefined): LyricsPriority {
  return priority === 'embedded' ? 'embedded' : 'lrc'
}

/** Extract the file basename from a library-relative path (`dir/01 Song.flac` → `01 Song.flac`). */
export function audioFilename(item: Pick<TrackLyricsInfo, 'file'>): string {
  const parts = item.file.path.split('/')
  return parts[parts.length - 1] ?? item.file.path
}

/** Existing sidecar basename, or the default `<stem>.lrc` that saving `.lrc` would create. */
export function sidecarFilename(item: Pick<TrackLyricsInfo, 'lrcFile' | 'file'>): string {
  if (item.lrcFile) return item.lrcFile
  const name = audioFilename(item)
  const dot = name.lastIndexOf('.')
  const stem = dot > 0 ? name.slice(0, dot) : name
  return `${stem}.lrc`
}

/** Build the initial dual-source draft, focusing the currently effective source. */
export function initialLyricsDraft(item: TrackLyricsInfo | undefined): LyricsDraft {
  if (!item) return { active: 'embedded', embedded: '', lrc: '' }
  const embedded = item.lyrics ?? ''
  const lrc = item.lrc ?? ''
  const hasEmbedded = embedded.trim() !== ''
  const hasLrc = lrc.trim() !== ''
  let active: LyricsTarget
  if (hasEmbedded && hasLrc) {
    active = normalizePriority(item.lyricsPriority)
  } else if (hasLrc) {
    active = 'lrc'
  } else if (hasEmbedded) {
    active = 'embedded'
  } else {
    active = item.lrc !== null ? 'lrc' : 'embedded'
  }
  return { active, embedded, lrc }
}

/** Report which lyrics sources changed relative to the loaded track snapshot. */
export function lyricsDirtyState(item: TrackLyricsInfo | undefined, draft: LyricsDraft | null): LyricsDirtyState {
  if (!item || !draft) return { embedded: false, lrc: false, any: false }
  const initEmbedded = item.lyrics ?? ''
  const embedded =
    initEmbedded.trim() === '' && draft.embedded.trim() === '' ? false : draft.embedded !== initEmbedded
  const lrc =
    item.lrc === null ? draft.lrc.trim() !== '' : draft.lrc !== item.lrc
  return { embedded, lrc, any: embedded || lrc }
}

/** Compute which lyrics source is active and whether the viewed source is shadowed. */
export function lyricsResolution(item: TrackLyricsInfo, draft: LyricsDraft): LyricsResolution {
  const priority = normalizePriority(item.lyricsPriority)
  const hasEmbedded = draft.embedded.trim() !== ''
  const hasLrc = draft.lrc.trim() !== ''
  const bothExist = hasEmbedded && hasLrc
  const effective: LyricsTarget | null = bothExist
    ? priority
    : hasLrc
      ? 'lrc'
      : hasEmbedded
        ? 'embedded'
        : null
  const shadowed = bothExist && draft.active !== effective
  const audioFile = audioFilename(item)
  const lrcFile = sidecarFilename(item)
  const effectiveFile = effective === 'lrc' ? lrcFile : effective === 'embedded' ? audioFile : ''
  return { priority, hasEmbedded, hasLrc, bothExist, effective, shadowed, audioFile, lrcFile, effectiveFile }
}

/**
 * Ordered save steps for dirty lyrics sources: non-empty writes run before removals so a
 * failed tag write never deletes the existing sidecar (or vice versa).
 */
export function lyricsSaveSteps(item: TrackLyricsInfo, draft: LyricsDraft): LyricsSaveStep[] {
  const dirty = lyricsDirtyState(item, draft)
  const steps: LyricsSaveStep[] = []
  if (dirty.embedded) steps.push({ target: 'embedded', text: draft.embedded })
  if (dirty.lrc) steps.push({ target: 'lrc', text: draft.lrc })
  steps.sort((a, b) => Number(a.text.trim() === '') - Number(b.text.trim() === ''))
  return steps
}

/** Copy or move lyrics from one source to the other in the draft and focus the destination. */
export function transferLyrics(draft: LyricsDraft, from: LyricsTarget, keepSource: boolean): LyricsDraft {
  const to: LyricsTarget = from === 'lrc' ? 'embedded' : 'lrc'
  const text = draft[from]
  return {
    ...draft,
    active: to,
    [to]: text,
    [from]: keepSource ? text : '',
  }
}
