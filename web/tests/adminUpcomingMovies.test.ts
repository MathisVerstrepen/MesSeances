import assert from 'node:assert/strict'
import { readdir, readFile } from 'node:fs/promises'
import test from 'node:test'
import { useAdminUpcomingMovies } from '../app/composables/useAdminUpcomingMovies.ts'
import {
  getFrenchAdminApiError,
  useMesSeancesApi,
} from '../app/composables/useMesSeancesApi.ts'
import type {
  AdminSetUpcomingDecisionRequest,
  AdminUpcomingMovie,
  AdminUpcomingMoviesQuery,
  AdminUpcomingMoviesResponse,
  AdminUpcomingMoviesSummary,
} from '../app/types/api.ts'
import {
  adjustedUpcomingSummary,
  chosenDecision,
  frenchReleaseTypeLabels,
  normalizeUpcomingReviewSearch,
  parseUpcomingReviewRoute,
  upcomingReviewApiQuery,
  upcomingReviewFilters,
  upcomingReviewGroups,
  upcomingReviewReasonLabels,
  upcomingReviewRouteQuery,
  upcomingReviewReasons,
  type UpcomingReviewRouteState,
} from '../app/utils/adminUpcomingMovies.ts'

const state: UpcomingReviewRouteState = {
  filter: 'needs_review',
  q: '',
  group: null,
  short: false,
  reason: null,
  page: 1,
}
const noScreenings: AdminUpcomingMovie['screenings'] = {
  total: 0,
  theaters: 0,
  upcoming: 0,
  upcoming_advance: 0,
  first_date: null,
  last_date: null,
}
function movie(
  overrides: Partial<AdminUpcomingMovie> = {},
): AdminUpcomingMovie {
  return {
    tmdb_id: 42,
    public_movie_id: '7',
    slug: 'film-7',
    title: 'Film test',
    poster_url: null,
    french_release_date: '2026-10-07',
    active: true,
    in_window: true,
    publicly_visible: true,
    assessment_status: 'assessed',
    assessed_at: '2026-09-13T12:00:00Z',
    french_releases: [
      {
        type: 2,
        date: '2026-10-07',
        note: '<img src=x onerror=alert(1)> Séance unique',
      },
    ],
    reason_codes: ['limited_only', 'single_screening_note'],
    decision: 'unreviewed',
    revision: 1,
    group: 'unscreened',
    runtime_minutes: 25,
    genres: ['Documentaire'],
    directors: ['Autrice'],
    original_language: 'fr',
    overview: null,
    screenings: noScreenings,
    ...overrides,
  }
}
function response(
  items = [movie()],
  total = items.length,
): AdminUpcomingMoviesResponse {
  return { items, total, limit: 50, offset: 0, summary: summary() }
}
function summary(): AdminUpcomingMoviesSummary {
  return {
    last_sync_at: '2026-12-23T23:32:00Z',
    filters: {
      needs_review: 3,
      pending_assessment: 0,
      approved: 31,
      excluded: 0,
      all: 577,
    },
    groups: { upcoming: 1, screened: 0, unscreened: 2, undated: 0 },
    short: 2,
    reasons: {
      limited_only: 3,
      non_theatrical_before_or_same_day: 0,
      broadcaster_theatrical_note: 0,
      single_screening_note: 1,
    },
  }
}
function failure(status: number, code = 'unknown') {
  return { status, data: { error: { code, message: 'private diagnostic' } } }
}
function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (cause: unknown) => void
  const promise = new Promise<T>((yes, no) => {
    resolve = yes
    reject = no
  })
  return { promise, resolve, reject }
}

test('route defaults, five filters, canonical search and bounded pagination match the frozen contract', () => {
  assert.deepEqual(parseUpcomingReviewRoute({}), state)
  assert.deepEqual(
    upcomingReviewFilters.map((filter) => filter.value),
    ['needs_review', 'pending_assessment', 'approved', 'excluded', 'all'],
  )
  for (const { value } of upcomingReviewFilters) {
    const parsed = parseUpcomingReviewRoute({
      filter: value,
      q: '  42  ',
      page: '2',
    })
    assert.deepEqual(upcomingReviewApiQuery(parsed), {
      filter: value,
      search: '42',
      group: undefined,
      short: undefined,
      reason: undefined,
      sort: 'group',
      summary: true,
      limit: 50,
      offset: 50,
    })
    assert.deepEqual(
      parseUpcomingReviewRoute(upcomingReviewRouteQuery(parsed)),
      parsed,
    )
  }
  assert.deepEqual(
    parseUpcomingReviewRoute({
      filter: ['all', 'approved'],
      q: ['x', 'y'],
      page: '-2',
    }),
    state,
  )
  for (const page of ['1e2', '0', '9007199254740992', '42949674'])
    assert.equal(parseUpcomingReviewRoute({ page }).page, 1)
  assert.equal(
    upcomingReviewApiQuery(parseUpcomingReviewRoute({ page: '42949673' }))
      .offset,
    2147483600,
  )
  assert.equal(
    upcomingReviewApiQuery(parseUpcomingReviewRoute({ q: '0042' })).search,
    '0042',
    'never reinterpret noncanonical ID as canonical',
  )
  assert.equal(
    upcomingReviewApiQuery(parseUpcomingReviewRoute({ q: '%_\\' })).search,
    '%_\\',
    'literal search is server-owned',
  )
  assert.equal(
    Array.from(normalizeUpcomingReviewSearch(' 😀'.repeat(1200))).length,
    1024,
  )
  assert.deepEqual(
    upcomingReviewRouteQuery(state, {
      filter: 'all',
      q: 'x',
      page: '2',
      other: 'kept',
    }),
    { other: 'kept' },
  )
})

test('group, runtime and signal criteria have canonical URLs and reach the API', () => {
  const query = { group: 'screened', short: '1', signal: 'limited_only' }
  const parsed = parseUpcomingReviewRoute(query)
  assert.deepEqual(parsed, {
    ...state,
    group: 'screened',
    short: true,
    reason: 'limited_only',
  })
  assert.deepEqual(upcomingReviewRouteQuery(parsed), query)
  const api = upcomingReviewApiQuery(parsed)
  assert.equal(api.group, 'screened')
  assert.equal(api.short, true)
  assert.equal(api.reason, 'limited_only')
  assert.deepEqual(
    parseUpcomingReviewRoute({ group: 'other', short: 'true', signal: 'x' }),
    state,
  )
})

test('labels cover every signal, date and group', () => {
  assert.equal(Object.keys(upcomingReviewReasonLabels).length, 4)
  assert.deepEqual(
    [...upcomingReviewReasons].sort(),
    Object.keys(upcomingReviewReasonLabels).sort(),
  )
  assert.equal(frenchReleaseTypeLabels[1], 'Première')
  assert.equal(frenchReleaseTypeLabels[6], 'TV')
  assert.deepEqual(
    upcomingReviewGroups.map((group) => group.value),
    ['upcoming', 'screened', 'unscreened', 'undated'],
  )
})

test('counts follow the decisions taken since the list was read', () => {
  const film = movie()
  const decided = adjustedUpcomingSummary(
    summary(),
    [{ movie: film, counted: 'unreviewed', decision: 'excluded' }],
    'needs_review',
  )
  assert.equal(decided.filters.needs_review, 2)
  assert.equal(decided.filters.excluded, 1)
  assert.equal(decided.filters.all, 577)
  assert.equal(decided.groups.unscreened, 1)
  assert.equal(decided.short, 1)
  assert.equal(decided.reasons.single_screening_note, 0)
  // On « Toutes » the film stays listed: only the tabs change.
  const everywhere = adjustedUpcomingSummary(
    summary(),
    [{ movie: film, counted: 'unreviewed', decision: 'approved' }],
    'all',
  )
  assert.equal(everywhere.filters.approved, 32)
  assert.deepEqual(everywhere.groups, summary().groups)
  // A film without signal never joins the review.
  const quiet = adjustedUpcomingSummary(
    summary(),
    [
      {
        movie: movie({ reason_codes: [] }),
        counted: 'approved',
        decision: 'unreviewed',
      },
    ],
    'approved',
  )
  assert.equal(quiet.filters.needs_review, 3)
  assert.equal(quiet.filters.approved, 30)
})

test('the active choice pressed again gives the film back to the review', () => {
  assert.equal(chosenDecision('unreviewed', 'approved'), 'approved')
  assert.equal(chosenDecision('excluded', 'approved'), 'approved')
  assert.equal(chosenDecision('approved', 'approved'), 'unreviewed')
  assert.equal(chosenDecision('excluded', 'excluded'), 'unreviewed')
})

test('GET and PATCH use exact routes, credentials, abortable reads and no retry or extra fields', async () => {
  interface FetchOptions {
    method?: string
    credentials: string
    query?: AdminUpcomingMoviesQuery
    signal?: AbortSignal
    body?: AdminSetUpcomingDecisionRequest
    retry: false
  }
  const calls: Array<{ url: string; options: FetchOptions }> = []
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: FetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve(response())
    },
  })
  const api = useMesSeancesApi()
  const signal = new AbortController().signal
  await api.adminUpcomingMovies(
    { filter: 'all', search: undefined, limit: 50, offset: 0 },
    signal,
  )
  await api.adminSetUpcomingDecision(42, {
    decision: 'excluded',
    expected_revision: 7,
  })
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-upcoming-movies',
      options: {
        credentials: 'include',
        query: { filter: 'all', limit: 50, offset: 0 },
        signal,
        retry: false,
      },
    },
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-upcoming-movies/42/decision',
      options: {
        method: 'PATCH',
        credentials: 'include',
        body: { decision: 'excluded', expected_revision: 7 },
        retry: false,
      },
    },
  ])
})

test('stale GET success or error cannot replace newer rows and disposal aborts reads', async () => {
  for (const reject of [false, true]) {
    const old = deferred<AdminUpcomingMoviesResponse>()
    let calls = 0
    let oldSignal: AbortSignal | undefined
    const review = useAdminUpcomingMovies(
      {
        adminUpcomingMovies: (_query, signal) => {
          if (++calls === 1) {
            oldSignal = signal
            return old.promise
          }
          return Promise.resolve(response([movie({ title: 'Latest' })]))
        },
        adminSetUpcomingDecision: async () => {
          assert.fail('no edit expected')
        },
      },
      async () => {
        assert.fail('no clamp expected')
      },
    )
    const first = review.load(state)
    await review.load({ ...state, q: 'Latest' })
    assert.equal(oldSignal?.aborted, true)
    if (reject) old.reject(failure(500))
    else old.resolve(response([movie({ title: 'Old' })]))
    await first
    assert.equal(review.rows.value[0]?.movie.title, 'Latest')
    assert.equal(review.error.value, '')
    review.dispose()
  }
  const pending = deferred<AdminUpcomingMoviesResponse>()
  let signal: AbortSignal | undefined
  const review = useAdminUpcomingMovies(
    {
      adminUpcomingMovies: (_q, s) => {
        signal = s
        return pending.promise
      },
      adminSetUpcomingDecision: async () => movie(),
    },
    async () => {},
  )
  const loading = review.load()
  review.dispose()
  pending.resolve(response())
  await loading
  assert.equal(signal?.aborted, true)
  assert.equal(review.loaded.value, false)
})

// Films decided in the background, one request at a time.
function harness(
  films: AdminUpcomingMovie[],
  options: {
    decide?: (
      id: number,
      input: AdminSetUpcomingDecisionRequest,
    ) => Promise<AdminUpcomingMovie>
    list?: (
      query: AdminUpcomingMoviesQuery,
      read: number,
    ) => Promise<AdminUpcomingMoviesResponse>
    clamp?: (page: number) => Promise<void>
  } = {},
) {
  const server = new Map(films.map((film) => [film.tmdb_id, film]))
  const reads: AdminUpcomingMoviesQuery[] = []
  const edits: Array<[number, string, number]> = []
  const review = useAdminUpcomingMovies(
    {
      adminUpcomingMovies: (query) => {
        reads.push(query)
        return options.list
          ? options.list(query, reads.length)
          : Promise.resolve(response([...server.values()]))
      },
      adminSetUpcomingDecision: async (id, input) => {
        edits.push([id, input.decision, input.expected_revision])
        if (options.decide) return options.decide(id, input)
        const film = {
          ...server.get(id)!,
          decision: input.decision,
          revision: input.expected_revision + 1,
        }
        server.set(id, film)
        return film
      },
    },
    options.clamp ?? (async () => {}),
  )
  const shown = (id: number) =>
    review.rows.value.find((row) => row.movie.tmdb_id === id)
  return { review, reads, edits, server, shown }
}
const settled = async () => {
  for (let turn = 0; turn < 20; turn += 1) await Promise.resolve()
}
const three = () => [
  movie({ tmdb_id: 1, title: 'Un', revision: 4 }),
  movie({ tmdb_id: 2, title: 'Deux' }),
  movie({ tmdb_id: 3, title: 'Trois' }),
]

test('a decision shows at once, is sent with the displayed revision and does not reload the list', async () => {
  const answer = deferred<AdminUpcomingMovie>()
  const { review, reads, edits, shown } = harness(three(), {
    decide: () => answer.promise,
  })
  await review.load()
  assert.equal(review.decide([1], 'unreviewed'), false, 'already so')
  assert.equal(review.decide([1], 'approved'), true)
  assert.equal(shown(1)?.decision, 'approved')
  assert.equal(shown(1)?.state, 'sending')
  assert.equal(review.unsaved.value, 1)
  assert.equal(review.summary.value?.filters.needs_review, 2)
  assert.equal(review.summary.value?.filters.approved, 32)
  assert.deepEqual(edits, [[1, 'approved', 4]])
  answer.resolve(movie({ tmdb_id: 1, decision: 'approved', revision: 5 }))
  await settled()
  assert.equal(review.unsaved.value, 0)
  assert.equal(shown(1)?.movie.revision, 5)
  assert.equal(review.rows.value.length, 3, 'the row stays until the next read')
  assert.equal(reads.length, 1)
  review.dispose()
})

test('decisions are sent one at a time and the latest wins for a film', async () => {
  const answers = [
    deferred<AdminUpcomingMovie>(),
    deferred<AdminUpcomingMovie>(),
    deferred<AdminUpcomingMovie>(),
  ]
  let sent = 0
  const { review, edits, shown } = harness(three(), {
    decide: () => answers[sent++]!.promise,
  })
  await review.load()
  review.decide([1], 'approved')
  review.decide([2], 'approved')
  review.decide([1], 'excluded')
  review.decide([3], 'excluded')
  // Taken back before being sent: nothing to send.
  review.undo()
  assert.equal(edits.length, 1)
  answers[0]!.resolve(movie({ tmdb_id: 1, decision: 'approved', revision: 5 }))
  await settled()
  assert.deepEqual(edits.at(-1), [1, 'excluded', 5])
  answers[1]!.resolve(movie({ tmdb_id: 1, decision: 'excluded', revision: 6 }))
  await settled()
  assert.deepEqual(edits.at(-1), [2, 'approved', 1])
  answers[2]!.resolve(movie({ tmdb_id: 2, decision: 'approved', revision: 2 }))
  await settled()
  assert.equal(edits.length, 3)
  assert.equal(shown(1)?.decision, 'excluded')
  assert.equal(shown(3)?.decision, 'unreviewed')
  assert.equal(review.unsaved.value, 0)
  review.dispose()
})

test('undo takes back the last step, a whole batch at once', async () => {
  const { review, edits, shown } = harness([
    ...three(),
    movie({ tmdb_id: 4, title: 'Quatre', decision: 'approved' }),
  ])
  await review.load()
  review.decide([1], 'approved')
  review.decide([1, 2, 4], 'excluded')
  await settled()
  assert.deepEqual(
    review.lastStep.value?.films.map((film) => film.title),
    ['Un', 'Deux', 'Quatre'],
  )
  assert.deepEqual(review.undo(), [1, 2, 4])
  await settled()
  assert.deepEqual(edits.slice(-3), [
    [1, 'approved', 6],
    [2, 'unreviewed', 2],
    [4, 'approved', 2],
  ])
  assert.equal(shown(4)?.decision, 'approved')
  assert.equal(review.lastStep.value?.films[0]?.title, 'Un')
  review.undo()
  await settled()
  assert.equal(shown(1)?.decision, 'unreviewed')
  assert.deepEqual(review.undo(), [])
  review.dispose()
})

test('a film undone after it left the list is sent, then the list is read again', async () => {
  const { review, reads, edits, server } = harness(three(), {
    list: async () => {
      const films = [...server.values()]
      return response(films.filter((film) => film.decision === 'unreviewed'))
    },
  })
  await review.load()
  review.decide([1], 'excluded')
  await review.load()
  assert.equal(reads.length, 2)
  assert.equal(review.rows.value.length, 2)
  assert.deepEqual(review.undo(), [1])
  await settled()
  assert.deepEqual(edits.at(-1), [1, 'unreviewed', 5])
  assert.equal(reads.length, 3)
  assert.equal(review.rows.value.length, 3)
  review.dispose()
})

test('the list is read after the decisions being sent, which it must count', async () => {
  const answer = deferred<AdminUpcomingMovie>()
  const { review, reads } = harness(three(), { decide: () => answer.promise })
  await review.load()
  review.decide([1], 'approved')
  const reading = review.load({ ...state, filter: 'approved' })
  await settled()
  assert.equal(reads.length, 1)
  assert.equal(review.decide([2], 'approved'), false, 'rows about to change')
  answer.resolve(movie({ tmdb_id: 1, decision: 'approved', revision: 5 }))
  await reading
  assert.equal(reads.length, 2)
  assert.equal(reads[1]?.filter, 'approved')
  assert.equal(review.canDecide.value, true)
  review.dispose()
})

test('a conflict shows the film as it is now, to decide again, and is never replayed', async () => {
  let changed = movie({ tmdb_id: 1, title: 'Un', revision: 9 })
  const { review, reads, edits, shown } = harness(three(), {
    list: async (query) =>
      query.search === '1'
        ? response([movie({ tmdb_id: 11 }), changed])
        : response(three()),
    decide: async (id, input) => {
      if (input.expected_revision !== changed.revision) throw failure(409)
      return movie({ tmdb_id: id, decision: input.decision, revision: 10 })
    },
  })
  await review.load()
  review.decide([1], 'approved')
  await settled()
  assert.equal(edits.length, 1)
  assert.deepEqual(reads[1], { filter: 'all', search: '1', limit: 50 })
  assert.equal(shown(1)?.state, 'conflict')
  assert.equal(shown(1)?.decision, 'unreviewed')
  assert.equal(review.problems.value.length, 1)
  assert.equal(review.lastStep.value, null, 'nothing to take back')
  review.decide([1], 'approved')
  await settled()
  assert.deepEqual(edits.at(-1), [1, 'approved', 9])
  assert.equal(shown(1)?.state, 'idle')

  // The same decision by someone else, or an answer lost on its way.
  changed = movie({ tmdb_id: 2, decision: 'excluded', revision: 7 })
  review.dispose()
  const lost = harness(three(), {
    list: async (query) => response(query.search ? [changed] : three()),
    decide: async () => {
      throw failure(409)
    },
  })
  await lost.review.load()
  lost.review.decide([2], 'excluded')
  await settled()
  assert.equal(lost.shown(2)?.state, 'idle')
  assert.equal(lost.shown(2)?.movie.revision, 7)
  assert.equal(lost.review.lastStep.value?.films.length, 1)
  lost.review.dispose()
})

test('a conflict already decided the same way is only acknowledged', async () => {
  const { review, edits, shown } = harness(three(), {
    list: async (query) =>
      response(
        query.search
          ? [movie({ tmdb_id: 1, decision: 'excluded', revision: 9 })]
          : three(),
      ),
    decide: async () => {
      throw failure(409)
    },
  })
  await review.load()
  review.decide([1], 'approved')
  await settled()
  assert.equal(shown(1)?.state, 'conflict')
  assert.equal(review.decide([1], 'excluded'), true)
  assert.equal(shown(1)?.state, 'idle')
  assert.equal(edits.length, 1)
  review.dispose()
})

test('a film that no longer exists leaves the list with a notice', async () => {
  const { review } = harness(three(), {
    decide: async () => {
      throw failure(404)
    },
  })
  await review.load()
  review.decide([2], 'excluded')
  await settled()
  assert.deepEqual(
    review.rows.value.map((row) => row.movie.tmdb_id),
    [1, 3],
  )
  assert.equal(review.notice.value, '« Deux » n’existe plus.')
  assert.equal(review.lastStep.value, null)
  review.dispose()
})

test('a refused decision stays on its film to send again or give up, without diagnostics', async () => {
  for (const cause of [
    new Error('private'),
    failure(500, 'upcoming_review_update_failed'),
    failure(401, 'unauthorized'),
  ]) {
    let refused = true
    const { review, edits, shown } = harness(three(), {
      decide: async (id, input) => {
        if (refused) throw cause
        return movie({ tmdb_id: id, decision: input.decision, revision: 5 })
      },
    })
    await review.load()
    review.decide([1], 'excluded')
    review.decide([2], 'approved')
    await settled()
    assert.equal(shown(1)?.state, 'failed')
    assert.equal(shown(1)?.decision, 'excluded')
    assert.notEqual(shown(1)?.error, '')
    assert.doesNotMatch(shown(1)!.error, /private/)
    assert.equal(review.unsaved.value, 2)
    assert.equal(review.summary.value?.filters.excluded, 0, 'not counted')
    assert.equal(edits.length, 2, 'the next film is still sent, none twice')
    // Kept over a new read of the list.
    await review.load()
    assert.equal(shown(1)?.state, 'failed')
    refused = false
    review.retry(1)
    await settled()
    assert.equal(shown(1)?.state, 'idle')
    assert.equal(shown(1)?.movie.decision, 'excluded')
    review.discard(2)
    assert.equal(shown(2)?.decision, 'unreviewed')
    assert.equal(review.unsaved.value, 0)
    assert.equal(edits.length, 3)
    review.dispose()
  }
})

test('a failed read keeps the rows but blocks decisions until the next one', async () => {
  const { review, reads } = harness(three(), {
    list: async (query, read) => {
      assert.equal(query.search, 'Film')
      if (read === 2) throw failure(500, 'upcoming_review_list_failed')
      return response(three())
    },
  })
  await review.load({ ...state, q: 'Film' })
  await review.load()
  assert.equal(review.rows.value.length, 3)
  assert.match(review.error.value, /Impossible de charger/)
  assert.equal(review.decide([1], 'approved'), false)
  await review.load()
  assert.equal(review.error.value, '')
  assert.equal(review.canDecide.value, true)
  assert.equal(reads.length, 3)
  review.dispose()
})

test('a page past the last one is replaced by it', async () => {
  const pages: number[] = []
  const { review } = harness([], {
    list: async () => response([], 50),
    clamp: async (page) => {
      pages.push(page)
    },
  })
  await review.load({ ...state, page: 2 })
  assert.deepEqual(pages, [1])
  assert.equal(review.loaded.value, false)
  review.dispose()
})

test('leaving the page stops what was not sent and ignores late answers', async () => {
  const answer = deferred<AdminUpcomingMovie>()
  const { review, reads, edits } = harness(three(), {
    decide: () => answer.promise,
  })
  await review.load()
  review.decide([1, 2], 'approved')
  review.dispose()
  answer.resolve(movie({ tmdb_id: 1, decision: 'approved' }))
  await settled()
  assert.equal(edits.length, 1)
  assert.equal(reads.length, 1)
})

test('French error mappings never display diagnostic details', () => {
  for (const code of [
    'invalid_upcoming_review_query',
    'invalid_upcoming_review_id',
    'invalid_upcoming_review_update',
    'upcoming_review_not_found',
    'upcoming_review_conflict',
    'upcoming_review_list_failed',
    'upcoming_review_update_failed',
  ]) {
    assert.doesNotMatch(getFrenchAdminApiError(failure(400, code)), /private/)
  }
})

test('page is client-only authenticated, escaped and keeps its history, with the synchronization in it only', async () => {
  const names = (
    await readdir(new URL('../app/components/admin/', import.meta.url))
  ).filter((name) => name.startsWith('AdminUpcoming'))
  const [page, dashboard, tools, ...components] = await Promise.all(
    [
      '../app/pages/admin/upcoming-movies.vue',
      '../app/pages/admin/index.vue',
      '../app/utils/adminTools.ts',
      ...names.map((name) => `../app/components/admin/${name}`),
    ].map((path) => readFile(new URL(path, import.meta.url), 'utf8')),
  )
  assert.ok(page && dashboard && tools && components.length)
  assert.match(page, /definePageMeta\(\{ middleware: 'admin-auth' \}\)/)
  assert.match(page, /onMounted\(\(\) => \{[^]*?void syncRoute\(\)/)
  assert.match(page, /onBeforeUnmount\([^]*?cancelSearch\(\)[^]*?dispose\(\)/)
  assert.match(page, /router\.push\(/)
  assert.match(page, /router\.replace\(/)
  assert.match(page, /queriesEqual\(next, previous\)\) void syncRoute\(\)/)
  assert.match(page, /UPCOMING_REVIEW_SEARCH_DELAY/)
  for (const source of [page, ...components])
    assert.doesNotMatch(
      source,
      /v-html|localStorage|sessionStorage|useAsyncData|image\.tmdb\.org/,
    )
  assert.match(tools, /path: '\/admin\/upcoming-movies'/)
  assert.doesNotMatch(dashboard, /useAdminUpcomingSync/)
})
