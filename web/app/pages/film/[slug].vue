<script setup lang="ts">
import { isBroadTheaterSelection } from '~/utils/cinemaSelection'
import {
  AlertTriangle,
  ArrowDownUp,
  CalendarDays,
  ChartNoAxesCombined,
  Film,
  MapPin,
  RefreshCw,
  SlidersHorizontal,
} from '@lucide/vue'
import type {
  MovieShowtimesResponse,
  MovieShowtimesTheater,
  MovieShowtimesQuery,
  Showtime,
  ShowtimeFormat,
} from '~/types/api'
import {
  formatDateLabel,
  formatLongDate,
  formatLongDateWithYear,
  formatParisTime,
  todayInParis,
} from '~/utils/date'
import { formatRuntime, isShowtimeFormat } from '~/utils/formats'
import {
  calendarDate,
  enumQueryValue,
  mergeOwnedQuery,
  queriesEqual,
  singularQueryValue,
} from '~/utils/routeQuery'
import { buildFilmJsonLd } from '~/utils/filmJsonLd'
import {
  resolveShowtimeEnd,
  type ResolvedShowtimeEnd,
} from '~/utils/showtimeEnd'
import {
  loadInitialFilmSchedule,
  NationwideInitialScheduleError,
} from '~/utils/filmInitialSchedule'
import { serializeJsonLd } from '~/utils/jsonLd'
import { liveShowLabel } from '~/utils/liveShow'
import { sessionTypeLabel } from '~/utils/nonFilm'
import { sessionNotes, spokenNotes } from '~/utils/sessionLabels'
import { isIndexableMovie } from '~/utils/movieIndexability'
import { buildMovieExternalLinks } from '~/utils/movieExternalLinks'
import { movieOriginalTitleSubtitle } from '~/utils/movieCatalogPresentation'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { absoluteSiteUrl } from '~/utils/siteUrl'
import { formatFrenchReleaseDate } from '~/utils/upcomingMovies'
import { showtimeInspectorItem } from '~/utils/showtimeInspector'
import { formatTheaterDistance } from '~/utils/theaterDistance'
import type { ShowtimeInspectorItem } from '~/types/showtimeInspector'
import {
  availableFormatOptions,
  availableFilmLanguageOptions,
  filmLanguageValues,
  languageLabel,
  matchesFilmLanguageFilter,
  showtimeFilterSummary,
  type FilmLanguageFilter,
} from '~/utils/showtimeFilters'
import {
  showtimeTimingState,
  showtimeTimingSuffix,
  type ShowtimeTimingState,
} from '~/utils/showtimeTiming'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

type LanguageFilter = FilmLanguageFilter
type TechnologyFilter = 'ALL' | ShowtimeFormat
type MobileControlPanel = 'date' | 'filters'

const OWNED_QUERY_KEYS = ['date', 'language', 'format', 'sort'] as const

const route = useRoute()
const showtimeInspector = provideShowtimeInspector()
const router = useRouter()
const api = useMesSeancesApi()
// Without any cinema selection, "Autour de moi" substitutes nearby cinemas.
const nearby = useNearbyTheaterSelection(usePageCinemaSelection(), 'film')
const preferences = nearby.selection
const today = ref(todayInParis())
const schedule = ref<MovieShowtimesResponse | null>(null)
const movieDirectors = computed(() => schedule.value?.movie.directors ?? [])
// « Opéra · Opéra de Paris » for a live show, else « Activité · Jeu »,
// « Ciné-conférence »… for anything but an ordinary film.
const kindBadge = computed(
  () =>
    liveShowLabel(schedule.value?.movie.live_show) ||
    sessionTypeLabel(schedule.value?.movie),
)
function directorSeparator(index: number) {
  const remaining = movieDirectors.value.length - index - 1
  if (remaining <= 0) return ''
  return remaining === 1 ? ' et ' : ', '
}
const originalTitleSubtitle = computed(() =>
  schedule.value ? movieOriginalTitleSubtitle(schedule.value.movie) : '',
)
const selectedDate = ref('')
const pending = ref(true)
const errorMessage = ref('')
const notFound = ref(false)
const backdropFailed = ref(false)
const posterBackdropFailed = ref(false)
const activeLanguage = ref<LanguageFilter>('ALL')
const activeTechnology = ref<TechnologyFilter>('ALL')
const sortByNextShowtime = ref(false)
const openMobilePanel = ref<MobileControlPanel | null>(null)
const desktopFiltersOpen = ref(false)
const mobileDateTrigger = ref<HTMLButtonElement | null>(null)
const mobileFilterTrigger = ref<HTMLButtonElement | null>(null)
const movieTitle = ref<HTMLHeadingElement | null>(null)
const synopsisText = ref<HTMLButtonElement | null>(null)
const synopsisExpanded = ref(false)
const synopsisOverflows = ref(false)
const currentTime = useShowtimeClock()
const isPersonalizedSchedule = ref(false)
const appendPending = ref(false)
const appendError = ref('')
const nationwideOverride = ref(false)
const broadScope = computed(
  () =>
    nationwideOverride.value ||
    isBroadTheaterSelection(
      preferences.activeTheaterIds.value,
      preferences.theaters.value,
    ),
)
let isUnmounted = false
const isEndedFilm = computed(() => schedule.value?.release_status === 'ended')
const isUpcomingFilm = computed(
  () => schedule.value?.release_status === 'upcoming',
)
const hasNoSessions = computed(
  () => schedule.value !== null && !schedule.value.currently_screened,
)
const frenchReleaseLabel = computed(() =>
  schedule.value?.movie.french_release_date
    ? formatFrenchReleaseDate(schedule.value.movie.french_release_date)
    : '',
)
let requestId = 0
let dayCheckTimer: number | undefined
let synopsisResizeObserver: ResizeObserver | null = null
let isReady = false
let lastScheduleKey = ''
// Public evidence is reusable across preference/session changes, but stays local
// to this page instance. Rejected requests are removed so retry can recover.
const nationwideRequests = new Map<string, Promise<MovieShowtimesResponse>>()

function publicSchedule(
  movieSlug: string,
  date: string,
  filters: Pick<MovieShowtimesQuery, 'language' | 'format' | 'sort'> = {},
) {
  const key = `${movieSlug}|${date}|${filters.language ?? 'ALL'}|${filters.format ?? 'ALL'}|${filters.sort ?? 'catalog'}`
  const existing = nationwideRequests.get(key)
  if (existing) return existing
  const request = api
    .movieShowtimes(movieSlug, { date, page: 1, ...filters })
    .catch((error) => {
      if (nationwideRequests.get(key) === request)
        nationwideRequests.delete(key)
      throw error
    })
  nationwideRequests.set(key, request)
  return request
}

function nationwideSchedule(movieSlug: string, date: string) {
  return publicSchedule(movieSlug, date)
}

function serverFilters() {
  return {
    language: activeLanguage.value || 'ALL',
    format: activeTechnology.value,
    sort: sortByNextShowtime.value ? ('next' as const) : ('catalog' as const),
  }
}

function resetPagination() {
  requestId++
  appendPending.value = false
  appendError.value = ''
  if (schedule.value)
    schedule.value = { ...schedule.value, theaters: [], pagination: null }
  lastScheduleKey = ''
}

function scheduleKey() {
  const filters = broadScope.value
    ? `|${activeLanguage.value}|${activeTechnology.value}|${sortByNextShowtime.value}`
    : ''
  return `${slug.value}|${selectedDate.value}|${preferences.selectionScopeKey.value}|${preferences.activeTheaterIds.value.join(',')}|${broadScope.value}${filters}`
}

const slug = computed(() => {
  const value = route.params.slug
  return Array.isArray(value) ? (value[0] ?? '') : (value ?? '')
})

function nonPastAvailableDates(response: MovieShowtimesResponse): string[] {
  return [...new Set(response.available_dates)]
    .filter((date) => calendarDate(date) === date && date >= today.value)
    .sort()
}

function resolvedAvailableDate(dates: string[], requestedDate: string): string {
  if (dates.includes(requestedDate)) return requestedDate
  return dates.includes(today.value) ? today.value : (dates[0] ?? today.value)
}

const availableDates = computed(() =>
  schedule.value ? nonPastAvailableDates(schedule.value) : [],
)
const hasAvailableDates = computed(() => availableDates.value.length > 0)
const canBroadenSearch = computed(
  () =>
    preferences.isInitialized.value &&
    isPersonalizedSchedule.value &&
    !broadScope.value &&
    !pending.value &&
    !errorMessage.value &&
    !hasAvailableDates.value,
)
const backdropUrl = computed(() =>
  safeBackdropUrl(schedule.value?.backdrop_url),
)
const usePosterBackdrop = computed(
  () => !backdropUrl.value || backdropFailed.value,
)
const heroBackdropUrl = computed(() =>
  usePosterBackdrop.value
    ? posterBackdropFailed.value
      ? null
      : safePosterUrl(schedule.value?.movie.poster_url)
    : backdropUrl.value,
)
const backdropAvailable = computed(() => Boolean(heroBackdropUrl.value))

function handleBackdropError() {
  if (usePosterBackdrop.value) posterBackdropFailed.value = true
  else backdropFailed.value = true
}
const releaseDateLabel = computed(() => {
  const value = schedule.value?.movie.release_date
  if (!value) return ''

  const [year, month, day] = value.split('-').map(Number)
  if (!year || !month || !day) return ''

  const date = new Date(Date.UTC(year, month - 1, day, 12))
  if (
    date.getUTCFullYear() !== year ||
    date.getUTCMonth() !== month - 1 ||
    date.getUTCDate() !== day
  )
    return ''

  return new Intl.DateTimeFormat('fr-FR', {
    timeZone: 'Europe/Paris',
    day: 'numeric',
    month: 'long',
    year: 'numeric',
  }).format(date)
})
const externalLinks = computed(() =>
  buildMovieExternalLinks(
    schedule.value?.movie.tmdb_id,
    schedule.value?.movie.imdb_id,
    schedule.value?.movie.metacritic_id,
    schedule.value
      ? {
          id: schedule.value.movie.senscritique_id,
          title: schedule.value.movie.title,
        }
      : undefined,
  ),
)
const tmdbUrl = computed(
  () =>
    externalLinks.value.find((link) => link.destination === 'tmdb')?.url ?? '',
)
const languages = computed<Array<Showtime['language']>>(() => {
  return schedule.value?.available_languages ?? []
})
const languageOptions = computed<
  Array<{ value: LanguageFilter; label: string }>
>(() => [...availableFilmLanguageOptions(languages.value)])
const technologyFormats = computed<ShowtimeFormat[]>(() => {
  return schedule.value?.available_formats ?? []
})
const technologyOptions = computed<
  Array<{ value: TechnologyFilter; label: string }>
>(() => [...availableFormatOptions(technologyFormats.value)])
const activeFilterCount = computed(
  () =>
    Number(activeLanguage.value !== 'ALL') +
    Number(activeTechnology.value !== 'ALL'),
)
const activeFilterSummary = computed(() =>
  showtimeFilterSummary(
    activeLanguage.value,
    activeTechnology.value,
    schedule.value?.movie.original_language,
  ),
)

function toggleMobilePanel(panel: MobileControlPanel) {
  openMobilePanel.value = openMobilePanel.value === panel ? null : panel
}

function closeMobilePanel(event?: KeyboardEvent) {
  const panel = openMobilePanel.value
  openMobilePanel.value = null
  if (!event || !panel) return
  nextTick(() =>
    (panel === 'date'
      ? mobileDateTrigger.value
      : mobileFilterTrigger.value
    )?.focus(),
  )
}

function fitMovieTitle(element: HTMLHeadingElement) {
  element.style.removeProperty('font-size')
  const style = getComputedStyle(element)
  const defaultSize = Number.parseFloat(style.fontSize)
  const fits = () =>
    element.getBoundingClientRect().height <=
    2 * Number.parseFloat(style.lineHeight) + 0.5
  if (fits()) return

  // Measure the browser's actual wrapping to find the largest size that fits.
  let lower = 0
  let upper = defaultSize
  while (upper - lower > 0.25) {
    const size = (lower + upper) / 2
    element.style.fontSize = `${size}px`
    if (fits()) lower = size
    else upper = size
  }
  element.style.fontSize = `${lower}px`
}

function updateSynopsisOverflow() {
  const element = synopsisText.value
  if (!element || synopsisExpanded.value) return
  synopsisOverflows.value = element.scrollHeight > element.clientHeight + 1
}

function observeSynopsis() {
  synopsisResizeObserver?.disconnect()
  synopsisResizeObserver = null
  updateSynopsisOverflow()

  const element = synopsisText.value
  if (!element) return
  synopsisResizeObserver = new ResizeObserver(updateSynopsisOverflow)
  synopsisResizeObserver.observe(element)
}

function toggleSynopsis() {
  if (!synopsisOverflows.value) return
  synopsisExpanded.value = !synopsisExpanded.value
  if (!synopsisExpanded.value) nextTick(updateSynopsisOverflow)
}

function selectMobileDate(date: string) {
  updateFilmQuery({ date: date === fallbackDate() ? undefined : date })
}

function matchesFilter(showtime: Showtime): boolean {
  const matchesLanguage = matchesFilmLanguageFilter(
    showtime.language,
    activeLanguage.value,
    showtime.movie.original_language,
  )
  const matchesTechnology =
    activeTechnology.value === 'ALL' ||
    showtime.format === activeTechnology.value
  return matchesLanguage && matchesTechnology
}

function resetFilters() {
  updateFilmQuery({ language: undefined, format: undefined })
}

const visibleTheaters = computed<
  Array<
    Omit<MovieShowtimesTheater, 'showtimes'> & {
      showtimes: Array<
        Showtime & {
          timingState: ShowtimeTimingState
          end: ResolvedShowtimeEnd | null
          inspector: ShowtimeInspectorItem
        }
      >
    }
  >
>(() => {
  const current = schedule.value
  if (!current) return []

  const favoriteOrder = new Map(
    preferences.activeTheaterIds.value.map((id, index) => [id, index]),
  )
  const sourceOrder = new Map(
    current.theaters.map((theater, index) => [theater.id, index]),
  )
  const inspectorContext = {
    serviceDate: current.date,
    posterUrl: current.movie.poster_url,
    backdropUrl: current.backdrop_url,
  }
  const theaters = current.theaters
    .map((theater) => {
      const inspectorTheater = {
        id: theater.id,
        provider: theater.provider,
        slug: theater.slug,
        name: theater.name,
        city: theater.city,
        citySlug: theater.city_slug,
      }
      return {
        ...theater,
        showtimes: theater.showtimes
          .filter((showtime) => broadScope.value || matchesFilter(showtime))
          .map((showtime) => ({
            ...showtime,
            timingState: showtimeTimingState(
              showtime.start_time,
              currentTime.value,
            ),
            end: resolveShowtimeEnd(showtime),
            inspector: showtimeInspectorItem(
              showtime,
              inspectorTheater,
              inspectorContext,
            ),
          })),
      }
    })
    .filter((theater) => theater.showtimes.length > 0)

  if (broadScope.value) return theaters
  return theaters.sort((left, right) => {
    if (sortByNextShowtime.value) {
      const earliestTime = (theater: MovieShowtimesTheater) =>
        Math.min(
          ...theater.showtimes.map((showtime) =>
            Date.parse(showtime.start_time),
          ),
        )
      const timeDifference = earliestTime(left) - earliestTime(right)
      if (timeDifference !== 0) return timeDifference
    }

    return (
      (favoriteOrder.get(left.id) ?? Number.MAX_SAFE_INTEGER) -
        (favoriteOrder.get(right.id) ?? Number.MAX_SAFE_INTEGER) ||
      (sourceOrder.get(left.id) ?? 0) - (sourceOrder.get(right.id) ?? 0)
    )
  })
})
useShowtimeInspectorItems(showtimeInspector, () =>
  visibleTheaters.value.flatMap((theater) =>
    theater.showtimes.map((showtime) => showtime.inspector),
  ),
)
const visibleShowtimeCount = computed(() =>
  visibleTheaters.value.reduce(
    (total, theater) => total + theater.showtimes.length,
    0,
  ),
)
// The default date lives at the canonical URL.
function filmDateHref(date: string): string {
  const path = `/film/${encodeURIComponent(canonicalSlug.value)}`
  return date === fallbackDate() ? path : `${path}?date=${date}`
}

function fallbackDate(): string {
  return availableDates.value.includes(today.value)
    ? today.value
    : (availableDates.value[0] ?? today.value)
}

function isAvailableDate(value: string | undefined): value is string {
  if (!value || value < today.value) return false
  if (!schedule.value) return true
  return availableDates.value.includes(value)
}

function filmQuery() {
  return mergeOwnedQuery(route.query, OWNED_QUERY_KEYS, {
    date:
      selectedDate.value === fallbackDate() ? undefined : selectedDate.value,
    language: activeLanguage.value === 'ALL' ? undefined : activeLanguage.value,
    format:
      activeTechnology.value === 'ALL' ? undefined : activeTechnology.value,
    sort: sortByNextShowtime.value ? 'next' : undefined,
  })
}

function updateFilmQuery(
  values: Partial<
    Record<'date' | 'language' | 'format' | 'sort', string | undefined>
  >,
) {
  const query = mergeOwnedQuery(route.query, Object.keys(values), values)
  if (!queriesEqual(route.query, query)) router.replace({ query })
}

function hydrateRoute() {
  const requestedDate = calendarDate(singularQueryValue(route.query.date))
  selectedDate.value = isAvailableDate(requestedDate)
    ? requestedDate
    : fallbackDate()

  const requestedLanguage = singularQueryValue(route.query.language)
  activeLanguage.value =
    requestedLanguage === 'ALL'
      ? 'ALL'
      : (enumQueryValue(requestedLanguage, filmLanguageValues) ?? 'ALL')

  const requestedFormat = singularQueryValue(route.query.format)
  activeTechnology.value =
    requestedFormat === 'ALL'
      ? 'ALL'
      : requestedFormat && isShowtimeFormat(requestedFormat)
        ? requestedFormat
        : 'ALL'
  sortByNextShowtime.value = singularQueryValue(route.query.sort) === 'next'
  return filmQuery()
}

async function normalizeDynamicFilters() {
  const values: Record<string, string | undefined> = {}
  if (
    activeLanguage.value !== 'ALL' &&
    activeLanguage.value !== 'ORIGINAL' &&
    activeLanguage.value !== 'VOF' &&
    !languages.value.includes(activeLanguage.value)
  )
    values.language = undefined
  if (
    activeTechnology.value !== 'ALL' &&
    !technologyFormats.value.includes(activeTechnology.value)
  )
    values.format = undefined
  if (Object.keys(values).length === 0) return
  const query = mergeOwnedQuery(route.query, Object.keys(values), values)
  if (!queriesEqual(route.query, query)) await router.replace({ query })
}

function showtimeLabel(
  showtime: Showtime,
  theater: MovieShowtimesTheater,
  timingState: ShowtimeTimingState,
): string {
  return `Séance de ${formatParisTime(showtime.start_time)} à ${theaterDisplayName(theater)}${spokenNotes(sessionNotes(showtime))}${showtimeTimingSuffix(timingState)}`
}

function bookingLabel(
  showtime: Showtime,
  theater: MovieShowtimesTheater,
  timingState: ShowtimeTimingState,
): string {
  return `${showtimeLabel(showtime, theater, timingState)}, réserver`
}

function formatRoom(room: string): string {
  const roomName = room.trim().replace(/^salle\b\s*/i, '')
  return roomName ? `Salle ${roomName}` : 'Salle'
}

interface NationwideSeoState {
  schedule: MovieShowtimesResponse | null
}

async function loadSchedule() {
  if (isUnmounted) return
  // Wait for stable selection before reloading an existing movie. A new slug
  // can still load public evidence even when account synchronization failed.
  if (
    !preferences.isInitialized.value &&
    (schedule.value?.currently_screened ||
      (!schedule.value && !preferences.error.value))
  ) {
    pending.value = !preferences.error.value
    errorMessage.value = preferences.error.value ?? ''
    return
  }
  const key = scheduleKey()
  if (key === lastScheduleKey) return
  lastScheduleKey = key
  const currentRequest = ++requestId
  appendPending.value = false
  appendError.value = ''
  if (schedule.value)
    schedule.value = { ...schedule.value, theaters: [], pagination: null }
  if (!slug.value || !selectedDate.value) return
  const movieSlug = slug.value
  const requestedDate = selectedDate.value
  const selectedTheaters = preferences.activeTheaterIds.value.join(',')
  const filters = serverFilters()
  const isBroad = broadScope.value
  pending.value = true
  errorMessage.value = ''
  notFound.value = false

  try {
    // Resolve nationwide screening evidence before sending saved theater IDs.
    let response =
      isBroad && preferences.isInitialized.value
        ? await publicSchedule(movieSlug, requestedDate, filters)
        : await nationwideSchedule(movieSlug, requestedDate)
    if (currentRequest !== requestId) return
    if (response.movie.slug !== movieSlug) {
      await navigateTo(
        {
          path: `/film/${encodeURIComponent(response.movie.slug)}`,
          query: route.query,
        },
        { redirectCode: 308, replace: true },
      )
      return
    }
    if (response.currently_screened && !preferences.isInitialized.value) {
      schedule.value = { ...response, theaters: [] }
      errorMessage.value = preferences.error.value ?? ''
      lastScheduleKey = ''
      return
    }
    const theaterIds =
      response.currently_screened && !isBroad && selectedTheaters
        ? selectedTheaters
        : undefined
    if (theaterIds)
      response = await api.movieShowtimes(movieSlug, {
        date: requestedDate,
        theaters: theaterIds,
      })
    else if (response.currently_screened)
      response = await publicSchedule(movieSlug, requestedDate, filters)
    if (currentRequest !== requestId) return
    if (currentRequest === requestId) {
      schedule.value = response
      const responseDates = nonPastAvailableDates(response)
      const resolvedDate = resolvedAvailableDate(
        responseDates,
        selectedDate.value,
      )

      if (resolvedDate !== selectedDate.value && responseDates.length > 0) {
        selectedDate.value = resolvedDate
        lastScheduleKey = scheduleKey()
        const query = filmQuery()
        if (!queriesEqual(route.query, query)) await router.replace({ query })
        if (currentRequest !== requestId) return
        response = theaterIds
          ? await api.movieShowtimes(movieSlug, {
              date: resolvedDate,
              theaters: theaterIds,
            })
          : await publicSchedule(movieSlug, resolvedDate, filters)
      } else if (responseDates.length === 0) {
        selectedDate.value = today.value
        lastScheduleKey = scheduleKey()
      }
      if (currentRequest !== requestId) return
      schedule.value = response
      isPersonalizedSchedule.value = response.currently_screened && !isBroad
      const canonicalQuery = filmQuery()
      if (!queriesEqual(route.query, canonicalQuery))
        await router.replace({ query: canonicalQuery })
      await nextTick()
      if (isUnmounted || currentRequest !== requestId) return
      await normalizeDynamicFilters()
    }
  } catch (error) {
    if (currentRequest === requestId) {
      lastScheduleKey = ''
      notFound.value = isNotFoundError(error)
      if (notFound.value) {
        schedule.value = null
        isPersonalizedSchedule.value = false
      } else {
        errorMessage.value = getFrenchApiError(error)
      }
    }
  } finally {
    if (currentRequest === requestId)
      pending.value =
        !preferences.isInitialized.value &&
        !preferences.error.value &&
        schedule.value?.currently_screened === true
  }
}

async function broadenSearch() {
  if (!canBroadenSearch.value) return
  nationwideOverride.value = true
  resetPagination()
  await loadSchedule()
}

async function loadMore() {
  const loaded = schedule.value
  if (
    isUnmounted ||
    !preferences.isInitialized.value ||
    !broadScope.value ||
    pending.value ||
    appendPending.value ||
    !loaded?.pagination?.has_more
  )
    return
  const currentRequest = requestId
  const key = scheduleKey()
  const movieSlug = slug.value
  const date = selectedDate.value
  const filters = serverFilters()
  const nextPage = loaded.pagination.page + 1
  const valid = () =>
    !isUnmounted &&
    currentRequest === requestId &&
    key === scheduleKey() &&
    schedule.value?.pagination?.page === nextPage - 1
  appendPending.value = true
  appendError.value = ''
  try {
    const response = await api.movieShowtimes(movieSlug, {
      date,
      page: nextPage,
      ...filters,
    })
    if (!valid()) return
    if (response.catalog_revision !== loaded.catalog_revision) {
      for (const cacheKey of nationwideRequests.keys())
        if (cacheKey.startsWith(`${movieSlug}|${date}|`))
          nationwideRequests.delete(cacheKey)
      clearNuxtData((cacheKey) =>
        cacheKey.startsWith(`film-schedule:${movieSlug}|`),
      )
      resetPagination()
      await loadSchedule()
      return
    }
    const existingIds = new Set(loaded.theaters.map((theater) => theater.id))
    schedule.value = {
      ...response,
      theaters: [
        ...loaded.theaters,
        ...response.theaters.filter((theater) => !existingIds.has(theater.id)),
      ],
    }
  } catch (cause) {
    if (valid()) appendError.value = getFrenchApiError(cause)
  } finally {
    if (!isUnmounted && currentRequest === requestId && key === scheduleKey())
      appendPending.value = false
  }
}

async function applyRoute() {
  const canonicalQuery = hydrateRoute()
  if (!queriesEqual(route.query, canonicalQuery)) {
    await router.replace({ query: canonicalQuery })
    return
  }

  if (schedule.value && !schedule.value.currently_screened) return
  await loadSchedule()
}

async function initializePreferencesAndLoad() {
  if (schedule.value && !schedule.value.currently_screened) {
    isReady = true
    const query = hydrateRoute()
    if (!queriesEqual(route.query, query)) await router.replace({ query })
    return
  }
  isReady = true
  // Keep initial API failures visible until explicit retry.
  if (notFound.value || errorMessage.value) return
  if (!preferences.isInitialized.value) await preferences.initialize()
  if (!isReady) return
  await applyRoute()
}

async function refreshFilmDay() {
  const currentDay = todayInParis()
  if (currentDay === today.value) return
  today.value = currentDay
  resetPagination()
  if (isReady) await applyRoute()
}

function scheduleDayCheck() {
  if (dayCheckTimer) window.clearTimeout(dayCheckTimer)
  const delay = 60_000 - (Date.now() % 60_000)
  dayCheckTimer = window.setTimeout(() => {
    dayCheckTimer = undefined
    void refreshFilmDay()
    scheduleDayCheck()
  }, delay)
}

function handleVisibilityChange() {
  if (document.visibilityState !== 'visible') return
  void refreshFilmDay()
  scheduleDayCheck()
}

async function retryLoad() {
  lastScheduleKey = ''
  if (preferences.error.value) await preferences.retrySynchronization()
  else if (!preferences.isInitialized.value) await preferences.initialize()
  await loadSchedule()
}

hydrateRoute()
const initialFilters = serverFilters()
const initialScheduleKey = `${slug.value}|${selectedDate.value}|${initialFilters.language}|${initialFilters.format}|${initialFilters.sort}`
const initialRequestedDate = selectedDate.value
const nationwideSeo: NationwideSeoState = { schedule: null }
const initialResult = await useAsyncData(
  `film-schedule:${initialScheduleKey}`,
  async () => {
    try {
      const result = await loadInitialFilmSchedule({
        requestedDate: initialRequestedDate,
        today: today.value,
        fetchScoped: (date) => publicSchedule(slug.value, date, initialFilters),
        fetchNationwide: (date) => nationwideSchedule(slug.value, date),
        fetchBundle:
          import.meta.server && api.hasInternalApiIdentity
            ? (date) =>
                api.movieShowtimesBundle(slug.value, date, initialFilters)
            : undefined,
      })
      if (import.meta.server) nationwideSeo.schedule = result.nationwide
      return {
        kind: 'success' as const,
        schedule: result.scoped,
        nationwide: result.nationwide,
        selectedDate: result.selectedDate,
        errorMessage: '',
      }
    } catch (error) {
      if (error instanceof NationwideInitialScheduleError) {
        return {
          kind: isNotFoundError(error.upstreamCause)
            ? ('not-found' as const)
            : ('upstream-error' as const),
          schedule: null,
          selectedDate: error.selectedDate,
          errorMessage: getFrenchApiError(error.upstreamCause),
        }
      }
      if (isNotFoundError(error)) {
        return {
          kind: 'not-found' as const,
          schedule: null,
          selectedDate: selectedDate.value,
          errorMessage: '',
        }
      }
      return {
        kind: 'upstream-error' as const,
        schedule: null,
        selectedDate: selectedDate.value,
        errorMessage: getFrenchApiError(error),
      }
    }
  },
  { immediate: import.meta.server },
)

const initialState = initialResult.data.value
if (initialState?.kind === 'success') {
  nationwideRequests.set(
    `${slug.value}|${initialState.nationwide.date}|ALL|ALL|catalog`,
    Promise.resolve(initialState.nationwide),
  )
  nationwideRequests.set(
    `${slug.value}|${initialState.schedule.date}|${initialFilters.language}|${initialFilters.format}|${initialFilters.sort}`,
    Promise.resolve(initialState.schedule),
  )
}
const responseSlug = initialState?.schedule?.movie.slug
if (
  initialState?.kind === 'success' &&
  responseSlug &&
  responseSlug !== slug.value
) {
  await navigateTo(
    { path: `/film/${encodeURIComponent(responseSlug)}`, query: route.query },
    { redirectCode: 308, replace: true },
  )
}
schedule.value = initialState?.schedule ?? null
selectedDate.value = initialState?.selectedDate ?? selectedDate.value
notFound.value = initialState?.kind === 'not-found'
errorMessage.value = initialState?.errorMessage ?? ''
pending.value = false
if (import.meta.server && initialState?.kind !== 'success') {
  const event = useRequestEvent()
  if (event)
    setResponseStatus(event, initialState?.kind === 'not-found' ? 404 : 502)
}

watch(
  [
    () => preferences.activeTheaterIds.value.join(','),
    preferences.selectionScopeKey,
    preferences.isInitialized,
    preferences.error,
  ],
  (selection, previous) => {
    if (selection[0] !== previous[0] || selection[1] !== previous[1])
      nationwideOverride.value = false
    resetPagination()
  },
  { flush: 'sync' },
)
// Separate synchronous privacy invalidation from batched request admission.
watch(
  [
    () => preferences.activeTheaterIds.value.join(','),
    preferences.selectionScopeKey,
    preferences.isInitialized,
    preferences.error,
  ],
  () => {
    if (isReady && !notFound.value && !(errorMessage.value && !schedule.value))
      void applyRoute()
  },
)
watch(
  () => route.query,
  (query, previous) => {
    const changed = [
      'date',
      ...(broadScope.value ? ['language', 'format', 'sort'] : []),
    ].some(
      (key) =>
        singularQueryValue(query[key]) !== singularQueryValue(previous[key]),
    )
    if (isReady && changed) resetPagination()
  },
  { flush: 'sync' },
)
watch(
  () => route.query,
  () => {
    if (isReady) applyRoute()
  },
)
watch(
  [movieTitle, () => schedule.value?.movie.title],
  ([element], _, onCleanup) => {
    if (!element) return
    fitMovieTitle(element)

    let frame = 0
    const requestFit = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => fitMovieTitle(element))
    }

    let width = element.getBoundingClientRect().width
    const observer = new ResizeObserver(([entry]) => {
      if (!entry || entry.contentRect.width === width) return
      width = entry.contentRect.width
      requestFit()
    })
    observer.observe(element)
    window.addEventListener('resize', requestFit)
    document.fonts.addEventListener('loadingdone', requestFit)
    onCleanup(() => {
      observer.disconnect()
      window.removeEventListener('resize', requestFit)
      document.fonts.removeEventListener('loadingdone', requestFit)
      cancelAnimationFrame(frame)
    })
  },
  { flush: 'post' },
)
watch(
  () => schedule.value?.movie.overview,
  async () => {
    synopsisExpanded.value = false
    synopsisOverflows.value = false
    await nextTick()
    observeSynopsis()
  },
)
watch([backdropUrl, () => schedule.value?.movie.poster_url], () => {
  backdropFailed.value = false
  posterBackdropFailed.value = false
})
watch(slug, () => {
  nationwideOverride.value = false
  resetPagination()
  schedule.value = null
  isPersonalizedSchedule.value = false
  backdropFailed.value = false
  synopsisExpanded.value = false
  lastScheduleKey = ''
  if (isReady) applyRoute()
})

onMounted(() => {
  scheduleDayCheck()
  document.addEventListener('visibilitychange', handleVisibilityChange)
  nextTick(observeSynopsis)
  initializePreferencesAndLoad()
})
onBeforeUnmount(() => {
  isUnmounted = true
  isReady = false
  requestId++
  if (dayCheckTimer) window.clearTimeout(dayCheckTimer)
  synopsisResizeObserver?.disconnect()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})

const config = useRuntimeConfig()
const canonicalSlug = computed(() => schedule.value?.movie.slug ?? slug.value)
const canonicalUrl = computed(() =>
  absoluteSiteUrl(
    config.public.siteUrl,
    `/film/${encodeURIComponent(canonicalSlug.value)}`,
  ),
)
const fallbackImageUrl = absoluteSiteUrl(
  config.public.siteUrl,
  '/pwa-512x512.png',
)
const seoTitle = computed(() => {
  if (!schedule.value) return 'Séances du film - MesSeances'
  const title = schedule.value.movie.title
  if (isUpcomingFilm.value)
    return `${title} : prochainement au cinéma - MesSeances`
  if (schedule.value.release_status === 'unavailable')
    return `${title} - MesSeances`
  return `${title} : horaires et séances au cinéma - MesSeances`
})
const seoDescription = computed(() => {
  const movie = schedule.value?.movie
  if (!movie)
    return 'Consultez les séances, horaires et cinémas disponibles pour ce film sur MesSeances.'
  if (isUpcomingFilm.value)
    return (
      movie.overview?.trim() ||
      `${movie.title}, sortie au cinéma le ${frenchReleaseLabel.value}.`
    )
  if (schedule.value?.release_status === 'unavailable')
    return movie.overview?.trim() || `Retrouvez ${movie.title} sur MesSeances.`
  return (
    movie.overview?.trim() ||
    `Retrouvez toutes les séances de ${movie.title} et choisissez votre cinéma sur MesSeances.`
  )
})
const seoImageUrl = computed(
  () =>
    safeBackdropUrl(schedule.value?.backdrop_url) ??
    safePosterUrl(schedule.value?.movie.poster_url) ??
    fallbackImageUrl,
)
const robots = computed(() =>
  schedule.value &&
  schedule.value.movie.slug === slug.value &&
  Object.keys(route.query).length === 0 &&
  !errorMessage.value &&
  !notFound.value &&
  isIndexableMovie(schedule.value.movie, schedule.value.currently_screened)
    ? 'index,follow'
    : 'noindex,follow',
)
useSeoMeta({
  robots,
  title: seoTitle,
  description: seoDescription,
  ogTitle: seoTitle,
  ogDescription: seoDescription,
  ogUrl: canonicalUrl,
  ogType: () => (schedule.value?.movie.non_film ? 'website' : 'video.movie'),
  ogImage: seoImageUrl,
  ogSiteName: 'MesSeances',
  ogLocale: 'fr_FR',
  twitterCard: 'summary_large_image',
  twitterTitle: seoTitle,
  twitterDescription: seoDescription,
  twitterImage: seoImageUrl,
})
useHead(() => ({
  link: notFound.value
    ? [{ rel: 'canonical', href: canonicalUrl.value }]
    : [
        { rel: 'canonical', href: canonicalUrl.value },
        {
          rel: 'alternate',
          type: 'text/markdown',
          href: `${canonicalUrl.value}.md`,
          title: 'Version Markdown pour agents IA',
        },
      ],
}))
const serverNationwideSchedule = nationwideSeo.schedule
if (
  import.meta.server &&
  initialState?.kind === 'success' &&
  responseSlug === slug.value &&
  serverNationwideSchedule
) {
  const filmJsonLd = serializeJsonLd(
    buildFilmJsonLd(serverNationwideSchedule, {
      movieUrl: canonicalUrl.value,
      siteUrl: config.public.siteUrl,
      datePublished: releaseDateLabel.value
        ? (serverNationwideSchedule.movie.release_date ?? undefined)
        : undefined,
      tmdbUrl: tmdbUrl.value || undefined,
    }),
  )
  useHead({
    script: [
      {
        key: 'film-jsonld',
        type: 'application/ld+json',
        innerHTML: filmJsonLd,
      },
    ],
  })
}
</script>

<template>
  <main
    id="film-catalog"
    :aria-busy="pending"
    class="mx-auto max-w-[1440px] bg-[#f8f7f2] px-4 py-8 [background-image:linear-gradient(rgba(39,39,42,0.07)_1px,transparent_1px),linear-gradient(90deg,rgba(39,39,42,0.07)_1px,transparent_1px)] [background-size:28px_28px] sm:px-6 sm:py-10 lg:px-10 lg:py-14"
  >
    <SkeletonStatus v-if="pending && !schedule" label="Chargement des séances…">
      <div class="mb-6 flex min-h-6 items-center gap-3">
        <div class="skeleton h-3 w-16" />
        <div class="skeleton h-3 w-12" />
        <div class="skeleton h-3 w-32" />
      </div>
      <div
        class="grid gap-7 border-2 border-ink/20 bg-surface p-5 sm:grid-cols-[180px_minmax(0,1fr)] sm:items-end sm:p-7 lg:grid-cols-[220px_minmax(0,1fr)] lg:gap-10 lg:p-10"
      >
        <div
          class="skeleton mx-auto aspect-[2/3] w-40 border-2 border-ink/20 sm:mx-0 sm:w-[180px] lg:w-[220px]"
        />
        <div class="min-w-0 space-y-4">
          <div class="skeleton h-12 w-4/5 sm:h-16 lg:h-24" />
          <div class="skeleton h-5 w-1/2" />
          <div class="flex flex-wrap gap-2 pt-2">
            <div class="skeleton h-6 w-16" />
            <div class="skeleton h-6 w-20" />
            <div class="skeleton h-6 w-14" />
          </div>
        </div>
      </div>
      <ShowtimeGroupsSkeleton class="mt-10" />
    </SkeletonStatus>

    <EditorialStatePanel
      v-else-if="notFound"
      semantic="alert"
      size="detail"
      shadow="large"
      class="film-state font-extrabold"
    >
      <template #icon><Film :size="36" aria-hidden="true" /></template>
      <template #heading
        ><div>
          <p class="text-2xl font-black tracking-[-0.04em] text-ink">
            Film introuvable
          </p>
          <p class="mt-1 text-sm">
            Ce film n’est pas disponible dans le catalogue actuel.
          </p>
        </div></template
      >
      <template #actions
        ><NuxtLink
          to="/films"
          class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-4 py-[0.65rem] font-mono text-[0.68rem] font-extrabold tracking-[0.08em] text-surface uppercase hover:bg-primary"
          >Voir les films</NuxtLink
        ></template
      >
    </EditorialStatePanel>

    <EditorialStatePanel
      v-else-if="errorMessage && !schedule"
      semantic="alert"
      size="detail"
      shadow="large"
      class="film-state font-extrabold"
    >
      <template #icon
        ><AlertTriangle
          :size="34"
          class="text-primary"
          aria-hidden="true"
        /></template
      >
      <p class="max-w-lg">{{ errorMessage }}</p>
      <template #actions
        ><div class="flex flex-wrap justify-center gap-3">
          <button
            v-if="!preferences.isInitialized.value || preferences.activeTheaterIds.value.length"
            type="button"
            class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-4 py-[0.65rem] font-mono text-[0.68rem] font-extrabold tracking-[0.08em] text-surface uppercase hover:bg-primary"
            @click="retryLoad"
          >
            <RefreshCw :size="17" aria-hidden="true" />
            Réessayer
          </button>
          <NuxtLink
            to="/cinemas"
            class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-surface px-4 py-[0.65rem] font-mono text-[0.68rem] font-extrabold tracking-[0.08em] text-ink uppercase hover:bg-highlight"
          >
            Mes cinémas
          </NuxtLink>
        </div></template
      >
    </EditorialStatePanel>

    <template v-else-if="schedule">
      <Breadcrumbs
        variant="film"
        :items="[
          { label: 'Accueil', to: '/' },
          { label: 'Films', to: '/films' },
          { label: schedule.movie.title }
        ]"
      />
      <header
        class="movie-hero relative grid gap-7 overflow-hidden border-2 border-ink p-5 shadow-[8px_8px_0_#27272a] sm:grid-cols-[180px_minmax(0,1fr)] sm:items-end sm:p-7 lg:grid-cols-[220px_minmax(0,1fr)] lg:gap-10 lg:p-10"
        :class="backdropAvailable ? 'isolate text-white' : 'bg-surface'"
      >
        <img
          v-if="backdropAvailable"
          :key="heroBackdropUrl ?? undefined"
          :src="heroBackdropUrl ?? undefined"
          alt=""
          aria-hidden="true"
          fetchpriority="high"
          class="absolute inset-0 -z-20 size-full object-cover"
          :class="usePosterBackdrop ? 'scale-110 blur-xl' : undefined"
          @error="handleBackdropError"
        >
        <div
          v-if="backdropAvailable"
          class="absolute inset-0 -z-10 bg-black/80"
          aria-hidden="true"
        />
        <div
          class="absolute right-4 top-4 z-20 flex flex-col items-end gap-3.5 sm:right-6 sm:top-6 sm:gap-[18px] lg:right-8 lg:top-8"
        >
          <!-- Above the rating, which the links menu covers when open. -->
          <div
            class="relative z-10 flex flex-col-reverse items-center gap-3 sm:flex-row"
          >
            <NuxtLink
              :to="{ path: '/statistiques', query: { period: 'all', film: schedule.movie.slug } }"
              rel="nofollow"
              aria-label="Statistiques"
              title="Statistiques"
              class="inline-flex size-11 shrink-0 items-center justify-center border-2 border-ink bg-surface text-ink shadow-[3px_3px_0_#27272a] hover:bg-highlight focus-visible:outline-3 focus-visible:outline-offset-3"
              :class="backdropAvailable ? 'focus-visible:outline-white' : 'focus-visible:outline-ink'"
            >
              <ChartNoAxesCombined :size="20" aria-hidden="true" />
            </NuxtLink>
            <MovieExternalLinksMenu
              :links="externalLinks"
              :movie-title="schedule.movie.title"
            />
          </div>
          <MovieRating
            v-if="schedule.movie.tmdb_id"
            :key="schedule.movie.slug"
            :slug="schedule.movie.slug"
            :on-dark="backdropAvailable"
          />
        </div>
        <div
          class="relative z-10 mx-auto aspect-[2/3] w-40 max-w-[calc(100%_-_7rem)] overflow-hidden border-2 border-ink bg-[#e8e6de] shadow-[8px_8px_0_#27272a] sm:mx-0 sm:w-[180px] sm:max-w-none lg:w-[220px]"
        >
          <FilmPoster
            :src="schedule.movie.poster_url"
            :movie-title="schedule.movie.title"
            :movie-slug="schedule.movie.slug"
            :reset-key="slug"
          />
        </div>
        <div
          class="min-w-0"
          :class="[backdropAvailable ? 'relative z-10' : undefined, externalLinks.length ? 'sm:pr-28' : 'sm:pr-16']"
        >
          <h1
            class="text-[clamp(3rem,7vw,7rem)] leading-[0.82] font-black tracking-[-0.075em] uppercase [overflow-wrap:anywhere]"
            :class="backdropAvailable ? 'text-white' : 'text-ink'"
            ref="movieTitle"
          >
            {{ schedule.movie.title }}
          </h1>
          <p
            v-if="originalTitleSubtitle || movieDirectors.length"
            class="mt-3 text-lg leading-snug opacity-70 sm:text-xl [overflow-wrap:anywhere]"
            :class="backdropAvailable ? 'text-white' : 'text-ink'"
          >
            <span v-if="originalTitleSubtitle">{{
              originalTitleSubtitle
            }}</span>
            <template v-if="movieDirectors.length">
              <span>{{ originalTitleSubtitle ? ', par ' : 'Par ' }}</span>
              <template
                v-for="(director, index) in movieDirectors"
                :key="director.id"
              >
                <NuxtLink
                  :to="{ path: '/films', query: { directors: String(director.id) }, hash: '#tous-les-films' }"
                  class="font-bold underline decoration-2 underline-offset-4 hover:decoration-highlight focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-current"
                  :title="`Voir les films de ${director.name} à l’affiche`"
                  >{{
                    director.name
                  }}</NuxtLink
                ><span>{{ directorSeparator(index) }}</span>
              </template>
            </template>
          </p>
          <div
            class="mt-6 flex flex-wrap items-center gap-2 font-mono text-[10px] font-bold uppercase tracking-[0.1em]"
            :class="backdropAvailable ? 'text-white' : 'text-ink'"
          >
            <span
              v-if="kindBadge"
              class="border-2 bg-ink px-[0.55rem] py-[0.35rem] leading-none text-white"
              :class="backdropAvailable ? 'border-white' : 'border-ink'"
              >{{
                kindBadge
              }}</span
            >
            <span
              v-if="schedule.movie.runtime_minutes > 0"
              class="border-2 border-ink bg-[#ffcf3f] px-[0.55rem] py-[0.35rem] leading-none text-ink"
              >{{
                formatRuntime(schedule.movie.runtime_minutes)
              }}</span
            >
            <time
              v-if="isUpcomingFilm && frenchReleaseLabel"
              :datetime="schedule.movie.french_release_date!"
              class="border-2 border-ink bg-[#ffcf3f] px-[0.55rem] py-[0.35rem] leading-none text-ink"
              >Sortie le {{ frenchReleaseLabel }}</time
            >
            <template v-else-if="releaseDateLabel">
              <time
                :datetime="schedule.movie.release_date!"
                class="border-2 border-ink bg-[#ffcf3f] px-[0.55rem] py-[0.35rem] leading-none text-ink"
                >{{
                  releaseDateLabel
                }}</time
              >
            </template>
          </div>
          <ul
            v-if="schedule.movie.genres.length"
            class="mt-3 flex flex-wrap gap-2"
            aria-label="Genres"
          >
            <li v-for="genre in schedule.movie.genres" :key="genre">
              <NuxtLink
                :to="{ path: '/films', query: { genres: genre }, hash: isUpcomingFilm ? undefined : '#tous-les-films' }"
                class="block border-2 border-ink bg-surface px-[0.55rem] py-[0.35rem] text-[0.7rem] leading-none font-extrabold text-ink hover:bg-highlight focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-current"
              >
                {{ genre }}
              </NuxtLink>
            </li>
          </ul>
          <div class="flex flex-wrap items-start gap-3">
            <MovieTrailer
              :movie-title="schedule.movie.title"
              :fallback="schedule.movie.trailer"
              :vf-youtube-key="schedule.movie.trailer_vf_youtube_key"
              :vo-youtube-key="schedule.movie.trailer_vo_youtube_key"
            />
            <div class="mt-5 flex items-start gap-3" aria-label="Ma collection">
              <WatchlistButton :slug="schedule.movie.slug" />
              <WatchedButton :slug="schedule.movie.slug" />
            </div>
          </div>
          <div
            v-if="schedule.movie.overview?.trim()"
            class="mt-7 max-w-3xl border-l-2 pl-4"
            :class="backdropAvailable ? 'border-white' : 'border-ink'"
          >
            <h2
              class="font-mono text-[10px] font-bold uppercase tracking-[0.18em]"
              :class="backdropAvailable ? 'text-white/70' : 'text-muted'"
            >
              Synopsis
            </h2>
            <button
              ref="synopsisText"
              type="button"
              class="mt-2 w-full appearance-none border-0 bg-transparent p-0 text-left text-sm font-medium leading-6 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-current sm:text-base"
              :class="[
                backdropAvailable ? 'text-white/90' : 'text-ink',
                synopsisExpanded ? 'block' : 'line-clamp-3',
                synopsisOverflows ? 'cursor-pointer' : 'cursor-text'
              ]"
              :disabled="!synopsisOverflows"
              :aria-expanded="synopsisOverflows ? synopsisExpanded : undefined"
              @click="toggleSynopsis"
            >
              {{ schedule.movie.overview }}
            </button>
          </div>
        </div>
      </header>

      <section
        v-if="hasNoSessions"
        class="mt-12 border-t-2 border-ink py-8"
        aria-labelledby="release-state-heading"
      >
        <h2
          id="release-state-heading"
          class="text-3xl font-black tracking-tight"
        >
          {{
            isUpcomingFilm ? 'Séances à venir' : schedule.release_status === 'unavailable' ? 'Aucune séance disponible' : 'Aucune séance programmée pour le moment.'
          }}
        </h2>
        <p
          v-if="isUpcomingFilm && frenchReleaseLabel"
          class="mt-4 font-mono text-sm font-bold"
        >
          Sortie le
          <time :datetime="schedule.movie.french_release_date!">{{
            frenchReleaseLabel
          }}</time>
        </p>
        <NuxtLink
          v-if="isUpcomingFilm"
          to="/films/prochainement"
          class="mt-6 inline-flex min-h-11 items-center font-bold underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-3 focus-visible:outline-ink"
          >Voir les prochaines sorties</NuxtLink
        >
      </section>
      <section
        v-if="!hasNoSessions"
        class="schedule-section mt-6 pt-4 sm:mt-10 sm:pt-0"
        aria-labelledby="schedule-heading"
      >
        <div
          class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 border-b-2 border-ink pb-3 sm:flex sm:items-end sm:gap-6 sm:pb-5"
        >
          <div class="min-w-0 sm:mr-auto">
            <h2
              id="schedule-heading"
              class="flex flex-wrap items-baseline gap-x-3 text-3xl font-black tracking-[-0.05em] text-ink sm:text-5xl"
            >
              <span>Séances</span>
              <span
                class="font-mono text-xs font-bold uppercase tracking-[0.1em] text-muted"
                >{{ visibleShowtimeCount }}
                horaire{{ visibleShowtimeCount === 1 ? '' : 's' }}</span
              >
            </h2>
            <p
              class="mt-1 font-mono text-[11px] font-bold uppercase tracking-[0.1em] capitalize text-muted sm:mt-2"
            >
              {{ formatLongDateWithYear(selectedDate) }}
            </p>
          </div>
          <div
            class="col-start-1 row-start-2 flex min-h-11 min-w-0 flex-wrap items-center gap-3 sm:min-h-0 sm:justify-end sm:self-end"
          >
            <SharedTheaterAction
              v-if="preferences.isInitialized.value && preferences.isSharedSelectionDifferent.value"
              v-slot="{ pending: restorePending, errorMessage: restoreError, restoreSavedTheaters }"
            >
              <div
                class="flex shrink-0 flex-col items-end gap-1"
                aria-live="polite"
              >
                <button
                  type="button"
                  class="inline-block border-b-2 border-current pb-[0.2rem] font-mono text-[0.68rem] font-extrabold tracking-[0.1em] uppercase disabled:cursor-wait disabled:opacity-[0.65]"
                  :disabled="restorePending"
                  :aria-busy="restorePending"
                  @click="restoreSavedTheaters"
                >
                  {{
                    restorePending ? 'Restauration…' : 'Utiliser mes cinémas'
                  }}
                </button>
                <span
                  v-if="restoreError"
                  class="max-w-72 text-right text-xs font-bold text-red-800"
                  role="alert"
                  >{{
                    restoreError
                  }}</span
                >
              </div>
            </SharedTheaterAction>
            <NuxtLink
              v-else
              to="/cinemas"
              class="inline-block shrink-0 border-b-2 border-current pb-[0.2rem] font-mono text-[0.68rem] font-extrabold tracking-[0.1em] uppercase"
              >Modifier mes cinémas</NuxtLink
            >
          </div>
          <ShareButton class="col-start-2 row-start-1 row-span-2 shrink-0" />
        </div>
        <NearbyTheaterBar :nearby="nearby" />

        <div
          class="filter-dock sticky top-0 z-20 -mx-4 mt-3 border-y-2 border-ink bg-[#f1efe8]/95 shadow-[0_6px_0_#27272a] backdrop-blur sm:-mx-6 sm:mt-5 lg:hidden"
        >
          <div class="grid grid-cols-3 divide-x-2 divide-ink">
            <button
              id="mobile-date-trigger"
              ref="mobileDateTrigger"
              type="button"
              class="flex min-h-12 min-w-0 items-center justify-center gap-[0.4rem] p-2 font-mono text-[0.65rem] font-black uppercase hover:bg-[#e8e6de]"
              aria-controls="mobile-date-panel"
              :aria-expanded="openMobilePanel === 'date'"
              :aria-label="`Choisir une date, sélection actuelle : ${formatDateLabel(selectedDate)}`"
              @click="toggleMobilePanel('date')"
            >
              <CalendarDays :size="17" class="shrink-0" aria-hidden="true" />
              <span class="flex min-w-0 flex-col leading-[1.1]">
                <span>Date</span>
                <span class="truncate text-[0.58rem] text-muted">{{
                  formatDateLabel(selectedDate)
                }}</span>
              </span>
            </button>
            <button
              id="mobile-filter-trigger"
              ref="mobileFilterTrigger"
              type="button"
              class="flex min-h-12 min-w-0 items-center justify-center gap-[0.4rem] p-2 font-mono text-[0.65rem] font-black uppercase hover:bg-[#e8e6de]"
              aria-controls="mobile-filter-panel"
              :aria-expanded="openMobilePanel === 'filters'"
              :aria-label="`Filtres, sélection actuelle : ${activeFilterSummary}`"
              @click="toggleMobilePanel('filters')"
            >
              <SlidersHorizontal
                :size="17"
                class="shrink-0"
                aria-hidden="true"
              />
              <span class="flex min-w-0 flex-col leading-[1.1]">
                <span>Filtres</span>
                <LanguageText
                  class="truncate text-[0.58rem] text-muted"
                  :text="activeFilterSummary"
                  :focusable="false"
                />
              </span>
            </button>
            <button
              type="button"
              class="flex min-h-12 min-w-0 items-center justify-center gap-[0.4rem] p-2 font-mono text-[0.65rem] font-black uppercase hover:bg-[#e8e6de]"
              :class="sortByNextShowtime ? 'bg-ink text-surface hover:bg-ink' : undefined"
              :aria-pressed="sortByNextShowtime"
              aria-label="Trier les cinémas par prochain horaire"
              @click="updateFilmQuery({ sort: sortByNextShowtime ? undefined : 'next' })"
            >
              <ArrowDownUp :size="17" class="shrink-0" aria-hidden="true" />
              <span class="min-w-0 truncate">Horaire</span>
            </button>
          </div>

          <div
            v-show="openMobilePanel === 'date'"
            id="mobile-date-panel"
            class="border-t-2 border-ink px-4 py-3 sm:px-6"
            @keydown.esc.stop="closeMobilePanel($event)"
          >
            <ShowtimeDateBar
              v-if="hasAvailableDates"
              :selected-date="selectedDate"
              :available-dates="availableDates"
              :today="today"
              mobile-tabs="all"
              :date-href="filmDateHref"
              @select="selectMobileDate"
            />
            <span
              v-else
              class="inline-flex h-11 items-center font-mono text-xs font-bold uppercase"
              >Aucune date disponible</span
            >
          </div>

          <div
            v-show="openMobilePanel === 'filters'"
            id="mobile-filter-panel"
            class="space-y-3 border-t-2 border-ink px-4 py-3 sm:px-6"
            @keydown.esc.stop="closeMobilePanel($event)"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span
                id="mobile-language-filter-label"
                class="shrink-0 font-mono text-[0.58rem] font-black uppercase tracking-[0.12em]"
                >Langue</span
              >
              <div
                class="flex max-w-full gap-1 overflow-x-auto"
                role="group"
                aria-labelledby="mobile-language-filter-label"
              >
                <button
                  v-for="option in languageOptions"
                  :key="option.value"
                  type="button"
                  class="inline-flex min-h-8 shrink-0 items-center gap-[0.3rem] border-[1.5px] border-ink px-[0.55rem] py-[0.35rem] text-[0.72rem] font-extrabold"
                  :class="activeLanguage === option.value ? 'bg-ink text-surface' : 'bg-transparent hover:bg-[#e8e6de]'"
                  :aria-pressed="activeLanguage === option.value"
                  @click="updateFilmQuery({ language: option.value === 'ALL' ? undefined : option.value })"
                >
                  <LanguageText :text="option.label" :focusable="false" />
                </button>
              </div>
            </div>
            <div
              v-if="technologyFormats.length > 1"
              class="flex flex-wrap items-center gap-2"
            >
              <span
                id="mobile-technology-filter-label"
                class="shrink-0 font-mono text-[0.58rem] font-black uppercase tracking-[0.12em]"
                >Format</span
              >
              <div
                class="flex max-w-full gap-1 overflow-x-auto"
                role="group"
                aria-labelledby="mobile-technology-filter-label"
              >
                <button
                  v-for="option in technologyOptions"
                  :key="option.value"
                  type="button"
                  class="inline-flex min-h-8 shrink-0 items-center gap-[0.3rem] border-[1.5px] border-ink px-[0.55rem] py-[0.35rem] text-[0.72rem] font-extrabold"
                  :class="activeTechnology === option.value ? 'bg-ink text-surface' : 'bg-transparent hover:bg-[#e8e6de]'"
                  :aria-pressed="activeTechnology === option.value"
                  @click="updateFilmQuery({ format: option.value === 'ALL' ? undefined : option.value })"
                >
                  {{ option.label }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <div
          class="filter-dock sticky top-[4.5rem] z-20 -mx-10 mt-5 hidden border-y-2 border-ink bg-[#f1efe8]/95 px-10 py-4 shadow-[0_6px_0_#27272a] backdrop-blur lg:block"
        >
          <div class="flex min-w-0 items-center gap-3">
            <ShowtimeDateBar
              v-if="hasAvailableDates"
              :selected-date="selectedDate"
              :available-dates="availableDates"
              :today="today"
              :date-href="filmDateHref"
              @select="updateFilmQuery({ date: $event === fallbackDate() ? undefined : $event })"
            />
            <span
              v-else
              class="inline-flex h-10 items-center font-mono text-xs font-bold uppercase"
              >Aucune date disponible</span
            >
            <button
              type="button"
              class="ml-auto inline-flex h-10 shrink-0 items-center gap-2 border-2 border-ink px-4 font-mono text-[10px] font-black uppercase tracking-[0.06em] focus-visible:z-[1] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
              :class="desktopFiltersOpen ? 'bg-ink text-surface shadow-[inset_0_-3px_0_var(--color-highlight)]' : 'bg-surface hover:bg-[#e8e6de]'"
              aria-controls="desktop-filter-panel"
              :aria-expanded="desktopFiltersOpen"
              :aria-label="`Filtres, sélection actuelle : ${activeFilterSummary}`"
              @click="desktopFiltersOpen = !desktopFiltersOpen"
            >
              <SlidersHorizontal :size="16" aria-hidden="true" />
              <span class="whitespace-nowrap">Filtres</span>
              <span
                v-if="activeFilterCount"
                class="grid size-5 place-items-center border-[1.5px] border-current text-[10px] leading-none"
                aria-hidden="true"
                >{{
                  activeFilterCount
                }}</span
              >
            </button>
            <button
              type="button"
              class="inline-flex h-10 shrink-0 items-center gap-2 border-2 border-ink px-4 font-mono text-[10px] font-black uppercase tracking-[0.06em] focus-visible:z-[1] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
              :class="sortByNextShowtime ? 'bg-ink text-surface shadow-[inset_0_-3px_0_var(--color-highlight)]' : 'bg-surface hover:bg-[#e8e6de]'"
              :aria-pressed="sortByNextShowtime"
              aria-label="Trier les cinémas par prochain horaire"
              @click="updateFilmQuery({ sort: sortByNextShowtime ? undefined : 'next' })"
            >
              <ArrowDownUp :size="16" aria-hidden="true" />
              <span class="whitespace-nowrap">Prochain horaire</span>
            </button>
          </div>

          <div
            v-show="desktopFiltersOpen"
            id="desktop-filter-panel"
            class="mt-3 flex flex-col gap-2 border-t-2 border-ink/30 pt-3"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span
                id="language-filter-label"
                class="shrink-0 font-mono text-[0.58rem] font-black uppercase tracking-[0.12em]"
                >Langue</span
              >
              <div
                class="flex max-w-full gap-1 overflow-x-auto"
                role="group"
                aria-labelledby="language-filter-label"
              >
                <button
                  v-for="option in languageOptions"
                  :key="option.value"
                  type="button"
                  class="inline-flex min-h-8 shrink-0 items-center gap-[0.3rem] border-[1.5px] border-ink px-[0.55rem] py-[0.35rem] text-[0.72rem] font-extrabold"
                  :class="activeLanguage === option.value ? 'bg-ink text-surface' : 'bg-transparent hover:bg-[#e8e6de]'"
                  :aria-pressed="activeLanguage === option.value"
                  @click="updateFilmQuery({ language: option.value === 'ALL' ? undefined : option.value })"
                >
                  <LanguageText :text="option.label" :focusable="false" />
                </button>
              </div>
            </div>
            <div class="flex min-w-0 items-center gap-2">
              <template v-if="technologyFormats.length > 1">
                <span
                  id="technology-filter-label"
                  class="shrink-0 font-mono text-[0.58rem] font-black uppercase tracking-[0.12em]"
                  >Format</span
                >
                <div
                  class="flex min-w-0 gap-1 overflow-x-auto"
                  role="group"
                  aria-labelledby="technology-filter-label"
                >
                  <button
                    v-for="option in technologyOptions"
                    :key="option.value"
                    type="button"
                    class="inline-flex min-h-8 shrink-0 items-center gap-[0.3rem] border-[1.5px] border-ink px-[0.55rem] py-[0.35rem] text-[0.72rem] font-extrabold"
                    :class="activeTechnology === option.value ? 'bg-ink text-surface' : 'bg-transparent hover:bg-[#e8e6de]'"
                    :aria-pressed="activeTechnology === option.value"
                    @click="updateFilmQuery({ format: option.value === 'ALL' ? undefined : option.value })"
                  >
                    {{ option.label }}
                  </button>
                </div>
              </template>
            </div>
          </div>
        </div>

        <div
          id="showtime-panel"
          role="tabpanel"
          :aria-label="`Séances du ${formatLongDate(selectedDate)}`"
          :aria-busy="pending"
        >
          <SkeletonStatus v-if="pending" label="Chargement des séances…">
            <ShowtimeGroupsSkeleton class="mt-10" />
          </SkeletonStatus>

          <EditorialStatePanel
            v-else-if="errorMessage"
            semantic="alert"
            size="detail"
            shadow="large"
            class="film-state mt-10 font-extrabold"
          >
            <template #icon
              ><AlertTriangle
                :size="34"
                class="text-primary"
                aria-hidden="true"
              /></template
            >
            <p class="max-w-lg">{{ errorMessage }}</p>
            <template #actions
              ><button
                type="button"
                class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-4 py-[0.65rem] font-mono text-[0.68rem] font-extrabold tracking-[0.08em] text-surface uppercase hover:bg-primary"
                @click="retryLoad"
              >
                <RefreshCw :size="17" aria-hidden="true" />
                Réessayer
              </button></template
            >
          </EditorialStatePanel>

          <EditorialStatePanel
            v-else-if="isEndedFilm"
            size="detail"
            shadow="large"
            class="film-state mt-10 font-extrabold"
          >
            <template #icon
              ><CalendarDays :size="36" aria-hidden="true" /></template
            >
            <p>Aucune séance programmée pour le moment.</p>
          </EditorialStatePanel>

          <EditorialStatePanel
            v-else-if="!hasAvailableDates"
            size="detail"
            shadow="large"
            class="film-state mt-10 font-extrabold"
          >
            <template #icon
              ><CalendarDays :size="36" aria-hidden="true" /></template
            >
            <p>
              {{
                nearby.active.value
                  ? `Aucune séance de ce film dans les cinémas à moins de ${nearby.radiusKm} km.`
                  : 'Aucune date de séance disponible pour ce film dans ces cinémas.'
              }}
            </p>
            <template v-if="canBroadenSearch" #actions
              ><button
                type="button"
                class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-4 py-[0.65rem] font-mono text-[0.68rem] font-extrabold tracking-[0.08em] text-surface uppercase hover:bg-primary focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
                @click="nearby.active.value ? nearby.stop() : broadenSearch()"
              >
                Rechercher dans toute la France
              </button></template
            >
          </EditorialStatePanel>

          <EditorialStatePanel
            v-else-if="schedule.theaters.length === 0 && activeLanguage === 'ALL' && activeTechnology === 'ALL'"
            size="detail"
            shadow="large"
            class="film-state mt-10 font-extrabold"
          >
            <template #icon
              ><CalendarDays :size="36" aria-hidden="true" /></template
            >
            <p>
              {{
                nearby.active.value
                  ? `Aucune séance à moins de ${nearby.radiusKm} km à cette date.`
                  : isPersonalizedSchedule
                    ? 'Aucune séance dans ces cinémas à cette date.'
                    : 'Aucune séance à cette date.'
              }}
            </p>
          </EditorialStatePanel>

          <EditorialStatePanel
            v-else-if="visibleTheaters.length === 0"
            size="detail"
            shadow="large"
            class="film-state mt-10 font-extrabold"
          >
            <template #icon
              ><CalendarDays :size="36" aria-hidden="true" /></template
            >
            <p>Aucune séance ne correspond à ces filtres.</p>
            <template #actions
              ><button
                type="button"
                class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-4 py-[0.65rem] font-mono text-[0.68rem] font-extrabold tracking-[0.08em] text-surface uppercase hover:bg-primary"
                @click="resetFilters"
              >
                Voir toutes les séances
              </button></template
            >
          </EditorialStatePanel>

          <div v-else class="mt-10 space-y-10">
            <section
              v-for="theater in visibleTheaters"
              :key="theater.id"
              class="theater-section border-2 border-ink bg-surface shadow-[7px_7px_0_#27272a]"
              :aria-labelledby="`theater-${theater.id}`"
            >
              <div
                class="flex flex-wrap items-center justify-between gap-2 border-b-2 border-ink bg-[#f1efe8] px-4 py-4 sm:px-6"
              >
                <h3
                  :id="`theater-${theater.id}`"
                  class="text-xl font-black tracking-[-0.035em] text-ink sm:text-2xl"
                >
                  <TheaterName
                    :name="theaterDisplayName(theater)"
                    :provider="theater.provider"
                    :theater-id="theater.id"
                    :cinema-url="`/cinema/${encodeURIComponent(theater.slug)}`"
                    :movie-url="theater.movie_url"
                    :movie-title="schedule.movie.title"
                  />
                </h3>
                <div class="flex flex-wrap items-center gap-x-3">
                  <NuxtLink
                    :to="`/ville/${encodeURIComponent(theater.city_slug)}`"
                    class="flex min-h-11 items-center gap-1.5 font-mono text-[10px] font-bold uppercase tracking-[0.12em] text-ink underline decoration-2 underline-offset-4 hover:text-primary"
                    ><MapPin :size="15" aria-hidden="true" />
                    {{ theater.city }}</NuxtLink
                  >
                  <span
                    v-if="nearby.active.value && formatTheaterDistance(nearby.distances.value.get(theater.id) ?? null)"
                    class="font-mono text-[10px] font-bold uppercase tracking-[0.12em] text-muted"
                    >à
                    {{
                      formatTheaterDistance(nearby.distances.value.get(theater.id) ?? null)
                    }}</span
                  >
                </div>
              </div>

              <ul
                class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3 p-4 sm:grid-cols-[repeat(auto-fill,minmax(180px,1fr))] sm:gap-4 sm:p-6"
              >
                <li
                  v-for="showtime in theater.showtimes"
                  :key="showtime.id"
                  class="relative min-w-0"
                >
                  <BookingLink
                    v-slot="{ available, kind, label }"
                    :url="showtime.booking_url"
                    :provider="showtime.provider"
                    :showtime-id="showtime.id"
                    :theater-id="theater.id"
                    :start-time="showtime.start_time"
                    :aria-label="bookingLabel(showtime, theater, showtime.timingState)"
                    :details-label="showtimeLabel(showtime, theater, showtime.timingState)"
                    :details-controls="showtimeInspector.panelId"
                    :details-expanded="showtimeInspector.isOpen(showtime.inspector.key)"
                    unstyled
                    class="showtime-card group relative flex h-full min-h-32 w-full scroll-mt-[19rem] flex-col items-start justify-between border-2 p-3 text-left lg:scroll-mt-52"
                    :class="showtime.timingState === 'past' ? 'opacity-60' : showtime.timingState === 'warning' ? 'outline-[3px] outline-offset-2 outline-[#f59e0b]' : undefined"
                    :available-class="showtime.timingState === 'past' ? 'border-ink bg-surface text-ink' : 'border-ink bg-surface text-ink shadow-[4px_4px_0_#27272a] hover:bg-[#f1efe8]'"
                    unavailable-class="border-dashed border-muted bg-[#e8e6de] text-muted shadow-none"
                    @open-details="showtimeInspector.open(showtime.inspector, $event)"
                  >
                    <div
                      class="flex w-full items-baseline justify-between gap-2"
                    >
                      <span class="text-2xl font-black tracking-[-0.045em]">{{
                        formatParisTime(showtime.start_time)
                      }}</span>
                      <span
                        v-if="showtime.end && !showtime.end.estimated"
                        class="font-mono text-[9px] font-bold uppercase text-muted"
                        >fin
                        <ShowtimeEndTime
                          :end="showtime.end"
                          :advertised-start="showtime.start_time"
                          :runtime-minutes="showtime.movie.runtime_minutes"
                        /></span
                      >
                      <span
                        v-else-if="showtime.end"
                        class="w-14"
                        aria-hidden="true"
                      />
                    </div>
                    <div
                      class="flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[9px] font-bold uppercase tracking-[0.08em] text-muted"
                      :class="sessionNotes(showtime).length > 0 ? 'mt-auto pt-5' : 'mt-5'"
                    >
                      <template v-if="showtime.language"
                        ><LanguageText
                          :text="languageLabel(showtime.language, showtime.movie.original_language)"
                          :focusable="false"
                        /><span aria-hidden="true">·</span></template
                      >
                      <ShowtimeFormat :format="showtime.format" />
                      <template v-if="showtime.room">
                        <span aria-hidden="true">·</span>
                        <span>{{ formatRoom(showtime.room) }}</span>
                      </template>
                    </div>
                    <ShowtimeTimingNotice :state="showtime.timingState" />
                    <span v-if="!available" class="mt-2 text-xs font-black"
                      >Réservation indisponible</span
                    >
                    <span
                      v-else-if="kind === 'website'"
                      class="mt-2 text-xs font-black"
                      >{{
                        label
                      }}</span
                    >
                    <SessionNotes
                      :names="sessionNotes(showtime)"
                      class="-mx-3 -mb-3 mt-3 self-stretch px-3 py-1.5"
                    />
                    <ShowtimePastStrike
                      v-if="showtime.timingState === 'past'"
                      class="text-muted"
                    />
                  </BookingLink>
                  <span
                    v-if="showtime.end?.estimated"
                    class="absolute right-3.5 top-6 font-mono text-[9px] font-bold uppercase text-muted"
                    >fin
                    <ShowtimeEndTime
                      :end="showtime.end"
                      :advertised-start="showtime.start_time"
                      :runtime-minutes="showtime.movie.runtime_minutes"
                    /></span
                  >
                </li>
              </ul>
            </section>
          </div>
          <div
            v-if="!pending && !errorMessage && broadScope && schedule.pagination"
            class="mt-8 flex flex-wrap items-center justify-center gap-3"
          >
            <p
              v-if="appendError"
              role="alert"
              class="w-full text-center text-sm font-bold text-primary"
            >
              {{ appendError }}
            </p>
            <button
              v-if="schedule.pagination.has_more"
              type="button"
              class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-4 py-2 text-sm font-bold text-white hover:bg-primary focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2 disabled:cursor-wait disabled:opacity-60"
              :disabled="appendPending"
              :aria-busy="appendPending"
              @click="loadMore"
            >
              {{
                appendPending ? 'Chargement…' : appendError ? 'Réessayer' : 'Charger plus'
              }}
            </button>
            <NuxtLink
              to="/cinemas"
              class="inline-flex min-h-11 items-center justify-center border-2 border-ink px-4 py-2 text-sm font-bold hover:bg-highlight focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
              >Configurer mes cinémas</NuxtLink
            >
          </div>
        </div>
      </section>
      <!-- Always last: expanded for nationwide results, a disclosure otherwise. -->
      <FilmCityDiscovery
        :key="`${slug}|${preferences.selectionScopeKey.value}|${preferences.hasSharedSelection.value}|${preferences.activeTheaterIds.value.join(',')}`"
        :discovery="schedule.discovery"
        :collapsible="!broadScope"
      />
    </template>
    <ShowtimeInspector :controller="showtimeInspector" />
  </main>
</template>
