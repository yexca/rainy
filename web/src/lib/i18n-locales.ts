/**
 * Supported UI languages and pure BCP-47 resolution helpers (no browser or i18next runtime),
 * so unit tests can import them directly.
 */
export const NAMESPACES = ['common', 'auth', 'library', 'player', 'settings', 'manage', 'admin', 'demo'] as const
export type Namespace = (typeof NAMESPACES)[number]

export const LANGUAGES = [
  { code: 'zh', label: '简体中文', htmlLang: 'zh-CN' },
  { code: 'en', label: 'English', htmlLang: 'en' },
  { code: 'ja', label: '日本語', htmlLang: 'ja' },
] as const
export type Language = (typeof LANGUAGES)[number]['code']

export const LANG_STORAGE_KEY = 'rainy.lang'

function matchLanguage(lng: string | undefined) {
  if (!lng) return undefined
  const lower = lng.toLowerCase()
  return LANGUAGES.find((l) => lower === l.code || lower.startsWith(`${l.code}-`))
}

/** Map an i18next / BCP-47 language tag to a supported UI language (`zh` | `en` | `ja`). */
export function resolveLanguage(lng: string | undefined): Language {
  return matchLanguage(lng)?.code ?? 'en'
}

/** Map an i18next / BCP-47 language tag to a BCP-47 tag for `<html lang>` and `Intl` (`zh-CN` | `en` | `ja`). */
export function resolveLocale(lng: string | undefined): string {
  return matchLanguage(lng)?.htmlLang ?? 'en'
}
