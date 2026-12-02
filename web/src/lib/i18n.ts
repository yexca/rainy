/**
 * i18next setup (docs/architecture/contract.md §9.6).
 *
 * Namespaces = files in `src/locales/<lng>/<ns>.json`; every namespace is bundled statically.
 * Language detection: saved choice (localStorage `rainy.lang`) → `navigator.language`
 * (`zh*` → `zh`, `ja*` → `ja`) → `en`. Use `setLanguage()` to switch and persist.
 */
import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'

import enAdmin from '@/locales/en/admin.json'
import enAuth from '@/locales/en/auth.json'
import enCommon from '@/locales/en/common.json'
import enDemo from '@/locales/en/demo.json'
import enLibrary from '@/locales/en/library.json'
import enManage from '@/locales/en/manage.json'
import enPlayer from '@/locales/en/player.json'
import enSettings from '@/locales/en/settings.json'
import jaAdmin from '@/locales/ja/admin.json'
import jaAuth from '@/locales/ja/auth.json'
import jaCommon from '@/locales/ja/common.json'
import jaDemo from '@/locales/ja/demo.json'
import jaLibrary from '@/locales/ja/library.json'
import jaManage from '@/locales/ja/manage.json'
import jaPlayer from '@/locales/ja/player.json'
import jaSettings from '@/locales/ja/settings.json'
import zhAdmin from '@/locales/zh/admin.json'
import zhAuth from '@/locales/zh/auth.json'
import zhCommon from '@/locales/zh/common.json'
import zhDemo from '@/locales/zh/demo.json'
import zhLibrary from '@/locales/zh/library.json'
import zhManage from '@/locales/zh/manage.json'
import zhPlayer from '@/locales/zh/player.json'
import zhSettings from '@/locales/zh/settings.json'

import {
  LANG_STORAGE_KEY,
  LANGUAGES,
  NAMESPACES,
  resolveLanguage,
  resolveLocale,
  type Language,
  type Namespace,
} from './i18n-locales'

export { LANG_STORAGE_KEY, LANGUAGES, NAMESPACES, resolveLanguage, resolveLocale, type Language, type Namespace }

const SUPPORTED: readonly string[] = LANGUAGES.map((l) => l.code)

export const resources = {
  en: {
    common: enCommon,
    auth: enAuth,
    library: enLibrary,
    player: enPlayer,
    settings: enSettings,
    manage: enManage,
    admin: enAdmin,
    demo: enDemo,
  },
  zh: {
    common: zhCommon,
    auth: zhAuth,
    library: zhLibrary,
    player: zhPlayer,
    settings: zhSettings,
    manage: zhManage,
    admin: zhAdmin,
    demo: zhDemo,
  },
  ja: {
    common: jaCommon,
    auth: jaAuth,
    library: jaLibrary,
    player: jaPlayer,
    settings: jaSettings,
    manage: jaManage,
    admin: jaAdmin,
    demo: jaDemo,
  },
} as const

function syncDocumentLanguage(lng: string): void {
  if (typeof document === 'undefined') return
  document.documentElement.lang = resolveLocale(lng)
}

i18n.on('languageChanged', syncDocumentLanguage)

void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources,
    ns: [...NAMESPACES],
    defaultNS: 'common',
    fallbackNS: 'common',
    fallbackLng: 'en',
    supportedLngs: [...SUPPORTED],
    nonExplicitSupportedLngs: true,
    load: 'languageOnly',
    interpolation: { escapeValue: false }, // React escapes
    returnNull: false,
    detection: {
      order: ['localStorage', 'navigator'],
      lookupLocalStorage: LANG_STORAGE_KEY,
      // Only an explicit choice (setLanguage) is persisted, so the browser language keeps
      // being followed until the user picks one.
      caches: [],
    },
    react: { useSuspense: false },
  })

/** The active UI language (`zh` | `en` | `ja`). */
export function currentLanguage(): Language {
  return resolveLanguage(i18n.resolvedLanguage ?? i18n.language)
}

/** BCP-47 tag for `Intl` formatters (`zh-CN` / `en` / `ja`). */
export function currentLocale(): string {
  return resolveLocale(i18n.resolvedLanguage ?? i18n.language)
}

/** Switch language and remember the choice. */
export async function setLanguage(lng: Language): Promise<void> {
  try {
    localStorage.setItem(LANG_STORAGE_KEY, lng)
  } catch {
    // storage unavailable (private mode) — the change still applies to this session
  }
  await i18n.changeLanguage(lng)
}

export default i18n
