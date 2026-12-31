import type { DownloadJob, DownloadSite } from '../../../lib/api/types.ts'

const DEFAULT_SCHEME = 'https:'

// The hosts of internal/ytdlp/sites.go.
const SITE_HOSTS: Record<string, DownloadSite> = {
  'youtube.com': 'youtube',
  'www.youtube.com': 'youtube',
  'm.youtube.com': 'youtube',
  'music.youtube.com': 'youtube',
  'youtu.be': 'youtube',
  'bilibili.com': 'bilibili',
  'www.bilibili.com': 'bilibili',
  'm.bilibili.com': 'bilibili',
  'space.bilibili.com': 'bilibili',
  'b23.tv': 'bilibili',
  'soundcloud.com': 'soundcloud',
  'www.soundcloud.com': 'soundcloud',
  'm.soundcloud.com': 'soundcloud',
  'on.soundcloud.com': 'soundcloud',
}

export function detectSite(text: string): DownloadSite | null {
  const trimmed = text.trim()
  const match = /https?:\/\/[^\s"'<>，。、【】（）《》「」]+/i.exec(trimmed)
  let raw = match?.[0]
  if (!raw) {
    if (!trimmed || /\s/.test(trimmed) || trimmed.includes('://')) return null
    raw = `${DEFAULT_SCHEME}//${trimmed}`
  }
  try {
    const url = new URL(raw)
    if (url.username || url.password) return null
    if (url.port && url.port !== '443' && url.port !== '80') return null
    return SITE_HOSTS[url.hostname.toLowerCase().replace(/\.$/, '')] ?? null
  } catch {
    return null
  }
}

export function isActiveJob(job: Pick<DownloadJob, 'status'>): boolean {
  return job.status === 'queued' || job.status === 'running' || job.status === 'importing'
}

export function formatEta(seconds: number): string {
  if (!(seconds >= 0) || !Number.isFinite(seconds)) return ''
  const s = Math.round(seconds)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const ss = String(s % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

export function jobName(job: Pick<DownloadJob, 'title' | 'url' | 'online'>): string {
  if (job.online) {
    const artists = job.online.song.artists.join(' / ')
    return artists ? `${job.online.song.title} — ${artists}` : job.online.song.title
  }
  return job.title || job.url
}
