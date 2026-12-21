import type { HideableSessionType, SessionType } from '~/types/api'
import type { AccountDisplayPreferences } from '~/types/account'
import { AccountApiError, accountErrorMessage } from '~/utils/accountState'
import { hiddenSession, isHideableSessionType } from '~/utils/nonFilm'

declare module '#app' {
  interface NuxtApp {
    _displayPreferences?: ReturnType<typeof createDisplayPreferences>
  }
}

// Session types (activities, talks…) the account removes from its views.
// App-owned private memory, read on the client only: never serialized,
// persisted on this device or sent with a public page.
export function useDisplayPreferences() {
  const app = useNuxtApp()
  const preferences = (app._displayPreferences ??= createDisplayPreferences())
  preferences.startSynchronization()
  return preferences
}

function createDisplayPreferences() {
  const account = useAccountSession()
  const api = useAccountApi()
  const snapshot = ref<AccountDisplayPreferences | null>(null)
  const error = ref('')
  const loading = ref(false)
  const saving = ref(false)
  let generation = 0
  let request = 0
  let controller: AbortController | undefined
  let started = false
  let admissionRevision = account.revision.value
  const owner = computed(() =>
    account.status.value === 'ready' &&
    account.session.value?.enabled &&
    account.session.value.state === 'complete'
      ? (account.session.value.account?.username ?? '')
      : '',
  )
  const ready = computed(
    () => !!owner.value && !!snapshot.value && !loading.value,
  )
  const writesBlocked = computed(
    () => account.writesBlocked.value || !ready.value || saving.value,
  )
  const hiddenCategories = computed(
    () =>
      new Set<HideableSessionType>(
        (snapshot.value?.hidden_non_film_categories ?? []).filter(
          isHideableSessionType,
        ),
      ),
  )

  function capture() {
    const expectedOwner = owner.value
    const current = generation
    const admitted = account.revision.value
    const inScope = () =>
      !!expectedOwner && expectedOwner === owner.value && current === generation
    return {
      expectedOwner,
      inScope,
      valid: () => inScope() && admitted === account.revision.value,
    }
  }
  function apply(value: AccountDisplayPreferences, expectedOwner: string) {
    if (value.username !== expectedOwner)
      throw new AccountApiError(401, 'authentication_required')
    snapshot.value = value
    error.value = ''
  }
  function fail(cause: unknown) {
    if (
      cause instanceof AccountApiError &&
      (cause.status === 401 || cause.status === 403)
    ) {
      account.clear()
      account.errorMessage.value = accountErrorMessage(cause)
      account.status.value = 'error'
      return
    }
    error.value = accountErrorMessage(cause)
  }
  function reset() {
    admissionRevision = account.revision.value
    generation++
    request++
    controller?.abort()
    snapshot.value = null
    error.value = ''
    loading.value = false
    saving.value = false
  }
  async function readSnapshot() {
    const token = capture()
    if (!import.meta.client || !token.expectedOwner) return
    const current = ++request
    controller?.abort()
    controller = new AbortController()
    loading.value = true
    try {
      const value = await api.displayPreferences(controller.signal)
      if (!token.valid() || current !== request) return
      apply(value, token.expectedOwner)
    } catch (cause) {
      if (token.valid() && current === request) fail(cause)
    } finally {
      if (token.inScope() && current === request) loading.value = false
    }
  }
  // Replaces the hidden categories. Resolves to an error message, '' on success.
  async function save(
    categories: readonly HideableSessionType[],
  ): Promise<string> {
    if (!import.meta.client || writesBlocked.value) return ''
    const token = capture()
    saving.value = true
    const current = ++request
    controller?.abort()
    controller = new AbortController()
    try {
      const value = await api.saveDisplayPreferences(
        {
          expected_username: token.expectedOwner,
          hidden_non_film_categories: [...new Set(categories)].join(','),
        },
        controller.signal,
      )
      if (!token.valid() || current !== request) return ''
      apply(value, token.expectedOwner)
      return ''
    } catch (cause) {
      if (!token.valid()) return ''
      if (
        cause instanceof AccountApiError &&
        (cause.status === 401 || cause.status === 403)
      ) {
        fail(cause)
        return ''
      }
      // The write may or may not have committed: read it back, never replay.
      await readSnapshot()
      return token.valid() ? accountErrorMessage(cause) : ''
    } finally {
      if (token.inScope()) saving.value = false
    }
  }
  async function revalidate() {
    const token = capture()
    if (!token.valid() || !token.expectedOwner) return () => {}
    const current = ++request
    controller?.abort()
    controller = new AbortController()
    try {
      const value = await api.displayPreferences(controller.signal)
      return () => {
        if (token.valid() && current === request) {
          apply(value, token.expectedOwner)
          loading.value = false
        }
      }
    } catch (cause) {
      if (
        token.valid() &&
        cause instanceof AccountApiError &&
        (cause.status === 401 || cause.status === 403)
      )
        throw cause
      return () => {
        if (token.valid() && current === request) {
          fail(cause)
          loading.value = false
        }
      }
    }
  }
  function startSynchronization() {
    if (!import.meta.client || started) return
    started = true
    effectScope(true).run(() => {
      account.onRevalidate(revalidate)
      watch([owner, () => account.status.value], reset, { flush: 'sync' })
      watch(account.revision, () => {
        if (admissionRevision === account.revision.value) return
        admissionRevision = account.revision.value
        if (account.revalidating.value) return
        reset()
        if (owner.value) void readSnapshot()
      })
      watch(
        owner,
        () => {
          if (owner.value && !snapshot.value && !loading.value)
            void readSnapshot()
        },
        { immediate: true },
      )
    })
  }
  /** Whether the account removes this type of session from its views. */
  function hides(session: SessionType | null | undefined): boolean {
    return hiddenSession(session, hiddenCategories.value)
  }
  return {
    owner,
    ready,
    writesBlocked,
    hiddenCategories,
    error: readonly(error),
    loading: readonly(loading),
    saving: readonly(saving),
    save,
    hides,
    retry: readSnapshot,
    startSynchronization,
  }
}
