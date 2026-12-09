import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import type { AccountSession } from '../app/types/account.ts'
import type { PageEvent } from '../app/utils/publicAnalytics.ts'
import { executeModule } from './helpers/renderVue.ts'

const source = await readFile(
  new URL('../app/composables/useAccountPromptAnalytics.ts', import.meta.url),
  'utf8',
)

test('account prompts are measured only for anonymous visitors with accounts enabled', () => {
  const tracked: PageEvent[] = []
  const { measureAccountPrompt } = executeModule<{
    measureAccountPrompt: typeof import('../app/composables/useAccountPromptAnalytics.ts').measureAccountPrompt
  }>(source, {
    useNuxtApp: () => ({
      _trackPageEvent: (event: PageEvent) => tracked.push(event),
    }),
  })
  const session = (
    enabled: boolean,
    state: AccountSession['state'],
  ): AccountSession => ({ enabled, state, account: null })
  measureAccountPrompt('watchlist', null)
  measureAccountPrompt('vu', session(true, 'anonymous'))
  // Accounts disabled, or a visitor already signed in or finishing sign-up.
  measureAccountPrompt('entete', session(false, 'anonymous'))
  measureAccountPrompt('planning', session(true, 'pending_email'))
  measureAccountPrompt('suivre_cinema', session(true, 'complete'))
  assert.deepEqual(tracked, [
    { name: 'incitation_compte', data: { action: 'watchlist' } },
    { name: 'incitation_compte', data: { action: 'vu' } },
  ])
})
