import type {
  AdminAcceptTheaterLocationSuggestionRequest,
  AdminSetSyncSourcesResponse,
  AdminSyncSourceRef,
  AdminSyncSourceShowtimesResponse,
  AdminSyncSourcesResponse,
  AdminAccountsQuery,
  AdminAccountsResponse,
  AdminAddLocalMovieMembersRequest,
  AdminAddLocalMovieMembersResponse,
  AdminCreateLocalMovieGroupRequest,
  AdminCorrectMatchRequest,
  AdminUnmatchMatchRequest,
  AdminLocalMovieGroup,
  AdminLocalMovieGroupsResponse,
  AdminMatchDecisionResponse,
  AdminMovieItem,
  AdminMoviePatchRequest,
  AdminMoviePostersResponse,
  AdminMoviesQuery,
  AdminMoviesResponse,
  AdminPendingMatchesFilter,
  AdminPendingMatchesQuery,
  AdminPendingMatchesResponse,
  AdminSaveSyncScheduleRequest,
  AdminSessionResponse,
  AdminSyncScheduleItem,
  AdminSyncScheduleTarget,
  AdminSyncSchedulesResponse,
  AdminSyncCurrentResponse,
  AdminDataQualityResponse,
  AdminRatingsResponse,
  AdminSummaryResponse,
  AdminSyncOverviewResponse,
  AdminSyncResponse,
  AdminSyncSourceRunsResponse,
  AdminSyncTarget,
  AdminSetManualTheaterLocationRequest,
  AdminTheaterGeocodingResponse,
  AdminTheaterLocationResolutionResponse,
  AdminTheaterLocationCandidatesResponse,
  AdminTheaterPositionsResponse,
  AdminVerifyTheaterLocationRequest,
  AdminVerifyTheaterLocationResponse,
  AdminTheaterImageFocusRequest,
  ImageFocus,
  AdminTheatersResponse,
  AdminTheaterImageResult,
  AdminImportTheaterImageRequest,
  AdminRemoveTheaterImageRequest,
  AdminTMDBMetadataRefreshResponse,
  AdminTMDBMovie,
  AdminTMDBRerunResponse,
  AdminTMDBSearchResponse,
  AdminMergeLocalMovieGroupsRequest,
  AdminMergeLocalMovieGroupsResponse,
  AdminUnmergeLocalMovieResponse,
  AdminUpcomingSyncResponse,
  AdminUpcomingMovie,
  AdminUpcomingMoviesQuery,
  AdminUpcomingMoviesResponse,
  AdminSetUpcomingDecisionRequest,
  ApiErrorResponse,
  CitiesResponse,
  CityDetailResponse,
  CityProgrammeQuery,
  CityProgrammeResponse,
  ContactMessageRequest,
  MoviesQuery,
  RatedListQuery,
  MoviesResponse,
  MovieShowtimesBundleResponse,
  MovieShowtimesQuery,
  MovieShowtimesResponse,
  Provider,
  SlotQuery,
  SlotResult,
  ShortLinkResponse,
  StatisticsQuery,
  HistoryStatisticsQuery,
  StatisticsResponse,
  HistoryStatisticsResponse,
  HistoryOptionsQuery,
  HistoryOptionsResponse,
  Theater,
  TheaterActivityPreviewItem,
  TheaterActivityQuery,
  TheaterActivityResponse,
  TheaterShowtimesResponse,
  TheaterQuery,
  TimelineQuery,
  TimelineResponse,
  UpcomingMoviesQuery,
  UpcomingMoviesResponse,
} from '~/types/api'
import type {
  MovieRatingsResponse,
  MovieScoresResponse,
  RatingExamplesResponse,
  RatingWeightParams,
} from '~/types/ratings'
import {
  adminCinemaImagePath,
  uploadAdminCinemaImage,
} from '../utils/adminCinemaImages.ts'
import type { ApiExampleId, ApiExampleResponses } from '../utils/apiExamples.ts'
import type { OpenApiDocument } from '../utils/apiReference.ts'
import {
  apiLoadResource,
  type ApiLoadOutcome,
} from '../utils/publicAnalytics.ts'

function queryValues<T extends object>(query: T) {
  return Object.fromEntries(
    Object.entries(query).filter(
      (entry): entry is [string, string | number | boolean] =>
        entry[1] !== undefined,
    ),
  )
}

/** Lists by rating have their own routes, outside the public API. */
function ratedPath(query: RatedListQuery & { sort?: string }) {
  return query.sort === 'rating' || query.minimum_rating !== undefined
    ? '/ratings'
    : ''
}

type LoadReporter = (outcome: ApiLoadOutcome) => void

// Public reads that fail or are slow are reported to public analytics once per
// logical request, retries included; requests the caller aborts never are.
// Only categorized public read URLs are measured, never their parameters.
function measuredFetch(
  fetcher: typeof $fetch,
  startLoad: () => LoadReporter | null | undefined,
): typeof $fetch {
  // Every call in this client passes a string URL.
  const measured = async (
    request: string,
    options?: Parameters<typeof $fetch>[1],
  ) => {
    const report = startLoad()
    const ressource = report ? apiLoadResource(request, options?.method) : null
    if (!report || !ressource) return fetcher(request, options)
    const began = performance.now()
    try {
      const value = await fetcher(request, options)
      report({
        ressource,
        durationMs: performance.now() - began,
        failed: false,
        offline: false,
      })
      return value
    } catch (error) {
      if (!options?.signal?.aborted)
        report({
          ressource,
          durationMs: performance.now() - began,
          status: getApiErrorStatus(error),
          failed: true,
          offline: navigator.onLine === false,
        })
      throw error
    }
  }
  return Object.assign(measured, fetcher)
}

export interface MesSeancesApiOptions {
  /**
   * The page is complete without this client's data (it only enriches it):
   * a failed call during SSR keeps the page status instead of answering 503,
   * and only keeps the degraded render out of caches.
   */
  optionalUpstream?: boolean
}

export function useMesSeancesApi(options: MesSeancesApiOptions = {}) {
  const config = useRuntimeConfig()
  const apiBase = (
    import.meta.server ? config.apiBase : config.public.apiBase
  ).replace(/\/$/, '')
  const requestEvent = import.meta.server ? useRequestEvent() : undefined
  const nuxtApp = import.meta.client ? tryUseNuxtApp() : undefined
  const hasInternalApiIdentity =
    import.meta.server && config.internalApiSharedSecret !== ''
  const apiFetch = import.meta.server
    ? $fetch.create({
        async onRequest({ options }) {
          if (!requestEvent) return
          const { internalApiHeaders } = await import(
            '~~/server/utils/internalApi'
          )
          const headers = new Headers(options.headers)
          for (const [name, value] of Object.entries(
            internalApiHeaders(requestEvent, config.internalApiSharedSecret),
          ))
            headers.set(name, value)
          options.headers = headers
        },
        // Lets the page answer 503 with Retry-After instead of a successful
        // page without showtimes when the API is saturated or down.
        async onResponseError({ response }) {
          if (!requestEvent) return
          const { recordUpstreamFailure } = await import(
            '~~/server/utils/upstreamAvailability'
          )
          recordUpstreamFailure(
            requestEvent,
            response.status,
            response.headers.get('retry-after'),
            options.optionalUpstream,
          )
        },
        async onRequestError() {
          if (!requestEvent) return
          const { recordUpstreamFailure } = await import(
            '~~/server/utils/upstreamAvailability'
          )
          recordUpstreamFailure(
            requestEvent,
            undefined,
            null,
            options.optionalUpstream,
          )
        },
      })
    : import.meta.client
      ? measuredFetch($fetch, () => nuxtApp?._startApiLoad?.())
      : $fetch

  async function withAdminRedirect<T>(request: Promise<T>): Promise<T> {
    try {
      return await request
    } catch (error) {
      if (
        getApiErrorStatus(error) === 401 &&
        import.meta.client &&
        useRoute().path !== '/admin/login'
      ) {
        await navigateTo(adminLoginLocation(useRoute().fullPath))
      }
      throw error
    }
  }

  return {
    hasInternalApiIdentity,
    statistics(query: StatisticsQuery = {}, signal?: AbortSignal) {
      const values = Object.fromEntries(
        Object.entries(query).filter(
          ([, value]) =>
            value !== undefined && (!Array.isArray(value) || value.length > 0),
        ),
      )
      return apiFetch<StatisticsResponse>(`${apiBase}/api/v1/statistics`, {
        query: values,
        signal,
        retry: false,
      })
    },
    historyStatistics(query: HistoryStatisticsQuery, signal?: AbortSignal) {
      const values = Object.fromEntries(
        Object.entries(query).filter(
          ([, value]) =>
            value !== undefined && (!Array.isArray(value) || value.length > 0),
        ),
      )
      return apiFetch<HistoryStatisticsResponse>(
        `${apiBase}/api/v1/statistics/history`,
        { query: values, signal, retry: false },
      )
    },
    historyStatisticsOptions(query: HistoryOptionsQuery, signal?: AbortSignal) {
      const values = Object.fromEntries(
        Object.entries(query).filter(
          ([, value]) =>
            value !== undefined && (!Array.isArray(value) || value.length > 0),
        ),
      )
      return apiFetch<HistoryOptionsResponse>(
        `${apiBase}/api/v1/statistics/history/options`,
        { query: values, signal, retry: false },
      )
    },
    timeline(query: TimelineQuery) {
      return apiFetch<TimelineResponse>(`${apiBase}/api/v1/timeline`, {
        query: queryValues(query),
      })
    },
    searchSlot(query: SlotQuery) {
      return apiFetch<SlotResult[]>(`${apiBase}/api/v1/search/slot`, {
        query: queryValues(query),
      })
    },
    theaters(query: TheaterQuery = {}) {
      return apiFetch<Theater[]>(`${apiBase}/api/v1/theaters`, {
        query: queryValues(query),
      })
    },
    cities() {
      return apiFetch<CitiesResponse>(`${apiBase}/api/v1/cities`)
    },
    publicApiDocument() {
      return apiFetch<OpenApiDocument>(`${apiBase}/api/v1/openapi.json`)
    },
    /** Reads the very address an example of the developer page advertises. */
    apiExample<Id extends ApiExampleId>(
      _id: Id,
      path: string,
      signal?: AbortSignal,
    ) {
      return apiFetch<ApiExampleResponses[Id]>(`${apiBase}${path}`, {
        signal,
        retry: false,
      })
    },
    city(slug: string) {
      return apiFetch<CityDetailResponse>(
        `${apiBase}/api/v1/cities/${encodeURIComponent(slug)}`,
      )
    },
    cityProgramme(
      slug: string,
      query: CityProgrammeQuery = {},
      signal?: AbortSignal,
    ) {
      return apiFetch<CityProgrammeResponse>(
        `${apiBase}/api/v1${ratedPath(query)}/cities/${encodeURIComponent(slug)}/programme`,
        { query: queryValues(query), signal },
      )
    },
    theaterShowtimes(slug: string, date?: string) {
      return apiFetch<TheaterShowtimesResponse>(
        `${apiBase}/api/v1/theaters/${encodeURIComponent(slug)}/showtimes`,
        {
          query: date ? { date } : undefined,
        },
      )
    },
    theaterActivity(
      slug: string,
      query: TheaterActivityQuery = {},
      signal?: AbortSignal,
    ) {
      return apiFetch<TheaterActivityResponse>(
        `${apiBase}/api/v1/theaters/${encodeURIComponent(slug)}/activity`,
        { query: queryValues(query), signal, retry: false },
      )
    },
    theaterActivityPreview(
      theaterIds: readonly string[],
      signal?: AbortSignal,
      excludedScreenings = '',
    ) {
      return apiFetch<TheaterActivityPreviewItem[]>(
        `${apiBase}/api/v1/theaters/activity-preview`,
        {
          method: 'POST',
          query: excludedScreenings
            ? { exclude_special_screenings: excludedScreenings }
            : undefined,
          body: [...theaterIds],
          credentials: 'omit',
          retry: false,
          signal,
        },
      )
    },
    movies(query: MoviesQuery = {}, signal?: AbortSignal) {
      return apiFetch<MoviesResponse>(
        `${apiBase}/api/v1${ratedPath(query)}/movies`,
        { query: queryValues(query), signal },
      )
    },
    upcomingMovies(query: UpcomingMoviesQuery = {}, signal?: AbortSignal) {
      return apiFetch<UpcomingMoviesResponse>(
        `${apiBase}/api/v1/movies/upcoming`,
        { query: queryValues(query), signal, retry: false },
      )
    },
    movieShowtimes(slug: string, query: MovieShowtimesQuery) {
      return apiFetch<MovieShowtimesResponse>(
        `${apiBase}/api/v1/movies/${encodeURIComponent(slug)}/showtimes`,
        { query: queryValues(query) },
      )
    },
    movieRatings(slug: string, signal?: AbortSignal) {
      return apiFetch<MovieRatingsResponse>(
        `${apiBase}/api/v1/movies/${encodeURIComponent(slug)}/ratings`,
        { signal, retry: false },
      )
    },
    movieScores(movies: string, weights: RatingWeightParams) {
      return apiFetch<MovieScoresResponse>(
        `${apiBase}/api/v1/ratings/averages`,
        { query: queryValues({ movies, ...weights }), retry: false },
      )
    },
    ratingExamples(signal?: AbortSignal) {
      return apiFetch<RatingExamplesResponse>(
        `${apiBase}/api/v1/ratings/examples`,
        { signal, retry: false },
      )
    },
    movieShowtimesBundle(
      slug: string,
      date: string,
      filters: Pick<MovieShowtimesQuery, 'language' | 'format' | 'sort'> = {},
    ) {
      if (!hasInternalApiIdentity)
        throw new Error('Internal API identity unavailable')
      return apiFetch<MovieShowtimesBundleResponse>(
        `${apiBase}/api/v1/internal/movies/${encodeURIComponent(slug)}/showtimes-bundle`,
        {
          query: queryValues({ date, ...filters, fallback: 'next' }),
          retry: false,
        },
      )
    },
    createShortLink(target: string) {
      return apiFetch<ShortLinkResponse>(`${apiBase}/api/v1/shortlinks`, {
        method: 'POST',
        body: { target },
      })
    },
    sendContactMessage(body: ContactMessageRequest) {
      return apiFetch<void>(`${apiBase}/api/v1/contact`, {
        method: 'POST',
        body,
        retry: false,
        timeout: 20000,
      })
    },
    adminSession() {
      return apiFetch<AdminSessionResponse>(`${apiBase}/api/v1/admin/session`, {
        credentials: 'include',
      })
    },
    adminAccounts(query: AdminAccountsQuery, signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminAccountsResponse>(`${apiBase}/api/v1/admin/accounts`, {
          credentials: 'include',
          query: queryValues(query),
          signal,
          retry: false,
          cache: 'no-store',
          referrerPolicy: 'no-referrer',
          timeout: 15000,
        }),
      )
    },
    adminMovies(query: AdminMoviesQuery, signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminMoviesResponse>(`${apiBase}/api/v1/admin/movies`, {
          credentials: 'include',
          query: queryValues(query),
          signal,
        }),
      )
    },
    adminMoviePosters(id: string, signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminMoviePostersResponse>(
          `${apiBase}/api/v1/admin/movies/${encodeURIComponent(id)}/posters`,
          {
            credentials: 'include',
            signal,
            retry: false,
          },
        ),
      )
    },
    adminUpdateMovie(id: string, input: AdminMoviePatchRequest) {
      return withAdminRedirect(
        apiFetch<AdminMovieItem>(
          `${apiBase}/api/v1/admin/movies/${encodeURIComponent(id)}`,
          {
            method: 'PATCH',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminLogin(password: string) {
      return apiFetch<AdminSessionResponse>(`${apiBase}/api/v1/admin/login`, {
        method: 'POST',
        credentials: 'include',
        body: { password },
      })
    },
    adminLogout() {
      return withAdminRedirect(
        apiFetch<AdminSessionResponse>(`${apiBase}/api/v1/admin/logout`, {
          method: 'POST',
          credentials: 'include',
        }),
      )
    },
    adminPendingMatches(
      status: AdminPendingMatchesFilter,
      limit: number,
      offset: number,
      search?: string,
    ) {
      const normalizedSearch = search?.trim()
      const query: AdminPendingMatchesQuery = {
        status,
        limit,
        offset,
      }
      if (status === 'matched' && normalizedSearch)
        query.search = normalizedSearch
      return withAdminRedirect(
        apiFetch<AdminPendingMatchesResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches`,
          {
            credentials: 'include',
            query,
          },
        ),
      )
    },
    adminTMDBSearch(query: string, signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminTMDBSearchResponse>(
          `${apiBase}/api/v1/admin/tmdb-search`,
          { credentials: 'include', query: { query }, signal },
        ),
      )
    },
    adminTMDBMovie(id: number, signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminTMDBMovie>(`${apiBase}/api/v1/admin/tmdb-search/${id}`, {
          credentials: 'include',
          signal,
        }),
      )
    },
    adminApproveMatch(
      sourceProvider: Provider,
      sourceMovieId: string,
      tmdbId: number,
    ) {
      return withAdminRedirect(
        apiFetch<AdminMatchDecisionResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/${encodeURIComponent(sourceProvider)}/${encodeURIComponent(sourceMovieId)}/approve`,
          {
            method: 'POST',
            credentials: 'include',
            body: { tmdb_id: tmdbId },
          },
        ),
      )
    },
    adminRejectMatch(sourceProvider: Provider, sourceMovieId: string) {
      return withAdminRedirect(
        apiFetch<AdminMatchDecisionResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/${encodeURIComponent(sourceProvider)}/${encodeURIComponent(sourceMovieId)}/reject`,
          {
            method: 'POST',
            credentials: 'include',
          },
        ),
      )
    },
    adminCorrectMatch(
      sourceProvider: Provider,
      sourceMovieId: string,
      input: AdminCorrectMatchRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminMatchDecisionResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/${encodeURIComponent(sourceProvider)}/${encodeURIComponent(sourceMovieId)}/correct`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminUnmatchMatch(
      sourceProvider: Provider,
      sourceMovieId: string,
      input: AdminUnmatchMatchRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminMatchDecisionResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/${encodeURIComponent(sourceProvider)}/${encodeURIComponent(sourceMovieId)}/unmatch`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminRerunTMDBMatches() {
      return withAdminRedirect(
        apiFetch<AdminTMDBRerunResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/rerun`,
          {
            method: 'POST',
            credentials: 'include',
          },
        ),
      )
    },
    adminTMDBRerunStatus() {
      return withAdminRedirect(
        apiFetch<AdminTMDBRerunResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/rerun`,
          { credentials: 'include' },
        ),
      )
    },
    adminRefreshTMDBMetadata() {
      return withAdminRedirect(
        apiFetch<AdminTMDBMetadataRefreshResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/refresh-metadata`,
          {
            method: 'POST',
            credentials: 'include',
          },
        ),
      )
    },
    adminTMDBMetadataRefreshStatus() {
      return withAdminRedirect(
        apiFetch<AdminTMDBMetadataRefreshResponse>(
          `${apiBase}/api/v1/admin/tmdb-matches/refresh-metadata`,
          {
            credentials: 'include',
          },
        ),
      )
    },
    adminUpcomingMovies(query: AdminUpcomingMoviesQuery, signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminUpcomingMoviesResponse>(
          `${apiBase}/api/v1/admin/tmdb-upcoming-movies`,
          {
            credentials: 'include',
            query: queryValues(query),
            signal,
            retry: false,
          },
        ),
      )
    },
    adminSetUpcomingDecision(
      tmdbID: number,
      input: AdminSetUpcomingDecisionRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminUpcomingMovie>(
          `${apiBase}/api/v1/admin/tmdb-upcoming-movies/${tmdbID}/decision`,
          {
            method: 'PATCH',
            credentials: 'include',
            body: input,
            retry: false,
          },
        ),
      )
    },
    adminStartUpcomingSync(signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminUpcomingSyncResponse>(
          `${apiBase}/api/v1/admin/tmdb-upcoming-movies/sync`,
          {
            method: 'POST',
            credentials: 'include',
            signal,
            retry: false,
            timeout: 15000,
          },
        ),
      )
    },
    adminUpcomingSyncStatus(signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminUpcomingSyncResponse>(
          `${apiBase}/api/v1/admin/tmdb-upcoming-movies/sync`,
          {
            credentials: 'include',
            signal,
            retry: false,
            timeout: 15000,
          },
        ),
      )
    },
    adminLocalMovieGroups(limit: number, offset: number) {
      return withAdminRedirect(
        apiFetch<AdminLocalMovieGroupsResponse>(
          `${apiBase}/api/v1/admin/local-movie-groups`,
          {
            credentials: 'include',
            query: { limit, offset },
          },
        ),
      )
    },
    adminCreateLocalMovieGroup(input: AdminCreateLocalMovieGroupRequest) {
      return withAdminRedirect(
        apiFetch<AdminLocalMovieGroup>(
          `${apiBase}/api/v1/admin/local-movie-groups`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminAddLocalMovieMembers(
      localMovieId: string,
      input: AdminAddLocalMovieMembersRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminAddLocalMovieMembersResponse>(
          `${apiBase}/api/v1/admin/local-movie-groups/${encodeURIComponent(localMovieId)}/members`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminMergeLocalMovieGroups(
      localMovieId: string,
      input: AdminMergeLocalMovieGroupsRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminMergeLocalMovieGroupsResponse>(
          `${apiBase}/api/v1/admin/local-movie-groups/${encodeURIComponent(localMovieId)}/merge-groups`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminUnmergeLocalMovie(localMovieId: string) {
      return withAdminRedirect(
        apiFetch<AdminUnmergeLocalMovieResponse>(
          `${apiBase}/api/v1/admin/local-movie-groups/${encodeURIComponent(localMovieId)}/unmerge`,
          {
            method: 'POST',
            credentials: 'include',
          },
        ),
      )
    },
    adminRatings() {
      return withAdminRedirect(
        apiFetch<AdminRatingsResponse>(`${apiBase}/api/v1/admin/ratings`, {
          credentials: 'include',
          retry: false,
          cache: 'no-store',
          timeout: 15000,
        }),
      )
    },
    adminDataQuality() {
      return withAdminRedirect(
        apiFetch<AdminDataQualityResponse>(
          `${apiBase}/api/v1/admin/data-quality`,
          {
            credentials: 'include',
            retry: false,
            cache: 'no-store',
            timeout: 15000,
          },
        ),
      )
    },
    /** Hides an alert until the end of a day, or without an end. */
    adminDismissDataQualityAlert(
      id: string,
      reason: string,
      until: string | null,
    ) {
      return withAdminRedirect(
        apiFetch<void>(
          `${apiBase}/api/v1/admin/data-quality/alerts/${encodeURIComponent(id)}/dismissal`,
          { method: 'PUT', credentials: 'include', body: { reason, until } },
        ),
      )
    },
    adminRestoreDataQualityAlert(id: string) {
      return withAdminRedirect(
        apiFetch<void>(
          `${apiBase}/api/v1/admin/data-quality/alerts/${encodeURIComponent(id)}/dismissal`,
          { method: 'DELETE', credentials: 'include' },
        ),
      )
    },
    adminSummary(refresh = false) {
      return withAdminRedirect(
        apiFetch<AdminSummaryResponse>(`${apiBase}/api/v1/admin/summary`, {
          credentials: 'include',
          query: refresh ? { refresh: 'true' } : undefined,
          retry: false,
          cache: 'no-store',
          timeout: 15000,
        }),
      )
    },
    adminSearchTheaters(q: string, limit: number, signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminTheatersResponse>(`${apiBase}/api/v1/admin/theaters`, {
          credentials: 'include',
          query: { q, limit },
          signal,
          retry: false,
        }),
      )
    },
    /** Every cinema at once: the page filters and sorts them itself. */
    adminTheaters(signal?: AbortSignal) {
      return withAdminRedirect(
        apiFetch<AdminTheatersResponse>(`${apiBase}/api/v1/admin/theaters`, {
          credentials: 'include',
          query: { all: 'true' },
          signal,
          retry: false,
          cache: 'no-store',
          timeout: 25000,
        }),
      )
    },
    adminUploadTheaterImage(
      provider: Provider,
      providerTheaterId: string,
      file: File,
      expectedRevision: number,
      signal: AbortSignal,
      onProgress: (percent: number | null) => void,
      focus: ImageFocus | null = null,
    ) {
      return withAdminRedirect(
        uploadAdminCinemaImage(
          config.public.apiBase,
          provider,
          providerTheaterId,
          file,
          expectedRevision,
          signal,
          onProgress,
          focus,
        ),
      )
    },
    adminImportTheaterImage(
      provider: Provider,
      providerTheaterId: string,
      input: AdminImportTheaterImageRequest,
      signal?: AbortSignal,
    ) {
      return withAdminRedirect(
        apiFetch<AdminTheaterImageResult>(
          `${apiBase}${adminCinemaImagePath(provider, providerTheaterId)}/import`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
            signal,
            retry: false,
            cache: 'no-store',
            timeout: 25000,
          },
        ),
      )
    },
    adminSetTheaterImageFocus(
      provider: Provider,
      providerTheaterId: string,
      input: AdminTheaterImageFocusRequest,
      signal?: AbortSignal,
    ) {
      return withAdminRedirect(
        apiFetch<AdminTheaterImageResult>(
          `${apiBase}${adminCinemaImagePath(provider, providerTheaterId)}/focus`,
          {
            method: 'PUT',
            credentials: 'include',
            body: input,
            signal,
            retry: false,
            cache: 'no-store',
            timeout: 25000,
          },
        ),
      )
    },
    adminRemoveTheaterImage(
      provider: Provider,
      providerTheaterId: string,
      input: AdminRemoveTheaterImageRequest,
      signal?: AbortSignal,
    ) {
      return withAdminRedirect(
        apiFetch<AdminTheaterImageResult>(
          `${apiBase}${adminCinemaImagePath(provider, providerTheaterId)}`,
          {
            method: 'DELETE',
            credentials: 'include',
            body: input,
            signal,
            retry: false,
            cache: 'no-store',
            timeout: 25000,
          },
        ),
      )
    },
    /** Every current cinema, with or without a position. */
    adminTheaterPositions() {
      return withAdminRedirect(
        apiFetch<AdminTheaterPositionsResponse>(
          `${apiBase}/api/v1/admin/theater-locations`,
          { credentials: 'include', query: { scope: 'all' } },
        ),
      )
    },
    /** Searches the address of the cinema, or the given text. */
    adminTheaterLocationCandidates(
      provider: Provider,
      providerTheaterId: string,
      text = '',
    ) {
      return withAdminRedirect(
        apiFetch<AdminTheaterLocationCandidatesResponse>(
          `${apiBase}/api/v1/admin/theater-locations/${encodeURIComponent(provider)}/${encodeURIComponent(providerTheaterId)}/candidates`,
          {
            credentials: 'include',
            query: text ? { q: text } : {},
            retry: false,
            timeout: 15000,
          },
        ),
      )
    },
    adminVerifyTheaterLocation(
      provider: Provider,
      providerTheaterId: string,
      input: AdminVerifyTheaterLocationRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminVerifyTheaterLocationResponse>(
          `${apiBase}/api/v1/admin/theater-locations/${encodeURIComponent(provider)}/${encodeURIComponent(providerTheaterId)}/verify`,
          { method: 'POST', credentials: 'include', body: input },
        ),
      )
    },
    adminAcceptTheaterLocationSuggestion(
      provider: Provider,
      providerTheaterId: string,
      input: AdminAcceptTheaterLocationSuggestionRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminTheaterLocationResolutionResponse>(
          `${apiBase}/api/v1/admin/theater-locations/${encodeURIComponent(provider)}/${encodeURIComponent(providerTheaterId)}/accept-suggestion`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminSetManualTheaterLocation(
      provider: Provider,
      providerTheaterId: string,
      input: AdminSetManualTheaterLocationRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminTheaterLocationResolutionResponse>(
          `${apiBase}/api/v1/admin/theater-locations/${encodeURIComponent(provider)}/${encodeURIComponent(providerTheaterId)}/manual`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminSyncSources() {
      return withAdminRedirect(
        apiFetch<AdminSyncSourcesResponse>(
          `${apiBase}/api/v1/admin/sync-sources`,
          { credentials: 'include' },
        ),
      )
    },
    adminSyncSourceShowtimes() {
      return withAdminRedirect(
        apiFetch<AdminSyncSourceShowtimesResponse>(
          `${apiBase}/api/v1/admin/sync-sources/showtimes`,
          { credentials: 'include' },
        ),
      )
    },
    adminSetSyncSources(
      sources: readonly AdminSyncSourceRef[],
      enabled: boolean,
    ) {
      return withAdminRedirect(
        apiFetch<AdminSetSyncSourcesResponse>(
          `${apiBase}/api/v1/admin/sync-sources/enabled`,
          {
            method: 'POST',
            credentials: 'include',
            body: { sources, enabled },
          },
        ),
      )
    },
    adminTheaterGeocodingStatus() {
      return withAdminRedirect(
        apiFetch<AdminTheaterGeocodingResponse>(
          `${apiBase}/api/v1/admin/theater-locations/geocoding-runs`,
          {
            credentials: 'include',
          },
        ),
      )
    },
    adminStartTheaterGeocoding() {
      return withAdminRedirect(
        apiFetch<AdminTheaterGeocodingResponse>(
          `${apiBase}/api/v1/admin/theater-locations/geocoding-runs`,
          {
            method: 'POST',
            credentials: 'include',
          },
        ),
      )
    },
    adminSyncStatus() {
      return withAdminRedirect(
        apiFetch<AdminSyncResponse>(`${apiBase}/api/v1/admin/syncs`, {
          credentials: 'include',
        }),
      )
    },
    adminCurrentSync() {
      return withAdminRedirect(
        apiFetch<AdminSyncCurrentResponse>(
          `${apiBase}/api/v1/admin/syncs/current`,
          { credentials: 'include' },
        ),
      )
    },
    adminSyncOverview() {
      return withAdminRedirect(
        apiFetch<AdminSyncOverviewResponse>(
          `${apiBase}/api/v1/admin/syncs/overview`,
          { credentials: 'include' },
        ),
      )
    },
    adminSyncSourceRuns(source: Provider) {
      return withAdminRedirect(
        apiFetch<AdminSyncSourceRunsResponse>(
          `${apiBase}/api/v1/admin/syncs/${encodeURIComponent(source)}/runs`,
          { credentials: 'include' },
        ),
      )
    },
    adminSyncSchedules() {
      return withAdminRedirect(
        apiFetch<AdminSyncSchedulesResponse>(
          `${apiBase}/api/v1/admin/sync-schedules`,
          {
            credentials: 'include',
          },
        ),
      )
    },
    adminCreateSyncSchedule(
      target: AdminSyncScheduleTarget,
      input: AdminSaveSyncScheduleRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminSyncScheduleItem>(
          `${apiBase}/api/v1/admin/sync-schedules/${encodeURIComponent(target)}`,
          {
            method: 'POST',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminUpdateSyncSchedule(
      target: AdminSyncScheduleTarget,
      id: string,
      input: AdminSaveSyncScheduleRequest,
    ) {
      return withAdminRedirect(
        apiFetch<AdminSyncScheduleItem>(
          `${apiBase}/api/v1/admin/sync-schedules/${encodeURIComponent(target)}/${encodeURIComponent(id)}`,
          {
            method: 'PUT',
            credentials: 'include',
            body: input,
          },
        ),
      )
    },
    adminDeleteSyncSchedule(target: AdminSyncScheduleTarget, id: string) {
      return withAdminRedirect(
        apiFetch<void>(
          `${apiBase}/api/v1/admin/sync-schedules/${encodeURIComponent(target)}/${encodeURIComponent(id)}`,
          {
            method: 'DELETE',
            credentials: 'include',
          },
        ),
      )
    },
    /** Waits its turn when another sync is running. */
    adminStartSync(target: AdminSyncTarget) {
      return withAdminRedirect(
        apiFetch<AdminSyncResponse>(
          `${apiBase}/api/v1/admin/syncs/${encodeURIComponent(target)}`,
          {
            method: 'POST',
            query: { queue: true },
            credentials: 'include',
          },
        ),
      )
    },
    /** Launches a sync, or adds it to the queue behind the running one. */
    adminQueueSync(target: AdminSyncTarget) {
      return withAdminRedirect(
        apiFetch<AdminSyncResponse>(
          `${apiBase}/api/v1/admin/syncs/${encodeURIComponent(target)}`,
          {
            method: 'POST',
            credentials: 'include',
            query: { queue: 'true' },
          },
        ),
      )
    },
  }
}

interface ApiFailure {
  status?: number
  statusCode?: number
  data?: ApiErrorResponse
}

function parseApiFailure(cause: unknown): ApiFailure | null {
  if (cause === null || Object(cause) !== cause) return null
  // SAFETY: Object identity above establishes a non-null object; every field remains optional.
  return cause as ApiFailure
}

export function getApiErrorStatus(cause: unknown): number | undefined {
  const failure = parseApiFailure(cause)
  const status = failure?.status
  if (status !== undefined && Number.isFinite(status)) return status
  const statusCode = failure?.statusCode
  if (statusCode !== undefined && Number.isFinite(statusCode)) return statusCode
  return undefined
}

export function getApiErrorCode(cause: unknown): string | undefined {
  return parseApiFailure(cause)?.data?.error?.code
}

export function isNotFoundError(cause: unknown): boolean {
  return (
    getApiErrorStatus(cause) === 404 || getApiErrorCode(cause) === 'not_found'
  )
}

export function getFrenchApiError(cause: unknown): string {
  if (getApiErrorCode(cause) === 'upcoming_unavailable')
    return 'Les prochaines sorties ne sont pas encore disponibles. Réessayez plus tard.'
  const message = parseApiFailure(cause)?.data?.error?.message
  if (message !== undefined) return message
  return 'Impossible de joindre le service. Vérifiez que l’API est démarrée, puis réessayez.'
}

export function getFrenchActivityApiError(cause: unknown): string {
  const code = getApiErrorCode(cause)
  const status = getApiErrorStatus(cause)
  if (code === 'history_query_timeout')
    return 'La recherche historique prend trop de temps. Réessayez.'
  if (code === 'history_busy' || status === 429)
    return 'Le service historique est occupé. Patientez un instant avant de réessayer.'
  if (code === 'history_unavailable' || status === 503)
    return 'L’historique est temporairement indisponible. Réessayez plus tard.'
  if (code === 'not_found' || status === 404)
    return 'L’historique de ce cinéma n’est plus disponible. Revenez à la liste des cinémas.'
  if (code === 'invalid_query' || status === 400)
    return 'Cette page d’activité n’est plus accessible. Actualisez la page pour reprendre depuis le début.'
  if (status !== undefined && status >= 500)
    return 'Le service historique a rencontré une erreur. Réessayez plus tard.'
  return 'Impossible de joindre le service historique. Vérifiez votre connexion, puis réessayez.'
}

export function getFrenchShortLinkPreparationError(cause: unknown): string {
  if (
    getApiErrorCode(cause) === 'rate_limited' ||
    getApiErrorStatus(cause) === 429
  ) {
    return 'Vous avez créé trop de liens trop rapidement. Patientez quelques minutes puis réessayez.'
  }
  return 'Le lien n’a pas pu être préparé. Réessayez.'
}

export function getFrenchAdminApiError(cause: unknown): string {
  const code = getApiErrorCode(cause)
  if (code === 'admin_accounts_unavailable')
    return 'Impossible de charger les comptes : le service est temporairement indisponible. Réessayez plus tard.'
  if (code === 'admin_unavailable')
    return 'L’administration est désactivée sur ce service.'
  if (code === 'invalid_upcoming_review_query')
    return 'Filtres de revue invalides.'
  if (code === 'invalid_upcoming_review_id') return 'Identifiant TMDB invalide.'
  if (code === 'invalid_upcoming_review_update')
    return 'Décision de revue invalide.'
  if (code === 'upcoming_review_not_found')
    return 'Cette sortie n’existe plus. La liste a été actualisée.'
  if (code === 'upcoming_review_conflict')
    return 'Cette évaluation a changé. La liste a été actualisée.'
  if (code === 'upcoming_review_list_failed')
    return 'Impossible de charger la revue des sorties.'
  if (code === 'upcoming_review_update_failed')
    return 'Impossible d’enregistrer la décision. Actualisez la liste avant de réessayer.'
  if (code === 'invalid_admin_movie_query') return 'Filtres de films invalides.'
  if (code === 'invalid_admin_movie_id') return 'Identifiant de film invalide.'
  if (code === 'invalid_admin_movie_update')
    return 'Modifications de film invalides.'
  if (code === 'admin_movie_not_found') return 'Film introuvable.'
  if (code === 'admin_movie_conflict')
    return 'Ce film a changé. La liste a été actualisée.'
  if (code === 'admin_movie_list_failed')
    return 'Impossible de charger les films.'
  if (code === 'admin_movie_update_failed')
    return 'Impossible d’enregistrer le film.'
  if (code === 'data_quality_unavailable')
    return 'Les alertes de qualité sont temporairement indisponibles.'
  if (code === 'alert_not_found')
    return 'Cette alerte n’est plus dans la liste. La liste a été actualisée.'
  if (code === 'review_unavailable')
    return 'Le service de validation TMDB est temporairement indisponible.'
  if (code === 'review_conflict')
    return 'Cette correspondance a changé. Les listes ont été actualisées.'
  if (code === 'tmdb_rerun_in_progress')
    return 'Une relance TMDB est déjà en cours.'
  if (code === 'tmdb_rerun_unavailable')
    return 'Le service de relance TMDB est temporairement indisponible.'
  if (code === 'tmdb_rerun_failed')
    return 'La relance TMDB a échoué. La liste a été actualisée, car certains films ont peut-être déjà été traités.'
  if (code === 'tmdb_metadata_refresh_in_progress')
    return 'Une autre opération TMDB est déjà en cours.'
  if (code === 'tmdb_metadata_refresh_unavailable')
    return 'Le service d’actualisation des métadonnées TMDB est temporairement indisponible.'
  if (code === 'tmdb_metadata_refresh_failed')
    return 'L’actualisation des métadonnées TMDB a échoué. Réessayez plus tard.'
  if (code === 'local_movie_conflict')
    return 'Ces films ont changé et ne peuvent plus être regroupés. La liste a été actualisée.'
  if (code === 'local_movie_failed')
    return 'Le regroupement des films est temporairement indisponible.'
  if (code === 'sync_unavailable')
    return 'Le service de synchronisation est temporairement indisponible.'
  if (code === 'sync_in_progress')
    return 'Une synchronisation est déjà en cours.'
  if (code === 'sync_failed')
    return 'La synchronisation n’a pas pu démarrer. Réessayez plus tard.'
  if (code === 'sync_state_failed')
    return 'Impossible de charger les synchronisations. Réessayez plus tard.'
  if (code === 'sync_source_not_found')
    return 'Un cinéma sélectionné n’existe plus. La liste a été actualisée.'
  if (code === 'sync_source_unavailable')
    return 'La gestion des cinémas sources est temporairement indisponible.'
  if (code === 'sync_source_failed')
    return 'Le service des cinémas sources a rencontré une erreur. Réessayez plus tard.'
  if (code === 'invalid_sync_schedule')
    return 'La configuration est invalide. Vérifiez les champs requis et leur format, puis réessayez.'
  if (code === 'sync_schedule_not_found')
    return 'Cette planification n’existe plus. Actualisez la page.'
  if (code === 'sync_schedule_target_unavailable')
    return 'Cette synchronisation est temporairement indisponible. Désactivez la planification ou réessayez plus tard.'
  if (code === 'sync_schedule_unavailable')
    return 'La planification des synchronisations est temporairement indisponible.'
  if (code === 'sync_schedule_failed')
    return 'La planification n’a pas pu être enregistrée. Vos modifications sont conservées, réessayez plus tard.'
  if (code === 'theater_location_not_found')
    return 'Ce cinéma n’a plus de position à modifier. Actualisez la liste.'
  if (code === 'theater_location_conflict')
    return 'Cette localisation a changé ou la suggestion n’est plus disponible. Actualisez la liste, puis réessayez.'
  if (code === 'theater_location_unavailable')
    return 'Le service de localisation des cinémas est temporairement indisponible. Réessayez plus tard.'
  if (code === 'theater_candidates_failed')
    return 'La recherche IGN n’a pas répondu. Réessayez.'
  if (code === 'theater_geocoding_in_progress')
    return 'Un géocodage IGN est déjà en cours.'
  if (code === 'theater_geocoding_unavailable')
    return 'Le service de géocodage IGN est temporairement indisponible.'
  if (code === 'theater_geocoding_failed')
    return 'Le service de géocodage IGN a rencontré une erreur. Réessayez plus tard.'
  if (
    code === 'review_failed' ||
    code === 'internal_error' ||
    getApiErrorStatus(cause) === 502
  ) {
    return 'Le service de validation a rencontré une erreur. Réessayez plus tard.'
  }
  return getFrenchApiError(cause)
}
