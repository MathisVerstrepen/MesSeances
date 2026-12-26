import type { HideableSessionType, SessionType } from '~/types/api'
import type { SessionVisibilities, SessionVisibility } from '~/types/account'
import { createAccountSnapshot } from '~/composables/useAccountSnapshot'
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
  const api = useAccountApi()
  const store = createAccountSnapshot({
    read: api.displayPreferences,
    write: api.saveDisplayPreferences,
  })
  const { snapshot } = store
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

  // Replaces every choice. Resolves to an error message, '' on success.
  function save(choices: SessionVisibilities): Promise<string> {
    const chosen = (visibility: SessionVisibility) =>
      hideableSessionTypes
        .map((type) => type.value)
        .filter((type) => choices[type] === visibility)
        .join(',')
    return store.save((username) => ({
      expected_username: username,
      hidden_non_film_categories: chosen('hide'),
      reduced_non_film_categories: chosen('reduce'),
    }))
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
    owner: store.owner,
    ready: store.ready,
    editable: store.editable,
    visibilities,
    hiddenOnCinemaPages,
    hiddenElsewhere,
    error: store.error,
    loading: store.loading,
    save,
    hidesOnCinemaPage,
    hidesElsewhere,
    retry: store.retry,
    startSynchronization: store.startSynchronization,
  }
}
