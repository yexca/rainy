import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CircleAlert, CircleCheck, Download, QrCode as QrCodeIcon, RefreshCw, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { OutboundNotice } from '@/components/outbound-notice'
import { PageLoader, Spinner } from '@/components/spinner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { adminKeys, ytdlpQuery } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'
import type { CookieInfo, DownloadSite, Settings, YtdlpInfo } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { formatDate, formatNumber, formatRelative } from '@/lib/format'
import { cn } from '@/lib/utils'

import { manageKeys } from '../queries'
import { BilibiliQrDialog } from './bilibili-qr-dialog'
import { CookieDialog } from './cookie-dialog'

/** Newer-than comparison of yt-dlp versions ("2026.08.19", "2026.08.19.1"). */
function isNewer(latest: string, installed: string): boolean {
  const a = latest.split('.').map(Number)
  const b = installed.split('.').map(Number)
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    const d = (a[i] ?? 0) - (b[i] ?? 0)
    if (d !== 0) return d > 0
  }
  return false
}

/**
 * `ytdlpEnabled`, saved as soon as it is switched (only that field is sent). Refreshes the yt-dlp
 * status and the Links page's download status.
 */
function useYtdlpToggle() {
  const { t } = useTranslation('manage')
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (on: boolean) => api.admin.settings.update({ ytdlpEnabled: on }),
    onSuccess: (saved) => {
      queryClient.setQueryData<Settings>(adminKeys.settings, (prev) => (prev ? { ...prev, ytdlpEnabled: saved.ytdlpEnabled } : prev))
      void queryClient.invalidateQueries({ queryKey: adminKeys.ytdlp })
      void queryClient.invalidateQueries({ queryKey: manageKeys.downloads })
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })
}

/** When link downloads contact other servers, and which: under their switch. */
function LinkDownloadsNotice() {
  const { t } = useTranslation('manage')
  return <OutboundNotice when={t('ytdlp.outbound')} services={['youtube', 'bilibili', 'soundcloud', 'github']} />
}

/**
 * The "Allow downloads from links" switch with what turning it on contacts, shown to an
 * administrator on Add › Links while downloads are off (`enabled` comes from the download status).
 */
export function LinkDownloadsSwitch({ enabled }: { enabled: boolean }) {
  const { t } = useTranslation('manage')
  const toggle = useYtdlpToggle()
  return (
    <div className="grid gap-2">
      <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3">
        <Label htmlFor="ytdlp-enable-inline" className="text-sm font-medium">
          {t('ytdlp.enable')}
        </Label>
        <Switch
          id="ytdlp-enable-inline"
          checked={toggle.isPending ? toggle.variables : enabled}
          onCheckedChange={(v) => toggle.mutate(v)}
          disabled={toggle.isPending}
        />
      </div>
      <LinkDownloadsNotice />
    </div>
  )
}

/**
 * Add › Links settings (administrators, in the page's settings sheet): enable downloads, install /
 * update yt-dlp, sign-in cookies. Every control saves on its own.
 */
export function YtdlpSettings() {
  const { t } = useTranslation('manage')
  const queryClient = useQueryClient()
  const info = useQuery({
    ...ytdlpQuery,
    refetchInterval: (query) => (query.state.data?.install.running ? 1000 : false),
  })
  const [cookieSite, setCookieSite] = useState<DownloadSite | null>(null)
  const [removeSite, setRemoveSite] = useState<DownloadSite | null>(null)
  const [qrOpen, setQrOpen] = useState(false)
  useInstallNotifications(info.data)

  const setInfo = (next: YtdlpInfo) => queryClient.setQueryData(adminKeys.ytdlp, next)

  const toggle = useYtdlpToggle()
  const toggleRefresh = useMutation({
    mutationFn: (on: boolean) => api.admin.settings.update({ ytdlpBilibiliRefresh: on }),
    onSuccess: (saved) => {
      queryClient.setQueryData<Settings>(adminKeys.settings, (prev) =>
        prev ? { ...prev, ytdlpBilibiliRefresh: saved.ytdlpBilibiliRefresh } : prev,
      )
      queryClient.setQueryData<YtdlpInfo>(adminKeys.ytdlp, (prev) => (prev ? { ...prev, bilibiliRefresh: saved.ytdlpBilibiliRefresh } : prev))
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })
  const check = useMutation({
    mutationFn: () => api.admin.ytdlp.check(),
    onSuccess: (next) => {
      setInfo(next)
      if (next.installed && next.latest && !isNewer(next.latest, next.version)) toast.success(t('ytdlp.upToDate', { version: next.version }))
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })
  const install = useMutation({
    mutationFn: () => api.admin.ytdlp.install(),
    onSuccess: setInfo,
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  if (!info.data) {
    return info.isError ? <ErrorState error={info.error} onRetry={() => void info.refetch()} retrying={info.isFetching} /> : <PageLoader />
  }
  const d = info.data
  const enabled = toggle.isPending ? toggle.variables : d.enabled
  const installing = d.install.running || install.isPending
  const updateAvailable = d.installed && !!d.latest && isNewer(d.latest, d.version)

  return (
    <div className="grid gap-8">
      <Section title={t('ytdlp.sections.downloads')}>
        <Row label={t('ytdlp.enable')} inline footer={<LinkDownloadsNotice />}>
          <Switch checked={enabled} onCheckedChange={(v) => toggle.mutate(v)} disabled={toggle.isPending} aria-label={t('ytdlp.enable')} />
        </Row>
      </Section>

      <Section title={t('ytdlp.sections.binary')}>
        <Row
          label={t('ytdlp.version')}
          description={d.managed ? undefined : t('ytdlp.unmanagedHelp')}
        >
          <div className="grid gap-1 text-sm sm:justify-items-end sm:text-right">
            <p className="flex flex-wrap items-center gap-2 sm:justify-end">
              {d.installed ? (
                <span className="font-mono tnum">{d.version}</span>
              ) : (
                <span className="text-muted-foreground">{t('ytdlp.notInstalled')}</span>
              )}
              {updateAvailable ? <Badge variant="secondary">{t('ytdlp.updateAvailable', { version: d.latest })}</Badge> : null}
            </p>
            {d.error ? <p className="text-xs text-destructive">{d.error}</p> : null}
            {d.latest || d.checkedAt ? (
              <p className="text-xs text-muted-foreground">
                {t('ytdlp.latest', { version: d.latest || '—', when: formatRelative(d.checkedAt) })}
              </p>
            ) : null}
          </div>
        </Row>
        <Row label={t('ytdlp.updates')} description={enabled ? undefined : t('ytdlp.enableFirst')}>
          <div className="flex flex-wrap gap-2 sm:justify-end">
            <Button variant="outline" onClick={() => check.mutate()} disabled={!enabled || check.isPending || installing}>
              {check.isPending ? <Spinner size="sm" className="text-current" /> : <RefreshCw />}
              {t('ytdlp.check')}
            </Button>
            {d.managed && (!d.installed || updateAvailable || installing) ? (
              <Button onClick={() => install.mutate()} disabled={!enabled || installing}>
                {installing ? <Spinner size="sm" className="text-current" /> : <Download />}
                {installing ? t('ytdlp.installing') : d.installed ? t('ytdlp.update', { version: d.latest }) : t('ytdlp.install')}
              </Button>
            ) : null}
          </div>
          {d.install.error && !installing ? <p className="text-xs text-destructive sm:text-right">{d.install.error}</p> : null}
        </Row>
        <Row label={t('ytdlp.requirements')}>
          <ul className="grid gap-1 text-sm sm:justify-items-end">
            <Requirement ok={d.ffmpeg} label={d.ffmpeg ? t('ytdlp.ffmpegOk') : t('ytdlp.ffmpegMissing')} />
            <Requirement
              ok={d.jsRuntime !== ''}
              label={d.jsRuntime ? t('ytdlp.jsRuntime', { name: t(`ytdlp.runtimes.${d.jsRuntime}`) }) : t('ytdlp.jsRuntimeMissing')}
            />
          </ul>
        </Row>
      </Section>

      <Section title={t('ytdlp.sections.cookies')} description={t('ytdlp.cookies.help')}>
        {d.cookies.map((c) => (
          <CookieRow
            key={c.site}
            info={c}
            onSet={() => setCookieSite(c.site)}
            onRemove={() => setRemoveSite(c.site)}
            onQr={c.site === 'bilibili' ? () => setQrOpen(true) : undefined}
            qrDisabled={!enabled}
          />
        ))}
        <Row label={t('ytdlp.qr.refresh')} inline footer={<OutboundNotice when={t('ytdlp.qr.refreshWhen')} services={['bilibili']} />}>
          <Switch
            checked={toggleRefresh.isPending ? toggleRefresh.variables : d.bilibiliRefresh}
            onCheckedChange={(v) => toggleRefresh.mutate(v)}
            disabled={toggleRefresh.isPending}
            aria-label={t('ytdlp.qr.refresh')}
          />
        </Row>
      </Section>

      <CookieDialog site={cookieSite} onOpenChange={(open) => !open && setCookieSite(null)} />
      <BilibiliQrDialog open={qrOpen} onOpenChange={setQrOpen} />
      <ConfirmDialog
        open={removeSite !== null}
        onOpenChange={(open) => !open && setRemoveSite(null)}
        title={t('ytdlp.cookies.removeTitle', { site: removeSite ? t(`ytdlp.sites.${removeSite}`) : '' })}
        description={t('ytdlp.cookies.removeDescription')}
        confirmLabel={t('ytdlp.cookies.remove')}
        destructive
        onConfirm={async () => {
          if (!removeSite) return
          try {
            await api.admin.ytdlp.deleteCookies(removeSite)
            await queryClient.invalidateQueries({ queryKey: adminKeys.ytdlp })
            void queryClient.invalidateQueries({ queryKey: manageKeys.downloads })
            toast.success(t('ytdlp.cookies.removed'))
          } catch (error) {
            toast.error(errorMessage(error, t))
            throw error
          }
        }}
      />
    </div>
  )
}

/** Toasts when a background install finishes while the page is open. */
function useInstallNotifications(data: YtdlpInfo | undefined) {
  const { t } = useTranslation('manage')
  const wasRunning = useRef(false)
  useEffect(() => {
    if (!data) return
    if (wasRunning.current && !data.install.running) {
      if (data.install.error) toast.error(t('ytdlp.installFailed'), { description: data.install.error })
      else toast.success(t('ytdlp.installed', { version: data.version }))
    }
    wasRunning.current = data.install.running
  }, [data, t])
}

function Requirement({ ok, label }: { ok: boolean; label: string }) {
  const Icon = ok ? CircleCheck : CircleAlert
  return (
    <li className={cn('flex items-center gap-1.5', ok ? 'text-muted-foreground' : 'text-amber-600 dark:text-amber-400')}>
      <Icon className={cn('size-4 shrink-0', ok && 'text-emerald-500')} strokeWidth={1.75} aria-hidden />
      {label}
    </li>
  )
}

function CookieRow({
  info,
  onSet,
  onRemove,
  onQr,
  qrDisabled,
}: {
  info: CookieInfo
  onSet: () => void
  onRemove: () => void
  /** Offered for bilibili: sign the server in by scanning a QR code. */
  onQr?: () => void
  qrDisabled?: boolean
}) {
  const { t } = useTranslation('manage')
  const name = t(`ytdlp.sites.${info.site}`)
  const refresh =
    info.via === 'qr'
      ? info.refreshError === 'expired'
        ? t('ytdlp.qr.ended')
        : info.refreshError === 'failed'
          ? t('ytdlp.qr.checkFailed', { when: formatRelative(info.checkedAt) })
          : info.refreshedAt
            ? t('ytdlp.qr.renewed', { when: formatRelative(info.refreshedAt) })
            : ''
      : ''
  return (
    <div className="grid gap-3 p-4 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
      <div className="grid gap-1">
        <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
          {name}
          {info.configured ? (
            <Badge variant={info.signedIn ? 'secondary' : 'outline'} className={cn(!info.signedIn && 'text-amber-600 dark:text-amber-400')}>
              {info.signedIn ? t('ytdlp.cookies.signedIn') : t('ytdlp.cookies.notSignedIn')}
            </Badge>
          ) : null}
          {info.via === 'qr' ? <Badge variant="outline">{t('ytdlp.qr.badge')}</Badge> : null}
        </p>
        {refresh ? (
          <p className={cn('text-xs', info.refreshError ? 'text-amber-600 dark:text-amber-400' : 'text-muted-foreground')}>{refresh}</p>
        ) : null}
        <p className="text-xs text-muted-foreground">
          {info.configured
            ? [
                t('ytdlp.cookies.count', { count: info.count, formatted: formatNumber(info.count) }),
                t('ytdlp.cookies.updated', { when: formatRelative(info.updatedAt) }),
                info.expiresAt ? t('ytdlp.cookies.expires', { date: formatDate(info.expiresAt) }) : '',
              ]
                .filter(Boolean)
                .join(' · ')
            : t('ytdlp.cookies.none')}
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        {onQr ? (
          <Button
            variant="outline"
            onClick={onQr}
            disabled={qrDisabled}
            title={qrDisabled ? t('ytdlp.enableFirst') : undefined}
            className="max-sm:h-11 max-sm:flex-1"
          >
            <QrCodeIcon />
            {t('ytdlp.qr.open')}
          </Button>
        ) : null}
        <Button variant="outline" onClick={onSet} className="max-sm:h-11 max-sm:flex-1">
          {info.configured ? t('ytdlp.cookies.replace') : t('ytdlp.cookies.set')}
        </Button>
        {info.configured ? (
          <Button variant="ghost" onClick={onRemove} className="text-destructive max-sm:size-11" aria-label={t('ytdlp.cookies.removeLabel', { site: name })} title={t('ytdlp.cookies.remove')}>
            <Trash2 />
          </Button>
        ) : null}
      </div>
    </div>
  )
}

function Section({ title, description, children }: { title: string; description?: string; children: ReactNode }) {
  return (
    <section className="grid gap-2">
      <h2 className="px-1 text-xs font-medium tracking-wide text-muted-foreground uppercase">{title}</h2>
      {description ? <p className="px-1 text-xs text-muted-foreground">{description}</p> : null}
      <div className="divide-y rounded-xl border">{children}</div>
    </section>
  )
}

function Row({
  label,
  description,
  inline,
  footer,
  children,
}: {
  label: string
  description?: string
  inline?: boolean
  /** Full width below the label and control: what an outbound switch contacts. */
  footer?: ReactNode
  children: ReactNode
}) {
  return (
    <div className={cn('grid gap-3 p-4', inline ? 'grid-cols-[minmax(0,1fr)_auto] items-center' : 'sm:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)] sm:items-center')}>
      <div className="grid gap-0.5">
        <Label className="text-sm font-medium">{label}</Label>
        {description ? <p className="text-xs text-muted-foreground">{description}</p> : null}
      </div>
      <div className="grid gap-1.5">{children}</div>
      {footer ? <div className="col-span-full">{footer}</div> : null}
    </div>
  )
}
