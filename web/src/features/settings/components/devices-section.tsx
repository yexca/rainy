import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Spinner } from '@/components/spinner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { SessionInfo } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { formatDateTime, formatRelative } from '@/lib/format'
import { queryKeys } from '@/lib/query-keys'

import { SettingsRow, SettingsSection } from './settings-ui'

export function DevicesSection() {
  const { t } = useTranslation('settings')
  const queryClient = useQueryClient()
  const [confirm, setConfirm] = useState(false)
  const sessions = useQuery({
    queryKey: queryKeys.sessions,
    queryFn: ({ signal }) => api.me.sessions.list({ signal }),
  })
  const endOthers = useMutation({
    mutationFn: () => api.me.sessions.endOthers(),
    onSuccess: () => toast.success(t('devices.othersLoggedOut')),
    onError: (error) => toast.error(errorMessage(error, t)),
    onSettled: () => queryClient.invalidateQueries({ queryKey: queryKeys.sessions }),
  })

  return (
    <SettingsSection id="devices" title={t('devices.title')}>
      {sessions.isPending ? (
        <div className="grid min-h-24 place-items-center">
          <Spinner />
        </div>
      ) : sessions.isError ? (
        <p className="px-4 py-3 text-[13px] text-destructive">{errorMessage(sessions.error, t)}</p>
      ) : (
        sessions.data.map((session) => <DeviceRow key={session.id} session={session} />)
      )}
      {sessions.data?.some((session) => !session.current) ? (
        <div className="flex justify-end px-4 py-3">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setConfirm(true)}
            className="text-destructive hover:bg-destructive/10 hover:text-destructive max-md:h-11"
          >
            {t('devices.logOutOthers')}
          </Button>
        </div>
      ) : null}
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={t('devices.othersTitle')}
        description={t('devices.othersDescription')}
        confirmLabel={t('devices.logOutOthers')}
        destructive
        onConfirm={() => endOthers.mutateAsync()}
      />
    </SettingsSection>
  )
}

function DeviceRow({ session }: { session: SessionInfo }) {
  const { t } = useTranslation('settings')
  const queryClient = useQueryClient()
  const name = session.name || t('devices.unknown')
  const end = useMutation({
    mutationFn: () => api.me.sessions.end(session.id),
    onSuccess: () => toast.success(t('devices.loggedOut', { name })),
    onError: (error) => {
      // 404: it ended in the meantime.
      if (!isApiError(error) || error.status !== 404) toast.error(errorMessage(error, t))
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: queryKeys.sessions }),
  })

  return (
    <SettingsRow
      label={
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="min-w-0 break-words">{name}</span>
          {session.current ? <Badge variant="secondary">{t('devices.current')}</Badge> : null}
        </span>
      }
      description={
        <span className="grid gap-0.5">
          <span>
            {session.ip ? (
              <>
                <span className="break-words max-sm:block">{session.ip}</span>
                <span className="max-sm:hidden"> · </span>
              </>
            ) : null}
            {t('devices.signedIn', { when: formatDateTime(session.createdAt) })}
          </span>
          <span>{t('devices.lastUsed', { when: formatRelative(session.lastSeenAt) })}</span>
        </span>
      }
    >
      {session.current ? undefined : (
        <Button
          variant="outline"
          size="sm"
          disabled={end.isPending}
          onClick={() => end.mutate()}
          aria-label={t('devices.logOut', { name })}
          className="max-md:h-11"
        >
          {end.isPending ? <Spinner size="sm" /> : null}
          {t('common:actions.logout')}
        </Button>
      )}
    </SettingsRow>
  )
}
