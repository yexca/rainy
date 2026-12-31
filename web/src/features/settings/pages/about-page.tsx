import { ArrowUpRight, Bug, CodeXml, Play, ScrollText, type LucideIcon } from 'lucide-react'
import { Fragment, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import { Logo } from '@/components/logo'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { useAuth } from '@/hooks/use-auth'
import { cn } from '@/lib/utils'

const REPOSITORY_URL = 'https://github.com/yexca/rainy'
const LICENSE_URL = `${REPOSITORY_URL}/blob/main/LICENSE`
const ISSUES_URL = `${REPOSITORY_URL}/issues`
const AUTHOR = 'yexca'
const COPYRIGHT_YEAR = '2026'
const SUBSONIC_COMPATIBILITY = ['Subsonic 1.16.1', 'OpenSubsonic'] as const

function releaseURL(version: string): string {
  if (!/^v?\d+\.\d+\.\d+$/.test(version)) return `${REPOSITORY_URL}/releases`
  return `${REPOSITORY_URL}/releases/tag/${version.startsWith('v') ? version : `v${version}`}`
}

const REFERENCE_PROJECTS = [
  { name: 'navidrome', url: 'https://github.com/navidrome/navidrome', description: 'aboutPage.navidromeReference' },
  {
    name: 'lx-music-desktop',
    url: 'https://github.com/lyswhut/lx-music-desktop',
    description: 'aboutPage.lxMusicReference',
  },
  {
    name: 'Music Tag',
    url: 'https://www.cnblogs.com/vinlxc/p/11347744.html',
    description: 'aboutPage.musicTagReference',
    closedSource: true,
  },
] as const

// Oldest first; `null` is an open bound.
const AI_MODEL_HISTORY: readonly { from: string | null; to: string | null; models: readonly string[] }[] = [
  { from: null, to: 'v0.1.3', models: ['Claude Opus 5.5', 'GPT-6.1-Sol'] },
  { from: 'v0.2.0', to: 'v0.4.4', models: ['Claude Opus 5.5', 'Gemini 4 Neon', 'GPT-6.2-Sol', 'Gemini 4 Carbon', 'Gemini 4 Hydrogen'] },
  { from: 'v0.4.5', to: null, models: ['Claude Opus 5.6', 'Gemini 4 Neon', 'GPT-6.3-Astra'] },
]

const MAIN_TECHNOLOGIES = ['Go', 'SQLite', 'TagLib', 'FFmpeg', 'React', 'Vite', 'Tailwind CSS'] as const

const TECHNOLOGY_GROUPS = [
  {
    key: 'frontend',
    items: ['React', 'TypeScript', 'Vite', 'Tailwind CSS', 'shadcn/ui', 'Radix UI', 'TanStack Query', 'Zustand', 'React Router', 'i18next', 'Motion', 'lucide-react'],
  },
  {
    key: 'backend',
    items: ['Go', 'chi', 'SQLite (modernc.org/sqlite)', 'sqlx', 'TagLib (go-taglib, WebAssembly)', 'goja', 'go-pinyin', 'golang.org/x/text'],
  },
  { key: 'standards', items: ['PWA', 'Media Session API'] },
  { key: 'runtime', items: ['FFmpeg', 'yt-dlp', 'Docker', 'GitHub Actions'] },
] as const

const focusRing = 'outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50'
const sectionTitle = 'mb-3 text-[22px] leading-7 font-bold tracking-tight md:text-xl md:font-semibold'
const creditRow = 'grid px-2 py-2 sm:grid-cols-[12rem_minmax(0,1fr)] sm:gap-x-2'

export default function AboutPage() {
  const { t } = useTranslation('settings')
  return (
    <Page centered>
      <PageHeader title={t('aboutPage.title')} back />
      <div className="grid gap-10 pb-4">
        <Hero />
        <section>
          <h2 className={sectionTitle}>{t('aboutPage.builtWithAi')}</h2>
          <VersionTracks />
        </section>
        <section>
          <h2 className={sectionTitle}>{t('aboutPage.credits')}</h2>
          <Credits />
        </section>
        <FinePrint />
      </div>
    </Page>
  )
}

function Hero() {
  const { t } = useTranslation('settings')
  const { version } = useAuth()
  return (
    <div className="grid grid-cols-[7.5rem_minmax(0,1fr)] gap-x-5 gap-y-5 sm:grid-cols-[13rem_minmax(0,1fr)] sm:gap-x-6 sm:gap-y-4">
      <Artwork />
      <div className="min-w-0 self-center sm:self-end">
        <h2 className="text-3xl leading-tight font-bold tracking-tight sm:text-4xl">Rainy</h2>
        <p className="tnum mt-1 text-[15px] text-muted-foreground md:text-sm">
          {AUTHOR} · {COPYRIGHT_YEAR}
          {version ? (
            <>
              {' · '}
              <span className="select-all">{version}</span>
            </>
          ) : null}
        </p>
      </div>
      <ul className="col-span-2 grid grid-cols-3 gap-2 sm:col-span-1 sm:col-start-2 sm:flex sm:flex-wrap sm:self-start">
        <HeroLink href={releaseURL(version)} icon={ScrollText} label={t('aboutPage.releaseNotes')} />
        <HeroLink href={REPOSITORY_URL} icon={CodeXml} label={t('aboutPage.sourceCode')} />
        <HeroLink href={ISSUES_URL} icon={Bug} label={t('aboutPage.reportProblem')} />
      </ul>
    </div>
  )
}

function Artwork() {
  return (
    <div className="group relative mr-[24%] self-center sm:row-span-2">
      <div
        aria-hidden
        className="about-record absolute inset-y-[4%] left-[32%] aspect-square rounded-full transition-transform duration-500 ease-out group-hover:translate-x-[8%] motion-reduce:transition-none"
      />
      <Logo size={240} className="relative aspect-square h-auto w-full rounded-[22%] shadow-md" />
    </div>
  )
}

function HeroLink({ href, icon: Icon, label }: { href: string; icon: LucideIcon; label: string }) {
  return (
    <li>
      <a
        href={href}
        target="_blank"
        rel="noreferrer"
        className={cn(
          'flex h-full min-h-14 flex-col items-center justify-center gap-1 rounded-xl border bg-card px-2 py-2 text-center text-xs font-medium transition-colors hover:bg-accent active:bg-accent',
          'sm:min-h-11 sm:flex-row sm:gap-2 sm:rounded-full sm:px-4 sm:text-sm md:min-h-9 md:py-1.5',
          focusRing,
        )}
      >
        <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
        {label}
      </a>
    </li>
  )
}

function VersionTracks() {
  const { t } = useTranslation('settings')
  const tracks = AI_MODEL_HISTORY.map((entry, index) => ({ ...entry, number: index + 1 })).reverse()
  return (
    <ol reversed className="divide-y border-y">
      {tracks.map((track) => {
        const current = track.to === null
        return (
          <li
            key={track.number}
            className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-2 px-2 py-3.5 text-[15px] leading-6 sm:grid-cols-[1.5rem_10rem_minmax(0,1fr)] md:text-sm md:leading-6"
          >
            <span aria-hidden className="tnum flex h-6 items-center text-muted-foreground">
              {current ? <Play className="size-3.5 fill-current text-primary" /> : track.number}
            </span>
            <p className={cn('tnum', current && 'font-semibold')}>
              {track.from ?? t('aboutPage.firstRelease')} – {track.to ?? t('aboutPage.present')}
            </p>
            <p className={cn('col-start-2 sm:col-start-3', !current && 'text-muted-foreground')}>
              <span className="text-muted-foreground">{t('aboutPage.featuring')}</span> <Names names={track.models} />
            </p>
          </li>
        )
      })}
    </ol>
  )
}

function Credits() {
  const { t } = useTranslation('settings')
  return (
    <dl className="-mx-2 grid text-[15px] leading-6 sm:mx-0 md:text-sm md:leading-6">
      {REFERENCE_PROJECTS.map((project) => (
        <div key={project.url} className={cn(creditRow, 'group relative rounded-lg transition-colors hover:bg-accent/60')}>
          <dt>
            <a
              href={project.url}
              target="_blank"
              rel="noreferrer"
              className="font-medium outline-none after:absolute after:inset-0 after:rounded-lg focus-visible:after:ring-[3px] focus-visible:after:ring-ring/50"
            >
              {project.name}
              <ArrowUpRight
                aria-hidden
                className="ml-1 inline size-3.5 align-[-0.125em] text-muted-foreground transition-colors group-hover:text-foreground"
              />
            </a>
            {'closedSource' in project ? (
              <span className="ml-2 inline-flex rounded-md border px-1.5 py-px align-[0.0625em] text-[11px] leading-4 text-muted-foreground">
                {t('aboutPage.closedSource')}
              </span>
            ) : null}
          </dt>
          <dd className="text-muted-foreground">{t(project.description)}</dd>
        </div>
      ))}
      <div className={creditRow}>
        <dt className="font-medium">{t('aboutPage.technologies')}</dt>
        <dd className="text-muted-foreground">
          <Technologies />
        </dd>
      </div>
      <div className={creditRow}>
        <dt className="font-medium">{t('aboutPage.compatibility')}</dt>
        <dd className="text-muted-foreground">
          <Names names={SUBSONIC_COMPATIBILITY} />
        </dd>
      </div>
    </dl>
  )
}

function Names({ names }: { names: readonly string[] }) {
  const { t } = useTranslation('settings')
  return names.map((name, index) => (
    <Fragment key={name}>
      {index > 0 ? t('aboutPage.nameSeparator') : null}
      <span className="whitespace-nowrap">{name}</span>
    </Fragment>
  ))
}

function Technologies() {
  const { t } = useTranslation('settings')
  const [expanded, setExpanded] = useState(false)
  return (
    <>
      {expanded ? (
        <dl className="mb-1 grid gap-y-2 max-sm:mt-1 sm:grid-cols-[8rem_minmax(0,1fr)]">
          {TECHNOLOGY_GROUPS.map((group) => (
            <div key={group.key} className="sm:contents">
              <dt className="max-sm:text-[13px] max-sm:leading-5">{t(`aboutPage.groups.${group.key}`)}</dt>
              <dd className="text-foreground">
                <Names names={group.items} />
              </dd>
            </div>
          ))}
        </dl>
      ) : (
        <span className="mr-2">
          <Names names={MAIN_TECHNOLOGIES} />
        </span>
      )}
      <button
        type="button"
        aria-expanded={expanded}
        onClick={() => setExpanded((v) => !v)}
        className={cn(
          'relative rounded-sm font-medium text-primary after:absolute after:-inset-x-2 after:-inset-y-2.5 hover:underline',
          focusRing,
        )}
      >
        {expanded ? t('aboutPage.showLess') : t('aboutPage.showAll')}
      </button>
    </>
  )
}

function FinePrint() {
  const { t } = useTranslation('settings')
  return (
    <footer className="grid gap-1 text-xs leading-5 text-muted-foreground sm:px-2">
      <p>{t('aboutPage.usageNotice')}</p>
      <p>
        © {COPYRIGHT_YEAR} {AUTHOR}.{' '}
        <Trans
          t={t}
          i18nKey="aboutPage.licenseText"
          components={{
            license: (
              <a
                href={LICENSE_URL}
                target="_blank"
                rel="noreferrer"
                className={cn(
                  'rounded-sm font-medium text-foreground underline decoration-border underline-offset-4 transition-colors hover:decoration-foreground',
                  focusRing,
                )}
              />
            ),
          }}
        />
      </p>
    </footer>
  )
}
