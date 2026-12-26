<script setup lang="ts">
import {
  AlertTriangle,
  Building2,
  CalendarX,
  ChartNoAxesCombined,
  MapPin,
  RefreshCw,
} from '@lucide/vue'
import type {
  CityProgrammeMovie,
  CityProgrammeResponse,
  CityProgrammeSelection,
} from '~/types/api'
import { atPlace } from '~/utils/atPlace'
import { filmTarget } from '~/utils/cinemaMovieTarget'
import { canonicalCitySlugRedirect } from '~/utils/citySlug'
import {
  CITY_CLASSICS_TAB_MINIMUM,
  CITY_PAGE_SIZE,
  type CityView,
  cityMovieGroups,
  cityMovieParams,
  cityProgrammeParams,
  citySummary,
  cityViewQuery,
  defaultCitySort,
  filmLinkTheaters,
  isRatedCityView,
  parseCityView,
  periodDates,
  shortDay,
  showsCityControls,
  usesCompactLayout,
} from '~/utils/cityProgramme'
import {
  addCalendarDays,
  formatLongDate,
  formatLongDateWithYear,
  todayInParis,
} from '~/utils/date'
import { cityShowtimesDescription } from '~/utils/entityDescriptions'
import { serializeJsonLd, type JsonLdNode } from '~/utils/jsonLd'
import { absoluteSiteUrl } from '~/utils/siteUrl'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

type CityState =
  | {
      kind: 'success'
      programme: CityProgrammeResponse
      view: CityView
      /** Whether the films follow the ratings the view asks for. */
      rated: boolean
    }
  | { kind: 'not-found' }
  | { kind: 'upstream-error'; errorMessage: string }

const route = useRoute()
const router = useRouter()
const api = useMesSeancesApi()
const config = useRuntimeConfig()
const showtimeInspector = provideShowtimeInspector()
const watchedDiscovery = useWatchedDiscovery('cinema_city')
const displayPreferences = useDisplayPreferences()

const slug = computed(() => {
  const value = route.params.slug
  return Array.isArray(value) ? (value[0] ?? '') : (value ?? '')
})
const requestedView = computed(() => parseCityView(route.query))
const excludedTypes = computed(() =>
  [...displayPreferences.hiddenElsewhere.value].sort().join(','),
)
// Watched films are removed here, never on the server: the whole list is then
// needed to fill a page.
const hidesWatched = computed(() => watchedDiscovery.hide.value)
const { params: ratingParams } = useRatedView(() =>
  isRatedCityView(requestedView.value),
)
const params = computed(() =>
  cityProgrammeParams(
    requestedView.value,
    excludedTypes.value,
    hidesWatched.value,
    ratingParams.value,
  ),
)

async function loadCity(): Promise<CityState> {
  const view = requestedView.value
  const rated = ratingParams.value !== null
  try {
    return {
      kind: 'success',
      programme: await api.cityProgramme(slug.value, params.value),
      view,
      rated,
    }
  } catch (error) {
    if (isNotFoundError(error)) return { kind: 'not-found' }
    return { kind: 'upstream-error', errorMessage: getFrenchApiError(error) }
  }
}

const { data, pending, refresh } = await useAsyncData(
  () => `city:${slug.value}:${JSON.stringify(params.value)}`,
  loadCity,
)
// The previous view stays on screen while a filter loads the next one.
const state = shallowRef<CityState | undefined>(data.value)
watch(data, (value) => {
  if (value) state.value = value
})

const success = computed(() =>
  state.value?.kind === 'success' ? state.value : null,
)
const programme = computed(() => success.value?.programme ?? null)
const notFound = computed(() => state.value?.kind === 'not-found')
const upstreamError = computed(() =>
  state.value?.kind === 'upstream-error' ? state.value.errorMessage : '',
)

if (import.meta.server && state.value && state.value.kind !== 'success') {
  const event = useRequestEvent()
  if (event)
    setResponseStatus(event, state.value.kind === 'not-found' ? 404 : 502)
}

async function redirectToCanonicalCity() {
  const target = canonicalCitySlugRedirect(
    slug.value,
    programme.value?.city.slug,
  )
  if (target)
    await navigateTo(
      { path: `/ville/${encodeURIComponent(target)}`, query: route.query },
      { redirectCode: 301, replace: true },
    )
}
await redirectToCanonicalCity()
watch(state, () => void redirectToCanonicalCity())

const today = computed(() => todayInParis())
const cityPath = computed(() => `/ville/${encodeURIComponent(slug.value)}`)
const view = computed(() => success.value?.view ?? requestedView.value)
// The server and the first rendering do not know the ratings: everything but
// the films shows meanwhile.
const awaitsRatings = computed(
  () => isRatedCityView(view.value) && success.value?.rated === false,
)
const compact = computed(
  () => !!programme.value && usesCompactLayout(programme.value, view.value),
)
const fullControls = computed(
  () => !!programme.value && showsCityControls(programme.value, view.value),
)
const theaters = computed(
  () => new Map(programme.value?.theaters.map((item) => [item.id, item])),
)
const onlyTheater = computed(() =>
  programme.value?.theaters.length === 1 ? programme.value.theaters[0] : null,
)

function viewQuery(change: Partial<CityView>) {
  return cityViewQuery(route.query, {
    ...requestedView.value,
    page: 1,
    ...change,
  })
}
function viewHref(change: Partial<CityView>) {
  return router.resolve({ path: cityPath.value, query: viewQuery(change) }).href
}
// Dates and selections are steps to come back to; filters are not.
function show(change: Partial<CityView>, { replace = false } = {}) {
  return router.push({
    path: cityPath.value,
    query: viewQuery(change),
    replace,
  })
}
const dayChange = (date: string) => ({ date, week: false })
const weekChange = { date: undefined, week: true }

const tabs = computed(() => {
  const current = programme.value
  if (!current || !fullControls.value) return []
  const values: {
    value: CityProgrammeSelection
    label: string
    short: string
  }[] = [
    { value: 'all', label: 'Tous les films', short: 'Tous' },
    { value: 'new', label: 'Nouveautés', short: 'Nouveautés' },
  ]
  if (
    current.upcoming_classic_count >= CITY_CLASSICS_TAB_MINIMUM ||
    view.value.selection === 'classics'
  )
    values.push({ value: 'classics', label: 'Classiques', short: 'Classiques' })
  return values.map((tab) => {
    const change: Partial<CityView> = {
      selection: tab.value,
      sort: defaultCitySort(tab.value),
    }
    return {
      ...tab,
      count: current.selections[tab.value],
      selected: view.value.selection === tab.value,
      change,
    }
  })
})

const visibleMovies = computed(() => {
  const movies = programme.value?.items ?? []
  if (!hidesWatched.value) return watchedDiscovery.filter(movies, movieSlug)
  // The whole list is already here: « Voir plus » loads nothing, so the page
  // comes from the address and not from the last response.
  return watchedDiscovery
    .filter(movies, movieSlug)
    .slice(0, requestedView.value.page * CITY_PAGE_SIZE)
})
const totalMovies = computed(() =>
  hidesWatched.value
    ? watchedDiscovery.filter(programme.value?.items ?? [], movieSlug).length
    : (programme.value?.total ?? 0),
)
const groups = computed(() =>
  programme.value
    ? cityMovieGroups(
        programme.value,
        visibleMovies.value,
        totalMovies.value,
        view.value.selection,
      )
    : [],
)
const otherMovies = computed(() =>
  view.value.selection !== 'all'
    ? []
    : watchedDiscovery.filter(
        programme.value?.other_movies ?? [],
        (movie) => movie.slug,
      ),
)
const hasFilters = computed(
  () =>
    view.value.theaters.length > 0 ||
    view.value.language !== 'ALL' ||
    view.value.hours !== '' ||
    view.value.wellRated,
)
const week = computed(() =>
  programme.value && view.value.week
    ? periodDates(programme.value.from, programme.value.through)
    : [],
)
// Rows forget what they opened when the listed sessions change, not when
// « Voir plus » adds films below.
const listKey = computed(() =>
  JSON.stringify({ ...view.value, page: 1, city: programme.value?.city.slug }),
)

function movieSlug(film: CityProgrammeMovie) {
  return film.movie.slug
}
const filmLink = useFilmLink()
function filmHref(film: CityProgrammeMovie) {
  return filmLink(
    filmTarget(
      film.movie.slug,
      filmLinkTheaters(film),
      view.value.week ? null : (programme.value?.from ?? null),
      today.value,
    ),
  )
}
function cinemaHref(cinemaSlug: string, date?: string) {
  const path = `/cinema/${encodeURIComponent(cinemaSlug)}`
  return date && date !== today.value ? `${path}?date=${date}` : path
}
async function loadDay(movie: string, date: string) {
  const response = await api.cityProgramme(
    slug.value,
    cityMovieParams(view.value, excludedTypes.value, movie, date),
  )
  return response.items[0] ?? null
}

const summary = computed(() => {
  if (!programme.value) return ''
  const current = { ...programme.value, total: totalMovies.value }
  // The line above already names the only cinema.
  if (onlyTheater.value) current.theater_count = 0
  if (hidesWatched.value)
    current.showtime_count = watchedDiscovery
      .filter(current.items, movieSlug)
      .reduce((sum, film) => sum + film.showtime_count, 0)
  // Films count where they can be filtered, sessions on a day elsewhere.
  const countsMovies = compact.value || fullControls.value
  if (!onlyTheater.value || countsMovies)
    return citySummary(current, view.value, countsMovies)
  const count = `${current.showtime_count} séance${current.showtime_count > 1 ? 's' : ''}`
  if (current.from === today.value) return `${count} aujourd’hui.`
  return current.from === addCalendarDays(today.value, 1)
    ? `${count} demain.`
    : `${count} ${formatLongDate(current.from)}.`
})
const theaterAddress = computed(() => {
  const theater = onlyTheater.value
  if (!theater) return ''
  const town = `${theater.postal_code} ${theater.city}`.trim()
  return theater.postal_code && theater.address.includes(theater.postal_code)
    ? theater.address
    : [theater.address, town].filter(Boolean).join(', ')
})

const cityName = computed(() => programme.value?.city.name ?? '')
const canonicalUrl = computed(() =>
  absoluteSiteUrl(config.public.siteUrl, cityPath.value),
)
const isDefaultView = computed(() => Object.keys(route.query).length === 0)
const pageTitle = computed(() => {
  const current = programme.value
  if (!current) return 'Cinéma par ville : programme et séances - MesSeances'
  const place = `Cinéma ${atPlace(cityName.value)}`
  if (view.value.selection === 'classics')
    return `${place} : films classiques et rétrospectives - MesSeances`
  if (view.value.week)
    return `${place} : programme et séances de la semaine - MesSeances`
  return `${place} : séances du ${formatLongDateWithYear(current.from)} - MesSeances`
})
const pageDescription = computed(() =>
  programme.value
    ? cityShowtimesDescription(
        cityName.value,
        programme.value.theaters.length,
        programme.value.items.map((film) => film.movie.title),
        programme.value.total,
        view.value.week,
      )
    : 'Les séances de cinéma de la semaine, ville par ville.',
)
const robots = computed(() =>
  success.value && isDefaultView.value ? 'index,follow' : 'noindex,follow',
)
const cityJsonLd = computed(() => {
  const current = programme.value
  if (!current) return null
  const site = config.public.siteUrl
  const list = (id: string, paths: string[]): JsonLdNode => ({
    '@type': 'ItemList',
    '@id': `${canonicalUrl.value}#${id}`,
    itemListElement: paths.map((path, index) => ({
      '@type': 'ListItem',
      position: index + 1,
      url: absoluteSiteUrl(site, path),
    })),
  })
  const graph: JsonLdNode[] = [
    {
      '@type': 'BreadcrumbList',
      '@id': `${canonicalUrl.value}#breadcrumb`,
      itemListElement: [
        { name: 'Accueil', item: absoluteSiteUrl(site, '/') },
        { name: 'Cinémas', item: absoluteSiteUrl(site, '/cinemas') },
        { name: current.city.name, item: canonicalUrl.value },
      ].map((item, index) => ({
        '@type': 'ListItem',
        position: index + 1,
        ...item,
      })),
    },
  ]
  if (isDefaultView.value && current.theaters.length)
    graph.push(
      list(
        'cinema-list',
        current.theaters.map(
          (theater) => `/cinema/${encodeURIComponent(theater.slug)}`,
        ),
      ),
    )
  if (isDefaultView.value && current.items.length)
    graph.push(
      list(
        'film-list',
        current.items.map((film) =>
          filmLink(filmTarget(film.movie.slug, [], null, today.value)),
        ),
      ),
    )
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
  script: cityJsonLd.value
    ? [
        {
          key: 'city-jsonld',
          type: 'application/ld+json',
          innerHTML: cityJsonLd.value,
        },
      ]
    : [],
}))
</script>

<template>
  <main
    id="city-programme"
    :aria-busy="pending || watchedDiscovery.blocked.value"
    class="mx-auto min-h-[70vh] max-w-[1440px] bg-[#f8f7f2] px-3 py-4 text-ink [background-image:linear-gradient(rgba(39,39,42,0.07)_1px,transparent_1px),linear-gradient(90deg,rgba(39,39,42,0.07)_1px,transparent_1px)] [background-size:28px_28px] [font-family:'Noto_Sans_Variable',sans-serif] sm:px-6 sm:py-6 lg:px-8"
  >
    <SkeletonStatus v-if="pending && !state" label="Chargement des séances…">
      <PageHeroSkeleton dates />
      <ShowtimeGroupsSkeleton class="mt-8" />
    </SkeletonStatus>
    <EditorialStatePanel
      v-else-if="notFound"
      semantic="alert"
      size="standard"
      shadow="large"
      class="mx-auto max-w-3xl font-bold"
      ><template #icon><MapPin :size="36" aria-hidden="true" /></template
      ><template #heading
        ><h1 class="text-2xl font-black">Ville introuvable</h1></template
      >
      <p>Cette ville n’est pas disponible dans la programmation actuelle.</p>
      <template #actions
        ><NuxtLink
          to="/cinemas"
          class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] text-sm font-extrabold text-surface"
          >Voir les cinémas</NuxtLink
        ></template
      ></EditorialStatePanel
    >
    <EditorialStatePanel
      v-else-if="upstreamError"
      semantic="alert"
      size="standard"
      shadow="large"
      class="mx-auto max-w-3xl font-bold"
      ><template #icon
        ><AlertTriangle
          :size="34"
          class="text-primary"
          aria-hidden="true"
        /></template
      ><template #heading
        ><h1 class="text-2xl font-black">
          Impossible de charger cette ville
        </h1></template
      >
      <p>{{ upstreamError }}</p>
      <template #actions
        ><button
          type="button"
          class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-ink px-[0.9rem] py-[0.65rem] text-sm font-extrabold text-surface"
          @click="refresh()"
        >
          <RefreshCw :size="17" aria-hidden="true" />
          Réessayer
        </button></template
      ></EditorialStatePanel
    >

    <template v-else-if="programme">
      <Breadcrumbs
        :items="[
          { label: 'Accueil', to: '/' },
          { label: 'Cinémas', to: '/cinemas' },
          { label: programme.city.name }
        ]"
        class="max-sm:mb-3"
      />
      <header class="border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a]">
        <div
          class="flex items-start justify-between gap-4 px-3.5 pt-[15px] pb-[13px] sm:px-7 sm:pt-6 sm:pb-5"
        >
          <div class="min-w-0">
            <h1
              class="text-[34px] leading-[0.92] font-black tracking-[-0.06em] break-words uppercase sm:text-[clamp(2.75rem,5vw,3.5rem)]"
            >
              Cinéma {{ atPlace(programme.city.name)
              }}<span class="text-primary">.</span>
            </h1>
            <p
              class="mt-2.5 text-sm leading-normal font-semibold sm:mt-4 sm:text-base"
            >
              <template v-if="onlyTheater"
                ><NuxtLink
                  :to="cinemaHref(onlyTheater.slug, view.week ? undefined : programme.from)"
                  class="font-extrabold hover:text-primary"
                  ><TheaterName
                    name-class="underline decoration-2 underline-offset-4"
                    :name="theaterDisplayName(onlyTheater)"
                    :provider="onlyTheater.provider"
                    :theater-id="onlyTheater.id"
                  /></NuxtLink
                ><template v-if="theaterAddress"
                  >, {{ theaterAddress }}</template
                >.<br></template
              >{{ summary }}
            </p>
          </div>
          <div class="flex shrink-0 gap-2 max-sm:hidden">
            <NuxtLink
              :to="{ path: '/statistiques', query: { period: 'all', city: [programme.city.slug] } }"
              rel="nofollow"
              aria-label="Statistiques"
              title="Statistiques"
              class="inline-flex size-11 shrink-0 items-center justify-center border-2 border-ink bg-surface hover:bg-highlight focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
            >
              <ChartNoAxesCombined :size="20" aria-hidden="true" />
            </NuxtLink>
            <ShareButton />
          </div>
        </div>
        <div
          v-if="programme.available_dates.length"
          class="border-t-2 border-ink bg-[#f1efe8] px-3.5 py-[9px] sm:px-7 sm:py-3"
        >
          <ShowtimeDateBar
            :selected-date="programme.from"
            :available-dates="programme.available_dates"
            :today="today"
            :date-href="(date) => viewHref(dayChange(date))"
            :week-tab="{ href: viewHref(weekChange), selected: view.week }"
            mobile-tabs="all"
            @select="show(dayChange($event))"
            @select-week="show(weekChange)"
          />
        </div>
        <nav
          v-if="tabs.length"
          class="flex border-t-2 border-ink"
          aria-label="Films affichés"
        >
          <NuxtLink
            v-for="tab in tabs"
            :key="tab.value"
            :to="viewHref(tab.change)"
            rel="nofollow"
            class="flex min-h-11 items-center justify-center border-r-2 border-ink px-4 text-[13.5px] font-extrabold whitespace-nowrap focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-accent max-sm:not-first:grow max-sm:not-first:px-1 max-sm:last:border-r-0 sm:px-5 sm:py-3 sm:text-[14.5px]"
            :class="tab.selected ? 'bg-ink text-white' : 'hover:bg-[#fff3c4]'"
            :aria-current="tab.selected ? 'page' : undefined"
          >
            <span class="sm:hidden">{{ tab.short }}</span
            ><span class="max-sm:hidden">{{ tab.label }}</span
            ><small class="ml-1 text-xs opacity-70 sm:ml-1.5">{{
              tab.count
            }}</small>
          </NuxtLink>
        </nav>
        <CityProgrammeFilters
          v-if="fullControls"
          :view="requestedView"
          :theaters="programme.theaters"
          @change="show($event, { replace: true })"
        />
        <div
          v-else-if="programme.theaters.length > 1"
          class="flex gap-2 overflow-x-auto border-t-2 border-ink px-3.5 py-[11px] sm:flex-wrap sm:px-7 sm:py-3"
          role="group"
          aria-label="Cinémas affichés"
        >
          <button
            type="button"
            class="min-h-11 shrink-0 border-2 border-ink px-3 text-[13px] font-extrabold focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-accent sm:min-h-9"
            :class="requestedView.theaters.length ? 'hover:bg-[#fff3c4]' : 'bg-ink text-white'"
            :aria-pressed="!requestedView.theaters.length"
            @click="show({ theaters: [] }, { replace: true })"
          >
            Tous
          </button>
          <button
            v-for="theater in programme.theaters"
            :key="theater.id"
            type="button"
            class="min-h-11 shrink-0 border-2 border-ink px-3 text-[13px] font-extrabold focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-accent sm:min-h-9"
            :class="requestedView.theaters.includes(theater.id) ? 'bg-ink text-white' : 'hover:bg-[#fff3c4]'"
            :aria-pressed="requestedView.theaters.includes(theater.id)"
            @click="show({ theaters: [theater.id] }, { replace: true })"
          >
            <TheaterName
              :name="theaterDisplayName(theater)"
              :provider="theater.provider"
              :theater-id="theater.id"
              :white-logo="requestedView.theaters.includes(theater.id)"
            /><small class="ml-1.5 text-xs opacity-70">{{
              theater.showtime_count
            }}</small>
          </button>
        </div>
      </header>

      <WatchedReadiness v-if="watchedDiscovery.blocked.value" />
      <SkeletonStatus v-else-if="awaitsRatings" label="Chargement des films…">
        <ShowtimeGroupsSkeleton class="mt-8" />
      </SkeletonStatus>
      <EditorialStatePanel
        v-else-if="programme.theaters.length === 0"
        size="standard"
        shadow="large"
        class="mx-auto mt-8 max-w-3xl font-bold"
        ><template #icon><Building2 :size="36" aria-hidden="true" /></template
        ><template #heading
          ><h2 class="text-2xl font-black">
            Aucun cinéma disponible
          </h2></template
        >
        <p>
          La programmation actuelle ne contient aucun cinéma dans cette ville.
        </p></EditorialStatePanel
      >
      <EditorialStatePanel
        v-else-if="visibleMovies.length === 0"
        size="standard"
        shadow="large"
        class="mx-auto mt-8 max-w-3xl font-bold"
        ><template #icon><CalendarX :size="36" aria-hidden="true" /></template
        ><template #heading
          ><h2 class="text-2xl font-black">Aucune séance trouvée</h2></template
        >
        <p v-if="hasFilters">Aucun film ne correspond à ces filtres.</p>
        <p v-else-if="hidesWatched">
          Vos réglages masquent les films que vous avez déjà vus.
        </p>
        <p v-else>Aucun film n’est programmé à ces dates.</p>
        <template v-if="hasFilters" #actions
          ><button
            type="button"
            class="inline-flex min-h-11 items-center border-2 border-ink bg-ink px-4 text-sm font-extrabold text-surface"
            @click="show({ theaters: [], language: 'ALL', hours: '', wellRated: false }, { replace: true })"
          >
            Effacer les filtres
          </button></template
        ></EditorialStatePanel
      >

      <div
        v-else
        :key="listKey"
        class="transition-opacity"
        :class="pending ? 'opacity-60' : undefined"
      >
        <template v-if="compact">
          <section
            v-for="group in groups"
            :key="group.key"
            class="mt-5 border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] sm:mt-7"
            :aria-label="group.title || 'Films'"
          >
            <div
              v-if="group.title"
              class="border-b-2 border-ink px-3 py-2.5 sm:flex sm:flex-wrap sm:items-baseline sm:gap-3 sm:px-5 sm:py-3.5"
              :class="group.cycle ? 'bg-[#ffcf3f]' : 'bg-[#f1efe8]'"
            >
              <h2
                class="text-[21px] leading-tight font-black tracking-[-0.045em] sm:text-2xl"
              >
                {{ group.title }}
              </h2>
              <p class="mt-[3px] text-[13px] font-bold sm:mt-0">
                {{ group.detail }}
              </p>
            </div>
            <div
              v-if="week.length"
              class="hidden gap-x-3.5 border-b-2 border-ink bg-[#f1efe8] px-[18px] py-2 text-xs font-extrabold lg:grid"
              :class="onlyTheater ? 'grid-cols-[46px_minmax(0,1fr)_520px]' : 'grid-cols-[46px_minmax(0,1fr)_138px_520px]'"
              aria-hidden="true"
            >
              <span />
              <span>Film</span>
              <span v-if="!onlyTheater">Cinéma</span>
              <div class="grid grid-cols-7 gap-[5px] text-center">
                <span v-for="date in week" :key="date">{{
                  shortDay(date)
                }}</span>
              </div>
            </div>
            <ul>
              <CityFilmRow
                v-for="film in group.movies"
                :key="film.movie.slug"
                :film="film"
                :theaters="theaters"
                :city-slug="programme.city.slug"
                :week="week"
                :in-cycle="group.cycle"
                :cycle-theater-id="group.theaterId"
                :single-cinema="!!onlyTheater"
                :film-href="filmHref(film)"
                :cinema-href="cinemaHref"
                :load-day="loadDay"
              />
            </ul>
          </section>
        </template>
        <ul
          v-else
          class="mt-6 divide-y-2 divide-ink border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] sm:mt-7"
        >
          <CityFilmBlock
            v-for="film in visibleMovies"
            :key="film.movie.slug"
            :film="film"
            :theaters="theaters"
            :city-slug="programme.city.slug"
            :single-cinema="!!onlyTheater"
            :film-href="filmHref(film)"
            :cinema-href="cinemaHref"
          />
        </ul>
        <div
          v-if="visibleMovies.length < totalMovies"
          class="mt-7 flex flex-wrap items-center gap-4 text-sm font-bold"
        >
          <NuxtLink
            :to="viewHref({ page: requestedView.page + 1 })"
            rel="nofollow"
            replace
            class="inline-flex min-h-12 items-center border-2 border-ink bg-[#ffcf3f] px-5 text-[15px] font-extrabold shadow-[4px_4px_0_#27272a] hover:bg-ink hover:text-white focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-accent"
            >Voir plus de films</NuxtLink
          >
          <span>{{ visibleMovies.length }} sur {{ totalMovies }}</span>
        </div>
      </div>

      <section
        v-if="otherMovies.length"
        class="mt-11"
        aria-labelledby="city-other-films"
      >
        <h2
          id="city-other-films"
          class="text-[25px] leading-tight font-black tracking-[-0.045em] sm:text-[30px]"
        >
          Aussi à l’affiche {{ atPlace(programme.city.name)
          }}<span class="text-primary">.</span>
        </h2>
        <ul
          class="mt-4 grid grid-cols-3 gap-[13px] sm:grid-cols-5 sm:gap-4 lg:grid-cols-7"
        >
          <li v-for="movie in otherMovies" :key="movie.slug">
            <NuxtLink
              :to="filmLink(filmTarget(movie.slug, [], movie.next_date, today))"
              class="group block"
            >
              <span
                class="relative block aspect-[2/3] border-2 border-ink bg-[#e8e6de] shadow-[4px_4px_0_#27272a]"
              >
                <PosterImage
                  :src="movie.poster_url"
                  :alt="`Affiche de ${movie.title}`"
                  sizes="(min-width: 1024px) 180px, 30vw"
                  class="size-full"
                  image-class="size-full object-cover"
                  fallback-variant="icon-only"
                  fallback-class="text-muted/60"
                  :fallback-text="null"
                />
                <WatchedBadge :slug="movie.slug" />
                <PosterScore :slug="movie.slug" small />
              </span>
              <span
                class="mt-3 block text-[13px] leading-tight font-extrabold break-words group-hover:underline"
                >{{
                  movie.title
                }}</span
              >
              <span class="mt-0.5 block text-xs font-semibold text-muted"
                >Dès le {{ formatLongDate(movie.next_date) }}</span
              >
            </NuxtLink>
          </li>
        </ul>
      </section>

      <section
        v-if="programme.theaters.length > 1"
        class="mt-11"
        aria-labelledby="city-cinemas"
      >
        <h2
          id="city-cinemas"
          class="text-[25px] leading-tight font-black tracking-[-0.045em] sm:text-[30px]"
        >
          Les {{ programme.theaters.length }} cinémas<span class="text-primary"
            >.</span
          >
        </h2>
        <ul
          class="mt-4 grid border-2 border-ink bg-surface shadow-[6px_6px_0_#27272a] sm:grid-cols-2 lg:grid-cols-3"
        >
          <li
            v-for="theater in programme.theaters"
            :key="theater.id"
            class="-mb-px border-b border-[#d4d4d8] px-3.5 py-3 sm:-mr-px sm:border-r sm:px-[18px]"
          >
            <NuxtLink
              :to="cinemaHref(theater.slug)"
              class="text-[15px] font-extrabold hover:text-primary"
              ><TheaterName
                name-class="underline decoration-2 underline-offset-4"
                :name="theaterDisplayName(theater)"
                :provider="theater.provider"
                :theater-id="theater.id"
              /></NuxtLink
            >
            <p class="mt-1 text-[13px] font-semibold text-[#52525b]">
              {{
                [theater.address, theater.postal_code].filter(Boolean).join(', ')
              }}
            </p>
          </li>
        </ul>
      </section>
    </template>
    <ShowtimeInspector :controller="showtimeInspector" />
  </main>
</template>
