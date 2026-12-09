import type { AccountSession } from '~/types/account'
import type { AccountPromptEventData } from '~/utils/publicAnalytics'

/**
 * Public analytics, inert without configured Umami: an anonymous visitor, with
 * accounts enabled, sent to sign in by a feature that needs an account. Called
 * from click handlers, where the client Nuxt app is available, like navigateTo.
 */
export function measureAccountPrompt(
  action: AccountPromptEventData['action'],
  session: AccountSession | null,
) {
  if (session && (!session.enabled || session.state !== 'anonymous')) return
  useNuxtApp()._trackPageEvent?.({
    name: 'incitation_compte',
    data: { action },
  })
}
