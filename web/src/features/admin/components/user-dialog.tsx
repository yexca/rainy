import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, ChevronRight, KeyRound, ShieldOff, Trash2, X } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { createPortal, flushSync } from 'react-dom'
import { Controller, useController, useForm, useWatch, type Control, type FieldErrors } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { FormField } from '@/components/form-field'
import { PasswordInput } from '@/components/password-input'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { Segmented } from '@/components/segmented'
import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { useIsMobile } from '@/hooks/use-media-query'
import { adminKeys, librariesQuery } from '@/lib/admin-queries'
import { isApiError } from '@/lib/api/client'
import { api, type CreateUserInput } from '@/lib/api/endpoints'
import type { LibraryInfo, User } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { cn } from '@/lib/utils'

import { effectiveFolders, setFolder, setLibrary, type Grants } from '../lib/library-grants'
import { LibraryAccessTree } from './library-access-tree'

export const PASSWORD_MIN = 4
const USERNAME_MAX = 64
const FORM_ID = 'user-form'

// Messages are i18n keys of the `admin` namespace.
const schema = z.object({
  username: z
    .string()
    .trim()
    .min(1, 'users.validation.usernameRequired')
    .max(USERNAME_MAX, 'users.validation.usernameTooLong')
    .regex(/^[\p{L}\p{N}._\-@+]+$/u, 'users.validation.usernameInvalid'),
  displayName: z.string().trim().max(128),
  email: z.union([z.literal(''), z.string().trim().email('users.validation.emailInvalid')]),
  password: z.string(),
  isAdmin: z.boolean(),
  canManage: z.boolean(),
  canDownload: z.boolean(),
  restrictLibraries: z.boolean(),
  libraryIds: z.array(z.number()),
  libraryFolders: z.array(z.object({ libraryId: z.number(), path: z.string() })),
})
type Values = z.infer<typeof schema>

/** The account page's validated fields, in the order they are shown. */
const ACCOUNT_FIELDS = ['username', 'displayName', 'email', 'password'] as const

/** A listener limited to some libraries or folders (administrators and managers see all). */
const isRestricted = (user: User | null) => !!user?.restrictLibraries && !user.isAdmin && !user.canManage

export interface UserDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** `null` = create a new user. */
  user: User | null
  /** The signed-in admin (to prevent locking yourself out). */
  currentUserId: string
  onResetPassword?: (user: User) => void
  onResetTwoFactor?: (user: User) => void
  onDelete?: (user: User) => void
}

/**
 * Create or edit a user. On tablets and desktops, choosing "Selected" library access widens the dialog into two
 * panes: the account on the left and the library and folder tree on the right, each scrolling on its own. On phones
 * the tree is a page of its own inside the sheet.
 */
export function UserDialog({ open, onOpenChange, user, currentUserId, onResetPassword, onResetTwoFactor, onDelete }: UserDialogProps) {
  const { t } = useTranslation('admin')
  const isMobile = useIsMobile()
  // Each opening starts at the width the user's current access needs; it changes with the form afterwards.
  const openKey = open ? (user?.id ?? 'new') : null
  const [layout, setLayout] = useState({ key: openKey, restricted: isRestricted(user) })
  if (openKey !== layout.key) setLayout({ key: openKey, restricted: openKey ? isRestricted(user) : layout.restricted })
  const onRestrictedChange = useCallback(
    (restricted: boolean) => setLayout((l) => (l.restricted === restricted ? l : { ...l, restricted })),
    [],
  )
  const twoPane = layout.restricted && !isMobile
  const [footer, setFooter] = useState<HTMLDivElement | null>(null)
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={user ? t('users.editTitle') : t('users.createTitle')}
      // Editing needs no subtitle: the username is the first field.
      description={user ? undefined : t('users.createDescription')}
      size={twoPane ? 'xl' : 'md'}
      className={twoPane ? 'sm:h-[min(85dvh,44rem)]' : undefined}
      bodyClassName={twoPane ? 'flex overflow-hidden p-0' : undefined}
      footer={<div ref={setFooter} className="contents" />}
    >
      {open ? (
        <UserForm
          key={user?.id ?? 'new'}
          user={user}
          currentUserId={currentUserId}
          twoPane={twoPane}
          footer={footer}
          onRestrictedChange={onRestrictedChange}
          onClose={() => onOpenChange(false)}
          onResetPassword={onResetPassword}
          onResetTwoFactor={onResetTwoFactor}
          onDelete={onDelete}
        />
      ) : null}
    </ResponsiveDialog>
  )
}

interface UserFormProps {
  user: User | null
  currentUserId: string
  /** Show the library tree beside the form (tablets and desktops, when access is restricted). */
  twoPane: boolean
  /** The dialog's sticky footer, where the form's buttons are rendered. */
  footer: HTMLElement | null
  onRestrictedChange: (restricted: boolean) => void
  onClose: () => void
  onResetPassword?: (user: User) => void
  onResetTwoFactor?: (user: User) => void
  onDelete?: (user: User) => void
}

function UserForm({
  user,
  currentUserId,
  twoPane,
  footer,
  onRestrictedChange,
  onClose,
  onResetPassword,
  onResetTwoFactor,
  onDelete,
}: UserFormProps) {
  const { t } = useTranslation('admin')
  const queryClient = useQueryClient()
  const isMobile = useIsMobile()
  const isSelf = !!user && user.id === currentUserId
  const {
    register,
    control,
    handleSubmit,
    setError,
    setFocus,
    formState: { errors, isDirty },
  } = useForm<Values>({
    resolver: zodResolver(
      user
        ? schema
        : schema.extend({ password: z.string().min(PASSWORD_MIN, 'users.validation.passwordMin') }),
    ),
    defaultValues: {
      username: user?.username ?? '',
      displayName: user?.displayName ?? '',
      email: user?.email ?? '',
      password: '',
      isAdmin: user?.isAdmin ?? false,
      canManage: user?.canManage ?? false,
      canDownload: user?.canDownload ?? true,
      restrictLibraries: user?.restrictLibraries ?? false,
      libraryIds: user?.libraryIds ?? [],
      libraryFolders: user?.libraryFolders ?? [],
    },
  })
  const isAdmin = useWatch({ control, name: 'isAdmin' })
  const canManage = useWatch({ control, name: 'canManage' })
  const restrictLibraries = useWatch({ control, name: 'restrictLibraries' })
  // Administrators and managers always see every library.
  const seesAll = isAdmin || canManage
  const restricted = restrictLibraries && !seesAll
  useEffect(() => onRestrictedChange(restricted), [restricted, onRestrictedChange])

  const ids = useController({ control, name: 'libraryIds' }).field
  const folders = useController({ control, name: 'libraryFolders' }).field
  const grants: Grants = { libraryIds: ids.value, libraryFolders: folders.value }
  const setGrants = (next: Grants) => {
    ids.onChange(next.libraryIds)
    folders.onChange(next.libraryFolders)
  }
  const libraries = useQuery({ ...librariesQuery, enabled: restricted })
  // Phones: the tree is a page of its own.
  const [page, setPage] = useState<'account' | 'folders'>('account')
  const foldersPage = isMobile && restricted && page === 'folders'

  const save = useMutation({
    mutationFn: (values: Values) => {
      const restrict = values.restrictLibraries && !values.isAdmin && !values.canManage
      const body: CreateUserInput = {
        username: values.username,
        password: values.password,
        displayName: values.displayName,
        email: values.email,
        isAdmin: values.isAdmin,
        canManage: values.canManage || values.isAdmin,
        canDownload: values.canDownload || values.isAdmin,
        restrictLibraries: restrict,
        libraryIds: restrict ? values.libraryIds : [],
        libraryFolders: restrict ? effectiveFolders(values) : [],
      }
      if (user) {
        // Editing never changes the password; that is a separate action.
        const rest: Omit<typeof body, 'password'> & { password?: string } = { ...body }
        delete rest.password
        return api.admin.users.update(user.id, isSelf ? { ...rest, isAdmin: true } : rest)
      }
      return api.admin.users.create(body)
    },
    onSuccess: (saved) => {
      toast.success(user ? t('users.saved', { name: saved.username }) : t('users.created', { name: saved.username }))
      void queryClient.invalidateQueries({ queryKey: adminKeys.users })
      if (isSelf) void queryClient.invalidateQueries({ queryKey: ['auth'] })
      onClose()
    },
    onError: (error) => {
      if (isApiError(error) && error.code === 'conflict') setError('username', { message: 'users.validation.usernameTaken' })
      else toast.error(errorMessage(error, t))
    },
  })

  const message = (key: string | undefined) => (key ? t(key, { min: PASSWORD_MIN, max: USERNAME_MAX }) : undefined)
  const accessError = message(errors.libraryIds?.message)

  const submit = (values: Values) => {
    if (
      values.restrictLibraries &&
      !values.isAdmin &&
      !values.canManage &&
      values.libraryIds.length === 0 &&
      effectiveFolders(values).length === 0
    ) {
      setError('libraryIds', { message: 'users.validation.libraryRequired' })
      setPage('account')
      return
    }
    save.mutate(values)
  }

  // A phone submitting from the folders page: the invalid fields are on the account page, so show it and focus
  // the first one (while the page is visible, the form focuses it itself).
  const invalid = (fieldErrors: FieldErrors<Values>) => {
    if (!foldersPage) return
    flushSync(() => setPage('account'))
    const first = ACCOUNT_FIELDS.find((name) => fieldErrors[name])
    if (first) setFocus(first)
  }

  const tree = libraries.isPending ? (
    <div className="flex min-h-11 items-center px-3">
      <Spinner size="sm" />
    </div>
  ) : libraries.data?.length ? (
    <LibraryAccessTree libraries={libraries.data} value={grants} onChange={setGrants} invalid={!!accessError} />
  ) : (
    <p className="px-3 py-2 text-sm text-muted-foreground">{t('users.access.none')}</p>
  )

  return (
    <>
      <form
        id={FORM_ID}
        onSubmit={handleSubmit(submit, invalid)}
        noValidate
        className={cn(twoPane ? 'grid min-h-0 flex-1 grid-cols-[minmax(0,5fr)_minmax(0,6fr)]' : 'grid')}
      >
        <div
          className={cn(
            'grid content-start gap-4',
            twoPane && 'overflow-y-auto overscroll-contain px-6 pb-4',
            foldersPage && 'hidden',
          )}
        >
          <FormField id="user-username" label={t('users.fields.username')} error={message(errors.username?.message)}>
            <Input
              id="user-username"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              aria-invalid={!!errors.username}
              {...register('username')}
            />
          </FormField>
          <div className={cn('grid gap-4', !twoPane && 'sm:grid-cols-2')}>
            <FormField id="user-display" label={t('users.fields.displayName')} error={message(errors.displayName?.message)}>
              <Input id="user-display" autoComplete="off" {...register('displayName')} />
            </FormField>
            <FormField id="user-email" label={t('users.fields.email')} error={message(errors.email?.message)}>
              <Input id="user-email" type="email" autoComplete="off" aria-invalid={!!errors.email} {...register('email')} />
            </FormField>
          </div>
          {user ? null : (
            <FormField id="user-password" label={t('users.fields.password')} error={message(errors.password?.message)}>
              <PasswordInput id="user-password" autoComplete="new-password" aria-invalid={!!errors.password} {...register('password')} />
            </FormField>
          )}

          <fieldset className="grid gap-1 rounded-xl border p-1">
            <legend className="sr-only">{t('users.fields.roles')}</legend>
            <RoleSwitch
              name="isAdmin"
              control={control}
              label={t('roles.admin')}
              description={isSelf ? t('users.selfAdmin') : t('roles.adminDescription')}
              disabled={isSelf}
            />
            <RoleSwitch
              name="canManage"
              control={control}
              label={t('roles.manager')}
              description={t('roles.managerDescription')}
              disabled={isAdmin}
              forced={isAdmin}
            />
            <RoleSwitch
              name="canDownload"
              control={control}
              label={t('roles.download')}
              description={t('roles.downloadDescription')}
              disabled={isAdmin}
              forced={isAdmin}
            />
          </fieldset>

          <LibraryAccess
            control={control}
            seesAll={seesAll}
            restricted={restricted}
            grants={grants}
            onGrantsChange={setGrants}
            libraries={libraries.data}
            error={accessError}
            onChooseFolders={isMobile ? () => setPage('folders') : undefined}
          />

          {user && (onResetPassword || onDelete) ? (
            <div className="flex flex-wrap gap-2">
              {/* Your own password needs the current one, and your own two-factor sign-in the password
                  and a code: both are in Settings → Account. */}
              {onResetPassword && !isSelf ? (
                <Button type="button" variant="outline" size="sm" className="max-sm:h-10" onClick={() => onResetPassword(user)}>
                  <KeyRound />
                  {t('users.resetTitle')}
                </Button>
              ) : null}
              {onResetTwoFactor && user.twoFactor && !isSelf ? (
                <Button type="button" variant="outline" size="sm" className="max-sm:h-10" onClick={() => onResetTwoFactor(user)}>
                  <ShieldOff />
                  {t('users.twoFactorOff')}
                </Button>
              ) : null}
              {onDelete ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="text-destructive hover:text-destructive max-sm:h-10"
                  disabled={isSelf}
                  title={isSelf ? t('users.selfDelete') : undefined}
                  onClick={() => onDelete(user)}
                >
                  <Trash2 />
                  {t('common:actions.delete')}
                </Button>
              ) : null}
            </div>
          ) : null}
        </div>

        {twoPane ? <div className="overflow-y-auto overscroll-contain border-s px-3 pb-4">{tree}</div> : null}

        {foldersPage ? (
          <div className="grid content-start gap-1">
            <Button
              type="button"
              variant="ghost"
              className="h-11 justify-self-start px-2"
              onClick={() => setPage('account')}
            >
              <ChevronLeft />
              {t('common:actions.back')}
            </Button>
            {tree}
          </div>
        ) : null}
      </form>

      {footer
        ? createPortal(
            <>
              <Button type="button" variant="outline" onClick={onClose} disabled={save.isPending}>
                {t('common:actions.cancel')}
              </Button>
              <Button type="submit" form={FORM_ID} disabled={save.isPending || (!!user && !isDirty)}>
                {save.isPending ? <Spinner size="sm" className="text-current" /> : null}
                {user ? t('common:actions.save') : t('common:actions.create')}
              </Button>
            </>,
            footer,
          )
        : null}
    </>
  )
}

function RoleSwitch({
  name,
  control,
  label,
  description,
  disabled,
  forced,
}: {
  name: 'isAdmin' | 'canManage' | 'canDownload'
  control: Control<Values>
  label: string
  description: string
  disabled?: boolean
  /** Shown as on (implied by admin) regardless of the stored value. */
  forced?: boolean
}) {
  const id = `role-${name}`
  return (
    <Controller
      name={name}
      control={control}
      render={({ field }) => (
        <Label htmlFor={id} className="flex min-h-14 items-center gap-3 rounded-lg px-3 py-2 font-normal hover:bg-accent/40">
          <span className="grid flex-1 gap-0.5">
            <span className="text-sm font-medium">{label}</span>
            <span className="text-xs text-muted-foreground">{description}</span>
          </span>
          <Switch id={id} checked={forced || field.value} onCheckedChange={field.onChange} disabled={disabled} />
        </Label>
      )}
    />
  )
}

/** "All" libraries, or the selected libraries and folders, listed as removable chips. */
function LibraryAccess({
  control,
  seesAll,
  restricted,
  grants,
  onGrantsChange,
  libraries,
  error,
  onChooseFolders,
}: {
  control: Control<Values>
  seesAll: boolean
  restricted: boolean
  grants: Grants
  onGrantsChange: (grants: Grants) => void
  libraries: readonly LibraryInfo[] | undefined
  error?: string
  /** Phones: open the tree page. */
  onChooseFolders?: () => void
}) {
  const { t } = useTranslation('admin')
  const legend = t('users.access.legend')
  return (
    <fieldset className="grid gap-3 rounded-xl border p-3">
      <legend className="sr-only">{legend}</legend>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <span className="text-sm font-medium" aria-hidden>
          {legend}
        </span>
        <Controller
          name="restrictLibraries"
          control={control}
          render={({ field }) => (
            <Segmented
              label={legend}
              value={restricted ? 'selected' : 'all'}
              onChange={(value) => field.onChange(value === 'selected')}
              disabled={seesAll}
              options={[
                { value: 'all', label: t('users.access.all') },
                { value: 'selected', label: t('users.access.selected') },
              ]}
            />
          )}
        />
      </div>
      {restricted ? (
        <GrantChips grants={grants} libraries={libraries} onChange={onGrantsChange} />
      ) : (
        <p className="text-xs text-muted-foreground">
          {seesAll ? t('users.access.allForced') : t('users.access.allDescription')}
        </p>
      )}
      {restricted && onChooseFolders ? (
        <Button type="button" variant="outline" className="h-11 justify-between" onClick={onChooseFolders}>
          {t('users.access.chooseFolders')}
          <ChevronRight />
        </Button>
      ) : null}
      {error ? (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      ) : null}
    </fieldset>
  )
}

/** The granted libraries and folders, in library order; each can be removed here without finding it in the tree. */
function GrantChips({
  grants,
  libraries,
  onChange,
}: {
  grants: Grants
  libraries: readonly LibraryInfo[] | undefined
  onChange: (grants: Grants) => void
}) {
  const { t } = useTranslation('admin')
  const order = (id: number) => {
    const index = libraries?.findIndex((l) => l.id === id) ?? -1
    return index < 0 ? Number.MAX_SAFE_INTEGER : index
  }
  const name = (id: number) => libraries?.find((l) => l.id === id)?.name ?? `#${id}`
  // The library name prefixes a folder only when there is more than one library to tell apart.
  const prefix = (libraries?.length ?? 0) > 1
  const chips = [
    ...grants.libraryIds.map((id) => ({
      key: `library-${id}`,
      label: name(id),
      sort: [order(id), ''] as const,
      remove: () => onChange(setLibrary(grants, id, false)),
    })),
    ...effectiveFolders(grants).map((f) => ({
      key: `folder-${f.libraryId}-${f.path}`,
      label: prefix ? `${name(f.libraryId)} / ${f.path}` : f.path,
      sort: [order(f.libraryId), f.path] as const,
      remove: () => onChange(setFolder(grants, f.libraryId, f.path, false)),
    })),
  ].sort((a, b) => a.sort[0] - b.sort[0] || a.sort[1].localeCompare(b.sort[1]))

  if (chips.length === 0) return <p className="text-xs text-muted-foreground">{t('users.access.nothing')}</p>
  return (
    <ul className="flex flex-wrap gap-1" aria-label={t('users.access.granted')}>
      {chips.map((chip) => (
        <li key={chip.key} className="flex max-w-full items-center rounded-md bg-secondary ps-2 text-xs">
          <span className="min-w-0 truncate" title={chip.label}>
            {chip.label}
          </span>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            className="shrink-0"
            aria-label={t('users.access.removeFolder', { name: chip.label })}
            onClick={chip.remove}
          >
            <X />
          </Button>
        </li>
      ))}
    </ul>
  )
}
