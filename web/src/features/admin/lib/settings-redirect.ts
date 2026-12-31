const MOVED: Readonly<Record<string, string>> = {
  general: '/admin/settings',
  ytdlp: '/manage/links?settings=1',
  sources: '/manage/online?settings=1',
  scrobbling: '/admin/settings#scrobbling',
  system: '/admin/status',
}

export function movedSettingsPath(part: string): string {
  return Object.hasOwn(MOVED, part) ? MOVED[part] : '/admin/settings'
}
