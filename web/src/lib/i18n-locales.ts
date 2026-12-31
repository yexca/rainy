export const NAMESPACES = ['common', 'auth', 'library', 'player', 'settings', 'manage', 'admin', 'demo'] as const
export type Namespace = (typeof NAMESPACES)[number]

export const LANGUAGES = [
  { code: 'en', label: 'English', htmlLang: 'en' },
  { code: 'zh', label: '简体中文', htmlLang: 'zh-CN' },
  { code: 'ja', label: '日本語', htmlLang: 'ja' },
] as const
export type Language = (typeof LANGUAGES)[number]['code']

export const LANG_STORAGE_KEY = 'rainy.lang'

function matchLanguage(lng: string | undefined) {
  if (!lng) return undefined
  const lower = lng.toLowerCase()
  return LANGUAGES.find((l) => lower === l.code || lower.startsWith(`${l.code}-`))
}

export function resolveLanguage(lng: string | undefined): Language {
  return matchLanguage(lng)?.code ?? 'en'
}

export function resolveLocale(lng: string | undefined): string {
  return matchLanguage(lng)?.htmlLang ?? 'en'
}
