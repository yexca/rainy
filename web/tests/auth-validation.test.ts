import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { checkLogin, checkResolver, checkSetup, USERNAME_MAX, type SetupValues } from '../src/features/auth/validation.ts'

const setup: SetupValues = { setupCode: 'ABCD-EFGH', username: 'listener', password: 'synthetic-pass', confirm: 'synthetic-pass' }

const list = (problems: { field: string; message: string }[]) => problems.map((p) => `${p.field} ${p.message}`)

describe('sign-in form', () => {
  it('requires a username and a password, and trims only the username', () => {
    assert.deepEqual(list(checkLogin({ username: '  ', password: '', code: '' }).problems), [
      'username validation.usernameRequired',
      'password validation.passwordRequired',
    ])
    const padded = ' synthetic-pass '
    assert.deepEqual(checkLogin({ username: ' listener ', password: padded, code: '' }), {
      values: { username: 'listener', password: padded, code: '' },
      problems: [],
    })
  })
})

describe('setup form', () => {
  const problems = (changes: Partial<SetupValues>) => list(checkSetup({ ...setup, ...changes }).problems)
  /** The same text in both password fields. */
  const both = (text: string) => ({ password: text, confirm: text })

  it('accepts valid values and trims the code and the username', () => {
    assert.deepEqual(checkSetup({ ...setup, setupCode: ' ABCD-EFGH ', username: ' listener ' }), { values: setup, problems: [] })
  })

  it('reports one problem for every field that has any', () => {
    assert.deepEqual(problems({ setupCode: ' ', username: '', ...both('abc'), confirm: 'other' }), [
      'setupCode validation.setupCodeRequired',
      'username validation.usernameRequired',
      'password validation.passwordMin',
      'confirm validation.passwordMismatch',
    ])
    assert.deepEqual(problems({ username: 'two words' }), ['username validation.usernameInvalid'])
    assert.deepEqual(problems({ username: `${'x'.repeat(USERNAME_MAX)} y` }), ['username validation.usernameTooLong'])
  })

  it('counts characters like the server, not UTF-16 units', () => {
    assert.deepEqual(problems({ username: '🎵'.repeat(USERNAME_MAX) }), [])
    assert.deepEqual(problems(both('🎵🎵')), ['password validation.passwordMin'])
  })
})

it('hands the form either the values or the errors with their inputs', async () => {
  const ref = { name: 'username' }
  const options = { fields: { username: { name: 'username' as const, ref } }, shouldUseNativeValidation: false }
  const resolve = checkResolver(checkLogin)
  assert.deepEqual(await resolve({ username: '', password: 'synthetic-pass', code: '' }, undefined, options), {
    values: {},
    errors: { username: { type: 'validate', message: 'validation.usernameRequired', ref } },
  })
  assert.deepEqual(await resolve({ username: 'listener ', password: 'synthetic-pass', code: '' }, undefined, options), {
    values: { username: 'listener', password: 'synthetic-pass', code: '' },
    errors: {},
  })
})
