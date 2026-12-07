/**
 * Where a part that was once a page of Admin › Settings (`/admin/settings/<part>` or
 * `/admin/settings?tab=<part>`) lives now. `?settings=1` opens the page's settings sheet.
 */
const MOVED: Readonly<Record<string, string>> = {
  general: '/admin/settings',
  ytdlp: '/manage/links?settings=1',
  sources: '/manage/online?settings=1',
  scrobbling: '/admin/settings#scrobbling',
  system: '/admin/status',
}

/** The target of an old Admin › Settings link; an unknown part opens the settings page. */
export function movedSettingsPath(part: string): string {
  return Object.hasOwn(MOVED, part) ? MOVED[part] : '/admin/settings'
}
