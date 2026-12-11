/** Pending (unsaved) cover and lyrics changes of the tag editor; its tabs. */

export type CoverScope = 'tracks' | 'album'

export type PendingCover =
  | {
      kind: 'set'
      file: File
      /** Object URL for the preview (revoked when replaced). */
      previewUrl: string
      scope: CoverScope
      embed: boolean
      saveToFolder: boolean
    }
  | {
      kind: 'remove'
      scope: CoverScope
      removeFolderImage: boolean
    }

export type { LyricsDraft, LyricsTarget } from '../lib/lyrics-draft'

/** Lyrics and segments are edited one track at a time, so several tracks show only tags and raw. */
export type EditorTab = 'tags' | 'lyrics' | 'segments' | 'raw'
