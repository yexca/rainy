/**
 * i18next setup (docs/architecture/contract.md §9.6).
 *
 * Namespaces = files in `src/locales/<lng>/<ns>.json`, collected per language by
 * `src/locales/<lng>.ts`. English is bundled; the other languages load on demand, so nothing may
 * render before `i18nReady` (main.tsx).
 * Language detection: saved choice (localStorage `rainy.lang`) → `navigator.language`
 * (`zh*` → `zh`, `ja*` → `ja`) → `en`. Use `setLanguage()` to switch and persist.
 */
import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'
import { toast } from 'sonner'

import en from '@/locales/en'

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

/** Every language but English, which is part of the main bundle: one chunk each, holding all its namespaces. */
const LOADERS: Record<Exclude<Language, 'en'>, () => Promise<{ default: Record<Namespace, object> }>> = {
  zh: () => import('@/locales/zh'),
  ja: () => import('@/locales/ja'),
}

/** Fetch a language's strings, once. Rejects when the chunk cannot be loaded; calling again retries. */
async function loadLanguage(lng: Language): Promise<void> {
  if (lng === 'en' || i18n.hasResourceBundle(lng, 'common')) return
  const { default: bundle } = await LOADERS[lng]()
  for (const ns of NAMESPACES) i18n.addResourceBundle(lng, ns, bundle[ns])
}

function syncDocumentLanguage(lng: string): void {
  if (typeof document === 'undefined') return
  document.documentElement.lang = resolveLocale(lng)
}

i18n.on('languageChanged', syncDocumentLanguage)

void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: { en },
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

/** Load the detected language; English stays in use (and the saved choice untouched) when that fails. */
async function start(): Promise<void> {
  const detected = i18n.language
  try {
    await loadLanguage(resolveLanguage(detected))
    await i18n.changeLanguage(detected)
  } catch {
    await i18n.changeLanguage('en')
  }
}

/** Resolves when the strings of the startup language are available. Never rejects. */
export const i18nReady: Promise<void> = start()

let lastSwitch = 0

/**
 * Switch language and remember the choice, once its strings are loaded. When they cannot be loaded
 * the current language stays and a toast says so. The latest call wins.
 */
export async function setLanguage(lng: Language): Promise<void> {
  const id = ++lastSwitch
  try {
    await loadLanguage(lng)
  } catch {
    if (id !== lastSwitch) return
    toast.error(i18n.t('common:language.loadFailed', { language: LANGUAGES.find((l) => l.code === lng)?.label }), {
      id: 'language-error',
      description: i18n.t('common:errors.chunkDescription'),
      action: { label: i18n.t('common:actions.reload'), onClick: () => window.location.reload() },
    })
    return
  }
  if (id !== lastSwitch) return
  toast.dismiss('language-error')
  try {
    localStorage.setItem(LANG_STORAGE_KEY, lng)
  } catch {
    // storage unavailable (private mode) — the change still applies to this session
  }
  await i18n.changeLanguage(lng)
}

export default i18n
