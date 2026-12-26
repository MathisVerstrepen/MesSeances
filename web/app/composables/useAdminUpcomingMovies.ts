import { computed, reactive, ref, shallowRef } from 'vue'
import type {
  AdminSetUpcomingDecisionRequest,
  AdminUpcomingMovie,
  AdminUpcomingMoviesQuery,
  AdminUpcomingMoviesResponse,
  AdminUpcomingMoviesSummary,
  UpcomingReviewDecision,
} from '../types/api.ts'
import {
  adjustedUpcomingSummary,
  parseUpcomingReviewRoute,
  upcomingReviewApiQuery,
  UPCOMING_REVIEW_PAGE_SIZE,
  type UpcomingReviewRouteState,
} from '../utils/adminUpcomingMovies.ts'
import {
  getApiErrorStatus,
  getFrenchAdminApiError,
} from './useMesSeancesApi.ts'

interface UpcomingReviewApi {
  adminUpcomingMovies: (
    query: AdminUpcomingMoviesQuery,
    signal?: AbortSignal,
  ) => Promise<AdminUpcomingMoviesResponse>
  adminSetUpcomingDecision: (
    tmdbID: number,
    input: AdminSetUpcomingDecisionRequest,
  ) => Promise<AdminUpcomingMovie>
}

/** A film with the decision asked for it, sent in the background. */
export interface UpcomingReviewEntry {
  /** As last read or written: its decision and revision are the server's. */
  movie: AdminUpcomingMovie
  /** Decision counted by the last read of the list. */
  counted: UpcomingReviewDecision
  /** Decision shown, sent when it is not the server's. */
  decision: UpcomingReviewDecision
  /**
   * conflict: someone else changed the film, to decide again.
   * failed: the decision may not be saved, to send again or to give up.
   */
  state: 'idle' | 'queued' | 'sending' | 'conflict' | 'failed'
  error: string
}

export interface UpcomingReviewStep {
  decision: UpcomingReviewDecision
  films: Array<{ id: number; title: string; previous: UpcomingReviewDecision }>
}

function decisionError(cause: unknown): string {
  const status = getApiErrorStatus(cause)
  if (status === 401)
    return 'Session expirée. Reconnectez-vous à l’administration.'
  if (status === 403 || status === 503) return getFrenchAdminApiError(cause)
  // Sending it again is safe: the server refuses a film changed meanwhile.
  return 'Impossible de confirmer la décision.'
}

/**
 * The review: one page of films, and decisions sent one after the other while
 * the next film is already open. Entries outlive the page they were decided
 * on, until they are saved, for the undo and the refused decisions.
 */
export function useAdminUpcomingMovies(
  api: UpcomingReviewApi,
  clampPage: (page: number) => Promise<void>,
) {
  const entries = reactive(new Map<number, UpcomingReviewEntry>())
  const ids = shallowRef<number[]>([])
  const total = ref(0)
  const counts = shallowRef<AdminUpcomingMoviesSummary | null>(null)
  const loading = ref(true)
  const loaded = ref(false)
  /** The rows are those of the criteria: they can be decided. */
  const current = ref(false)
  const error = ref('')
  const notice = ref('')
  const steps = ref<UpcomingReviewStep[]>([])
  let state = parseUpcomingReviewRoute({})
  let shown = state
  let disposed = false
  let request: AbortController | undefined
  let pump: Promise<void> | null = null

  const rows = computed(() =>
    ids.value.flatMap((id) => {
      const entry = entries.get(id)
      return entry ? [entry] : []
    }),
  )
  const canDecide = computed(() => current.value && !loading.value)
  const summary = computed(() =>
    counts.value
      ? adjustedUpcomingSummary(
          counts.value,
          rows.value.map((entry) => ({
            movie: entry.movie,
            counted: entry.counted,
            decision:
              entry.state === 'failed' ? entry.movie.decision : entry.decision,
          })),
          shown.filter,
        )
      : null,
  )
  const problems = computed(() =>
    [...entries.values()].filter(
      (entry) => entry.state === 'conflict' || entry.state === 'failed',
    ),
  )
  /** Decisions the server has not confirmed. */
  const unsaved = computed(
    () =>
      [...entries.values()].filter((entry) =>
        ['queued', 'sending', 'failed'].includes(entry.state),
      ).length,
  )
  const lastStep = computed(() => steps.value.at(-1) ?? null)

  async function load(next: UpcomingReviewRouteState = state) {
    if (disposed) return
    state = { ...next }
    request?.abort()
    const controller = new AbortController()
    request = controller
    const stale = () =>
      disposed || controller.signal.aborted || request !== controller
    loading.value = true
    error.value = ''
    // The list must count the decisions being sent.
    if (pump) {
      await pump
      if (stale()) return
    }
    try {
      const result = await api.adminUpcomingMovies(
        upcomingReviewApiQuery(next),
        controller.signal,
      )
      if (stale()) return
      const lastPage = Math.max(
        1,
        Math.ceil(result.total / UPCOMING_REVIEW_PAGE_SIZE),
      )
      if (next.page > lastPage) {
        await clampPage(lastPage)
        return
      }
      show(result, next)
    } catch (cause) {
      if (stale()) return
      current.value = false
      error.value =
        getApiErrorStatus(cause) === 401
          ? 'Session expirée. Reconnectez-vous à l’administration.'
          : getFrenchAdminApiError(cause)
    } finally {
      if (!stale()) loading.value = false
    }
  }

  function show(
    result: AdminUpcomingMoviesResponse,
    next: UpcomingReviewRouteState,
  ) {
    const undoable = new Set(
      steps.value.flatMap((step) => step.films.map((film) => film.id)),
    )
    const wasShown = new Set(ids.value)
    for (const [id, entry] of entries) {
      // A conflict not seen yet stays until its film is.
      const pending =
        entry.state === 'failed' ||
        (entry.state === 'conflict' && !wasShown.has(id))
      if (!pending) entry.state = 'idle'
      if (!pending && !undoable.has(id)) entries.delete(id)
      else entry.counted = entry.movie.decision
    }
    for (const movie of result.items) {
      const entry = entries.get(movie.tmdb_id)
      const failed =
        entry?.state === 'failed' && entry.decision !== movie.decision
      entries.set(movie.tmdb_id, {
        movie,
        counted: movie.decision,
        decision: failed ? entry.decision : movie.decision,
        state: failed || entry?.state === 'conflict' ? entry.state : 'idle',
        error: failed ? entry.error : '',
      })
    }
    ids.value = result.items.map((movie) => movie.tmdb_id)
    total.value = result.total
    counts.value = result.summary ?? null
    shown = next
    loaded.value = true
    current.value = true
  }

  function ask(entry: UpcomingReviewEntry, decision: UpcomingReviewDecision) {
    entry.decision = decision
    entry.error = ''
    // A decision being sent is compared again once it is answered.
    if (entry.state !== 'sending')
      entry.state = decision === entry.movie.decision ? 'idle' : 'queued'
  }

  /** Decides films at once; those already decided so are left out. */
  function decide(
    films: readonly number[],
    decision: UpcomingReviewDecision,
  ): boolean {
    if (disposed || !canDecide.value) return false
    const step: UpcomingReviewStep = { decision, films: [] }
    let agreed = false
    for (const id of films) {
      const entry = entries.get(id)
      if (!entry) continue
      if (entry.state === 'failed') {
        forget(id)
        entry.decision = entry.movie.decision
      } else if (entry.decision === decision) {
        // The film changed meanwhile, to the same decision.
        if (entry.state === 'conflict') {
          entry.state = 'idle'
          agreed = true
        }
        continue
      }
      step.films.push({
        id,
        title: entry.movie.title,
        previous: entry.decision,
      })
      ask(entry, decision)
    }
    if (!step.films.length) return agreed
    notice.value = ''
    steps.value.push(step)
    send()
    return true
  }

  /** Takes the last step back; returns its films. */
  function undo(): number[] {
    if (disposed || !canDecide.value) return []
    const step = steps.value.pop()
    if (!step) return []
    notice.value = ''
    for (const film of step.films) {
      const entry = entries.get(film.id)
      if (entry) ask(entry, film.previous)
    }
    send()
    // Films of an earlier page or tab: only the server knows what they join.
    if (step.films.some((film) => !ids.value.includes(film.id))) void load()
    return step.films.map((film) => film.id)
  }

  function forget(id: number) {
    steps.value = steps.value
      .map((step) => ({
        ...step,
        films: step.films.filter((film) => film.id !== id),
      }))
      .filter((step) => step.films.length)
  }

  function remove(entry: UpcomingReviewEntry) {
    const id = entry.movie.tmdb_id
    forget(id)
    entries.delete(id)
    ids.value = ids.value.filter((other) => other !== id)
    notice.value = `« ${entry.movie.title} » n’existe plus.`
  }

  function nextQueued() {
    return disposed
      ? undefined
      : [...entries.values()].find((entry) => entry.state === 'queued')
  }

  function send() {
    if (!pump && nextQueued()) pump = drain()
  }

  async function drain() {
    for (let entry = nextQueued(); entry; entry = nextQueued())
      await submit(entry)
    pump = null
  }

  async function submit(entry: UpcomingReviewEntry) {
    const { tmdb_id: id, revision } = entry.movie
    const sent = entry.decision
    entry.state = 'sending'
    try {
      entry.movie = await api.adminSetUpcomingDecision(id, {
        decision: sent,
        expected_revision: revision,
      })
      // Decided again, or undone, in the meantime.
      ask(settle(entry), entry.decision)
    } catch (cause) {
      settle(entry)
      const status = getApiErrorStatus(cause)
      if (status === 409) await reread(entry)
      else if (status === 404) remove(entry)
      else fail(entry, cause)
    }
  }

  function settle(entry: UpcomingReviewEntry) {
    entry.state = 'idle'
    return entry
  }

  function fail(entry: UpcomingReviewEntry, cause: unknown) {
    entry.state = 'failed'
    entry.error = decisionError(cause)
  }

  /** The film changed since it was read: show it as it is now. */
  async function reread(entry: UpcomingReviewEntry) {
    const id = entry.movie.tmdb_id
    entry.state = 'sending'
    try {
      const { items } = await api.adminUpcomingMovies({
        filter: 'all',
        search: String(id),
        limit: UPCOMING_REVIEW_PAGE_SIZE,
      })
      const movie = items.find((item) => item.tmdb_id === id)
      if (!movie) return remove(entry)
      entry.movie = movie
      settle(entry)
      // An answer lost on its way: the decision was saved.
      if (movie.decision === entry.decision) return
      entry.decision = movie.decision
      entry.state = 'conflict'
      forget(id)
    } catch (cause) {
      fail(entry, cause)
    }
  }

  function retry(id: number) {
    const entry = entries.get(id)
    if (loading.value || entry?.state !== 'failed') return
    // Even the server's own decision: its answer tells what was saved.
    entry.state = 'queued'
    entry.error = ''
    send()
  }

  /** Gives up a refused decision: the film keeps the server's. */
  function discard(id: number) {
    const entry = entries.get(id)
    if (loading.value || entry?.state !== 'failed') return
    forget(id)
    ask(entry, entry.movie.decision)
  }

  function dispose() {
    disposed = true
    request?.abort()
  }

  return {
    rows,
    total,
    summary,
    loading,
    loaded,
    canDecide,
    error,
    notice,
    problems,
    unsaved,
    lastStep,
    load,
    decide,
    undo,
    retry,
    discard,
    dispose,
  }
}
