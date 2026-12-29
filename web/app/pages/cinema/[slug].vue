<script setup lang="ts">
import { collectPublicPages } from '~/utils/watchedDiscovery'
import {
  AlertTriangle,
  Building2,
  CalendarDays,
  ChartNoAxesCombined,
  Clapperboard,
  Film,
  MapPin,
  RefreshCw,
} from '@lucide/vue'
import type {
  CatalogMovie,
  MovieSort,
  TheaterShowtimesResponse,
} from '~/types/api'
import type { ResultGrouping, ResultLayout } from '~/types/showtimeResults'
import {
  cinemaHeroImageSizes,
  cinemaImagePosition,
  publicCinemaImageSrcset,
  publicCinemaImageUrl,
  publicCinemaPreviewImageUrl,
} from '~/utils/cinemaImage'
import { cinemaLocation, formatCinemaCity } from '~/utils/cinemaLocation'
import { cinemaMovieTarget } from '~/utils/cinemaMovieTarget'
import {
  formatLongDate,
  formatLongDateWithYear,
  formatParisUpdate,
  todayInParis,
} from '~/utils/date'
import { formatOptions, formatShowtimeCount } from '~/utils/formats'
import {
  cinemaDisplayName,
  cinemaSeoDescription,
  cinemaSeoTitle,
} from '~/utils/cinemaSeo'
import { titlesByShowtimeCount } from '~/utils/cityDay'
import { serializeJsonLd, type JsonLdNode } from '~/utils/jsonLd'
import {
  movieNodeId,
  sessionEvent,
  theaterPostalAddress,
} from '~/utils/screeningJsonLd'
import {
  filterAndSortCatalogMovies,
  movieCatalogSortValues,
} from '~/utils/movieCatalogPresentation'
import { isWellRated, wellRatedQueryValue } from '~/utils/movieRatings'
import {
  calendarDate,
  enumQueryValue,
  mergeOwnedQuery,
  queriesEqual,
  searchQueryValue,
  singularQueryValue,
} from '~/utils/routeQuery'
import { premiumCinemaLabel } from '~/utils/premiumRooms'
import { safePosterUrl } from '~/utils/safeImageUrl'
import { absoluteSiteUrl } from '~/utils/siteUrl'
import {
  groupShowtimeResults,
  resultGroupingOptions,
  resultLayoutOptions,
  sortShowtimeResults,
  toTheaterShowtimeResults,
} from '~/utils/showtimeResults'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

const route = useRoute()
const showtimeInspector = provideShowtimeInspector()
const router = useRouter()
const api = useMesSeancesApi()
const selectionAccount = useAccountSession()
const selection = useCinemaPreferences()
const selectionFeedback = ref('')
useAccountLifetime(() => {
  selectionFeedback.value = ''
})
const selectionNotice = computed(
  () => selection.syncError.value || selectionFeedback.value,
)
const response = ref<TheaterShowtimesResponse | null>(null)
const pending = ref(true)
const errorMessage = ref('')
const notFound = ref(false)
const cinemaMovies = ref<CatalogMovie[]>([])
const discovery = useWatchedCatalog('cinema_city')
const displayPreferences = useDisplayPreferences()
const filmLink = useFilmLink()
const linksReady = useLinksReady()
let moviesController: AbortController | undefined
onBeforeUnmount(() => moviesController?.abort())
// This cinema's films without watched films or the session types the account
// hides.
function visibleMovies(movies: readonly CatalogMovie[]) {
  return discovery
    .filter(movies, (movie) => movie.slug)
    .filter((movie) => !displayPreferences.hidesOnCinemaPage(movie))
}
const discoveryMovies = computed(() =>
  visibleMovies(response.value?.discovery.movies ?? []),
)
const moviesPending = ref(false)
const moviesErrorMessage = ref('')
let requestId = 0
let moviesRequestId = 0
let loadedMoviesTheaterId = ''
const CATALOG_PAGE_SIZE = 100
const DISPLAY_QUERY_KEYS = ['grouping', 'layout', 'view'] as const
const FILMS_DEFAULT_SORT: MovieSort = 'showtimes_desc'
const FILMS_QUERY_KEYS = ['view', 'q', 'sort', 'rating'] as const

const slug = computed(() => {
  const value = route.params.slug
  return Array.isArray(value) ? (value[0] ?? '') : (value ?? '')
})
watch(
  [slug, selectionAccount.revision],
  () => {
    selectionFeedback.value = ''
  },
  { flush: 'sync' },
)
async function retrySelection() {
  selectionFeedback.value = ''
  await selection.retrySynchronization()
}
const requestedDate = computed(() =>
  calendarDate(singularQueryValue(route.query.date)),
)
const selectedDate = computed(() => requestedDate.value ?? todayInParis())
const currentView = computed(
  () =>
    enumQueryValue(singularQueryValue(route.query.view), [
      'films',
      'activity',
    ]) ?? 'showtimes',
)
const filmSearch = computed(() =>
  currentView.value === 'films' ? searchQueryValue(route.query.q) : '',
)
const filmSort = computed<MovieSort>(() =>
  currentView.value === 'films'
    ? (enumQueryValue(
        singularQueryValue(route.query.sort),
        movieCatalogSortValues,
      ) ?? FILMS_DEFAULT_SORT)
    : FILMS_DEFAULT_SORT,
)
const filmsWellRated = computed(
  () =>
    currentView.value === 'films' &&
    singularQueryValue(route.query.rating) === wellRatedQueryValue,
)
const scores = useMovieScores()
const needsScores = computed(
  () => filmSort.value === 'rating' || filmsWellRated.value,
)
const cinemaMovieSlugs = computed(() =>
  cinemaMovies.value.map((movie) => movie.slug),
)
const scoresState = computed(() =>
  needsScores.value ? scores.state(cinemaMovieSlugs.value) : 'ready',
)
watch(
  [needsScores, cinemaMovieSlugs],
  () => {
    if (needsScores.value) scores.request(cinemaMovieSlugs.value)
  },
  { immediate: true },
)
const displayedCinemaMovies = computed(() => {
  const movies = filterAndSortCatalogMovies(
    visibleMovies(cinemaMovies.value),
    filmSearch.value,
    filmSort.value,
    scores.known.value,
  )
  return filmsWellRated.value
    ? movies.filter((movie) => isWellRated(scores.known.value.get(movie.slug)))
    : movies
})
const resultGrouping = computed<ResultGrouping>(() =>
  singularQueryValue(route.query.grouping) === 'chronological'
    ? 'chronological'
    : 'movie',
)
const resultLayout = computed<ResultLayout>(() =>
  singularQueryValue(route.query.layout) === 'lines' ? 'lines' : 'boxes',
)
const groupingOptions = resultGroupingOptions
const layoutOptions = resultLayoutOptions
const availableDates = computed(
  () =>
    response.value?.theater.available_dates.filter(
      (date) => date >= todayInParis(),
    ) ?? [],
)
const theaterTechnologies = computed(() =>
  formatOptions.filter(
    (option) =>
      option.brand &&
      (response.value?.technologies ?? response.value?.available_formats)?.some(
        (format) => format === option.value,
      ),
  ),
)
const premiumLabel = computed(() => premiumCinemaLabel(response.value?.premium))

const displayLocation = computed(() => {
  const theater = response.value?.theater
  return theater ? cinemaLocation(theater) : { address: '', locality: '' }
})

async function fetchCinema(date: string) {
  try {
    return {
      kind: 'success' as const,
      response: await api.theaterShowtimes(slug.value, date),
      errorMessage: '',
    }
  } catch (error) {
    if (isNotFoundError(error))
      return { kind: 'not-found' as const, response: null, errorMessage: '' }
    return {
      kind: 'upstream-error' as const,
      response: null,
      errorMessage: getFrenchApiError(error),
    }
  }
}

// Films and activity show no day: the server renders them without the one of
// the URL, and the programme loads it when the visitor opens it.
let programmeDate =
  currentView.value === 'showtimes' ? selectedDate.value : todayInParis()
const initial = await useAsyncData(
  `cinema:${slug.value}:${programmeDate}`,
  () => fetchCinema(programmeDate),
)
const initialState = initial.data.value
response.value = initialState?.response ?? null
notFound.value = initialState?.kind === 'not-found'
errorMessage.value = initialState?.errorMessage ?? ''
pending.value = false
if (import.meta.server && initialState?.kind !== 'success') {
  const event = useRequestEvent()
  if (event)
    setResponseStatus(event, initialState?.kind === 'not-found' ? 404 : 502)
}

async function loadCinema() {
  const currentRequest = ++requestId
  pending.value = true
  errorMessage.value = ''
  notFound.value = false
  programmeDate = selectedDate.value
  const state = await fetchCinema(programmeDate)
  if (currentRequest !== requestId) return
  if (state.kind !== 'upstream-error') response.value = state.response
  notFound.value = state.kind === 'not-found'
  errorMessage.value = state.errorMessage
  pending.value = false
  if (state.response && currentView.value === 'films')
    void loadMovies(state.response.theater.id)
}

async function fetchMovies(theaterId: string): Promise<CatalogMovie[]> {
  const query = {
    currently_screened: true,
    theaters: theaterId,
    sort: 'showtimes_desc' as const,
    page_size: CATALOG_PAGE_SIZE,
    facets: 'none' as const,
  }
  moviesController?.abort()
  moviesController = new AbortController()
  const result = await collectPublicPages(
    (page, signal) => api.movies({ ...query, page }, signal),
    moviesController.signal,
  )
  await discovery.observeCatalog(result.catalog_revision)
  return result.items
}

async function fetchMoviesState(theaterId: string) {
  try {
    return {
      kind: 'success' as const,
      movies: await fetchMovies(theaterId),
      errorMessage: '',
    }
  } catch (error) {
    return {
      kind: 'upstream-error' as const,
      movies: [],
      errorMessage: getFrenchApiError(error),
    }
  }
}

async function loadMovies(theaterId: string, force = false) {
  if (
    !force &&
    loadedMoviesTheaterId === theaterId &&
    !moviesErrorMessage.value
  )
    return
  const currentRequest = ++moviesRequestId
  moviesPending.value = true
  moviesErrorMessage.value = ''
  const state = await fetchMoviesState(theaterId)
  if (currentRequest !== moviesRequestId) return
  cinemaMovies.value = state.movies
  loadedMoviesTheaterId = state.kind === 'success' ? theaterId : ''
  moviesErrorMessage.value = state.errorMessage
  moviesPending.value = false
}

function viewQuery(view: 'showtimes' | 'films' | 'activity') {
  const query = mergeOwnedQuery(route.query, FILMS_QUERY_KEYS, {
    view: view === 'showtimes' ? undefined : view,
    q: undefined,
    sort: undefined,
    rating: undefined,
  })
  // The browser alone carries the day from one view to another.
  return linksReady.value ? query : mergeOwnedQuery(query, ['date'], {})
}

function cinemaFilmsQuery(
  search: string,
  nextSort: MovieSort,
  wellRated = filmsWellRated.value,
) {
  return mergeOwnedQuery(route.query, FILMS_QUERY_KEYS, {
    view: 'films',
    q: search || undefined,
    sort: nextSort === FILMS_DEFAULT_SORT ? undefined : nextSort,
    rating: wellRated ? wellRatedQueryValue : undefined,
  })
}

async function applyFilmsRoute() {
  if (currentView.value !== 'films') return
  const query = cinemaFilmsQuery(filmSearch.value, filmSort.value)
  if (!queriesEqual(route.query, query)) await router.replace({ query })
}

function submitFilmSearch(search: string) {
  const query = cinemaFilmsQuery(search, filmSort.value)
  if (!queriesEqual(route.query, query)) void router.replace({ query })
}

function changeFilmSort(sort: MovieSort) {
  const query = cinemaFilmsQuery(filmSearch.value, sort)
  if (!queriesEqual(route.query, query)) void router.replace({ query })
}

function changeFilmsWellRated(wellRated: boolean) {
  const query = cinemaFilmsQuery(filmSearch.value, filmSort.value, wellRated)
  if (!queriesEqual(route.query, query)) void router.replace({ query })
}

function clearFilmFilters() {
  const query = cinemaFilmsQuery('', filmSort.value, false)
  if (!queriesEqual(route.query, query)) void router.replace({ query })
}

// Today's programme lives at the canonical URL.
function cinemaDateHref(date: string): string {
  const path = `/cinema/${encodeURIComponent(slug.value)}`
  return date === todayInParis() ? path : `${path}?date=${date}`
}

function selectDate(date: string) {
  router.replace({
    query: mergeOwnedQuery(route.query, ['date', ...DISPLAY_QUERY_KEYS], {
      date: date === todayInParis() ? undefined : date,
      grouping:
        resultGrouping.value === 'chronological' ? 'chronological' : undefined,
      layout: resultLayout.value === 'lines' ? 'lines' : undefined,
    }),
  })
}

async function setResultGrouping(grouping: string) {
  if (grouping !== 'movie' && grouping !== 'chronological') return
  if (grouping === resultGrouping.value) return
  await router.push({
    query: mergeOwnedQuery(route.query, DISPLAY_QUERY_KEYS, {
      grouping: grouping === 'chronological' ? grouping : undefined,
      layout: resultLayout.value === 'lines' ? 'lines' : undefined,
    }),
  })
}

async function setResultLayout(layout: string) {
  if (layout !== 'lines' && layout !== 'boxes') return
  if (layout === resultLayout.value) return
  await router.push({
    query: mergeOwnedQuery(route.query, DISPLAY_QUERY_KEYS, {
      grouping:
        resultGrouping.value === 'chronological' ? 'chronological' : undefined,
      layout: layout === 'lines' ? layout : undefined,
    }),
  })
}

if (currentView.value === 'films' && response.value) {
  moviesPending.value = true
  const initialTheaterId = response.value.theater.id
  const initialMovies = await useAsyncData(
    `cinema-movies:${slug.value}:${initialTheaterId}`,
    () => fetchMoviesState(initialTheaterId),
  )
  const initialMoviesState = initialMovies.data.value
  cinemaMovies.value = initialMoviesState?.movies ?? []
  moviesErrorMessage.value = initialMoviesState?.errorMessage ?? ''
  loadedMoviesTheaterId =
    initialMoviesState?.kind === 'success' ? initialTheaterId : ''
  moviesPending.value = false
  if (import.meta.server && initialMoviesState?.kind === 'upstream-error') {
    const event = useRequestEvent()
    if (event) setResponseStatus(event, 502)
  }
}

watch(
  [slug, selectedDate, currentView],
  ([nextSlug, date, view], [previousSlug]) => {
    if (nextSlug !== previousSlug) {
      response.value = null
      moviesRequestId++
      cinemaMovies.value = []
      moviesErrorMessage.value = ''
      moviesPending.value = false
      loadedMoviesTheaterId = ''
    } else if (view !== 'showtimes' || date === programmeDate) return
    void loadCinema()
  },
)
watch(currentView, (view) => {
  const theaterId = response.value?.theater.id
  if (view === 'films' && theaterId) void loadMovies(theaterId)
})
watch(
  () => route.query,
  () => void applyFilmsRoute(),
)
onMounted(() => void applyFilmsRoute())

const normalizedResults = computed(() =>
  discovery
    .filter(
      response.value ? toTheaterShowtimeResults(response.value) : [],
      (item) => item.movieSlug,
    )
    .filter(
      (item) => !displayPreferences.hidesOnCinemaPage(item.movieSessionType),
    ),
)
const movieGroups = computed(() =>
  groupShowtimeResults(sortShowtimeResults(normalizedResults.value), 'title'),
)

const config = useRuntimeConfig()
const cinemaImageUrl = computed(() =>
  publicCinemaImageUrl(
    response.value?.theater.image ?? null,
    config.public.apiBase,
  ),
)
const cinemaImage = ref<HTMLImageElement | null>(null)
const failedCinemaImageUrl = ref('')
const hasCinemaImage = computed(
  () =>
    Boolean(cinemaImageUrl.value) &&
    failedCinemaImageUrl.value !== cinemaImageUrl.value,
)

function markCinemaImageFailed(image: HTMLImageElement | null) {
  if (image?.getAttribute('src') === cinemaImageUrl.value)
    failedCinemaImageUrl.value = cinemaImageUrl.value
}

function onCinemaImageError(event: Event) {
  // SAFETY: This handler is attached only to the hero img element's error event.
  markCinemaImageFailed(event.target as HTMLImageElement | null)
}

function checkCinemaImage() {
  const image = cinemaImage.value
  if (image?.complete && image.naturalWidth === 0) markCinemaImageFailed(image)
}

watch(
  cinemaImageUrl,
  () => {
    failedCinemaImageUrl.value = ''
  },
  { flush: 'sync' },
)
watch(cinemaImage, checkCinemaImage, { flush: 'post' })
onMounted(checkCinemaImage)

const canonicalUrl = computed(() =>
  absoluteSiteUrl(
    config.public.siteUrl,
    `/cinema/${encodeURIComponent(slug.value)}`,
  ),
)
const heroTheaterName = computed(() =>
  response.value
    ? cinemaDisplayName(
        response.value.theater.name,
        response.value.theater.city,
      )
    : '',
)
const pageTitle = computed(() =>
  response.value
    ? cinemaSeoTitle(response.value.theater.name, response.value.theater.city)
    : 'Cinéma - MesSeances',
)
const pageDescription = computed(() =>
  response.value
    ? cinemaSeoDescription({
        name: response.value.theater.name,
        city: response.value.theater.city,
        movieTitles: titlesByShowtimeCount([response.value]),
        languages: response.value.showtimes.map(
          (showtime) => showtime.language,
        ),
        premiumFormats: theaterTechnologies.value
          .filter((option) => option.brand !== '3D')
          .map((option) => option.label),
      })
    : 'Consultez les séances et films programmés dans ce cinéma.',
)
const seoImageUrl = computed(() => {
  const image = publicCinemaPreviewImageUrl(
    response.value?.theater.image ?? null,
    config.public.apiBase,
  )
  if (!image) return absoluteSiteUrl(config.public.siteUrl, '/pwa-512x512.png')
  return /^https?:\/\//.test(image)
    ? image
    : absoluteSiteUrl(config.public.siteUrl, image)
})
const robots = computed(() =>
  response.value &&
  !pending.value &&
  !errorMessage.value &&
  !notFound.value &&
  Object.keys(route.query).length === 0
    ? 'index,follow'
    : 'noindex,follow',
)
const cinemaJsonLd = computed(() => {
  const current = response.value
  if (!current || pending.value || errorMessage.value || notFound.value)
    return null
  const theaterUrl = canonicalUrl.value
  const theaterId = `${theaterUrl}#cinema`
  const theaterNode: JsonLdNode = {
    '@type': 'MovieTheater',
    '@id': theaterId,
    name: current.theater.name,
    url: theaterUrl,
    description: pageDescription.value,
  }
  if (
    current.theater.address.trim() &&
    current.theater.city.trim() &&
    current.theater.postal_code.trim()
  )
    theaterNode.address = theaterPostalAddress(current.theater)
  const cityUrl = absoluteSiteUrl(
    config.public.siteUrl,
    `/ville/${encodeURIComponent(current.theater.city_slug)}`,
  )
  const graph: JsonLdNode[] = [
    theaterNode,
    {
      '@type': 'BreadcrumbList',
      '@id': `${theaterUrl}#breadcrumb`,
      itemListElement: [
        {
          '@type': 'ListItem',
          position: 1,
          name: 'Accueil',
          item: absoluteSiteUrl(config.public.siteUrl, '/'),
        },
        {
          '@type': 'ListItem',
          position: 2,
          name: current.theater.city,
          item: cityUrl,
        },
        {
          '@type': 'ListItem',
          position: 3,
          name: current.theater.name,
          item: theaterUrl,
        },
      ],
    },
  ]
  const movieUrls = new Map<string, string>()
  for (const group of movieGroups.value) {
    const movie = group.results[0]
    if (!movie) continue
    const movieUrl = absoluteSiteUrl(
      config.public.siteUrl,
      `/film/${encodeURIComponent(movie.movieSlug)}`,
    )
    movieUrls.set(movie.movieSlug, movieUrl)
    // Activities, talks and on-site shows are events, not films.
    if (movie.movieSessionType?.non_film) continue
    graph.push({
      '@type': 'Movie',
      '@id': movieNodeId(movieUrl),
      name: movie.movieTitle,
      url: movieUrl,
    })
  }
  const seen = new Set<string>()
  for (const showtime of current.showtimes) {
    const id = showtime.id.trim()
    const movieUrl = movieUrls.get(showtime.movie.slug)
    const start = Date.parse(showtime.start_time)
    const end = Date.parse(showtime.end_time)
    const unknownEnd = end === start
    if (
      !id ||
      seen.has(id) ||
      !movieUrl ||
      !showtime.movie.title.trim() ||
      !Number.isFinite(start) ||
      !Number.isFinite(end) ||
      (end <= start && !unknownEnd)
    )
      continue
    seen.add(id)
    graph.push({
      '@id': `${theaterUrl}#screening-${encodeURIComponent(id)}`,
      ...sessionEvent(showtime, {
        theaterId: current.theater.id,
        theaterName: current.theater.name,
        originalLanguage: showtime.movie.original_language,
        image: safePosterUrl(showtime.poster_url),
        theaterNodeId: theaterId,
        movieUrl,
      }),
    })
  }
  return serializeJsonLd({ '@context': 'https://schema.org', '@graph': graph })
})

useSeoMeta({
  robots,
  title: pageTitle,
  description: pageDescription,
  ogTitle: pageTitle,
  ogDescription: pageDescription,
  ogUrl: canonicalUrl,
  ogType: 'website',
  ogImage: seoImageUrl,
})
useHead(() => ({
  link: [{ rel: 'canonical', href: canonicalUrl.value }],
  script: cinemaJsonLd.value
    ? [
        {
          key: 'cinema-jsonld',
          type: 'application/ld+json',
          innerHTML: cinemaJsonLd.value,
        },
      ]
    : [],
}))
useHead(() => ({
  link: notFound.value
    ? []
    : [
        {
          rel: 'alternate',
          type: 'text/markdown',
          href: `${canonicalUrl.value}.md`,
          title: 'Version Markdown pour agents IA',
        },
      ],
}))
</script>

<template>
  <main
    class="mx-auto min-h-[70vh] max-w-[1440px] bg-[#f8f7f2] px-4 py-8 [background-image:linear-gradient(rgba(39,39,42,0.07)_1px,transparent_1px),linear-gradient(90deg,rgba(39,39,42,0.07)_1px,transparent_1px)] [background-size:28px_28px] sm:px-6 sm:py-10 lg:px-10 lg:py-14"
  >
    <SkeletonStatus v-if="pending && !response" label="Chargement du cinéma…">
      <div class="mb-6 flex min-h-6 items-center gap-3">
        <div class="skeleton h-3 w-16" />
        <div class="skeleton h-3 w-20" />
        <div class="skeleton h-3 w-36" />
      </div>
      <div class="border-2 border-ink/20 bg-surface">
        <div
          class="flex min-h-[200px] items-center bg-[#f1efe8] p-5 lg:min-h-[288px] lg:p-8"
        >
          <div class="w-full space-y-4">
            <div class="skeleton h-3 w-28" />
            <div class="skeleton h-10 w-3/4 max-w-xl lg:h-14" />
            <div class="skeleton h-4 w-1/2 max-w-sm" />
            <div class="flex flex-wrap gap-2 pt-2">
              <div class="skeleton h-6 w-14" />
              <div class="skeleton h-6 w-16" />
              <div class="skeleton h-6 w-12" />
            </div>
          </div>
        </div>
      </div>
      <div class="mt-6 border-b-2 border-ink/20 pb-5 lg:mt-8">
        <div class="skeleton h-10 w-48 sm:h-12" />
        <div class="skeleton mt-3 h-3 w-32" />
      </div>
      <div class="mt-5 flex gap-2 overflow-hidden">
        <div v-for="day in 6" :key="day" class="skeleton h-14 w-16 shrink-0" />
      </div>
      <ShowtimeGroupsSkeleton header="poster" class="mt-8" />
    </SkeletonStatus>
    <EditorialStatePanel
      v-else-if="notFound"
      semantic="alert"
      size="standard"
      shadow="large"
      class="discovery-state mx-auto max-w-3xl font-bold"
    >
      <template #icon><Building2 :size="36" aria-hidden="true" /></template>
      <template #heading
        ><h1 class="text-2xl font-black">Cinéma introuvable</h1></template
      >
      <p>Ce cinéma n’est pas disponible dans la programmation actuelle.</p>
      <template #actions
        ><NuxtLink
          to="/cinemas"
          class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] font-mono text-[0.7rem] font-black text-surface uppercase"
          >Voir les cinémas</NuxtLink
        ></template
      >
    </EditorialStatePanel>
    <EditorialStatePanel
      v-else-if="errorMessage && !response"
      semantic="alert"
      size="standard"
      shadow="large"
      class="discovery-state mx-auto max-w-3xl font-bold"
    >
      <template #icon
        ><AlertTriangle
          :size="34"
          class="text-primary"
          aria-hidden="true"
        /></template
      >
      <template #heading
        ><h1 class="text-2xl font-black">
          Impossible de charger ce cinéma
        </h1></template
      >
      <p>{{ errorMessage }}</p>
      <template #actions
        ><button
          type="button"
          class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] font-mono text-[0.7rem] font-black text-surface uppercase"
          @click="loadCinema"
        >
          <RefreshCw :size="17" aria-hidden="true" />
          Réessayer
        </button></template
      >
    </EditorialStatePanel>

    <template v-else-if="response">
      <Breadcrumbs
        :items="[
          { label: 'Accueil', to: '/' },
          { label: response.theater.city, to: `/ville/${encodeURIComponent(response.theater.city_slug)}` },
          { label: heroTheaterName }
        ]"
      />
      <header class="border-2 border-ink bg-surface shadow-[8px_8px_0_#27272a]">
        <div
          class="relative flex min-w-0 overflow-hidden p-5 lg:p-8"
          :class="hasCinemaImage
              ? 'min-h-[240px] items-end bg-[#f8f7f2] [background-image:linear-gradient(rgba(39,39,42,0.07)_1px,transparent_1px),linear-gradient(90deg,rgba(39,39,42,0.07)_1px,transparent_1px)] [background-size:28px_28px] lg:min-h-[380px]'
              : 'min-h-[200px] items-center bg-[#f1efe8] lg:min-h-[288px]'"
        >
          <Clapperboard
            v-if="!hasCinemaImage"
            :stroke-width="1"
            class="pointer-events-none absolute top-4 right-4 size-28 -rotate-8 text-ink opacity-[0.12] sm:top-1/2 sm:right-8 sm:size-52 sm:-translate-y-1/2 lg:right-12 lg:size-64"
            aria-hidden="true"
          />
          <img
            v-if="hasCinemaImage"
            :key="cinemaImageUrl"
            ref="cinemaImage"
            :srcset="publicCinemaImageSrcset(response.theater.image, config.public.apiBase)"
            :sizes="response.theater.image ? cinemaHeroImageSizes(response.theater.image) : undefined"
            :src="cinemaImageUrl"
            :width="response.theater.image?.width"
            :height="response.theater.image?.height"
            alt=""
            aria-hidden="true"
            loading="eager"
            fetchpriority="high"
            decoding="async"
            referrerpolicy="no-referrer"
            class="absolute inset-0 h-full w-full object-cover object-[center_40%]"
            :style="cinemaImagePosition(response.theater.image)"
            @error="onCinemaImageError"
          >
          <div
            class="relative w-full min-w-0 lg:pr-28"
            :class="hasCinemaImage ? 'text-white' : 'text-ink'"
          >
            <div
              v-if="hasCinemaImage"
              aria-hidden="true"
              class="pointer-events-none absolute -inset-x-5 -bottom-5 -top-10 bg-[linear-gradient(to_top,rgba(39,39,42,0.95)_0%,rgba(39,39,42,0.82)_calc(100%_-_4rem),transparent_100%)] lg:-inset-x-8 lg:-bottom-8"
            />
            <h1
              class="relative break-words text-[2.125rem] font-black leading-[1.05] tracking-[-0.05em] [overflow-wrap:anywhere] lg:text-[3.75rem]"
            >
              <TheaterName
                :name="heroTheaterName"
                :provider="response.theater.provider"
                :theater-id="response.theater.id"
                variant="hero"
              />
            </h1>
            <p
              v-if="response.theater.city"
              class="relative mt-2 break-words text-base font-bold [overflow-wrap:anywhere] lg:hidden"
            >
              {{ formatCinemaCity(response.theater.city) }}
            </p>
            <p
              v-if="displayLocation.address || response.theater.city"
              class="relative mt-2 hidden break-words text-base font-bold [overflow-wrap:anywhere] lg:block"
            >
              {{
                displayLocation.address
                ? [displayLocation.address, displayLocation.locality].filter(Boolean).join(' ')
                : formatCinemaCity(response.theater.city)
              }}
            </p>
            <ul
              v-if="theaterTechnologies.length || premiumLabel"
              aria-label="Équipements du cinéma"
              class="relative mt-4 flex flex-wrap items-center gap-2"
            >
              <li
                v-for="technology in theaterTechnologies"
                :key="technology.value"
                :title="technology.label"
                class="inline-flex min-h-9 max-w-full items-center border-2 border-ink bg-surface px-3 py-2 font-mono text-sm font-black text-ink"
              >
                <ShowtimeFormat :format="technology.value" />
              </li>
              <li
                v-if="premiumLabel"
                class="inline-flex min-h-9 max-w-full items-center border-2 border-ink bg-surface px-3 py-2 font-mono text-sm font-black text-ink"
              >
                {{ premiumLabel }}
              </li>
            </ul>
          </div>
          <div
            class="absolute bottom-8 right-8 hidden items-center gap-2 lg:flex"
          >
            <CinemaSelectionButton
              :theater-id="response.theater.id"
              :theater-name="heroTheaterName"
              @feedback="selectionFeedback = $event"
            />
            <NuxtLink
              :to="{ path: '/statistiques', query: { period: 'all', theater: [response.theater.id] } }"
              rel="nofollow"
              aria-label="Statistiques"
              title="Statistiques"
              class="inline-flex size-11 items-center justify-center border-2 border-ink bg-surface text-ink hover:bg-highlight focus-visible:ring-3 focus-visible:ring-surface focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-3 focus-visible:outline-ink"
            >
              <ChartNoAxesCombined :size="20" aria-hidden="true" />
            </NuxtLink>
          </div>
        </div>

        <div
          class="flex items-center gap-4 border-t-2 border-ink px-4 py-3 sm:px-6 lg:hidden"
        >
          <dl
            v-if="displayLocation.address || displayLocation.locality"
            class="min-w-0 flex-1"
          >
            <div class="flex min-w-0 items-center gap-3">
              <dt class="shrink-0">
                <MapPin
                  :size="20"
                  class="shrink-0 text-primary"
                  aria-hidden="true"
                />
                <span class="sr-only">Adresse</span>
              </dt>
              <dd
                class="min-w-0 break-words text-sm font-bold leading-5 [overflow-wrap:anywhere]"
              >
                {{
                  [displayLocation.address, displayLocation.locality].filter(Boolean).join(' ')
                }}
              </dd>
            </div>
          </dl>
          <div class="ml-auto flex shrink-0 items-center gap-2">
            <CinemaSelectionButton
              :theater-id="response.theater.id"
              :theater-name="heroTheaterName"
              @feedback="selectionFeedback = $event"
            />
            <NuxtLink
              :to="{ path: '/statistiques', query: { period: 'all', theater: [response.theater.id] } }"
              rel="nofollow"
              aria-label="Statistiques"
              title="Statistiques"
              class="inline-flex size-11 shrink-0 items-center justify-center border-2 border-ink bg-surface text-ink hover:bg-highlight focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
            >
              <ChartNoAxesCombined :size="20" aria-hidden="true" />
            </NuxtLink>
          </div>
        </div>
      </header>

      <div
        v-if="selectionNotice"
        class="mt-4 max-w-3xl border-l-2 border-primary pl-4 text-sm text-primary"
        role="alert"
      >
        <p>{{ selectionNotice }}</p>
        <button
          type="button"
          class="min-h-11 font-semibold underline focus-visible:outline-2 focus-visible:outline-offset-2"
          :disabled="selection.isSaving.value || selectionAccount.revalidating.value"
          @click="retrySelection"
        >
          Réessayer
        </button>
      </div>

      <section
        class="mt-6 lg:mt-8"
        :aria-labelledby="`cinema-${currentView}-heading`"
      >
        <div
          class="flex flex-col gap-5 border-b-2 border-ink pb-5 sm:flex-row sm:items-end sm:justify-between"
        >
          <div>
            <h2
              v-if="currentView === 'showtimes'"
              id="cinema-showtimes-heading"
              class="text-4xl font-black tracking-[-0.05em] sm:text-5xl"
            >
              Séances
            </h2>
            <h2
              v-else-if="currentView === 'films'"
              id="cinema-films-heading"
              class="text-4xl font-black tracking-[-0.05em] sm:text-5xl"
            >
              Films
            </h2>
            <h2
              v-else
              id="cinema-activity-heading"
              class="text-4xl font-black tracking-[-0.05em] sm:text-5xl"
            >
              Activité
            </h2>
            <p
              v-if="currentView === 'showtimes' && response.date"
              class="mt-2 font-mono text-xs font-bold uppercase capitalize text-muted"
            >
              <time :datetime="response.date">{{
                formatLongDateWithYear(response.date)
              }}</time><template
                v-if="formatParisUpdate(response.generated_at)"
              >
                · mis à jour le
                {{ formatParisUpdate(response.generated_at) }}</template
              >
            </p>
          </div>
          <div
            class="flex items-center gap-3 self-stretch sm:shrink-0 sm:self-auto"
          >
            <nav
              class="grid min-w-0 flex-1 grid-cols-3 border-2 border-ink bg-surface sm:flex-none"
              aria-label="Vue de la programmation"
            >
              <NuxtLink
                :to="{ query: viewQuery('showtimes') }"
                class="inline-flex min-h-11 items-center justify-center px-[0.9rem] py-[0.6rem] font-mono text-[0.7rem] font-black uppercase tracking-[0.08em] [transition:background-color_150ms_ease,color_150ms_ease] hover:bg-ink hover:text-surface focus-visible:relative focus-visible:z-[1] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent motion-reduce:transition-none"
                :class="currentView === 'showtimes' ? 'bg-ink text-surface' : ''"
                :aria-current="currentView === 'showtimes' ? 'page' : undefined"
              >
                Séances
              </NuxtLink>
              <NuxtLink
                :to="{ query: viewQuery('films') }"
                class="inline-flex min-h-11 items-center justify-center border-l-2 border-ink px-[0.9rem] py-[0.6rem] font-mono text-[0.7rem] font-black uppercase tracking-[0.08em] [transition:background-color_150ms_ease,color_150ms_ease] hover:bg-ink hover:text-surface focus-visible:relative focus-visible:z-[1] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent motion-reduce:transition-none"
                :class="currentView === 'films' ? 'bg-ink text-surface' : ''"
                :aria-current="currentView === 'films' ? 'page' : undefined"
              >
                Films
              </NuxtLink>
              <NuxtLink
                :to="{ query: viewQuery('activity') }"
                class="inline-flex min-h-11 items-center justify-center border-l-2 border-ink px-[0.9rem] py-[0.6rem] font-mono text-[0.7rem] font-black uppercase tracking-[0.08em] [transition:background-color_150ms_ease,color_150ms_ease] hover:bg-ink hover:text-surface focus-visible:relative focus-visible:z-[1] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent motion-reduce:transition-none"
                :class="currentView === 'activity' ? 'bg-ink text-surface' : ''"
                :aria-current="currentView === 'activity' ? 'page' : undefined"
              >
                Activité
              </NuxtLink>
            </nav>
            <ShareButton class="shrink-0" />
          </div>
        </div>

        <WatchedReadiness
          v-if="currentView !== 'activity' && discovery.blocked.value"
        />
        <template v-else-if="currentView === 'showtimes'">
          <section
            v-if="response.discovery.window && discoveryMovies.length"
            class="mt-6"
            aria-labelledby="cinema-discovery-films-heading"
          >
            <h3
              id="cinema-discovery-films-heading"
              class="text-2xl font-black tracking-tight"
            >
              Films du {{ formatLongDate(response.discovery.window.from) }} au
              {{ formatLongDate(response.discovery.window.through) }}
            </h3>
            <ul
              class="-mx-2 mt-5 flex snap-x snap-mandatory scroll-p-2 gap-4 overflow-x-auto p-2 focus-within:snap-none sm:gap-6 lg:mx-0 lg:grid lg:snap-none lg:grid-cols-6 lg:overflow-visible lg:p-0"
            >
              <li
                v-for="movie in discoveryMovies"
                :key="movie.slug"
                class="w-40 min-w-0 shrink-0 snap-start sm:w-48 lg:w-auto"
                @focusin="
                  ($event.currentTarget as HTMLElement).scrollIntoView({
                    block: 'nearest',
                    inline: 'nearest',
                  })
                "
              >
                <MovieCatalogCard
                  :movie="movie"
                  :to="filmLink(cinemaMovieTarget(movie.slug, response.theater.id))"
                >
                  <template v-if="movie.runtime_minutes <= 0" #release>
                    <p class="text-xs font-bold">
                      {{ formatShowtimeCount(movie.showtime_count!) }}
                    </p>
                  </template>
                </MovieCatalogCard>
              </li>
            </ul>
          </section>
          <div
            class="mt-5 flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between"
          >
            <ShowtimeDateBar
              :selected-date="selectedDate"
              :available-dates="availableDates"
              :today="todayInParis()"
              :disabled="availableDates.length === 0"
              :date-href="cinemaDateHref"
              @select="selectDate"
            />
            <div
              v-if="!pending && !errorMessage && normalizedResults.length"
              class="grid grid-cols-2 border-2 border-ink bg-surface divide-x-2 divide-ink lg:hidden"
              role="group"
              aria-label="Réglages d’affichage des séances"
            >
              <ResultSettingMenu
                id="cinema-mobile-result-grouping"
                label="Groupement"
                :current-value="resultGrouping"
                :options="groupingOptions"
                @select="setResultGrouping"
              />
              <ResultSettingMenu
                id="cinema-mobile-result-layout"
                label="Vue"
                :current-value="resultLayout"
                :options="layoutOptions"
                @select="setResultLayout"
              />
            </div>
            <div
              v-if="!pending && !errorMessage && normalizedResults.length"
              class="hidden shrink-0 items-stretch border-2 border-ink bg-surface divide-x-2 divide-ink lg:flex"
              role="group"
              aria-label="Réglages d’affichage des séances"
            >
              <ResultSettingMenu
                id="cinema-desktop-result-grouping"
                class="w-40"
                label="Groupement"
                :current-value="resultGrouping"
                :options="groupingOptions"
                @select="setResultGrouping"
              />
              <ResultSettingMenu
                id="cinema-desktop-result-layout"
                class="w-32"
                label="Vue"
                :current-value="resultLayout"
                :options="layoutOptions"
                @select="setResultLayout"
              />
            </div>
          </div>

          <SkeletonStatus v-if="pending" label="Chargement des séances…">
            <ShowtimeGroupsSkeleton header="poster" class="mt-8" />
          </SkeletonStatus>
          <EditorialStatePanel
            v-else-if="errorMessage"
            semantic="alert"
            size="standard"
            shadow="large"
            class="discovery-state mx-auto mt-8 max-w-3xl font-bold"
            ><template #icon
              ><AlertTriangle
                :size="34"
                class="text-primary"
                aria-hidden="true"
              /></template
            ><template #heading
              ><h3 class="text-2xl font-black">
                Impossible de charger ces séances
              </h3></template
            >
            <p>{{ errorMessage }}</p>
            <template #actions
              ><button
                type="button"
                class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] font-mono text-[0.7rem] font-black text-surface uppercase"
                @click="loadCinema"
              >
                <RefreshCw :size="17" aria-hidden="true" />
                Réessayer
              </button></template
            ></EditorialStatePanel
          >
          <EditorialStatePanel
            v-else-if="normalizedResults.length === 0"
            size="standard"
            shadow="large"
            class="discovery-state mx-auto mt-8 max-w-3xl font-bold"
            ><template #icon
              ><CalendarDays :size="36" aria-hidden="true" /></template
            ><template #heading
              ><h3 class="text-2xl font-black">
                Aucune séance à cette date
              </h3></template
            >
            <p>
              Choisissez une autre date pour consulter la programmation.
            </p></EditorialStatePanel
          >
          <ShowtimeResults
            v-else
            :results="normalizedResults"
            :grouping="resultGrouping"
            :layout="resultLayout"
            scope="single-theater"
            movie-order="title"
          />
          <section
            v-if="response.discovery.window && response.discovery.other_theaters.length"
            class="mt-10 border-t-2 border-ink pt-6"
            aria-labelledby="cinema-discovery-alternatives-heading"
          >
            <h3
              id="cinema-discovery-alternatives-heading"
              class="text-2xl font-black tracking-tight"
            >
              Autres cinémas à {{ formatCinemaCity(response.theater.city) }} du
              {{ formatLongDate(response.discovery.window.from) }} au
              {{ formatLongDate(response.discovery.window.through) }}
            </h3>
            <ul class="mt-5 grid gap-x-8 sm:grid-cols-2 lg:grid-cols-3">
              <li
                v-for="other in response.discovery.other_theaters"
                :key="other.id"
                class="border-b-2 border-ink"
              >
                <NuxtLink
                  :to="`/cinema/${encodeURIComponent(other.slug)}`"
                  class="flex min-h-11 flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3 font-bold hover:text-primary"
                >
                  <TheaterName
                    :name="theaterDisplayName(other)"
                    :provider="other.provider"
                    :theater-id="other.id"
                  />
                  <span class="text-sm"
                    >{{ other.movie_count }}
                    film{{ other.movie_count > 1 ? 's' : '' }}
                    · {{ formatShowtimeCount(other.showtime_count) }}</span
                  >
                </NuxtLink>
              </li>
            </ul>
          </section>
        </template>

        <CinemaActivity
          v-else-if="currentView === 'activity'"
          :key="slug"
          :slug="slug"
        />

        <template v-else>
          <MovieCatalogControls
            v-if="cinemaMovies.length && !moviesPending && !moviesErrorMessage"
            class="mt-5 border-2 border-ink bg-[#ffcf3f] p-4 shadow-[6px_6px_0_#27272a]"
            compact
            :search="filmSearch"
            :sort="filmSort"
            :well-rated="filmsWellRated"
            :pending="moviesPending"
            input-id="cinema-film-search"
            @search="submitFilmSearch"
            @sort="changeFilmSort"
            @well-rated="changeFilmsWellRated"
          />
          <SkeletonStatus
            v-if="moviesPending || (!moviesErrorMessage && scoresState === 'loading')"
            label="Chargement des films…"
          >
            <div class="mt-5 flex justify-end border-y-2 border-ink py-4">
              <div class="skeleton h-3 w-16" />
            </div>
            <MovieCatalogGridSkeleton class="mt-8" />
          </SkeletonStatus>
          <EditorialStatePanel
            v-else-if="moviesErrorMessage"
            semantic="alert"
            size="standard"
            shadow="large"
            class="discovery-state mx-auto mt-8 max-w-3xl font-bold"
            ><template #icon
              ><AlertTriangle
                :size="34"
                class="text-primary"
                aria-hidden="true"
              /></template
            ><template #heading
              ><h3 class="text-2xl font-black">
                Impossible de charger ces films
              </h3></template
            >
            <p>{{ moviesErrorMessage }}</p>
            <template #actions
              ><button
                type="button"
                class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] font-mono text-[0.7rem] font-black text-surface uppercase"
                @click="loadMovies(response.theater.id, true)"
              >
                <RefreshCw :size="17" aria-hidden="true" />
                Réessayer
              </button></template
            ></EditorialStatePanel
          >
          <EditorialStatePanel
            v-else-if="scoresState === 'failed'"
            semantic="alert"
            size="standard"
            shadow="large"
            class="discovery-state mx-auto mt-8 max-w-3xl font-bold"
            ><template #icon
              ><AlertTriangle
                :size="34"
                class="text-primary"
                aria-hidden="true"
              /></template
            ><template #heading
              ><h3 class="text-2xl font-black">
                Notes indisponibles
              </h3></template
            >
            <template #actions
              ><button
                type="button"
                class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] font-mono text-[0.7rem] font-black text-surface uppercase"
                @click="scores.retry"
              >
                <RefreshCw :size="17" aria-hidden="true" />
                Réessayer
              </button></template
            ></EditorialStatePanel
          >
          <EditorialStatePanel
            v-else-if="cinemaMovies.length === 0"
            size="standard"
            shadow="large"
            class="discovery-state mx-auto mt-8 max-w-3xl font-bold"
            ><template #icon><Film :size="36" aria-hidden="true" /></template
            ><template #heading
              ><h3 class="text-2xl font-black">
                Aucun film à l’affiche
              </h3></template
            >
            <p>
              Ce cinéma ne propose aucun film actuellement.
            </p></EditorialStatePanel
          >
          <EditorialStatePanel
            v-else-if="displayedCinemaMovies.length === 0"
            size="standard"
            shadow="large"
            class="discovery-state mx-auto mt-8 max-w-3xl font-bold"
            ><template #icon><Film :size="36" aria-hidden="true" /></template
            ><template #heading
              ><h3 class="text-2xl font-black">Aucun résultat</h3></template
            >
            <p v-if="filmsWellRated">Aucun film ne correspond à ces filtres.</p>
            <p v-else>
              Aucun film ne correspond à la recherche « {{ filmSearch }} ».
            </p>
            <template #actions
              ><button
                type="button"
                class="inline-flex min-h-11 items-center justify-center border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] font-mono text-[0.7rem] font-black text-surface uppercase"
                @click="clearFilmFilters"
              >
                {{
                  filmsWellRated ? 'Effacer les filtres' : 'Effacer la recherche'
                }}
              </button></template
            ></EditorialStatePanel
          >
          <template v-else>
            <p
              class="mt-5 border-y-2 border-ink py-4 text-right font-mono text-[11px] font-bold uppercase tracking-[0.14em]"
            >
              {{ displayedCinemaMovies.length }} film{{
                displayedCinemaMovies.length > 1 ? 's' : ''
              }}
            </p>
            <ul
              class="catalog-grid mt-8 grid grid-cols-2 gap-x-4 gap-y-8 sm:grid-cols-3 sm:gap-x-6 lg:grid-cols-4 xl:grid-cols-6"
              :aria-label="`Films à l’affiche au cinéma ${theaterDisplayName(response.theater)}`"
            >
              <li
                v-for="movie in displayedCinemaMovies"
                :key="movie.slug"
                class="min-w-0"
              >
                <MovieCatalogCard
                  :movie="movie"
                  :to="filmLink(cinemaMovieTarget(movie.slug, response.theater.id))"
                />
              </li>
            </ul>
          </template>
        </template>
      </section>
    </template>
    <ShowtimeInspector :controller="showtimeInspector" />
  </main>
</template>
