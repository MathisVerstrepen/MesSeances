import type { InjectionKey } from 'vue'
import type {
  AdminLocalMovieGroup,
  AdminLocalMovieSource,
  AdminPendingMatch,
  AdminPendingMatchesFilter,
} from '~/types/api'
import {
  createDecisionQueue,
  type DecisionRequest,
} from '~/utils/adminDecisionQueue'
import {
  loadLocalMovieGroupCatalog,
  loadPendingMatchCatalog,
  localMovieGroupTitle,
} from '~/utils/adminLocalMovieGroups'
import type { AdminTMDBMatchesTab } from '~/utils/adminTmdbMatches'
import { reviewSourceKey, type TMDBDetailsState } from '~/utils/adminTmdbReview'

export const MATCHED_PAGE_SIZE = 100
// Decisions often come in a row: read the lists again once they are all sent.
const REFRESH_DELAY = 1500

export function reviewGroupKey(localMovieId: string): string {
  return `group:${localMovieId}`
}

interface ReviewListOptions<T> {
  read: (isCurrent: () => boolean) => Promise<T[] | null>
  keyOf: (item: T) => string
}

/**
 * A list read as a whole. What a saved decision took out of it stays hidden
 * until a read that started after the decision.
 */
function useReviewList<T>(options: ReviewListOptions<T>) {
  const all = shallowRef<readonly T[]>([])
  const hidden = shallowRef<ReadonlyMap<string, number>>(new Map())
  const loaded = ref(false)
  const pending = ref(false)
  const error = ref('')
  const items = computed(() =>
    hidden.value.size
      ? all.value.filter((item) => !hidden.value.has(options.keyOf(item)))
      : all.value,
  )
  let clock = 0
  let latest: Promise<void> | null = null
  let requestId = 0
  let active = true

  async function read() {
    const id = ++requestId
    const started = ++clock
    pending.value = true
    try {
      const next = await options.read(() => active && id === requestId)
      if (!next || !active || id !== requestId) return
      all.value = next
      hidden.value = new Map(
        [...hidden.value].filter(([, hiddenAt]) => hiddenAt > started),
      )
      loaded.value = true
      error.value = ''
    } catch (cause) {
      if (active && id === requestId)
        error.value = getFrenchAdminApiError(cause)
    } finally {
      if (id === requestId) pending.value = false
    }
  }

  /** Resolves once the list shows a state at least as recent as the call. */
  async function refresh() {
    latest = read()
    let seen: Promise<void> | null = null
    while (seen !== latest) {
      seen = latest
      await seen
    }
  }

  function hide(keys: readonly string[]) {
    const next = new Map(hidden.value)
    for (const key of keys) next.set(key, ++clock)
    hidden.value = next
  }

  function cancel() {
    active = false
  }

  return { all, items, loaded, pending, error, refresh, hide, cancel }
}

/** Lists, selection and decisions shared by the tabs of the page. */
export function createAdminTmdbReview() {
  const api = useMesSeancesApi()

  const matchCatalog = (status: AdminPendingMatchesFilter) =>
    useReviewList<AdminPendingMatch>({
      read: (isCurrent) =>
        loadPendingMatchCatalog(
          (limit, offset) => api.adminPendingMatches(status, limit, offset),
          isCurrent,
        ),
      keyOf: reviewSourceKey,
    })
  const unresolved = matchCatalog('unresolved')
  const nonFilm = matchCatalog('non_film')
  const rejected = matchCatalog('rejected')
  const groups = useReviewList<AdminLocalMovieGroup>({
    read: (isCurrent) =>
      loadLocalMovieGroupCatalog(
        (limit, offset) => api.adminLocalMovieGroups(limit, offset),
        isCurrent,
      ),
    keyOf: (group) => group.local_movie_id,
  })

  // Thousands of films: read by page, and only counted from the other tabs.
  const matchedSearch = ref('')
  const matchedPage = ref(1)
  const matchedShown = ref(false)
  const matchedTotal = ref<number | null>(null)
  const matchedCount = ref<number | null>(null)
  const matched = useReviewList<AdminPendingMatch>({
    read: async (isCurrent) => {
      const search = matchedSearch.value
      const response = await api.adminPendingMatches(
        'matched',
        matchedShown.value ? MATCHED_PAGE_SIZE : 1,
        matchedShown.value ? (matchedPage.value - 1) * MATCHED_PAGE_SIZE : 0,
        search,
      )
      if (!isCurrent()) return null
      matchedCount.value = response.total
      if (!search) matchedTotal.value = response.total
      else if (matchedTotal.value === null)
        matchedTotal.value = (
          await api.adminPendingMatches('matched', 1, 0)
        ).total
      return matchedShown.value ? response.items : []
    },
    keyOf: reviewSourceKey,
  })

  const lists = { unresolved, nonFilm, rejected, matched, groups }

  async function refreshAll() {
    await Promise.all(Object.values(lists).map((list) => list.refresh()))
    pruneSelection()
  }

  /** Reads the open tab first: the others only feed counters and suggestions. */
  async function loadAll(tab: AdminTMDBMatchesTab) {
    const first = {
      unresolved: ['unresolved', 'nonFilm'],
      rejected: ['rejected', 'groups'],
      matched: ['matched'],
      groups: ['groups'],
    }[tab]
    const read = (isFirst: boolean) =>
      Promise.all(
        Object.entries(lists)
          .filter(([name]) => first.includes(name) === isFirst)
          .map(([, list]) => list.refresh()),
      )
    await read(true)
    await read(false)
  }

  // -------------------------------------------------------------- selection

  /** Films to group or to decide together, kept from one tab to another. */
  const selected = shallowRef<ReadonlyMap<string, AdminPendingMatch>>(new Map())
  const selectedGroupIds = shallowRef<ReadonlySet<string>>(new Set())

  function toggleSelected(match: AdminPendingMatch) {
    const next = new Map(selected.value)
    const key = reviewSourceKey(match)
    if (!next.delete(key)) next.set(key, match)
    selected.value = next
  }

  function clearSelected() {
    selected.value = new Map()
  }

  function unselect(keys: readonly string[]) {
    if (!keys.some((key) => selected.value.has(key))) return
    const next = new Map(selected.value)
    for (const key of keys) next.delete(key)
    selected.value = next
  }

  function pruneSelection() {
    if (selected.value.size) {
      const known = new Map(
        [
          ...unresolved.items.value,
          ...nonFilm.items.value,
          ...rejected.items.value,
        ].map((match) => [reviewSourceKey(match), match]),
      )
      selected.value = new Map(
        [...selected.value.keys()].flatMap((key) => {
          const match = known.get(key)
          return match ? [[key, match] as const] : []
        }),
      )
    }
    if (selectedGroupIds.value.size) {
      const known = new Set(
        groups.items.value.map((group) => group.local_movie_id),
      )
      selectedGroupIds.value = new Set(
        [...selectedGroupIds.value].filter((id) => known.has(id)),
      )
    }
  }

  // -------------------------------------------------------------- decisions

  const notice = ref('')
  let refreshTimer: ReturnType<typeof setTimeout> | undefined

  const queue = createDecisionQueue({
    describeError: getFrenchAdminApiError,
    isConflict: (error) => [404, 409].includes(getApiErrorStatus(error) ?? 0),
    refresh: refreshAll,
    dropped: (job) => {
      notice.value = `« ${job.label} » a changé entre-temps : la décision n’a plus lieu d’être.`
    },
    idle: () => {
      clearTimeout(refreshTimer)
      refreshTimer = setTimeout(() => {
        if (!queue.sending.value) void refreshAll()
      }, REFRESH_DELAY)
    },
  })

  /** Films left to decide, whatever their class. */
  const undecided = computed(() => [
    ...unresolved.items.value,
    ...nonFilm.items.value,
  ])

  function listed(
    key: string,
    ...sources: Array<{ all: { value: readonly AdminPendingMatch[] } }>
  ): AdminPendingMatch | undefined {
    for (const source of sources) {
      const match = source.all.value.find(
        (item) => reviewSourceKey(item) === key,
      )
      if (match) return match
    }
    return undefined
  }

  function settled(keys: readonly string[]) {
    unresolved.hide(keys)
    nonFilm.hide(keys)
    unselect(keys)
  }

  function enqueue(
    keys: readonly string[],
    label: string,
    prepare: () => DecisionRequest | null,
    saved: () => void | Promise<void>,
  ): boolean {
    notice.value = ''
    clearTimeout(refreshTimer)
    return queue.enqueue({ keys, label, prepare, saved })
  }

  function associate(match: AdminPendingMatch, tmdbId: number): boolean {
    const key = reviewSourceKey(match)
    return enqueue(
      [key],
      match.source_title,
      () =>
        listed(key, unresolved, nonFilm)
          ? async () => {
              await api.adminApproveMatch(
                match.source_provider,
                match.source_movie_id,
                tmdbId,
              )
            }
          : null,
      () => settled([key]),
    )
  }

  function reject(match: AdminPendingMatch): boolean {
    const key = reviewSourceKey(match)
    return enqueue(
      [key],
      match.source_title,
      () =>
        listed(key, unresolved, nonFilm)
          ? async () => {
              await api.adminRejectMatch(
                match.source_provider,
                match.source_movie_id,
              )
            }
          : null,
      () => settled([key]),
    )
  }

  /** Version of a match in the open page, or the one the decision was taken on. */
  function matchedVersion(match: AdminPendingMatch): string | null {
    const current = listed(reviewSourceKey(match), matched) ?? match
    return current.updated_at ?? null
  }

  function correct(match: AdminPendingMatch, tmdbId: number): boolean {
    const key = reviewSourceKey(match)
    return enqueue(
      [key],
      match.source_title,
      () => {
        const version = matchedVersion(match)
        if (!version || listed(key, matched)?.current_match?.id === tmdbId)
          return null
        return async () => {
          await api.adminCorrectMatch(
            match.source_provider,
            match.source_movie_id,
            { tmdb_id: tmdbId, expected_updated_at: version },
          )
        }
      },
      // The film stays in the list, matched to the other one.
      () => matched.refresh(),
    )
  }

  function unmatch(match: AdminPendingMatch): boolean {
    const key = reviewSourceKey(match)
    return enqueue(
      [key],
      match.source_title,
      () => {
        const version = matchedVersion(match)
        if (!version || (!listed(key, matched) && listed(key, rejected)))
          return null
        return async () => {
          await api.adminUnmatchMatch(
            match.source_provider,
            match.source_movie_id,
            { expected_updated_at: version },
          )
        }
      },
      () => matched.hide([key]),
    )
  }

  /**
   * Gives the pages of the films a class of session. The class belongs to the
   * public page, so sources sharing one are a single decision.
   */
  function classify(matches: readonly AdminPendingMatch[], token: string) {
    const byMovie = new Map<string, AdminPendingMatch[]>()
    for (const match of matches) {
      if (!match.movie_id) continue
      byMovie.set(match.movie_id, [
        ...(byMovie.get(match.movie_id) ?? []),
        match,
      ])
    }
    const rows = () => [
      ...unresolved.all.value,
      ...nonFilm.all.value,
      ...rejected.all.value,
    ]
    let accepted = 0
    for (const [movieId, sources] of byMovie) {
      const queued = enqueue(
        sources.map(reviewSourceKey),
        sources[0]!.source_title,
        () => {
          const version = rows().find(
            (row) => row.movie_id === movieId,
          )?.movie_updated_at
          if (!version) return null
          return async () => {
            const movie = await api.adminUpdateMovie(movieId, {
              expected_updated_at: version,
              overrides: {
                non_film: token,
              },
            })
            setMovieVersion(movieId, movie.updated_at)
          }
        },
        () => {
          const keys = rows()
            .filter((row) => row.movie_id === movieId)
            .map(reviewSourceKey)
          unresolved.hide(keys)
          if (token.startsWith('hidden:')) nonFilm.hide(keys)
          unselect(keys)
        },
      )
      if (queued) accepted += 1
    }
    return accepted
  }

  function setMovieVersion(movieId: string, updatedAt: string) {
    for (const list of [unresolved, nonFilm, rejected]) {
      list.all.value = list.all.value.map((match) =>
        match.movie_id === movieId
          ? { ...match, movie_updated_at: updatedAt }
          : match,
      )
    }
  }

  function sourceOf(source: AdminLocalMovieSource): AdminLocalMovieSource {
    return {
      source_provider: source.source_provider,
      source_movie_id: source.source_movie_id,
    }
  }

  /** The films can still join a group: undecided, or marked « Non-TMDB ». */
  const groupable = (keys: readonly string[]) =>
    keys.every((key) => listed(key, unresolved, nonFilm, rejected))

  function leaveForGroup(keys: readonly string[]) {
    settled(keys)
    rejected.hide(keys)
  }

  function createGroup(
    members: readonly AdminPendingMatch[],
    primary: AdminLocalMovieSource,
  ): boolean {
    const keys = members.map(reviewSourceKey)
    return enqueue(
      keys,
      members[0]!.source_title,
      () =>
        groupable(keys)
          ? async () => {
              await api.adminCreateLocalMovieGroup({
                members: members.map(sourceOf),
                primary: sourceOf(primary),
              })
            }
          : null,
      () => leaveForGroup(keys),
    )
  }

  function addToGroup(
    group: AdminLocalMovieGroup,
    members: readonly AdminPendingMatch[],
  ): boolean {
    const keys = members.map(reviewSourceKey)
    return enqueue(
      keys,
      members[0]!.source_title,
      () =>
        groupable(keys) && groupById(group.local_movie_id)
          ? async () => {
              await api.adminAddLocalMovieMembers(group.local_movie_id, {
                members: members.map(sourceOf),
              })
            }
          : null,
      () => leaveForGroup(keys),
    )
  }

  function groupById(id: string): AdminLocalMovieGroup | undefined {
    return groups.all.value.find((group) => group.local_movie_id === id)
  }

  function mergeGroups(
    target: AdminLocalMovieGroup,
    others: readonly AdminLocalMovieGroup[],
  ): boolean {
    const ids = [target, ...others].map((group) => group.local_movie_id)
    return enqueue(
      ids.map(reviewGroupKey),
      localMovieGroupTitle(target),
      () =>
        ids.every(groupById)
          ? async () => {
              await api.adminMergeLocalMovieGroups(target.local_movie_id, {
                local_movie_ids: ids.slice(1),
              })
            }
          : null,
      () => {
        groups.hide(ids.slice(1))
        selectedGroupIds.value = new Set()
      },
    )
  }

  function unmerge(group: AdminLocalMovieGroup): boolean {
    const id = group.local_movie_id
    return enqueue(
      [reviewGroupKey(id)],
      localMovieGroupTitle(group),
      () =>
        groupById(id)
          ? async () => {
              await api.adminUnmergeLocalMovie(id)
            }
          : null,
      () => {
        groups.hide([id])
        selectedGroupIds.value = new Set(
          [...selectedGroupIds.value].filter((other) => other !== id),
        )
      },
    )
  }

  // ----------------------------------------------------------- TMDB details

  const details = shallowRef<ReadonlyMap<number, TMDBDetailsState>>(new Map())

  function setDetails(id: number, state: TMDBDetailsState | null) {
    const next = new Map(details.value)
    if (state) next.set(id, state)
    else next.delete(id)
    details.value = next
  }

  /**
   * Reads what TMDB knows of these films, once each unless it failed. The API
   * spaces its TMDB requests: a film left before its turn must give it up.
   */
  async function loadDetails(ids: readonly number[], signal?: AbortSignal) {
    await Promise.all(
      ids.map(async (id) => {
        const known = details.value.get(id)
        if (known && known.state !== 'error') return
        setDetails(id, { state: 'loading', movie: null })
        try {
          setDetails(id, {
            state: 'ready',
            movie: await api.adminTMDBMovie(id, signal),
          })
        } catch {
          setDetails(
            id,
            signal?.aborted ? null : { state: 'error', movie: null },
          )
        }
      }),
    )
  }

  /** Film shown in each tab, so that coming back to one finds it again. */
  const current = reactive<Record<AdminTMDBMatchesTab, string | null>>({
    unresolved: null,
    rejected: null,
    matched: null,
    groups: null,
  })
  /** On a narrow screen, the film replaces the list. */
  const detailOpen = ref(false)
  const sideOpen = ref(false)
  /** A TMDB job is rewriting the matches: nothing can be decided meanwhile. */
  const locked = ref(false)

  onBeforeUnmount(() => {
    clearTimeout(refreshTimer)
    queue.stop()
    for (const list of Object.values(lists)) list.cancel()
  })

  return {
    ...lists,
    undecided,
    matchedSearch,
    matchedPage,
    matchedShown,
    matchedTotal,
    matchedCount,
    refreshAll,
    loadAll,
    selected,
    selectedGroupIds,
    toggleSelected,
    clearSelected,
    unselect,
    queue,
    notice,
    locked,
    associate,
    reject,
    correct,
    unmatch,
    classify,
    createGroup,
    addToGroup,
    mergeGroups,
    unmerge,
    details,
    loadDetails,
    current,
    detailOpen,
    sideOpen,
  }
}

export type AdminTmdbReview = ReturnType<typeof createAdminTmdbReview>

const reviewKey: InjectionKey<AdminTmdbReview> = Symbol('admin-tmdb-review')

export function provideAdminTmdbReview(): AdminTmdbReview {
  const review = createAdminTmdbReview()
  provide(reviewKey, review)
  return review
}

export function useAdminTmdbReview(): AdminTmdbReview {
  const review = inject(reviewKey)
  if (!review) throw new Error('useAdminTmdbReview needs its provider')
  return review
}
