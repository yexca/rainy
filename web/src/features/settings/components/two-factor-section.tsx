import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ShieldCheck, TriangleAlert } from 'lucide-react'
import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { PasswordInput } from '@/components/password-input'
import { QrCode } from '@/components/qr-code'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { PageLoader, Spinner } from '@/components/spinner'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { AuthStatus, User } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { authQueryKey } from '@/lib/query-client'

import { CopyField, SettingsRow, SettingsSection } from './settings-ui'

type Patch = Partial<Pick<User, 'twoFactor' | 'hasAppPassword'>>

function usePatchUser() {
  const queryClient = useQueryClient()
  return (patch: Patch) =>
    queryClient.setQueryData<AuthStatus>(authQueryKey, (old) => (old?.user ? { ...old, user: { ...old.user, ...patch } } : old))
}

interface FieldErrors {
  password?: string
  code?: string
}

/** Maps a failed enable / disable to the field it concerns; anything else is a toast. */
function fieldErrors(error: unknown, t: (key: string) => string): FieldErrors | null {
  if (!isApiError(error)) return null
  if (error.status === 403) return { password: t('twoFactor.wrongPassword') }
  if (error.code === 'totp_invalid') return { code: t('twoFactor.wrongCode') }
  return null
}

/**
 * Account → Two-factor sign-in: a code from an authenticator app on top of the password. While
 * it is on, Subsonic apps sign in with an app password the server generates instead of the
 * account password.
 */
export function TwoFactorSection({ user }: { user: User }) {
  const { t } = useTranslation('settings')
  const patchUser = usePatchUser()
  const [dialog, setDialog] = useState<'enable' | 'disable' | null>(null)
  const [confirmNew, setConfirmNew] = useState(false)
  const [appPassword, setAppPassword] = useState<string | null>(null)

  const regenerate = useMutation({
    mutationFn: () => api.me.newAppPassword(),
    onSuccess: ({ appPassword }) => {
      setAppPassword(appPassword)
      patchUser({ hasAppPassword: true })
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  return (
    <SettingsSection id="two-factor" title={t('twoFactor.title')} footer={t('twoFactor.footer')}>
      <SettingsRow
        label={
          <span className="inline-flex items-center gap-2">
            {t('twoFactor.label')}
            {user.twoFactor ? <Badge variant="secondary">{t('twoFactor.on')}</Badge> : null}
          </span>
        }
        description={user.twoFactor ? t('twoFactor.onHelp') : t('twoFactor.offHelp')}
        stacked
      >
        {user.twoFactor ? (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setDialog('disable')}
            className="text-destructive hover:bg-destructive/10 hover:text-destructive"
          >
            {t('twoFactor.turnOff')}
          </Button>
        ) : (
          <Button size="sm" onClick={() => setDialog('enable')}>
            <ShieldCheck />
            {t('twoFactor.turnOn')}
          </Button>
        )}
      </SettingsRow>

      {user.twoFactor ? (
        <SettingsRow
          label={t('twoFactor.appPassword')}
          description={user.hasAppPassword ? t('twoFactor.appPasswordActive') : t('twoFactor.appPasswordNone')}
          stacked
        >
          <Button
            variant="outline"
            size="sm"
            disabled={regenerate.isPending}
            onClick={() => (user.hasAppPassword ? setConfirmNew(true) : regenerate.mutate())}
          >
            {regenerate.isPending ? <Spinner size="sm" /> : null}
            {user.hasAppPassword ? t('twoFactor.newAppPassword') : t('twoFactor.createAppPassword')}
          </Button>
        </SettingsRow>
      ) : null}

      {appPassword ? <ShownOnce value={appPassword} onDone={() => setAppPassword(null)} /> : null}

      <EnableDialog
        open={dialog === 'enable'}
        onOpenChange={(open) => setDialog(open ? 'enable' : null)}
        username={user.username}
      />
      <DisableDialog open={dialog === 'disable'} onOpenChange={(open) => setDialog(open ? 'disable' : null)} username={user.username} />

      <AlertDialog open={confirmNew} onOpenChange={setConfirmNew}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('twoFactor.newAppPasswordTitle')}</AlertDialogTitle>
            <AlertDialogDescription>{t('twoFactor.newAppPasswordWarning')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common:actions.cancel')}</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                regenerate.mutate()
                setConfirmNew(false)
              }}
            >
              {t('twoFactor.newAppPassword')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </SettingsSection>
  )
}

/** The app password, shown once with a copy button. */
function ShownOnce({ value, onDone }: { value: string; onDone?: () => void }) {
  const { t } = useTranslation('settings')
  return (
    <div className="grid gap-2 bg-primary/5 px-4 py-4" role="status">
      <p className="flex items-start gap-2 text-[13px] font-medium">
        <TriangleAlert className="mt-0.5 size-4 shrink-0 text-amber-500" aria-hidden />
        {t('twoFactor.copyNow')}
      </p>
      <CopyField value={value} label={t('twoFactor.appPassword')} className="bg-background font-mono" />
      {onDone ? (
        <div className="flex justify-end">
          <Button variant="ghost" size="sm" onClick={onDone}>
            {t('common:actions.done')}
          </Button>
        </div>
      ) : null}
    </div>
  )
}

function Field({ id, label, error, children }: { id: string; label: string; error?: string; children: ReactNode }) {
  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="text-[13px] font-medium text-foreground/80">
        {label}
      </label>
      {children}
      {error ? (
        <p id={`${id}-error`} role="alert" className="text-[13px] text-destructive">
          {error}
        </p>
      ) : null}
    </div>
  )
}

/** The current-password and code fields both dialogs ask for. */
function CredentialFields({
  idPrefix,
  username,
  password,
  code,
  errors,
  onPassword,
  onCode,
}: {
  idPrefix: string
  username: string
  password: string
  code: string
  errors: FieldErrors
  onPassword: (v: string) => void
  onCode: (v: string) => void
}) {
  const { t } = useTranslation('settings')
  return (
    <>
      {/* Helps password managers pair the password with the account. */}
      <input type="text" name="username" autoComplete="username" value={username} className="hidden" readOnly tabIndex={-1} aria-hidden />
      <Field id={`${idPrefix}-code`} label={t('twoFactor.code')} error={errors.code}>
        <Input
          id={`${idPrefix}-code`}
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={7}
          placeholder="123456"
          value={code}
          aria-invalid={errors.code ? true : undefined}
          aria-describedby={errors.code ? `${idPrefix}-code-error` : undefined}
          className="font-mono tracking-widest"
          onChange={(e) => onCode(e.target.value)}
        />
      </Field>
      <Field id={`${idPrefix}-password`} label={t('twoFactor.password')} error={errors.password}>
        <PasswordInput
          id={`${idPrefix}-password`}
          autoComplete="current-password"
          value={password}
          aria-invalid={errors.password ? true : undefined}
          aria-describedby={errors.password ? `${idPrefix}-password-error` : undefined}
          onChange={(e) => onPassword(e.target.value)}
        />
      </Field>
    </>
  )
}

function EnableDialog({ open, onOpenChange, username }: { open: boolean; onOpenChange: (open: boolean) => void; username: string }) {
  const { t } = useTranslation('settings')
  const patchUser = usePatchUser()
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [errors, setErrors] = useState<FieldErrors>({})
  const [appPassword, setAppPassword] = useState<string | null>(null)

  const setup = useMutation({
    mutationFn: () => api.me.totp.setup(),
    onError: (error) => toast.error(errorMessage(error, t)),
  })
  const { mutate: startSetup, reset: resetSetup } = setup
  useEffect(() => {
    if (open) startSetup()
  }, [open, startSetup])

  const enable = useMutation({
    mutationFn: () => api.me.totp.enable({ password, code }),
    onSuccess: ({ appPassword }) => {
      setAppPassword(appPassword)
      setPassword('')
      setCode('')
      patchUser({ twoFactor: true, hasAppPassword: true })
    },
    onError: (error) => {
      const found = fieldErrors(error, t)
      if (found) {
        setErrors(found)
        return
      }
      toast.error(errorMessage(error, t))
      // The setup expired or ended after five wrong codes: start a new one.
      if (isApiError(error) && error.status === 409) startSetup()
    },
  })

  const close = (next: boolean) => {
    if (!next) {
      if (!appPassword && setup.data) void api.me.totp.cancelSetup().catch(() => undefined)
      resetSetup()
      enable.reset()
      setPassword('')
      setCode('')
      setErrors({})
      setAppPassword(null)
    }
    onOpenChange(next)
  }

  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    const found: FieldErrors = {}
    if (!code.trim()) found.code = t('twoFactor.codeRequired')
    if (!password) found.password = t('twoFactor.passwordRequired')
    setErrors(found)
    if (Object.keys(found).length === 0) enable.mutate()
  }

  if (appPassword) {
    return (
      <ResponsiveDialog
        open={open}
        onOpenChange={close}
        title={t('twoFactor.enabledTitle')}
        description={t('twoFactor.enabledDescription')}
        size="sm"
        footer={<Button onClick={() => close(false)}>{t('common:actions.done')}</Button>}
      >
        <ShownOnce value={appPassword} />
      </ResponsiveDialog>
    )
  }

  const data = setup.data
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={close}
      title={t('twoFactor.enableTitle')}
      description={t('twoFactor.enableDescription')}
      size="sm"
      dismissible={!enable.isPending}
      footer={
        <>
          <Button variant="outline" onClick={() => close(false)} disabled={enable.isPending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form="two-factor-enable" disabled={!data || enable.isPending}>
            {enable.isPending ? <Spinner size="sm" className="text-current" /> : null}
            {t('twoFactor.turnOn')}
          </Button>
        </>
      }
    >
      {!data ? (
        setup.isError ? (
          <div className="grid justify-items-center gap-3 py-6 text-center text-sm">
            <p>{errorMessage(setup.error, t)}</p>
            <Button variant="outline" onClick={() => startSetup()}>
              {t('twoFactor.retry')}
            </Button>
          </div>
        ) : (
          <PageLoader />
        )
      ) : (
        <form id="two-factor-enable" onSubmit={onSubmit} noValidate className="grid gap-4">
          <ol className="grid list-decimal gap-2 pl-5 text-sm marker:text-muted-foreground">
            <li>{t('twoFactor.step1')}</li>
            <li>{t('twoFactor.step2')}</li>
          </ol>
          <div className="grid justify-items-center gap-3">
            <QrCode picture={data.qr} label={t('twoFactor.qrLabel')} className="w-48 max-w-full border p-1" />
            <div className="grid w-full gap-1">
              <p className="text-[13px] text-muted-foreground">{t('twoFactor.manual')}</p>
              <CopyField value={data.secret} label={t('twoFactor.secret')} className="font-mono" />
            </div>
          </div>
          <CredentialFields
            idPrefix="two-factor-enable"
            username={username}
            password={password}
            code={code}
            errors={errors}
            onPassword={(v) => {
              setPassword(v)
              setErrors((e) => ({ ...e, password: undefined }))
            }}
            onCode={(v) => {
              setCode(v)
              setErrors((e) => ({ ...e, code: undefined }))
            }}
          />
        </form>
      )}
    </ResponsiveDialog>
  )
}

function DisableDialog({ open, onOpenChange, username }: { open: boolean; onOpenChange: (open: boolean) => void; username: string }) {
  const { t } = useTranslation('settings')
  const queryClient = useQueryClient()
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [errors, setErrors] = useState<FieldErrors>({})

  const close = (next: boolean) => {
    if (!next) {
      setPassword('')
      setCode('')
      setErrors({})
    }
    onOpenChange(next)
  }

  const disable = useMutation({
    mutationFn: () => api.me.totp.disable({ password, code }),
    onSuccess: (user) => {
      queryClient.setQueryData<AuthStatus>(authQueryKey, (old) => (old ? { ...old, user } : old))
      toast.success(t('twoFactor.turnedOff'))
      close(false)
    },
    onError: (error) => {
      const found = fieldErrors(error, t)
      if (found) setErrors(found)
      else toast.error(errorMessage(error, t))
    },
  })

  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    const found: FieldErrors = {}
    if (!code.trim()) found.code = t('twoFactor.codeRequired')
    if (!password) found.password = t('twoFactor.passwordRequired')
    setErrors(found)
    if (Object.keys(found).length === 0) disable.mutate()
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={close}
      title={t('twoFactor.disableTitle')}
      description={t('twoFactor.disableDescription')}
      size="sm"
      dismissible={!disable.isPending}
      footer={
        <>
          <Button variant="outline" onClick={() => close(false)} disabled={disable.isPending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form="two-factor-disable" variant="destructive" disabled={disable.isPending}>
            {disable.isPending ? <Spinner size="sm" className="text-current" /> : null}
            {t('twoFactor.turnOff')}
          </Button>
        </>
      }
    >
      <form id="two-factor-disable" onSubmit={onSubmit} noValidate className="grid gap-4">
        <CredentialFields
          idPrefix="two-factor-disable"
          username={username}
          password={password}
          code={code}
          errors={errors}
          onPassword={(v) => {
            setPassword(v)
            setErrors((e) => ({ ...e, password: undefined }))
          }}
          onCode={(v) => {
            setCode(v)
            setErrors((e) => ({ ...e, code: undefined }))
          }}
        />
      </form>
    </ResponsiveDialog>
  )
}
