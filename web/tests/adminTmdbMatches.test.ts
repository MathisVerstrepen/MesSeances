import assert from 'node:assert/strict'
import test from 'node:test'
import {
  getFrenchAdminApiError,
  useMesSeancesApi,
} from '../app/composables/useMesSeancesApi.ts'
import {
  adminPendingMatchStatusLabel,
  adminTMDBMatchedSearch,
  adminTMDBMetadataRefreshPresentation,
  adminTMDBRerunPresentation,
  shouldRefreshAdminTMDBRerunLists,
  adminTMDBMatchesTab,
  adminTMDBSearchQuery,
  ADMIN_TMDB_MATCH_SEARCH_DEBOUNCE_MS,
  shouldRefreshAdminTMDBMatchLists,
} from '../app/utils/adminTmdbMatches.ts'
import type {
  AdminPendingMatchesQuery,
  AdminTMDBMetadataRefreshJob,
} from '../app/types/api.ts'

interface AdminFetchOptions {
  method?: 'POST'
  credentials: 'include'
  body?: unknown
  query?: AdminPendingMatchesQuery
}

interface AdminTMDBFetchOptions {
  credentials: 'include'
  query?: { query: string }
  signal?: AbortSignal
}

test('tells a film never evaluated from one to review', () => {
  const label = (
    status: 'review_required' | 'unmatched' | 'rejected' | 'matched',
    evaluated_at: string | null = '2026-12-22T21:00:00Z',
  ) => adminPendingMatchStatusLabel({ status, evaluated_at })
  assert.equal(label('review_required', null), 'Jamais évalué')
  assert.equal(label('review_required'), 'À vérifier')
  assert.equal(label('unmatched'), 'Sans correspondance')
  assert.equal(label('rejected'), 'Non-TMDB')
  assert.equal(label('matched'), 'Associé TMDB')
})

test('normalizes match tabs and defaults invalid values to unresolved', () => {
  assert.equal(adminTMDBMatchesTab('rejected'), 'rejected')
  assert.equal(adminTMDBMatchesTab('matched'), 'matched')
  assert.equal(adminTMDBMatchesTab('groups'), 'groups')
  assert.equal(adminTMDBMatchesTab('invalid'), 'unresolved')
  assert.equal(adminTMDBMatchesTab(undefined), 'unresolved')
})

test('trims matched search without truncating or changing literal text', () => {
  const overlong = ` ${'é'.repeat(1025)} `
  assert.equal(adminTMDBMatchedSearch('  Alien_%  '), 'Alien_%')
  assert.equal(adminTMDBMatchedSearch('   '), '')
  assert.equal(adminTMDBMatchedSearch(undefined), '')
  assert.equal(adminTMDBMatchedSearch(overlong), 'é'.repeat(1025))
  assert.equal(ADMIN_TMDB_MATCH_SEARCH_DEBOUNCE_MS, 350)
})

test('normalizes manual TMDB search titles by removing balanced annotations only', () => {
  const cases = [
    ['America America 2 (Version Kannada)', 'America America 2'],
    ['  America\tAmerica 2 (Version Kannada) (VOSTFR)  ', 'America America 2'],
    ['America (Version (Kannada)) America 2', 'America America 2'],
    ['America(Version Kannada)America 2', 'America America 2'],
    ['Alien', 'Alien'],
    ['  Le\u00a0\u00a0Film\n2 ', 'Le Film 2'],
    ['Film (unfinished', 'Film (unfinished'],
    ['Film ) title (VO)', 'Film ) title'],
    ['Film (unfinished (VO)', 'Film (unfinished'],
    ['(Version (Kannada)) ()', ''],
    ['   ', ''],
  ] as const

  for (const [title, expected] of cases) {
    assert.equal(adminTMDBSearchQuery(title), expected, title)
  }
})

test('sends trimmed search only in non-empty matched-list query objects', async () => {
  const calls: Array<{ url: string; options: AdminFetchOptions }> = []
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({ items: [], limit: 20, offset: 0 })
    },
  })

  const api = useMesSeancesApi()
  await api.adminPendingMatches('unresolved', 20, 0, 'ignored')
  await api.adminPendingMatches('matched', 20, 20, '   ')
  await api.adminPendingMatches('matched', 20, 40, '  Alien_%  ')

  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches',
      options: {
        credentials: 'include',
        query: { status: 'unresolved', limit: 20, offset: 0 },
      },
    },
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches',
      options: {
        credentials: 'include',
        query: { status: 'matched', limit: 20, offset: 20 },
      },
    },
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches',
      options: {
        credentials: 'include',
        query: { status: 'matched', limit: 20, offset: 40, search: 'Alien_%' },
      },
    },
  ])
})

test('searches TMDB and reads a film with credentials and a way to give up', async () => {
  const calls: Array<{ url: string; options: AdminTMDBFetchOptions }> = []
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminTMDBFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({ items: [] })
    },
  })
  const api = useMesSeancesApi()
  const { signal } = new AbortController()
  await api.adminTMDBSearch('Alien & fils', signal)
  await api.adminTMDBMovie(348, signal)
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-search',
      options: {
        credentials: 'include',
        query: { query: 'Alien & fils' },
        signal,
      },
    },
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-search/348',
      options: { credentials: 'include', signal },
    },
  ])
})

test('posts a matched correction with credentials, encoded identity, and optimistic token', async () => {
  const calls: Array<{ url: string; options: AdminFetchOptions }> = []
  const input = {
    tmdb_id: 456,
    expected_updated_at: '2026-08-30T12:34:56.123456Z',
  }
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({ status: 'matched' })
    },
  })

  const response = await useMesSeancesApi().adminCorrectMatch(
    'pathe',
    'film/123',
    input,
  )

  assert.deepEqual(response, { status: 'matched' })
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches/pathe/film%2F123/correct',
      options: { method: 'POST', credentials: 'include', body: input },
    },
  ])
})

test('posts the matched-metadata refresh with admin credentials and no body', async () => {
  const calls: Array<{ url: string; options: AdminFetchOptions }> = []
  const runningJob = {
    state: 'running' as const,
    started_at: '2026-08-28T12:00:00Z',
    finished_at: null,
    summary: null,
  }
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({ job: runningJob })
    },
  })

  const response = await useMesSeancesApi().adminRefreshTMDBMetadata()

  assert.deepEqual(response, { job: runningJob })
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches/refresh-metadata',
      options: { method: 'POST', credentials: 'include' },
    },
  ])
})

test('loads the matched-metadata refresh status with admin credentials', async () => {
  const calls: Array<{ url: string; options: AdminFetchOptions }> = []
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({ job: null })
    },
  })

  const response = await useMesSeancesApi().adminTMDBMetadataRefreshStatus()

  assert.deepEqual(response, { job: null })
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches/refresh-metadata',
      options: { credentials: 'include' },
    },
  ])
})

test('posts selected sources to the encoded existing local group endpoint', async () => {
  const calls: Array<{ url: string; options: AdminFetchOptions }> = []
  const input = {
    members: [
      { source_provider: 'ugc' as const, source_movie_id: '123' },
      { source_provider: 'pathe' as const, source_movie_id: 'film/456' },
    ],
  }
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({
        status: 'members_added',
        local_movie_id: 'local-film/7',
      })
    },
  })

  const response = await useMesSeancesApi().adminAddLocalMovieMembers(
    'local-film/7',
    input,
  )

  assert.deepEqual(response, {
    status: 'members_added',
    local_movie_id: 'local-film/7',
  })
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/local-movie-groups/local-film%2F7/members',
      options: { method: 'POST', credentials: 'include', body: input },
    },
  ])
})

test('maps matched-metadata refresh failures to safe French messages', () => {
  const failure = (code: string) => ({ data: { error: { code } } })

  assert.equal(
    getFrenchAdminApiError(failure('tmdb_metadata_refresh_in_progress')),
    'Une autre opération TMDB est déjà en cours.',
  )
  assert.equal(
    getFrenchAdminApiError(failure('tmdb_metadata_refresh_unavailable')),
    'Le service d’actualisation des métadonnées TMDB est temporairement indisponible.',
  )
  assert.equal(
    getFrenchAdminApiError(failure('tmdb_metadata_refresh_failed')),
    'L’actualisation des métadonnées TMDB a échoué. Réessayez plus tard.',
  )
})

test('maps stale matched corrections to the list-refresh conflict message', () => {
  assert.equal(
    getFrenchAdminApiError({
      status: 409,
      data: { error: { code: 'review_conflict' } },
    }),
    'Cette correspondance a changé. Les listes ont été actualisées.',
  )
})

test('maps matched-metadata job states to loading, counters, and safe failure UI', () => {
  const startedAt = '2026-08-28T12:00:00Z'
  const summary = { processed: 4, updated: 2, unchanged: 1, failed: 1 }
  const jobs = {
    running: {
      state: 'running',
      started_at: startedAt,
      finished_at: null,
      summary: null,
    },
    succeeded: {
      state: 'succeeded',
      started_at: startedAt,
      finished_at: '2026-08-28T12:03:00Z',
      summary,
    },
    failed: {
      state: 'failed',
      started_at: startedAt,
      finished_at: '2026-08-28T12:01:00Z',
      summary: null,
      error_code: 'refresh_failed',
    },
  } satisfies Record<
    'running' | 'succeeded' | 'failed',
    AdminTMDBMetadataRefreshJob
  >

  assert.deepEqual(adminTMDBMetadataRefreshPresentation(null), {
    running: false,
    summary: null,
    error: '',
  })
  assert.deepEqual(adminTMDBMetadataRefreshPresentation(jobs.running), {
    running: true,
    summary: null,
    error: '',
  })
  assert.deepEqual(adminTMDBMetadataRefreshPresentation(jobs.succeeded), {
    running: false,
    summary,
    error: '',
  })
  assert.deepEqual(adminTMDBMetadataRefreshPresentation(jobs.failed), {
    running: false,
    summary: null,
    error:
      'L’actualisation des métadonnées TMDB a échoué. Réessayez plus tard.',
  })
})

test('refreshes match lists once only after an observed running job succeeds', () => {
  const startedAt = '2026-08-28T12:00:00Z'
  const running: AdminTMDBMetadataRefreshJob = {
    state: 'running',
    started_at: startedAt,
    finished_at: null,
    summary: null,
  }
  const succeeded: AdminTMDBMetadataRefreshJob = {
    state: 'succeeded',
    started_at: startedAt,
    finished_at: '2026-08-28T12:03:00Z',
    summary: { processed: 4, updated: 2, unchanged: 1, failed: 1 },
  }

  assert.equal(
    shouldRefreshAdminTMDBMatchLists(null, succeeded, new Set()),
    false,
  )
  assert.equal(
    shouldRefreshAdminTMDBMatchLists(startedAt, running, new Set()),
    false,
  )
  assert.equal(
    shouldRefreshAdminTMDBMatchLists(startedAt, succeeded, new Set()),
    true,
  )
  assert.equal(
    shouldRefreshAdminTMDBMatchLists(
      startedAt,
      succeeded,
      new Set([startedAt]),
    ),
    false,
  )
})

test('starts and polls unresolved reruns with admin credentials', async () => {
  const calls: Array<{ url: string; options: AdminFetchOptions }> = []
  const running = {
    state: 'running',
    started_at: '2026-11-06T12:00:00Z',
    finished_at: null,
    summary: null,
  }
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({ job: running })
    },
  })
  const api = useMesSeancesApi()
  assert.deepEqual(await api.adminRerunTMDBMatches(), { job: running })
  assert.deepEqual(await api.adminTMDBRerunStatus(), { job: running })
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches/rerun',
      options: { method: 'POST', credentials: 'include' },
    },
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches/rerun',
      options: { credentials: 'include' },
    },
  ])
})

test('presents rerun states and refreshes partial results once after success or failure', () => {
  const started_at = '2026-11-06T12:00:00Z'
  const running = {
    state: 'running' as const,
    started_at,
    finished_at: null,
    summary: null,
  }
  const summary = {
    processed: 5,
    matched: 2,
    unmatched: 1,
    review_required: 1,
    reused: 0,
    failed: 1,
  }
  const succeeded = {
    state: 'succeeded' as const,
    started_at,
    finished_at: '2026-11-06T12:05:00Z',
    summary,
  }
  const failed = {
    state: 'failed' as const,
    started_at,
    finished_at: '2026-11-06T12:05:00Z',
    summary: null,
    error_code: 'rerun_failed' as const,
  }
  assert.deepEqual(adminTMDBRerunPresentation(null), {
    running: false,
    summary: null,
    error: '',
  })
  assert.deepEqual(adminTMDBRerunPresentation(running), {
    running: true,
    summary: null,
    error: '',
  })
  assert.deepEqual(adminTMDBRerunPresentation(succeeded), {
    running: false,
    summary,
    error: '',
  })
  assert.deepEqual(adminTMDBRerunPresentation(failed), {
    running: false,
    summary: null,
    error: 'La relance TMDB a échoué. Réessayez plus tard.',
  })
  assert.equal(
    shouldRefreshAdminTMDBRerunLists(started_at, running, new Set()),
    false,
  )
  assert.equal(
    shouldRefreshAdminTMDBRerunLists(null, succeeded, new Set()),
    false,
  )
  for (const terminal of [succeeded, failed]) {
    assert.equal(
      shouldRefreshAdminTMDBRerunLists(started_at, terminal, new Set()),
      true,
    )
    assert.equal(
      shouldRefreshAdminTMDBRerunLists(
        started_at,
        terminal,
        new Set([started_at]),
      ),
      false,
    )
  }
})

test('posts a matched unmatch with credentials, encoded identity, and optimistic token', async () => {
  const calls: Array<{ url: string; options: AdminFetchOptions }> = []
  const input = { expected_updated_at: '2026-08-30T12:34:56.123456Z' }
  Object.assign(globalThis, {
    useRuntimeConfig: () => ({ public: { apiBase: 'http://localhost:8080/' } }),
    $fetch: (url: string, options: AdminFetchOptions) => {
      calls.push({ url, options })
      return Promise.resolve({ status: 'rejected' })
    },
  })

  const response = await useMesSeancesApi().adminUnmatchMatch(
    'pathe',
    'film/123',
    input,
  )

  assert.deepEqual(response, { status: 'rejected' })
  assert.deepEqual(calls, [
    {
      url: 'http://localhost:8080/api/v1/admin/tmdb-matches/pathe/film%2F123/unmatch',
      options: { method: 'POST', credentials: 'include', body: input },
    },
  ])
})
