import type { HideableSessionType, SessionType } from '~/types/api'
import type {
  AccountDisplayPreferences,
  SessionVisibilities,
  SessionVisibility,
} from '~/types/account'
import { AccountApiError, accountErrorMessage } from '~/utils/accountState'
import {
  defaultReducedTypes,
  hiddenSession,
  hideableSessionTypes,
  isHideableSessionType,
} from '~/utils/nonFilm'

declare module '#app' {
  interface NuxtApp {
    _displayPreferences?: ReturnType<typeof createDisplayPreferences>
  }
}

// Session types (activities, talks…) the account hides everywhere, or reduces
// to each cinema's own page. Visitors, and accounts until their choices load,
// get the defaults, so public pages render the same for everyone.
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
  /** Whether choices can be made, a running save included. */
  const editable = computed(() => !account.writesBlocked.value && ready.value)
  const hidden = computed(
    () => snapshot.value?.hidden_non_film_categories ?? [],
  )
  const reduced = computed(
    () => snapshot.value?.reduced_non_film_categories ?? defaultReducedTypes,
  )
  /** Types absent from a cinema's own page. */
  const hiddenOnCinemaPages = computed(
    () =>
      new Set<HideableSessionType>(hidden.value.filter(isHideableSessionType)),
  )
  /** Types absent from every other listing: planning, cities, catalog… */
  const hiddenElsewhere = computed(
    () =>
      new Set<HideableSessionType>(
        [...hidden.value, ...reduced.value].filter(isHideableSessionType),
      ),
  )
  function visibility(type: HideableSessionType): SessionVisibility {
    if (hiddenOnCinemaPages.value.has(type)) return 'hide'
    return hiddenElsewhere.value.has(type) ? 'reduce' : 'show'
  }
  const visibilities = computed<SessionVisibilities>(() => ({
    activity: visibility('activity'),
    talk: visibility('talk'),
    stage: visibility('stage'),
    film_lecture: visibility('film_lecture'),
    surprise: visibility('surprise'),
  }))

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
  // Replaces every choice. Resolves to an error message, '' on success.
  async function save(choices: SessionVisibilities): Promise<string> {
    if (!import.meta.client || !editable.value || saving.value) return ''
    const token = capture()
    const chosen = (visibility: SessionVisibility) =>
      hideableSessionTypes
        .map((type) => type.value)
        .filter((type) => choices[type] === visibility)
        .join(',')
    saving.value = true
    const current = ++request
    controller?.abort()
    controller = new AbortController()
    try {
      const value = await api.saveDisplayPreferences(
        {
          expected_username: token.expectedOwner,
          hidden_non_film_categories: chosen('hide'),
          reduced_non_film_categories: chosen('reduce'),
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
  /** Whether the account removes this session from a cinema's own page. */
  function hidesOnCinemaPage(session: SessionType | null | undefined): boolean {
    return hiddenSession(session, hiddenOnCinemaPages.value)
  }
  /** Whether the account removes this session from any other listing. */
  function hidesElsewhere(session: SessionType | null | undefined): boolean {
    return hiddenSession(session, hiddenElsewhere.value)
  }
  return {
    owner,
    ready,
    editable,
    visibilities,
    hiddenOnCinemaPages,
    hiddenElsewhere,
    error: readonly(error),
    loading: readonly(loading),
    save,
    hidesOnCinemaPage,
    hidesElsewhere,
    retry: readSnapshot,
    startSynchronization,
  }
}
