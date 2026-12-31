import { Check, Circle, Feather, Layers3, Monitor, Moon, Shapes, Sun, type LucideIcon } from 'lucide-react'
import { Fragment, useRef, type CSSProperties, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Segmented } from '@/components/segmented'
import { useTheme } from '@/hooks/use-theme'
import { LANGUAGES, currentLanguage, setLanguage, type Language } from '@/lib/i18n'
import {
  IMMERSIVE_SWATCH,
  STYLES,
  STYLE_PREVIEWS,
  accentChoices,
  accentForStyle,
  accentSwatch,
  resolveAccent,
  type Accent,
  type AccentSwatch,
  type Style,
  type Theme,
} from '@/lib/theme'
import { cn } from '@/lib/utils'

import { SettingsRow, SettingsSection } from './settings-ui'

export function AppearanceSection() {
  const { t, i18n } = useTranslation('settings')
  const { theme, setTheme, style, setStyle, accent, savedAccent, setAccent, immersive } = useTheme()
  // Reading i18n.language re-renders on a language change.
  const language: Language = i18n.language ? currentLanguage() : 'en'

  const themes: { value: Theme; label: string; icon: ReactNode }[] = [
    { value: 'light', label: t('common:theme.light'), icon: <Sun className="size-3.5" aria-hidden /> },
    { value: 'dark', label: t('common:theme.dark'), icon: <Moon className="size-3.5" aria-hidden /> },
    { value: 'system', label: t('common:theme.system'), icon: <Monitor className="size-3.5" aria-hidden /> },
  ]

  return (
    <SettingsSection id="appearance" title={t('appearance.title')}>
      <SettingsRow label={t('appearance.theme')} stacked>
        <Segmented label={t('appearance.theme')} value={theme} onChange={setTheme} options={themes} />
      </SettingsRow>
      <SettingsRow label={t('common:style.label')} description={t('appearance.styleHint')} stacked>
        <StylePicker value={style} accent={savedAccent} onChange={setStyle} className="w-full sm:w-80" />
      </SettingsRow>
      <div>
        <SettingsRow
          label={t('common:accent.label')}
          description={immersive ? t('appearance.immersiveHint') : t('appearance.accentHint')}
          className="pb-1"
        />
        <div className="px-4 pb-2">
          <AccentPicker value={accent} style={style} onChange={setAccent} />
        </div>
      </div>
      <SettingsRow label={t('common:language.label')} stacked>
        <Segmented
          label={t('common:language.label')}
          value={language}
          onChange={(lng) => void setLanguage(lng)}
          options={LANGUAGES.map((l) => ({ value: l.code, label: <span lang={l.htmlLang}>{l.label}</span> }))}
        />
      </SettingsRow>
    </SettingsSection>
  )
}

const STYLE_ICONS: Record<Style, LucideIcon> = {
  anthropic: Feather,
  openai: Circle,
  apple: Layers3,
  'google-md': Shapes,
}

function useRadioKeys<T>(values: readonly T[], onChange: (value: T) => void) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const onKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    const dir = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 0
    if (!dir) return
    event.preventDefault()
    const next = (index + dir + values.length) % values.length
    onChange(values[next])
    refs.current[next]?.focus()
  }
  return { refs, onKeyDown }
}

const PREVIEW_BAR = 'h-1.5 flex-1 rounded-full ring-1 ring-black/10 dark:ring-white/15'

function swatchStyle({ light, dark }: AccentSwatch, wheel: boolean): CSSProperties {
  return {
    '--swatch-light': light.primary,
    '--swatch-dark': dark.primary,
    '--swatch-fg-light': light.foreground,
    '--swatch-fg-dark': dark.foreground,
    ...(wheel ? { backgroundImage: IMMERSIVE_SWATCH } : {}),
  } as CSSProperties
}

export function StylePicker({
  value,
  accent,
  onChange,
  className,
}: {
  value: Style
  accent: Accent
  onChange: (style: Style) => void
  className?: string
}) {
  const { t } = useTranslation()
  const { refs, onKeyDown } = useRadioKeys(STYLES, onChange)

  return (
    <div role="radiogroup" aria-label={t('style.label')} className={cn('grid grid-cols-2 gap-2', className)}>
      {STYLES.map((style, index) => {
        const Icon = STYLE_ICONS[style]
        const selected = style === value
        const { background } = STYLE_PREVIEWS[style]
        const colour = resolveAccent(accentForStyle(accent, value, style), style)
        return (
          <button
            key={style}
            ref={(el) => {
              refs.current[index] = el
            }}
            type="button"
            role="radio"
            aria-checked={selected}
            tabIndex={selected ? 0 : -1}
            onClick={() => onChange(style)}
            onKeyDown={(event) => onKeyDown(event, index)}
            className={cn(
              'flex min-h-14 min-w-0 items-center gap-2.5 rounded-lg border px-3 py-2 text-left outline-none transition-[color,background-color,border-color,scale] duration-150 active:scale-[0.97]',
              'focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
              selected
                ? 'border-primary bg-primary/10 text-primary'
                : 'bg-background text-muted-foreground hover:bg-muted hover:text-foreground immersive:bg-transparent immersive:hover:bg-muted',
            )}
          >
            <Icon className="size-4 shrink-0" strokeWidth={1.75} aria-hidden />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-medium">{t(`style.${style}`)}</span>
              <span className="mt-1.5 flex gap-1" aria-hidden>
                <span
                  className={cn(PREVIEW_BAR, 'accent-swatch bg-(--swatch)')}
                  style={swatchStyle(accentSwatch(colour, style), colour === 'cover')}
                />
                {[background.light, background.dark].map((fill) => (
                  <span key={fill} className={PREVIEW_BAR} style={{ background: fill }} />
                ))}
              </span>
            </span>
          </button>
        )
      })}
    </div>
  )
}

export function AccentPicker({ value, style, onChange }: { value: Accent; style: Style; onChange: (accent: Accent) => void }) {
  const { t } = useTranslation()
  const accents = accentChoices(style)
  const { refs, onKeyDown } = useRadioKeys(accents, onChange)

  return (
    <div role="radiogroup" aria-label={t('accent.label')} className="-mx-1 flex flex-wrap items-center">
      {accents.map((accent, index) => {
        const selected = accent === value
        const wheel = accent === 'cover'
        const label = t(`accent.${accent}`)
        return (
          <Fragment key={accent}>
            {index === 1 ? <span aria-hidden className="mx-1 h-6 w-px bg-foreground/20" /> : null}
            <button
              ref={(el) => {
                refs.current[index] = el
              }}
              type="button"
              role="radio"
              aria-checked={selected}
              aria-label={label}
              title={label}
              tabIndex={selected ? 0 : -1}
              onClick={() => onChange(accent)}
              onKeyDown={(event) => onKeyDown(event, index)}
              className="group grid size-11 place-items-center rounded-full outline-none"
            >
              <span
                className={cn(
                  'accent-swatch grid size-8 place-items-center rounded-full bg-(--swatch) shadow-sm ring-1 ring-black/10 transition-[box-shadow,scale] duration-150 group-active:scale-90 dark:ring-white/15',
                  'group-focus-visible:ring-2 group-focus-visible:ring-ring group-focus-visible:ring-offset-2 group-focus-visible:ring-offset-background',
                  selected && 'ring-2 ring-offset-2 ring-offset-card',
                )}
                style={{ ...swatchStyle(accentSwatch(accent, style), wheel), ...(selected ? { ['--tw-ring-color' as string]: 'var(--swatch)' } : {}) }}
              >
                {selected ? (
                  <Check className={cn('size-4', wheel ? 'text-white drop-shadow-sm' : 'text-(--swatch-fg)')} strokeWidth={3} aria-hidden />
                ) : null}
              </span>
            </button>
          </Fragment>
        )
      })}
    </div>
  )
}
