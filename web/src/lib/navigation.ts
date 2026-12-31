export interface LoginRedirectState {
  from?: string
}

// `//host` is another site, not a path of this one.
export function redirectTarget(state: unknown): string {
  const from = (state as LoginRedirectState | null)?.from
  if (typeof from !== 'string' || !from.startsWith('/') || from.startsWith('//')) return '/'
  if (from.startsWith('/login') || from.startsWith('/setup')) return '/'
  return from
}
