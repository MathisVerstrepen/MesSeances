import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import type { AdminAccountItem } from '../app/types/api.ts'
import {
  ADMIN_ACCOUNT_PENDING_DAYS,
  adminAccountDeadline,
  describeAdminAccountAccess,
} from '../app/utils/adminAccountAccess.ts'

function account(overrides: Partial<AdminAccountItem> = {}): AdminAccountItem {
  return {
    email: 'owner@example.test',
    username: 'owner',
    state: 'complete',
    created_at: '2026-10-01T12:34:00Z',
    email_verified_at: '2026-10-01T12:35:00Z',
    has_password: true,
    google_linked: false,
    ...overrides,
  }
}
const pendingEmail = {
  state: 'pending_email',
  username: null,
  email_verified_at: null,
} as const
const googleOnly = { has_password: false, google_linked: true } as const

function describe(overrides: Partial<AdminAccountItem>) {
  return Object.fromEntries(
    describeAdminAccountAccess(account(overrides)).map((item) => [
      item.label,
      `${item.allowed ? 'oui' : 'non'} : ${item.result}`,
    ]),
  )
}

const compact = (source: string) => source.replaceAll(/\s+/g, ' ')

/** Body of a function of api/internal/accounts, on one line. */
async function goFunction(file: string, name: string): Promise<string> {
  const source = await readFile(
    new URL(`../../api/internal/accounts/${file}`, import.meta.url),
    'utf8',
  )
  const start = source.search(
    new RegExp(`^func (\\(\\w+ \\S+\\) )?${name}\\(`, 'm'),
  )
  assert.notEqual(start, -1, `${file}: ${name} is gone, check the panel rules`)
  return compact(source.slice(start, source.indexOf('\n}\n', start)))
}

/** The panel repeats these conditions: when one changes, change both. */
async function assertGoRule(file: string, name: string, conditions: string[]) {
  const body = await goFunction(file, name)
  for (const condition of conditions)
    assert.ok(
      body.includes(compact(condition)),
      `${file}: ${name} no longer contains « ${condition} ». Update app/utils/adminAccountAccess.ts, then this test.`,
    )
}

test('types.go PendingLifetime, service.go state and expired: 7 days to finish a registration', async () => {
  const types = await readFile(
    new URL('../../api/internal/accounts/types.go', import.meta.url),
    'utf8',
  )
  const days = /PendingLifetime\s+= (\d+) \* 24 \* time\.Hour/.exec(types)?.[1]
  assert.equal(Number(days), ADMIN_ACCOUNT_PENDING_DAYS)
  assert.equal(
    new Date(adminAccountDeadline(account())).toISOString(),
    '2026-10-08T12:34:00.000Z',
  )
  await assertGoRule('service.go', 'expired', [
    'a.state() != StateComplete && !now.Before(a.created.Add(PendingLifetime))',
  ])
  await assertGoRule('service.go', 'state', [
    'if a.verified == nil { return StatePendingEmail }',
    'if a.username == nil { return StatePendingUsername }',
  ])
  await assertGoRule('cleanup.go', 'Cleanup', [
    'pending_kind IS NOT NULL AND created_at<=$1',
    'now.Add(-PendingLifetime)',
  ])
})

test('lifecycle.go Login: needs a password and a live account, verified or not', async () => {
  await assertGoRule('lifecycle.go', 'Login', [
    'if err != nil || snapshot.hash == nil || snapshot.expired(s.now().UTC()) || (snapshot.verified != nil && snapshot.tentative) {',
  ])
  const label = 'Mot de passe'
  assert.equal(describe({})[label], 'oui : Oui')
  assert.equal(
    describe({ state: 'pending_username', username: null })[label],
    'oui : Oui',
  )
  assert.equal(describe(pendingEmail)[label], 'oui : Mène à la vérification')
  assert.equal(describe(googleOnly)[label], 'non : Aucun')
  assert.equal(
    describe({ ...pendingEmail, ...googleOnly })[label],
    'non : Aucun',
  )
  assert.equal(
    describe({ ...pendingEmail, state: 'expired' })[label],
    'non : Refusé',
  )
})

test('google_flows.go googleLoginAccount: never links an address already in use, replaces an expired account', async () => {
  await assertGoRule('google_flows.go', 'googleLoginAccount', [
    'if old.expired(s.now().UTC()) {',
    'purgeAccountExceptFlow(ctx, tx, id, f.digest[:])',
    '} else if !existing { if identity.EmailVerified { return account{}, ErrGoogleEmailInUse }',
    'return account{}, ErrIdentityUnavailable',
  ])
  for (const state of [
    {},
    { state: 'pending_username', username: null },
    pendingEmail,
  ] as const) {
    assert.equal(describe(state).Google, 'non : Refusé pour cette adresse')
    assert.equal(describe({ ...state, ...googleOnly }).Google, 'oui : Associé')
  }
  for (const method of [{}, googleOnly])
    assert.equal(
      describe({ ...pendingEmail, ...method, state: 'expired' }).Google,
      'oui : Recrée un compte',
    )
})

test('lifecycle.go requestMail and recovery.go ConfirmReset: a reset needs a verified address with a password', async () => {
  await assertGoRule('lifecycle.go', 'requestMail', [
    'if a.expired(s.now().UTC()) { return nil }',
    'if purpose == TokenPasswordReset && (a.verified == nil || a.hash == nil || a.tentative) { return nil }',
  ])
  await assertGoRule('recovery.go', 'ConfirmReset', [
    'if a.google { if _, err = tx.Exec(ctx, `DELETE FROM account_google_identities WHERE account_id=$1`, a.id)',
  ])
  const label = 'Mot de passe oublié'
  const nothing = 'non : Aucun e-mail envoyé'
  assert.equal(describe({})[label], 'oui : E-mail envoyé')
  assert.equal(
    describe({ google_linked: true })[label],
    'oui : E-mail envoyé, dissocie Google',
  )
  assert.equal(
    describe({ state: 'pending_username', username: null })[label],
    'oui : E-mail envoyé',
  )
  assert.equal(describe(googleOnly)[label], nothing)
  assert.equal(describe(pendingEmail)[label], nothing)
  assert.equal(describe({ ...pendingEmail, state: 'expired' })[label], nothing)
})

test('lifecycle.go ConfirmVerification: the link wants the browser of the registration, or the Google session', async () => {
  await assertGoRule('lifecycle.go', 'ConfirmVerification', [
    'case "email": if a.hash == nil || !a.tentative || a.google { return ErrInvalidLink } if !a.registrationMatches(browser) { return ErrVerificationBrowser }',
    'case "google": ss, err := s.verificationGoogleSession(ctx, tx, a, rawSession)',
  ])
  const label = 'Lien de vérification'
  assert.equal(
    describe(pendingEmail)[label],
    'oui : Navigateur d’inscription seulement',
  )
  assert.equal(
    describe({ ...pendingEmail, ...googleOnly })[label],
    'oui : Session Google ouverte',
  )
  assert.equal(describe({})[label], undefined)
  assert.equal(
    describe({ ...pendingEmail, state: 'expired' })[label],
    undefined,
  )
})

test('lifecycle.go Register: restarts a pending registration without moving its deadline', async () => {
  await assertGoRule('lifecycle.go', 'Register', [
    'ON CONFLICT(email) DO NOTHING',
    'if a.expired(s.now().UTC()) { purged = a.avatarPath if err = purgeAccount(ctx, tx, a.id)',
    'if a.verified != nil || a.pending == nil || *a.pending != "email" { return nil }',
  ])
  assert.doesNotMatch(
    await goFunction('lifecycle.go', 'Register'),
    /UPDATE accounts SET[^`]*created_at/,
  )
  const label = 'Nouvelle inscription'
  assert.equal(
    describe(pendingEmail)[label],
    'oui : Possible, échéance inchangée',
  )
  assert.equal(
    describe({ ...pendingEmail, ...googleOnly })[label],
    'non : Aucun e-mail envoyé',
  )
  assert.equal(
    describe({ ...pendingEmail, state: 'expired' })[label],
    'oui : Possible',
  )
  assert.equal(describe({})[label], undefined)
})
