import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CircleAlert, CircleCheck, RefreshCw, ShieldAlert, Smartphone } from 'lucide-react'
import { useEffect, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { QrCode } from '@/components/qr-code'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { Spinner } from '@/components/spinner'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { adminKeys } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'
import type { BilibiliQRState } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'

import { manageKeys } from '../queries'

const qrKey = [...adminKeys.ytdlp, 'bilibiliQr'] as const
const POLL_MS = 1500

const isActive = (s: BilibiliQRState | undefined) => s?.state === 'waiting' || s?.state === 'scanned'

/**
 * Signs the server in to bilibili with a QR code scanned in the bilibili app. Opening the
 * dialog asks the server for a code; the server polls bilibili and stores the cookies once
 * the app confirms. Closing it while the code is open cancels the sign-in.
 */
export function BilibiliQrDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation('manage')
  const queryClient = useQueryClient()

  const start = useMutation({
    mutationFn: () => api.admin.ytdlp.bilibiliQr.start(),
    onSuccess: (next) => queryClient.setQueryData(qrKey, next),
  })
  const { mutate: startSignIn, reset: resetStart } = start
  // Polls only the sign-in this dialog started, so an earlier one's outcome never shows.
  const status = useQuery({
    queryKey: qrKey,
    queryFn: ({ signal }) => api.admin.ytdlp.bilibiliQr.get({ signal }),
    enabled: open && start.isSuccess,
    refetchInterval: (query) => (isActive(query.state.data) ? POLL_MS : false),
  })

  useEffect(() => {
    if (open) startSignIn()
  }, [open, startSignIn])

  const data = start.isSuccess ? status.data : undefined
  const active = isActive(data)

  const close = (next: boolean) => {
    if (!next) {
      if (isActive(queryClient.getQueryData<BilibiliQRState>(qrKey))) {
        void api.admin.ytdlp.bilibiliQr.cancel().then((s) => queryClient.setQueryData(qrKey, s), () => undefined)
      }
      resetStart()
    }
    onOpenChange(next)
  }

  useEffect(() => {
    if (data?.state !== 'signed_in') return
    void queryClient.invalidateQueries({ queryKey: adminKeys.ytdlp })
    void queryClient.invalidateQueries({ queryKey: manageKeys.downloads })
    toast.success(t('ytdlp.qr.signedIn'))
    resetStart()
    onOpenChange(false)
  }, [data?.state, queryClient, t, resetStart, onOpenChange])

  const retry = (
    <Button variant="outline" onClick={() => start.mutate()} disabled={start.isPending}>
      {start.isPending ? <Spinner size="sm" /> : <RefreshCw />}
      {t('ytdlp.qr.newCode')}
    </Button>
  )

  let body
  if (start.isError) {
    body = <Outcome icon="error" text={errorMessage(start.error, t)} action={retry} />
  } else if (!data || data.state === 'signed_in') {
    body = (
      <div className="grid min-h-64 place-items-center">
        <Spinner />
      </div>
    )
  } else if (active && data.qr) {
    body = (
      <div className="grid justify-items-center gap-4">
        <QrCode picture={data.qr} label={t('ytdlp.qr.codeLabel')} className="w-56 max-w-full border p-1" />
        <p className="flex items-center gap-2 text-sm font-medium" role="status" aria-live="polite">
          {data.state === 'scanned' ? (
            <>
              <CircleCheck className="size-4 text-emerald-500" aria-hidden />
              {t('ytdlp.qr.scanned')}
            </>
          ) : (
            <>
              <Smartphone className="size-4 text-muted-foreground" aria-hidden />
              {t('ytdlp.qr.waiting')}
            </>
          )}
        </p>
      </div>
    )
  } else if (data.state === 'failed') {
    body = <Outcome icon="error" text={data.error ? t('ytdlp.qr.failedWith', { error: data.error }) : t('ytdlp.qr.failed')} action={retry} />
  } else {
    body = <Outcome icon="expired" text={t('ytdlp.qr.expired')} action={retry} />
  }

  return (
    <ResponsiveDialog
      dialogOnly
      open={open}
      onOpenChange={close}
      title={t('ytdlp.qr.title')}
      description={t('ytdlp.qr.description')}
      size="sm"
      footer={
        <Button variant="outline" onClick={() => close(false)}>
          {t('common:actions.cancel')}
        </Button>
      }
    >
      <div className="grid gap-4">
        {body}
        <Alert className="py-2.5">
          <ShieldAlert />
          <AlertDescription>{t('ytdlp.qr.note')}</AlertDescription>
        </Alert>
      </div>
    </ResponsiveDialog>
  )
}

function Outcome({ icon, text, action }: { icon: 'error' | 'expired'; text: string; action: ReactNode }) {
  return (
    <div className="grid min-h-48 place-items-center content-center gap-3 text-center" role="status">
      <CircleAlert className={icon === 'error' ? 'size-8 text-destructive' : 'size-8 text-muted-foreground'} strokeWidth={1.5} aria-hidden />
      <p className="max-w-72 text-sm">{text}</p>
      {action}
    </div>
  )
}
