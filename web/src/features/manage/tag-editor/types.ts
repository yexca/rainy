export type CoverScope = 'tracks' | 'album'

export type PendingCover =
  | {
      kind: 'set'
      file: File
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

export type EditorTab = 'tags' | 'lyrics' | 'segments' | 'raw'
