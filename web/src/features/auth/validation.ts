/**
 * Validation of the sign-in and setup forms, written out so that these first pages load no schema
 * library. The messages are interpolated with {min, max}.
 */
import { toNestErrors } from '@hookform/resolvers'
import type { FieldValues, Resolver } from 'react-hook-form'

export const PASSWORD_MIN = 4
export const USERNAME_MAX = 64

export interface LoginValues {
  username: string
  password: string
  /** The two-factor code, asked for only after the server answers `totp_required`. */
  code: string
}

export interface SetupValues {
  setupCode: string
  username: string
  password: string
  confirm: string
}

export interface Problem<T> {
  field: keyof T & string
  /** i18n key in the `auth` namespace. */
  message: string
}

/** The values to send, and at most one problem per field. */
export interface Checked<T> {
  values: T
  problems: Problem<T>[]
}

/** Characters, as the server counts them: an emoji is one, not two. */
const length = (text: string) => [...text].length

export function checkLogin(input: LoginValues): Checked<LoginValues> {
  const values = { ...input, username: input.username.trim() }
  const problems: Problem<LoginValues>[] = []
  if (!values.username) problems.push({ field: 'username', message: 'validation.usernameRequired' })
  if (!values.password) problems.push({ field: 'password', message: 'validation.passwordRequired' })
  return { values, problems }
}

function usernameProblem(username: string): string | undefined {
  if (!username) return 'validation.usernameRequired'
  if (length(username) > USERNAME_MAX) return 'validation.usernameTooLong'
  if (/\s/.test(username)) return 'validation.usernameInvalid'
  return undefined
}

export function checkSetup(input: SetupValues): Checked<SetupValues> {
  const values = { ...input, setupCode: input.setupCode.trim(), username: input.username.trim() }
  const problems: Problem<SetupValues>[] = []
  if (!values.setupCode) problems.push({ field: 'setupCode', message: 'validation.setupCodeRequired' })
  const username = usernameProblem(values.username)
  if (username) problems.push({ field: 'username', message: username })
  if (length(values.password) < PASSWORD_MIN) problems.push({ field: 'password', message: 'validation.passwordMin' })
  if (values.password !== values.confirm) problems.push({ field: 'confirm', message: 'validation.passwordMismatch' })
  return { values, problems }
}

/** react-hook-form resolver for a check above. */
export function checkResolver<T extends FieldValues>(check: (input: T) => Checked<T>): Resolver<T> {
  return (input, _context, options) => {
    const { values, problems } = check(input)
    if (problems.length === 0) return { values, errors: {} }
    const errors = Object.fromEntries(problems.map(({ field, message }) => [field, { type: 'validate', message }]))
    return { values: {}, errors: toNestErrors<T>(errors, options) }
  }
}
