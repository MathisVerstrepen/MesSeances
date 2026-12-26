import type { AdminAccountItem } from '../types/api.ts'

// What each way in gives for an account, deduced from the fields of the list.
// These rules copy those of the API (api/internal/accounts): the names in the
// comments are its functions, and tests/adminAccountAccess.test.ts fails when
// their conditions change.

/** `PendingLifetime`: an incomplete registration is erased after 7 days. */
export const ADMIN_ACCOUNT_PENDING_DAYS = 7

export interface AdminAccountAccess {
  label: string
  allowed: boolean
  result: string
}

/** When an incomplete registration expires, whatever happens since then. */
export function adminAccountDeadline(account: AdminAccountItem): number {
  return (
    Date.parse(account.created_at) +
    ADMIN_ACCOUNT_PENDING_DAYS * 24 * 60 * 60 * 1000
  )
}

export function describeAdminAccountAccess(
  account: AdminAccountItem,
): AdminAccountAccess[] {
  const { has_password: password, google_linked: google } = account

  if (account.state === 'expired')
    return [
      // Login refuses an expired account.
      { label: 'Mot de passe', allowed: false, result: 'Refusé' },
      // googleLoginAccount erases it, then registers the address again.
      { label: 'Google', allowed: true, result: 'Recrée un compte' },
      // requestMail ignores it.
      {
        label: 'Mot de passe oublié',
        allowed: false,
        result: 'Aucun e-mail envoyé',
      },
      // Register erases it, then registers the address again.
      { label: 'Nouvelle inscription', allowed: true, result: 'Possible' },
    ]

  const pendingEmail = account.state === 'pending_email'
  const access: AdminAccountAccess[] = [
    // Login needs a password; it opens a session limited to the verification
    // while the address is not verified.
    {
      label: 'Mot de passe',
      allowed: password,
      result: !password
        ? 'Aucun'
        : pendingEmail
          ? 'Mène à la vérification'
          : 'Oui',
    },
    // googleLoginAccount never links an address that already has an account.
    {
      label: 'Google',
      allowed: google,
      result: google ? 'Associé' : 'Refusé pour cette adresse',
    },
  ]

  // requestMail sends nothing, without saying so, unless the address is
  // verified and has a password. ConfirmReset then removes the Google link.
  const resettable = password && !pendingEmail
  access.push({
    label: 'Mot de passe oublié',
    allowed: resettable,
    result: !resettable
      ? 'Aucun e-mail envoyé'
      : google
        ? 'E-mail envoyé, dissocie Google'
        : 'E-mail envoyé',
  })

  if (pendingEmail)
    access.push(
      // ConfirmVerification wants the browser of the registration, or the
      // Google session for an account created with Google.
      {
        label: 'Lien de vérification',
        allowed: true,
        result: password
          ? 'Navigateur d’inscription seulement'
          : 'Session Google ouverte',
      },
      // Register replaces the pending password without moving the deadline, and
      // sends nothing for an account created with Google.
      {
        label: 'Nouvelle inscription',
        allowed: password,
        result: password
          ? 'Possible, échéance inchangée'
          : 'Aucun e-mail envoyé',
      },
    )
  return access
}
