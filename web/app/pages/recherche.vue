<script setup lang="ts">
import { isBroadTheaterSelection } from '~/utils/cinemaSelection'
import {
  AlertTriangle,
  CalendarSearch,
  Check,
  ChevronDown,
  LoaderCircle,
  LocateFixed,
  Search,
  SlidersHorizontal,
  X,
} from '@lucide/vue'
import TimeRangeSlider from '~/components/TimeRangeSlider.vue'
import type { Language, QueryFormat, SlotResult } from '~/types/api'
import type { ResultGrouping, ResultLayout } from '~/types/showtimeResults'
import {
  addCalendarDays,
  createServiceTimeOptions,
  formatLongDate,
  todayInParis,
} from '~/utils/date'
import { formatLabel } from '~/utils/formats'
import {
  calendarDate,
  enumQueryValue,
  mergeOwnedQuery,
  queriesEqual,
  singularQueryValue,
} from '~/utils/routeQuery'
import { buildSearchMetaDescription } from '~/utils/searchMetadata'
import { partitionWatchlistResults } from '~/utils/watchlistResults'
import { buildCompleteSearchShareTarget } from '~/utils/searchShareTarget'
import { theaterSelectionsEqual } from '~/utils/sharedTheaterSelection'
import { absoluteSiteUrl } from '~/utils/siteUrl'
import {
  type SpecialChoice,
  specialFilterName,
  specialOptions,
  specialValues,
} from '~/utils/specialSessions'
import { theaterDisplayName } from '~/utils/theaterDisplayName'
import {
  formatPositionAccuracy,
  formatTheaterDistance,
} from '~/utils/theaterDistance'
import {
  languageLabel,
  queryFormatOptions,
  queryFormatValues,
  queryLanguageOptions,
  queryLanguageValues,
} from '~/utils/showtimeFilters'
import { languageOptionTitle } from '~/utils/languageGlossary'
import {
  filterCompatibleShowtimeResults,
  filterSelectedShowtimeResults,
  parseShowtimeSelection,
  resultGroupingOptions,
  resultLayoutOptions,
  showtimeSelectionQueryValues,
  toSlotShowtimeResults,
  validShowtimeSelectionKeys,
} from '~/utils/showtimeResults'
import type { LocationQuery } from 'vue-router'

const OWNED_QUERY_KEYS = [
  'theaters',
  'date',
  'start_after',
  'finish_before',
  'language',
  'format',
  'include_ads',
  'buffer_ads',
  'allow_overlap',
  'special',
] as const
const DISPLAY_QUERY_KEYS = ['grouping', 'layout', 'view'] as const
const SELECTION_QUERY_KEYS = ['selected', 'selected_only'] as const
const PROJECTION_QUERY_KEYS = [
  ...SELECTION_QUERY_KEYS,
  'allow_overlap',
] as const
const REQUIRED_QUERY_KEYS = [
  'theaters',
  'date',
  'start_after',
  'finish_before',
] as const
const PARIS_TIMEZONE = 'Europe/Paris'
const DEFAULT_RANGE_STEPS = 12
const ADS_BUFFER_MINUTES = 15
const THEATER_BATCH_SIZE = 10
// The API accepts at most this many theaters in one slot search.
const SLOT_THEATER_LIMIT = 100
// "Autour de moi" radii; nearby cinemas stop at 50 km (at most 100).
const NEARBY_RADIUS_OPTIONS = [5, 10, 25, 50] as const
const DEFAULT_NEARBY_RADIUS = 10

const api = useMesSeancesApi()
const route = useRoute()
const showtimeInspector = provideShowtimeInspector()
const router = useRouter()
const watchlist = useWatchlist()
const discovery = useWatchedDiscovery('search')
const displayPreferences = useDisplayPreferences()
const watchlistOnly = ref(false)
watch(
  watchlist.scopeKey,
  () => {
    watchlistOnly.value = false
  },
  { flush: 'sync' },
)
const cinemaSelection = usePageCinemaSelection()
const {
  activeTheaterIds,
  activeTheaters,
  theaters,
  isInitialized,
  isLoading,
  error: preferencesError,
  initialize,
  retrySynchronization,
  isSharedSelectionDifferent,
  selectionScopeKey,
} = cinemaSelection
// Without any cinema selection, "Autour de moi" fills the cinema list with the
// located cinemas within a radius, nearest first and all checked. They then
// behave like any cinema selection, in the request and in the search URL.
const nearby = useNearbyTheaterSelection(cinemaSelection, 'recherche')
const nearbyRadius = ref<number>(DEFAULT_NEARBY_RADIUS)

interface SearchForm {
  date: string
  startAfter: string
  finishBefore: string
  language: Language
  format: QueryFormat
  includeAds: boolean
  allowOverlap: boolean
  special: SpecialChoice
}

const form = reactive<SearchForm>({
  date: '',
  startAfter: '12:00',
  finishBefore: '15:00',
  language: 'ALL',
  format: 'ALL',
  includeAds: true,
  allowOverlap: false,
  special: 'ALL',
})
const timeOptions = createServiceTimeOptions()
const validTimes = new Set(timeOptions.map((option) => option.value))
const results = ref<SlotResult[] | null>(null)
const pending = ref(false)
const errorMessage = ref('')
const searchedDate = ref('')
const theaterValidationMessage = ref('')
const appliedSearch = ref<AppliedSearch | null>(null)
const isFilterSheetOpen = ref(false)
const isTheaterListOpen = ref(false)
const isAdvancedOptionsOpen = ref(false)
const draftTheaterIds = ref<string[]>([])
const draftBroadScope = ref(false)
const broadPreferenceScope = computed(() =>
  isBroadTheaterSelection(activeTheaterIds.value, theaters.value),
)
// Cinemas a route or a draft may reference.
const preferenceScopeTheaters = computed(() =>
  broadPreferenceScope.value ? theaters.value : activeTheaters.value,
)
const nearbyScope = computed(
  () => nearby.active.value && broadPreferenceScope.value,
)
function nearbyTheatersWithin(radius: number) {
  const distances = nearby.distances.value
  return nearby.selection.activeTheaters.value.filter(
    (theater) =>
      (distances.get(theater.id) ?? Number.POSITIVE_INFINITY) <= radius,
  )
}
const nearbyRadiusOptions = computed(() =>
  nearbyScope.value
    ? NEARBY_RADIUS_OPTIONS.map((radius) => ({
        radius,
        count: nearbyTheatersWithin(radius).length,
      }))
    : [],
)
// The listed cinemas: nearby ones within the radius, else the preference scope.
const searchScopeTheaters = computed(() =>
  nearbyScope.value
    ? nearbyTheatersWithin(nearbyRadius.value)
    : preferenceScopeTheaters.value,
)
const nearbyRadiusModel = computed({
  get: () => nearbyRadius.value,
  set: (radius: number) => selectNearbyTheaters(radius),
})
const filterForm = ref<HTMLFormElement | null>(null)
const timeRange = ref<InstanceType<typeof TimeRangeSlider> | null>(null)
const sheetCloseButton = ref<HTMLButtonElement | null>(null)
const modifierButton = ref<HTMLButtonElement | null>(null)
const dateBar = ref<{
  getTriggerElement: () => HTMLButtonElement | null
} | null>(null)
const calendarMenu = ref<HTMLElement | null>(null)
const resultsRegion = ref<HTMLElement | null>(null)
const isCalendarOpen = ref(false)
const isCompactCalendarViewport = ref(false)
const isResolvingInitialSearch = ref(
  REQUIRED_QUERY_KEYS.every((key) => key in route.query),
)
const isFilterFormVisible = computed(
  () =>
    isFilterSheetOpen.value ||
    !(appliedSearch.value || isResolvingInitialSearch.value),
)
const searchActionBarVisible = useState(
  'search-action-bar-visible',
  () => false,
)
watch(
  isFilterFormVisible,
  (visible) => {
    searchActionBarVisible.value = visible
  },
  { immediate: true, flush: 'sync' },
)
const isCenteredCalendar = computed(
  () => isFilterSheetOpen.value && isCompactCalendarViewport.value,
)
const todayDate = ref(todayInParis())
const resultGrouping = computed<ResultGrouping>(() =>
  singularQueryValue(route.query.grouping) === 'chronological'
    ? 'chronological'
    : 'movie',
)
const resultLayout = computed<ResultLayout>(() =>
  singularQueryValue(route.query.layout) === 'boxes' ? 'boxes' : 'lines',
)
const groupingOptions = resultGroupingOptions
const layoutOptions = resultLayoutOptions
const normalizedResults = computed(() =>
  toSlotShowtimeResults(results.value ?? [], appliedSearch.value?.date ?? null),
)
// Film groups open on the searched cinemas; the saved ones need no parameter.
const resultFilmTheaterIds = computed(() => {
  const ids = appliedSearch.value?.theaterIds ?? []
  return theaterSelectionsEqual(ids, cinemaSelection.favoriteTheaterIds.value)
    ? []
    : ids
})
const policyResults = computed(() =>
  discovery
    .filter(normalizedResults.value, (item) => item.movieSlug)
    .filter(
      (item) => !displayPreferences.hidesElsewhere(item.movieSessionType),
    ),
)
const routeSelectedShowtimeKeys = computed(() =>
  parseShowtimeSelection(singularQueryValue(route.query.selected)),
)
const selectedShowtimeKeys = computed(() =>
  validShowtimeSelectionKeys(
    policyResults.value,
    routeSelectedShowtimeKeys.value,
  ),
)
const selectedCount = computed(() => selectedShowtimeKeys.value.length)
const routeSelectedOnly = computed(
  () => singularQueryValue(route.query.selected_only) === '1',
)
const selectedOnly = computed(
  () => selectedCount.value > 0 && routeSelectedOnly.value,
)
const compatibleResults = computed(() =>
  selectedOnly.value
    ? filterSelectedShowtimeResults(
        policyResults.value,
        selectedShowtimeKeys.value,
      )
    : appliedSearch.value?.allowOverlap
      ? policyResults.value
      : filterCompatibleShowtimeResults(
          policyResults.value,
          selectedShowtimeKeys.value,
        ),
)
const personalizedPending = computed(
  () =>
    discovery.blocked.value ||
    (!!watchlist.owner.value && !watchlist.ready.value),
)
const resultSections = computed(() => {
  if (personalizedPending.value) return []
  if (!watchlist.owner.value)
    return [{ key: 'public', title: '', results: compatibleResults.value }]
  return partitionWatchlistResults(
    compatibleResults.value,
    watchlist.slugs.value,
    watchlistOnly.value,
  )
})
const visibleResults = computed(() =>
  resultSections.value.flatMap((section) => section.results),
)
const shareTarget = computed(() => {
  const search = appliedSearch.value
  if (!search) return null

  return buildCompleteSearchShareTarget({
    ...search,
    grouping: resultGrouping.value,
    layout: resultLayout.value,
    selectedShowtimeKeys:
      results.value === null
        ? routeSelectedShowtimeKeys.value
        : validShowtimeSelectionKeys(
            normalizedResults.value,
            routeSelectedShowtimeKeys.value,
          ),
    selectedOnly: routeSelectedOnly.value,
  })
})
const activeFilterSummary = computed(() => {
  const search = appliedSearch.value
  if (!search) return []
  const items = [
    formatLongDate(search.date),
    `${search.startAfter.replace(':', 'h')}–${search.finishBefore.replace(':', 'h')}`,
    search.theaterIds.length
      ? `${search.theaterIds.length} cinéma${search.theaterIds.length > 1 ? 's' : ''}`
      : 'Tous les cinémas',
  ]
  if (!search.includeAds) items.push('Publicités non incluses')
  if (search.language !== 'ALL') items.push(languageLabel(search.language))
  if (search.format !== 'ALL') items.push(formatLabel(search.format))
  if (search.special !== 'ALL') items.push(specialFilterName(search.special))
  if (search.allowOverlap) items.push('Chevauchement autorisé')
  return items
})
const compactFilterSummary = computed(() => {
  const search = appliedSearch.value
  if (!search) return ''
  return `${formatCompactDate(search.date)} · ${formatCompactTime(search.startAfter)}–${formatCompactTime(search.finishBefore)} · ${search.theaterIds.length ? `${search.theaterIds.length} cinémas` : 'Tous les cinémas'}`
})
const draftTheaterIdSet = computed(() => new Set(draftTheaterIds.value))
const draftTheaters = computed(() =>
  preferenceScopeTheaters.value.filter((theater) =>
    draftTheaterIdSet.value.has(theater.id),
  ),
)
const availableDateOptions = computed(() => {
  const available = new Set(
    (draftBroadScope.value ? theaters.value : draftTheaters.value).flatMap(
      (theater) => theater.available_dates ?? [],
    ),
  )
  return [...available].sort()
})
const hasAvailableDates = computed(() => availableDateOptions.value.length > 0)
const quickDateOptions = computed(() => [
  todayDate.value,
  addCalendarDays(todayDate.value, 1),
])
const hasValidSelectedDate = computed(() => Boolean(calendarDate(form.date)))
const favoriteSummary = computed(() => {
  const count = draftTheaterIds.value.length
  if (draftBroadScope.value) return 'Tous les cinémas'
  return `${count} cinéma${count === 1 ? '' : 's'} inclus`
})
let isReady = false
let lastSearchKey = ''
let requestId = 0
// Search key last launched from the form, to tell it from a link or history.
let submittedSearchKey = ''
const searchAnalytics = usePublicSearchAnalytics()
let sheetTrigger: HTMLElement | null = null
let bodyOverflowBeforeLock: string | null = null
let mobileMediaQuery: MediaQueryList | null = null
let compactCalendarMediaQuery: MediaQueryList | null = null
let resultScrollIntent = false

interface AppliedSearch {
  theaterIds: string[]
  date: string
  startAfter: string
  finishBefore: string
  language: Language
  format: QueryFormat
  includeAds: boolean
  allowOverlap: boolean
  special: SpecialChoice
  bufferAds: number
}

function parisWallMinutes(now: Date): number {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: PARIS_TIMEZONE,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(now)
  const hour = Number(parts.find((part) => part.type === 'hour')?.value)
  const minute = Number(parts.find((part) => part.type === 'minute')?.value)
  const second = Number(parts.find((part) => part.type === 'second')?.value)
  return (
    (Number.isFinite(hour) ? hour : 0) * 60 +
    (Number.isFinite(minute) ? minute : 0) +
    (Number.isFinite(second) ? second : 0) / 60 +
    now.getMilliseconds() / 60_000
  )
}

function serviceMinutes(value: string): number {
  const [hour, minute] = value.split(':').map(Number)
  const wallMinutes = (hour ?? 0) * 60 + (minute ?? 0)
  return wallMinutes < 8 * 60 ? wallMinutes + 24 * 60 : wallMinutes
}

function currentDefaultTimeRange(now: Date) {
  const lastIndex = timeOptions.length - 1
  const firstServiceMinute = serviceMinutes(timeOptions[0]?.value ?? '08:00')
  const wallMinutes = parisWallMinutes(now)
  const currentMinutes =
    wallMinutes < firstServiceMinute ? wallMinutes + 24 * 60 : wallMinutes
  let startIndex = timeOptions.findIndex(
    (option) => serviceMinutes(option.value) >= currentMinutes,
  )
  if (startIndex < 0) startIndex = lastIndex
  startIndex = Math.min(startIndex, Math.max(lastIndex - 1, 0))
  const endIndex = Math.min(startIndex + DEFAULT_RANGE_STEPS, lastIndex)
  return {
    start: timeOptions[startIndex]?.value ?? '12:00',
    end: timeOptions[endIndex]?.value ?? '15:00',
  }
}

function formatCompactDate(date: string) {
  const [year, month, day] = date.split('-').map(Number)
  if (!year || !month || !day) return date
  return new Intl.DateTimeFormat('fr-FR', {
    day: 'numeric',
    month: 'long',
    timeZone: 'Europe/Paris',
  }).format(new Date(Date.UTC(year, month - 1, day, 12)))
}

function formatCompactTime(time: string) {
  const [hour, minute] = time.split(':')
  return minute === '00' ? `${Number(hour)}h` : `${Number(hour)}h${minute}`
}

function toggleSearchTheater(theaterId: string) {
  const selected = new Set(draftTheaterIds.value)
  if (selected.has(theaterId)) selected.delete(theaterId)
  else selected.add(theaterId)
  draftTheaterIds.value = searchScopeTheaters.value
    .filter((theater) => selected.has(theater.id))
    .map((theater) => theater.id)
  if (draftTheaterIds.value.length > 0) theaterValidationMessage.value = ''
}

function defaultNearbyRadius(): number {
  const options = nearbyRadiusOptions.value
  return (
    (
      options.find(
        (option) => option.radius >= DEFAULT_NEARBY_RADIUS && option.count > 0,
      ) ?? options.find((option) => option.count > 0)
    )?.radius ?? DEFAULT_NEARBY_RADIUS
  )
}

// Checks every nearby cinema within the radius, replacing the draft scope.
function selectNearbyTheaters(radius: number = defaultNearbyRadius()) {
  nearbyRadius.value = radius
  draftBroadScope.value = false
  draftTheaterIds.value = searchScopeTheaters.value.map((theater) => theater.id)
  if (draftTheaterIds.value.length > 0) theaterValidationMessage.value = ''
}

// The smallest radius listing every drafted cinema, so none is hidden.
function fitNearbyRadius(ids: readonly string[]) {
  const distances = nearby.distances.value
  const farthest = Math.max(
    0,
    ...ids.map((id) => distances.get(id) ?? Number.POSITIVE_INFINITY),
  )
  nearbyRadius.value =
    NEARBY_RADIUS_OPTIONS.find((radius) => radius >= farthest) ??
    defaultNearbyRadius()
}

function applyDefaultDraftScope() {
  if (nearbyScope.value) {
    selectNearbyTheaters()
    return
  }
  draftBroadScope.value = broadPreferenceScope.value
  draftTheaterIds.value = draftBroadScope.value
    ? []
    : [...activeTheaterIds.value]
}

function startNearby() {
  if (!nearbyScope.value) {
    nearby.start()
    return
  }
  selectNearbyTheaters()
  isTheaterListOpen.value = true
}

function adsBufferFromQuery(value: string | null | undefined): number {
  if (!value || !/^\d+$/.test(value)) return ADS_BUFFER_MINUTES
  const buffer = Number(value)
  return Number.isSafeInteger(buffer) && buffer <= 120
    ? buffer
    : ADS_BUFFER_MINUTES
}

function canonicalDisplayValues(query: LocationQuery) {
  return {
    grouping:
      singularQueryValue(query.grouping) === 'chronological'
        ? 'chronological'
        : undefined,
    layout: singularQueryValue(query.layout) === 'boxes' ? 'boxes' : undefined,
  }
}

function withCanonicalDisplayQuery(query: LocationQuery) {
  return mergeOwnedQuery(
    query,
    DISPLAY_QUERY_KEYS,
    canonicalDisplayValues(query),
  )
}

function bareQuery() {
  const query = mergeOwnedQuery(
    mergeOwnedQuery(route.query, OWNED_QUERY_KEYS, {}),
    SELECTION_QUERY_KEYS,
    {},
  )
  return withCanonicalDisplayQuery(query)
}

function submittedQuery(search: AppliedSearch, preserveSelection = true) {
  let query = mergeOwnedQuery(route.query, OWNED_QUERY_KEYS, {
    theaters: search.theaterIds.join(','),
    date: search.date,
    start_after: search.startAfter,
    finish_before: search.finishBefore,
    language: search.language === 'ALL' ? undefined : search.language,
    format: search.format === 'ALL' ? undefined : search.format,
    include_ads: search.includeAds ? undefined : '0',
    allow_overlap: search.allowOverlap ? '1' : undefined,
    special: search.special === 'ALL' ? undefined : search.special,
    buffer_ads:
      search.bufferAds === ADS_BUFFER_MINUTES
        ? undefined
        : String(search.bufferAds),
  })
  if (!preserveSelection)
    query = mergeOwnedQuery(query, SELECTION_QUERY_KEYS, {})
  return withCanonicalDisplayQuery(query)
}

function searchKey(search: AppliedSearch) {
  // Overlap only changes the local projection; retain loaded results and selection.
  return [
    search.theaterIds.join(','),
    search.date,
    search.startAfter,
    search.finishBefore,
    search.language,
    search.format,
    search.includeAds ? '1' : '0',
    search.bufferAds,
    search.special,
  ].join('|')
}

async function canonicalizeShowtimeSelection() {
  if (results.value === null) return
  const query = mergeOwnedQuery(
    route.query,
    SELECTION_QUERY_KEYS,
    showtimeSelectionQueryValues(
      validShowtimeSelectionKeys(
        normalizedResults.value,
        routeSelectedShowtimeKeys.value,
      ),
      routeSelectedOnly.value,
    ),
  )
  if (!queriesEqual(route.query, query)) await router.replace({ query })
}

async function setShowtimeSelection(keys: readonly string[]) {
  const query = mergeOwnedQuery(
    route.query,
    SELECTION_QUERY_KEYS,
    showtimeSelectionQueryValues(keys, routeSelectedOnly.value),
  )
  if (!queriesEqual(route.query, query)) await router.replace({ query })
}

async function setSelectedOnly(event: Event) {
  // SAFETY: This handler is bound directly to the selected-only checkbox's change event.
  const checked = (event.target as HTMLInputElement).checked
  const query = mergeOwnedQuery(
    route.query,
    SELECTION_QUERY_KEYS,
    showtimeSelectionQueryValues(selectedShowtimeKeys.value, checked),
  )
  if (!queriesEqual(route.query, query)) await router.replace({ query })
}

async function setAllowOverlap() {
  if (!appliedSearch.value) return
  appliedSearch.value.allowOverlap = form.allowOverlap
  const query = mergeOwnedQuery(route.query, ['allow_overlap'], {
    allow_overlap: form.allowOverlap ? '1' : undefined,
  })
  if (!queriesEqual(route.query, query)) await router.replace({ query })
}

async function toggleShowtimeSelection(key: string) {
  const nextKeys = new Set(selectedShowtimeKeys.value)
  if (nextKeys.has(key)) nextKeys.delete(key)
  else nextKeys.add(key)
  await setShowtimeSelection([...nextKeys])
}

async function clearShowtimeSelection() {
  await setShowtimeSelection([])
}

async function setResultGrouping(grouping: string) {
  if (grouping !== 'movie' && grouping !== 'chronological') return
  if (grouping === resultGrouping.value) return
  await router.push({
    query: mergeOwnedQuery(route.query, DISPLAY_QUERY_KEYS, {
      grouping: grouping === 'chronological' ? grouping : undefined,
      layout: resultLayout.value === 'boxes' ? 'boxes' : undefined,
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
      layout: layout === 'boxes' ? layout : undefined,
    }),
  })
}

function lockBodyScroll() {
  if (bodyOverflowBeforeLock !== null) return
  bodyOverflowBeforeLock = document.body.style.overflow
  document.body.style.overflow = 'hidden'
}

function unlockBodyScroll() {
  if (bodyOverflowBeforeLock === null) return
  document.body.style.overflow = bodyOverflowBeforeLock
  bodyOverflowBeforeLock = null
}

async function openFilterSheet(event: MouseEvent) {
  sheetTrigger =
    event.currentTarget instanceof HTMLElement
      ? event.currentTarget
      : modifierButton.value
  isFilterSheetOpen.value = true
  lockBodyScroll()
  await nextTick()
  sheetCloseButton.value?.focus()
}

function openTimeSlotEditor(event: MouseEvent) {
  if (isMobileViewport()) return openFilterSheet(event)
  timeRange.value?.focusStart()
}

function closeFilterSheet({ restoreFocus = true } = {}) {
  if (!isFilterSheetOpen.value) return
  isFilterSheetOpen.value = false
  unlockBodyScroll()
  if (restoreFocus && sheetTrigger?.isConnected)
    nextTick(() => sheetTrigger?.focus())
}

const FOCUSABLE_SELECTOR =
  'a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])'

function focusableElementsWithin(container: HTMLElement) {
  return [
    ...container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR),
  ].filter(
    (element) =>
      !element.hasAttribute('disabled') &&
      element.getAttribute('aria-hidden') !== 'true' &&
      element.getClientRects().length > 0,
  )
}

function sheetFocusableElements() {
  if (!filterForm.value) return []
  const formElements = focusableElementsWithin(filterForm.value)
  if (!isCalendarOpen.value || !calendarMenu.value) return formElements

  const menuElements = focusableElementsWithin(calendarMenu.value)
  const calendarTrigger = dateBar.value?.getTriggerElement() ?? null
  const triggerIndex = calendarTrigger
    ? formElements.indexOf(calendarTrigger)
    : -1
  if (triggerIndex < 0) return [...formElements, ...menuElements]
  return [
    ...formElements.slice(0, triggerIndex + 1),
    ...menuElements,
    ...formElements.slice(triggerIndex + 1),
  ]
}

function originatedInCalendarMenu(event: KeyboardEvent) {
  return event
    .composedPath()
    .some(
      (target) =>
        target instanceof Element &&
        target.classList.contains('editorial-calendar-menu'),
    )
}

function handleSheetKeydown(event: KeyboardEvent) {
  if (!isFilterSheetOpen.value) return
  if (event.key === 'Escape') {
    if (isCalendarOpen.value || originatedInCalendarMenu(event)) return
    event.preventDefault()
    closeFilterSheet()
    return
  }
  if (event.key !== 'Tab') return

  const focusable = sheetFocusableElements()
  if (focusable.length === 0) {
    event.preventDefault()
    return
  }
  const first = focusable[0]!
  const last = focusable.at(-1)!
  if (isCalendarOpen.value) {
    event.preventDefault()
    const activeIndex =
      document.activeElement instanceof HTMLElement
        ? focusable.indexOf(document.activeElement)
        : -1
    const nextIndex = event.shiftKey
      ? activeIndex <= 0
        ? focusable.length - 1
        : activeIndex - 1
      : activeIndex < 0 || activeIndex === focusable.length - 1
        ? 0
        : activeIndex + 1
    focusable[nextIndex]?.focus()
    return
  }
  if (
    event.shiftKey &&
    (document.activeElement === first ||
      !filterForm.value?.contains(document.activeElement))
  ) {
    event.preventDefault()
    last.focus()
  } else if (
    !event.shiftKey &&
    (document.activeElement === last ||
      !filterForm.value?.contains(document.activeElement))
  ) {
    event.preventDefault()
    first.focus()
  }
}

function isMobileViewport() {
  return mobileMediaQuery?.matches ?? false
}

async function consumeResultScrollIntent() {
  if (!resultScrollIntent) return
  resultScrollIntent = false
  await nextTick()
  await nextTick()
  if (!appliedSearch.value || !isMobileViewport() || !resultsRegion.value)
    return
  resultsRegion.value.focus({ preventScroll: true })
  const reducedMotion = window.matchMedia(
    '(prefers-reduced-motion: reduce)',
  ).matches
  resultsRegion.value.scrollIntoView({
    behavior: reducedMotion ? 'auto' : 'smooth',
    block: 'start',
  })
}

function handleViewportChange(event: MediaQueryListEvent) {
  if (!event.matches) closeFilterSheet({ restoreFocus: false })
}

function handleCompactCalendarViewportChange(event: MediaQueryListEvent) {
  isCompactCalendarViewport.value = event.matches
}

function handleCalendarMounted(menu: HTMLElement) {
  calendarMenu.value = menu
}

function handleCalendarUnmounted(menu: HTMLElement) {
  if (calendarMenu.value !== menu) return
  calendarMenu.value = null
  isCalendarOpen.value = false
}

function resetBareState() {
  closeFilterSheet({ restoreFocus: false })
  resultScrollIntent = false
  requestId++
  todayDate.value = todayInParis()
  applyDefaultDraftScope()
  form.date = availableDateOptions.value.includes(todayDate.value)
    ? todayDate.value
    : (availableDateOptions.value[0] ?? '')
  const defaultRange = currentDefaultTimeRange(new Date())
  form.startAfter = defaultRange.start
  form.finishBefore = defaultRange.end
  form.language = 'ALL'
  form.format = 'ALL'
  form.includeAds = true
  form.allowOverlap = false
  form.special = 'ALL'
  results.value = null
  appliedSearch.value = null
  searchedDate.value = ''
  errorMessage.value = ''
  pending.value = false
  lastSearchKey = ''
}

function parseAppliedSearch(): AppliedSearch | null | 'bare' {
  const hasOwnedKey = OWNED_QUERY_KEYS.some((key) => key in route.query)
  if (!hasOwnedKey) return 'bare'
  if (REQUIRED_QUERY_KEYS.some((key) => !(key in route.query))) return null

  const theaterValue = singularQueryValue(route.query.theaters)
  const date = calendarDate(singularQueryValue(route.query.date))
  const startAfter = singularQueryValue(route.query.start_after)
  const finishBefore = singularQueryValue(route.query.finish_before)
  if (
    theaterValue === undefined ||
    theaterValue === null ||
    !date ||
    !startAfter ||
    !finishBefore ||
    !validTimes.has(startAfter) ||
    !validTimes.has(finishBefore)
  )
    return null

  const theaterIds = theaterValue === '' ? [] : theaterValue.split(',')
  const availableTheaterIds = new Set(
    broadPreferenceScope.value
      ? theaters.value.map((theater) => theater.id)
      : activeTheaterIds.value,
  )
  if (
    new Set(theaterIds).size !== theaterIds.length ||
    theaterIds.some((id) => !availableTheaterIds.has(id))
  )
    return null

  const routeAvailableDates = new Set(
    (theaterIds.length === 0 ? theaters.value : preferenceScopeTheaters.value)
      .filter(
        (theater) => theaterIds.length === 0 || theaterIds.includes(theater.id),
      )
      .flatMap((theater) => theater.available_dates ?? []),
  )
  if (!routeAvailableDates.has(date) && !quickDateOptions.value.includes(date))
    return null

  const languageValue = singularQueryValue(route.query.language)
  const formatValue = singularQueryValue(route.query.format)
  const includeAdsValue = singularQueryValue(route.query.include_ads)
  const bufferAds = adsBufferFromQuery(
    singularQueryValue(route.query.buffer_ads),
  )
  return {
    theaterIds,
    date,
    startAfter,
    finishBefore,
    language: enumQueryValue(languageValue, queryLanguageValues) ?? 'ALL',
    format: enumQueryValue(formatValue, queryFormatValues) ?? 'ALL',
    includeAds: includeAdsValue !== '0',
    allowOverlap: singularQueryValue(route.query.allow_overlap) === '1',
    special:
      enumQueryValue(singularQueryValue(route.query.special), specialValues) ??
      'ALL',
    bufferAds,
  }
}

function hydrateAppliedSearch(search: AppliedSearch) {
  draftBroadScope.value = search.theaterIds.length === 0
  draftTheaterIds.value = [...search.theaterIds]
  if (nearbyScope.value && !draftBroadScope.value)
    fitNearbyRadius(search.theaterIds)
  form.date = search.date
  form.startAfter = search.startAfter
  form.finishBefore = search.finishBefore
  form.language = search.language
  form.format = search.format
  form.includeAds = search.includeAds
  form.allowOverlap = search.allowOverlap
  form.special = search.special
}

async function runSearch(search: AppliedSearch) {
  const currentRequest = ++requestId
  pending.value = true
  errorMessage.value = ''
  theaterValidationMessage.value = ''
  results.value = null
  const submitted = submittedSearchKey === searchKey(search)
  submittedSearchKey = ''
  const broad = isBroadTheaterSelection(search.theaterIds, theaters.value)
  const nearbyMode = nearbyScope.value
  const measure = (found: number | null) =>
    searchAnalytics.slotSearch({
      results: found,
      broad,
      theaterCount: search.theaterIds.length,
      nearby: nearbyMode,
      date: search.date,
      today: todayInParis(),
      startAfter: search.startAfter,
      finishBefore: search.finishBefore,
      language: search.language,
      format: search.format,
      includeAds: search.includeAds,
      allowOverlap: search.allowOverlap,
      special: search.special,
      submitted,
    })
  try {
    const theaterIds = broad
      ? theaters.value.slice(0, THEATER_BATCH_SIZE).map((theater) => theater.id)
      : search.theaterIds
    if (theaterIds.length === 0) {
      errorMessage.value =
        'Aucun cinéma disponible pour la recherche. Rechargez la page pour réessayer.'
      return
    }
    const response = await api.searchSlot({
      theaters: theaterIds.join(','),
      date: search.date,
      start_after: search.startAfter,
      finish_before: search.finishBefore,
      buffer_ads: search.bufferAds,
      include_ads: search.includeAds,
      language: search.language,
      format: search.format,
      special: search.special === 'ALL' ? undefined : search.special,
    })
    if (currentRequest === requestId) {
      results.value = response
      measure(response.length)
      await canonicalizeShowtimeSelection()
    }
  } catch (error) {
    if (currentRequest === requestId) {
      errorMessage.value = getFrenchApiError(error)
      measure(null)
    }
  } finally {
    if (currentRequest === requestId) pending.value = false
  }
}

async function applyRoute() {
  if (!isInitialized.value || preferencesError.value) return
  const parsed = parseAppliedSearch()
  if (parsed === 'bare' || parsed === null) {
    resetBareState()
    const query = bareQuery()
    if (!queriesEqual(route.query, query)) await router.replace({ query })
    return
  }

  hydrateAppliedSearch(parsed)
  appliedSearch.value = { ...parsed, theaterIds: [...parsed.theaterIds] }
  searchedDate.value = parsed.date
  const query = submittedQuery(parsed)
  if (!queriesEqual(route.query, query)) {
    await router.replace({ query })
    return
  }

  const key = searchKey(parsed)
  if (key === lastSearchKey) {
    await canonicalizeShowtimeSelection()
    return
  }
  lastSearchKey = key
  await runSearch(parsed)
}

watch(
  [activeTheaterIds, selectionScopeKey, isInitialized, preferencesError],
  () => {
    const favoriteIds = activeTheaterIds.value
    requestId++
    results.value = null
    pending.value = false
    lastSearchKey = ''
    if (!isReady || !OWNED_QUERY_KEYS.some((key) => key in route.query))
      applyDefaultDraftScope()
    if (favoriteIds.length > 0) theaterValidationMessage.value = ''
    if (isReady && isInitialized.value) void applyRoute()
    else if (!isResolvingInitialSearch.value && isInitialized.value) {
      isReady = true
      void applyRoute()
    }
  },
  { immediate: true, flush: 'sync' },
)

// A position located on this page checks the nearby cinemas and opens the list;
// one remembered from another page only fills a fresh form. Turning the mode
// off returns to every cinema.
watch(nearbyScope, (active) => {
  const locatedHere = nearby.status.value === 'active'
  if (active) {
    if (!locatedHere && OWNED_QUERY_KEYS.some((key) => key in route.query))
      return
    selectNearbyTheaters()
    if (locatedHere) isTheaterListOpen.value = true
  } else if (broadPreferenceScope.value) {
    draftBroadScope.value = true
    draftTheaterIds.value = []
  }
})

watch(isCenteredCalendar, () => {
  calendarMenu.value = null
  isCalendarOpen.value = false
})

watch(
  () => route.query,
  async (query, previousQuery) => {
    if (!isReady) return
    // Local result filters must not reset draft filters or close the mobile sheet.
    if (
      appliedSearch.value &&
      queriesEqual(
        mergeOwnedQuery(query, PROJECTION_QUERY_KEYS, {}),
        mergeOwnedQuery(previousQuery, PROJECTION_QUERY_KEYS, {}),
      )
    ) {
      const allowOverlap = singularQueryValue(query.allow_overlap) === '1'
      form.allowOverlap = allowOverlap
      appliedSearch.value.allowOverlap = allowOverlap
      const canonicalQuery = mergeOwnedQuery(query, ['allow_overlap'], {
        allow_overlap: allowOverlap ? '1' : undefined,
      })
      if (!queriesEqual(query, canonicalQuery))
        await router.replace({ query: canonicalQuery })
      canonicalizeShowtimeSelection()
      return
    }
    if (isFilterSheetOpen.value) {
      const parsed = parseAppliedSearch()
      closeFilterSheet({ restoreFocus: parsed !== 'bare' && parsed !== null })
    }
    applyRoute()
  },
)

async function initializePreferences() {
  if (preferencesError.value) await retrySynchronization()
  else await initialize()
  if (!isInitialized.value) {
    isResolvingInitialSearch.value = false
    return
  }
  isReady = true
  await applyRoute()
  isResolvingInitialSearch.value = false
}

onMounted(() => {
  mobileMediaQuery = window.matchMedia('(max-width: 1023px)')
  compactCalendarMediaQuery = window.matchMedia(
    '(max-width: 1023px) and (max-height: 600px)',
  )
  isCompactCalendarViewport.value = compactCalendarMediaQuery.matches
  mobileMediaQuery.addEventListener('change', handleViewportChange)
  compactCalendarMediaQuery.addEventListener(
    'change',
    handleCompactCalendarViewportChange,
  )
  document.addEventListener('keydown', handleSheetKeydown)
  initializePreferences()
})

onBeforeUnmount(() => {
  searchActionBarVisible.value = false
  isReady = false
  requestId++
  mobileMediaQuery?.removeEventListener('change', handleViewportChange)
  compactCalendarMediaQuery?.removeEventListener(
    'change',
    handleCompactCalendarViewportChange,
  )
  document.removeEventListener('keydown', handleSheetKeydown)
  unlockBodyScroll()
})

async function submitSearch() {
  if (!isInitialized.value || preferencesError.value) return
  const theaterIds = [...draftTheaterIds.value]
  if (theaterIds.length === 0 && !draftBroadScope.value) {
    theaterValidationMessage.value =
      'Sélectionnez au moins un cinéma pour lancer la recherche.'
    return
  }
  if (theaterIds.length > SLOT_THEATER_LIMIT) {
    theaterValidationMessage.value = `Sélectionnez au plus ${SLOT_THEATER_LIMIT} cinémas pour lancer la recherche.`
    return
  }

  if (
    !calendarDate(form.date) ||
    !validTimes.has(form.startAfter) ||
    !validTimes.has(form.finishBefore)
  )
    return

  const search: AppliedSearch = {
    theaterIds,
    date: form.date,
    startAfter: form.startAfter,
    finishBefore: form.finishBefore,
    language: form.language,
    format: form.format,
    includeAds: form.includeAds,
    allowOverlap: form.allowOverlap,
    special: form.special,
    bufferAds: ADS_BUFFER_MINUTES,
  }
  if (isMobileViewport()) {
    resultScrollIntent = true
    closeFilterSheet({ restoreFocus: false })
  }
  const preserveSelection =
    appliedSearch.value !== null &&
    searchKey(search) === searchKey(appliedSearch.value)
  const query = submittedQuery(search, preserveSelection)
  submittedSearchKey = searchKey(search)
  if (queriesEqual(route.query, query)) {
    const searchRequest = errorMessage.value ? runSearch(search) : null
    // An unchanged search that did not run again is not measured.
    submittedSearchKey = ''
    await consumeResultScrollIntent()
    await searchRequest
    return
  }
  await router.replace({ query })
  await consumeResultScrollIntent()
}

const config = useRuntimeConfig()
const canonicalUrl = absoluteSiteUrl(config.public.siteUrl, '/recherche')
const pageTitle = 'Trouver une séance - MesSeances'
const pageDescription = computed(() => buildSearchMetaDescription(route.query))

useSeoMeta({
  title: pageTitle,
  description: () => pageDescription.value,
  ogTitle: pageTitle,
  ogDescription: () => pageDescription.value,
  twitterCard: 'summary',
  twitterTitle: pageTitle,
  twitterDescription: () => pageDescription.value,
  robots: 'noindex,follow',
})
useHead({ link: [{ rel: 'canonical', href: canonicalUrl }] })
</script>

<template>
  <main
    id="search-catalog"
    :aria-busy="pending || isResolvingInitialSearch || personalizedPending"
    class="mx-auto max-w-[1440px] bg-[#f8f7f2] bg-[linear-gradient(rgba(39,39,42,0.07)_1px,transparent_1px),linear-gradient(90deg,rgba(39,39,42,0.07)_1px,transparent_1px)] bg-[size:28px_28px] px-4 py-4 sm:px-6 sm:py-6 lg:px-10 lg:py-8"
  >
    <h1 class="sr-only">Trouver une séance</h1>

    <SharedTheaterNotice
      v-if="isInitialized && isSharedSelectionDifferent"
      class="mb-8"
    />

    <div
      class="grid gap-8 lg:grid-cols-[360px_minmax(0,1fr)] lg:items-start lg:gap-12"
    >
      <div
        v-if="isFilterSheetOpen"
        class="fixed inset-0 z-40 bg-black/60 lg:hidden"
        aria-hidden="true"
        @click.self="closeFilterSheet()"
      />

      <form
        id="search-filters"
        ref="filterForm"
        class="filter-form min-w-0 scroll-mt-28 lg:sticky lg:top-24 lg:flex lg:max-h-[calc(100dvh-8rem)] lg:flex-col lg:border-2 lg:border-ink lg:bg-[#f1efe8] lg:p-6 lg:shadow-[7px_7px_0_#27272a]"
        :class="[
          !isFilterFormVisible ? 'hidden' : '',
          isFilterSheetOpen ? 'fixed inset-x-0 bottom-0 z-50 flex max-h-[calc(100dvh-1rem)] flex-col border-2 border-b-0 border-ink bg-[#f8f7f2] px-4 pt-4 shadow-[0_-8px_0_#27272a] sm:px-6' : 'pb-[calc(7rem+env(safe-area-inset-bottom))] lg:pb-6'
        ]"
        :role="isFilterSheetOpen ? 'dialog' : undefined"
        :aria-modal="isFilterSheetOpen ? 'true' : undefined"
        :aria-labelledby="isFilterSheetOpen ? 'search-filter-sheet-title' : undefined"
        @submit.prevent="submitSearch"
      >
        <div
          id="search-filter-settings"
          class="-mx-1 min-h-0 px-1 py-1 lg:overflow-y-auto lg:overscroll-contain"
          :class="isFilterSheetOpen ? 'overflow-y-auto overscroll-contain' : ''"
        >
          <div
            class="mb-6 flex items-center gap-2.5 border-b-2 border-ink pb-4"
          >
            <SlidersHorizontal :size="18" aria-hidden="true" />
            <h2
              id="search-filter-sheet-title"
              class="text-xl font-black tracking-[-0.035em] text-ink"
            >
              {{
                isFilterSheetOpen ? 'Modifier la recherche' : 'Votre disponibilité'
              }}
            </h2>
            <button
              v-if="isFilterSheetOpen"
              ref="sheetCloseButton"
              type="button"
              class="ml-auto inline-flex size-10 items-center justify-center border-2 border-ink bg-surface text-ink hover:bg-[#e8e6de] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2 lg:hidden"
              aria-label="Fermer les filtres"
              @click="closeFilterSheet()"
            >
              <X :size="20" aria-hidden="true" />
            </button>
          </div>

          <div class="space-y-5">
            <fieldset
              :aria-invalid="theaterValidationMessage || preferencesError ? 'true' : undefined"
              :aria-describedby="theaterValidationMessage || preferencesError ? 'theater-selection-message' : undefined"
            >
              <legend
                class="float-left mb-2 font-mono text-[0.62rem] font-black uppercase tracking-[0.14em]"
              >
                Cinémas
              </legend>
              <NuxtLink
                to="/cinemas"
                class="float-right mb-2 border-b-2 border-ink font-mono text-[10px] font-bold uppercase tracking-[0.08em] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
                >Gérer mes cinémas</NuxtLink
              >
              <div
                v-if="preferencesError && !isInitialized"
                id="theater-selection-message"
                class="clear-both rounded-md border border-red-200 bg-red-50 p-3 text-sm text-red-700"
                role="alert"
              >
                <p>{{ preferencesError }}</p>
                <button
                  type="button"
                  class="mt-3 font-semibold underline underline-offset-4"
                  @click="initializePreferences"
                >
                  Réessayer
                </button>
              </div>
              <SkeletonStatus
                v-else-if="isLoading || !isInitialized"
                label="Chargement des cinémas…"
                class="clear-both"
              >
                <div
                  class="flex min-h-12 items-center gap-3 border-2 border-ink/20 bg-surface px-3"
                >
                  <div class="skeleton h-3.5 w-2/5" />
                  <div class="skeleton ml-auto h-3.5 w-12" />
                </div>
              </SkeletonStatus>
              <div
                v-else-if="!draftBroadScope && searchScopeTheaters.length"
                class="clear-both"
              >
                <div
                  v-if="nearbyScope"
                  class="mb-2 border-2 border-ink bg-surface px-3 py-2"
                >
                  <div class="flex min-h-9 items-center justify-between gap-3">
                    <p class="min-w-0 text-sm font-bold" role="status">
                      Autour de vous
                      <span
                        class="block font-mono text-[0.62rem] font-bold tracking-[0.06em] text-muted uppercase"
                        >{{
                          formatPositionAccuracy(nearby.accuracyMeters.value)
                        }}</span
                      >
                    </p>
                    <button
                      type="button"
                      class="inline-flex min-h-9 shrink-0 items-center justify-center border-2 border-ink bg-surface px-2.5 font-mono text-[10px] font-black uppercase tracking-[0.06em] hover:bg-highlight focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ink"
                      @click="nearby.stop()"
                    >
                      Toute la France
                    </button>
                  </div>
                  <label class="mt-2 flex items-center gap-3">
                    <span
                      class="font-mono text-[0.62rem] font-black uppercase tracking-[0.14em]"
                      >Rayon</span
                    >
                    <select
                      v-model.number="nearbyRadiusModel"
                      class="h-10 min-w-0 flex-1 rounded-none border-2 border-ink bg-surface px-2 text-[0.85rem] font-bold text-ink focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
                    >
                      <option
                        v-for="option in nearbyRadiusOptions"
                        :key="option.radius"
                        :value="option.radius"
                        :disabled="option.count === 0"
                      >
                        {{ option.radius }} km ·
                        {{ option.count }}
                        cinéma{{ option.count > 1 ? 's' : '' }}
                      </option>
                    </select>
                  </label>
                </div>
                <button
                  type="button"
                  class="flex min-h-12 w-full items-center justify-between gap-3 border-2 border-ink bg-surface px-3 py-2.5 text-left text-sm font-bold text-ink hover:bg-[#e8e6de] focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
                  :aria-expanded="isTheaterListOpen"
                  aria-controls="search-theater-list"
                  @click="isTheaterListOpen = !isTheaterListOpen"
                >
                  <span>{{ favoriteSummary }}</span>
                  <ChevronDown
                    :size="18"
                    class="shrink-0 transition-transform motion-reduce:transition-none"
                    :class="isTheaterListOpen ? 'rotate-180' : ''"
                    aria-hidden="true"
                  />
                </button>
                <div
                  v-show="isTheaterListOpen"
                  id="search-theater-list"
                  class="border-2 border-t-0 border-ink bg-surface"
                >
                  <label
                    v-for="theater in searchScopeTheaters"
                    :key="theater.id"
                    class="flex min-h-12 cursor-pointer items-center gap-3 border-b border-ink/25 px-3 py-2.5 text-sm last:border-b-0 hover:bg-[#e8e6de]"
                  >
                    <input
                      type="checkbox"
                      class="peer sr-only"
                      :checked="draftTheaterIdSet.has(theater.id)"
                      :aria-label="`Inclure ${theaterDisplayName(theater)}`"
                      @change="toggleSearchTheater(theater.id)"
                    >
                    <span
                      class="grid size-5 shrink-0 place-items-center border-2 border-ink bg-surface peer-focus-visible:outline-3 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ink peer-checked:bg-ink peer-checked:text-white"
                      aria-hidden="true"
                    >
                      <Check
                        v-if="draftTheaterIdSet.has(theater.id)"
                        :size="14"
                        stroke-width="3"
                      />
                    </span>
                    <TheaterName
                      :name="theaterDisplayName(theater)"
                      :provider="theater.provider"
                      :theater-id="theater.id"
                      class="min-w-0 font-bold leading-tight"
                    />
                    <span
                      v-if="nearbyScope"
                      class="ml-auto shrink-0 font-mono text-[0.68rem] font-bold text-muted"
                      >{{
                        formatTheaterDistance(
                          nearby.distances.value.get(theater.id) ?? null,
                        )
                      }}</span
                    >
                  </label>
                </div>
              </div>
              <div
                v-else
                class="clear-both border-2 border-ink bg-surface px-3 py-2 text-sm text-ink"
              >
                <div class="flex min-h-9 items-center justify-between gap-3">
                  <p class="min-w-0" role="status">
                    <template v-if="nearby.status.value === 'requesting'">
                      Recherche de votre position…
                      <span
                        v-if="nearby.slow.value"
                        class="block text-xs font-semibold text-muted"
                        >L’appareil met du temps à répondre…</span
                      >
                    </template>
                    <template v-else>Tous les cinémas</template>
                  </p>
                  <button
                    v-if="nearby.noneNearby.value"
                    type="button"
                    class="inline-flex min-h-9 shrink-0 items-center justify-center border-2 border-ink bg-surface px-2.5 font-mono text-[10px] font-black uppercase tracking-[0.06em] hover:bg-highlight focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ink"
                    @click="nearby.stop()"
                  >
                    Toute la France
                  </button>
                  <button
                    v-else-if="nearby.available.value"
                    type="button"
                    class="inline-flex min-h-9 shrink-0 items-center justify-center gap-1.5 border-2 border-ink bg-ink px-2.5 font-mono text-[10px] font-black uppercase tracking-[0.06em] text-surface hover:bg-primary focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ink disabled:cursor-wait disabled:opacity-60"
                    :disabled="nearby.status.value === 'requesting'"
                    :aria-busy="nearby.status.value === 'requesting'"
                    @click="startNearby"
                  >
                    <LoaderCircle
                      v-if="nearby.status.value === 'requesting'"
                      :size="14"
                      class="animate-spin motion-reduce:animate-none"
                      aria-hidden="true"
                    />
                    <LocateFixed v-else :size="14" aria-hidden="true" />
                    Autour de moi
                  </button>
                </div>
                <p
                  v-if="nearby.noneNearby.value"
                  class="mt-1.5 text-xs font-semibold text-muted"
                >
                  Aucun cinéma à moins de {{ nearby.radiusKm }} km de votre
                  position.
                </p>
                <p
                  v-if="nearby.error.value"
                  class="mt-1.5 text-sm text-red-700"
                  role="alert"
                >
                  {{ nearby.error.value }}
                </p>
              </div>
              <p
                v-if="theaterValidationMessage"
                id="theater-selection-message"
                class="mt-1.5 text-sm text-red-700"
                role="alert"
              >
                {{ theaterValidationMessage }}
              </p>
            </fieldset>

            <fieldset class="min-w-0">
              <legend
                class="mb-2 font-mono text-[0.62rem] font-black uppercase tracking-[0.14em]"
              >
                Date de la séance
              </legend>
              <ShowtimeDateBar
                :key="isCenteredCalendar ? 'centered' : 'anchored'"
                ref="dateBar"
                :selected-date="form.date"
                :available-dates="availableDateOptions"
                :today="todayDate"
                :disabled="!hasAvailableDates"
                :centered="isCenteredCalendar"
                desktop-tabs="today-tomorrow"
                calendar-position="end"
                stretch-tabs
                @select="form.date = $event"
                @picker-open="isCalendarOpen = true"
                @picker-closed="isCalendarOpen = false"
                @menu-mounted="handleCalendarMounted"
                @menu-unmounted="handleCalendarUnmounted"
              />
              <p
                v-if="isInitialized && !hasAvailableDates"
                class="mt-2 text-sm font-semibold text-ink"
                role="status"
              >
                Aucune date de séance disponible pour ces cinémas.
              </p>
            </fieldset>

            <TimeRangeSlider
              ref="timeRange"
              v-model:start="form.startAfter"
              v-model:end="form.finishBefore"
              :options="timeOptions"
            />

            <label class="block">
              <span
                class="mb-2 block font-mono text-[0.62rem] font-black uppercase tracking-[0.14em]"
                >Langue</span
              >
              <select
                v-model="form.language"
                class="h-12 w-full rounded-none border-2 border-ink bg-surface px-3 text-[0.85rem] font-bold text-ink focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
              >
                <option
                  v-for="option in queryLanguageOptions"
                  :key="option.value"
                  :value="option.value"
                  :title="languageOptionTitle(option.label)"
                >
                  {{ option.label }}
                </option>
              </select>
            </label>

            <div>
              <button
                type="button"
                class="flex w-full cursor-pointer items-center gap-3 text-left text-sm font-bold text-ink hover:text-primary focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
                :aria-expanded="isAdvancedOptionsOpen"
                aria-controls="search-advanced-options"
                @click="isAdvancedOptionsOpen = !isAdvancedOptionsOpen"
              >
                <span class="shrink-0">Options avancées</span>
                <span class="h-px min-w-0 flex-1 bg-ink" aria-hidden="true" />
                <ChevronDown
                  :size="18"
                  class="shrink-0 transition-transform motion-reduce:transition-none"
                  :class="isAdvancedOptionsOpen ? 'rotate-180' : ''"
                  aria-hidden="true"
                />
              </button>
              <div
                v-show="isAdvancedOptionsOpen"
                id="search-advanced-options"
                class="space-y-5 pt-5"
              >
                <label class="block">
                  <span
                    class="mb-2 block font-mono text-[0.62rem] font-black uppercase tracking-[0.14em]"
                    >Format</span
                  >
                  <select
                    v-model="form.format"
                    class="h-12 w-full rounded-none border-2 border-ink bg-surface px-3 text-[0.85rem] font-bold text-ink focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
                  >
                    <option
                      v-for="option in queryFormatOptions"
                      :key="option.value"
                      :value="option.value"
                    >
                      {{ option.label }}
                    </option>
                  </select>
                </label>

                <label class="block">
                  <span
                    class="mb-2 block font-mono text-[0.62rem] font-black uppercase tracking-[0.14em]"
                    >Séances spéciales</span
                  >
                  <select
                    v-model="form.special"
                    class="h-12 w-full rounded-none border-2 border-ink bg-surface px-3 text-[0.85rem] font-bold text-ink focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink"
                  >
                    <option
                      v-for="option in specialOptions"
                      :key="option.value"
                      :value="option.value"
                    >
                      {{ option.label }}
                    </option>
                  </select>
                </label>

                <label
                  class="flex cursor-pointer items-start gap-3 border-2 border-ink bg-surface p-3 text-sm font-medium text-ink hover:bg-[#e8e6de]"
                >
                  <input
                    v-model="form.includeAds"
                    type="checkbox"
                    class="mt-0.5 size-4 accent-primary"
                  >
                  <span
                    >Inclure les publicités (+{{ ADS_BUFFER_MINUTES }}
                    min)</span
                  >
                </label>

                <label
                  class="flex cursor-pointer items-start gap-3 border-2 border-ink bg-surface p-3 text-sm font-medium text-ink hover:bg-[#e8e6de]"
                >
                  <input
                    v-model="form.allowOverlap"
                    type="checkbox"
                    class="mt-0.5 size-4 accent-primary"
                    @change="setAllowOverlap"
                  >
                  <span>Autoriser le chevauchement des séances</span>
                </label>

                <label
                  class="flex cursor-pointer items-start gap-3 border-2 border-ink bg-surface p-3 text-sm font-medium text-ink hover:bg-[#e8e6de]"
                >
                  <input
                    :checked="selectedOnly"
                    :disabled="selectedCount === 0"
                    type="checkbox"
                    class="mt-0.5 size-4 accent-primary"
                    @change="setSelectedOnly"
                  >
                  <span>Afficher uniquement les séances sélectionnées</span>
                </label>

                <label
                  v-if="watchlist.owner.value"
                  class="flex min-h-12 cursor-pointer items-center gap-3 border-2 border-ink bg-surface p-3 text-sm font-medium text-ink"
                >
                  <input
                    v-model="watchlistOnly"
                    type="checkbox"
                    class="size-4 accent-primary"
                    :disabled="!watchlist.ready.value"
                  >
                  <span>Ma watchlist uniquement</span>
                </label>
                <label
                  v-if="discovery.personal.value"
                  class="flex min-h-12 cursor-pointer items-center gap-3 border-2 border-ink bg-surface p-3 text-sm font-medium text-ink"
                >
                  <input
                    type="checkbox"
                    class="size-4 accent-primary"
                    :checked="discovery.show.value"
                    :disabled="discovery.blocked.value"
                    @change="discovery.temporary.value = ($event.target as HTMLInputElement).checked"
                  >
                  <span>Afficher les films vus</span>
                </label>
              </div>
            </div>
          </div>
        </div>

        <div
          class="shrink-0 lg:static lg:border-t-0 lg:bg-transparent lg:px-0 lg:pt-5 lg:pb-0"
          :class="isFilterSheetOpen ? 'pt-5 pb-[max(1rem,env(safe-area-inset-bottom))]' : 'fixed inset-x-0 bottom-0 z-30 border-t-2 border-ink bg-[#f8f7f2] px-4 pt-4 pb-[max(1rem,env(safe-area-inset-bottom))] sm:px-6'"
        >
          <button
            type="submit"
            class="inline-flex min-h-[3.25rem] w-full items-center justify-center gap-[0.55rem] border-2 border-ink bg-ink font-mono text-[0.68rem] font-black uppercase tracking-[0.1em] text-white enabled:hover:bg-primary focus-visible:outline-3 focus-visible:outline-offset-3 focus-visible:outline-ink disabled:cursor-not-allowed disabled:opacity-55"
            :disabled="pending || isLoading || !isInitialized || (draftTheaterIds.length === 0 && !draftBroadScope) || !hasValidSelectedDate"
          >
            <LoaderCircle
              v-if="pending"
              :size="18"
              class="animate-spin"
              aria-hidden="true"
            />
            <Search v-else :size="18" aria-hidden="true" />
            {{ pending ? 'Recherche…' : 'Trouver une séance' }}
          </button>
        </div>
      </form>

      <section
        ref="resultsRegion"
        class="min-w-0 scroll-mt-28 outline-none"
        aria-live="polite"
        aria-label="Résultats de recherche"
        tabindex="-1"
      >
        <div
          class="mb-5 flex items-end justify-between gap-4 border-b-2 border-ink pb-5"
        >
          <div>
            <p
              class="font-mono text-[0.62rem] font-black uppercase tracking-[0.14em]"
            >
              Résultats
            </p>
            <h2
              class="mt-2 text-3xl font-black capitalize tracking-[-0.045em] text-ink sm:text-4xl"
            >
              {{
                searchedDate ? formatLongDate(searchedDate) : 'Lancez votre recherche'
              }}
            </h2>
          </div>
          <ShareButton
            v-if="appliedSearch && shareTarget"
            class="shrink-0"
            :target="shareTarget"
            :theater-ids="appliedSearch.theaterIds"
          />
        </div>

        <div
          v-if="appliedSearch"
          class="sticky top-0 z-20 mb-6 border-2 border-ink bg-[#f1efe8]/95 shadow-[5px_5px_0_#27272a] backdrop-blur lg:top-[4.5rem] lg:p-3"
          :class="results ? '' : 'lg:hidden'"
        >
          <div
            class="grid grid-cols-[auto_minmax(0,1fr)_minmax(3.5rem,auto)_minmax(3.5rem,auto)] divide-x-2 divide-ink lg:hidden"
          >
            <p
              class="flex min-h-12 min-w-14 flex-col items-center justify-center px-2 font-mono font-black leading-none text-ink"
            >
              <span class="text-base">{{
                results && !personalizedPending ? visibleResults.length : '-'
              }}</span>
              <span class="mt-1 text-[9px] uppercase"
                >séance{{ visibleResults.length === 1 ? '' : 's' }}</span
              >
            </p>
            <button
              ref="modifierButton"
              type="button"
              class="flex min-h-12 min-w-0 items-center gap-2 bg-surface px-3 text-left hover:bg-[#e8e6de] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ink"
              aria-controls="search-filters"
              :aria-expanded="isFilterSheetOpen"
              :aria-label="`Modifier les filtres. Filtres appliqués : ${compactFilterSummary}`"
              @click="openFilterSheet"
            >
              <SlidersHorizontal
                :size="17"
                class="shrink-0"
                aria-hidden="true"
              />
              <span
                class="flex min-w-0 flex-col font-mono font-black uppercase leading-none"
              >
                <span class="text-[10px]">Filtres</span>
                <span class="mt-1 truncate text-[9px] text-muted">{{
                  compactFilterSummary
                }}</span>
              </span>
            </button>
            <ResultSettingMenu
              id="mobile-result-grouping"
              label="Groupe"
              :current-value="resultGrouping"
              :options="groupingOptions"
              @select="setResultGrouping"
            />
            <ResultSettingMenu
              id="mobile-result-layout"
              label="Vue"
              :current-value="resultLayout"
              :options="layoutOptions"
              @select="setResultLayout"
            />
          </div>

          <div
            v-if="results && selectedCount"
            class="flex min-h-11 items-center justify-between gap-3 border-t-2 border-ink px-3 font-mono text-[10px] font-black uppercase tracking-[0.08em] lg:hidden"
            role="status"
          >
            <span
              >{{ selectedCount }}
              séance{{ selectedCount > 1 ? 's' : '' }}
              sélectionnée{{ selectedCount > 1 ? 's' : '' }}</span
            >
            <button
              type="button"
              class="min-h-10 shrink-0 underline decoration-2 underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
              @click="clearShowtimeSelection"
            >
              Effacer
            </button>
          </div>

          <div
            v-if="results"
            class="hidden lg:flex lg:items-center lg:justify-between lg:gap-3"
          >
            <div class="min-w-0">
              <p class="shrink-0 font-semibold text-ink">
                {{ personalizedPending ? '-' : visibleResults.length }} séance{{
                  visibleResults.length > 1 ? 's' : ''
                }}
              </p>
              <ul
                class="mt-1 hidden flex-wrap gap-x-2 gap-y-1 text-sm text-ink lg:flex"
                aria-label="Filtres appliqués"
              >
                <li
                  v-for="(item, index) in activeFilterSummary"
                  :key="item"
                  class="flex items-center gap-2 capitalize"
                >
                  <span v-if="index > 0" aria-hidden="true">·</span>
                  <LanguageText :text="item" />
                </li>
              </ul>
              <div
                v-if="selectedCount"
                class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[10px] font-black uppercase tracking-[0.08em]"
                role="status"
              >
                <span
                  >{{ selectedCount }}
                  séance{{ selectedCount > 1 ? 's' : '' }}
                  sélectionnée{{ selectedCount > 1 ? 's' : '' }}</span
                >
                <button
                  type="button"
                  class="underline decoration-2 underline-offset-4 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
                  @click="clearShowtimeSelection"
                >
                  Effacer la sélection
                </button>
              </div>
            </div>
            <div
              class="flex shrink-0 items-stretch border-2 border-ink bg-surface divide-x-2 divide-ink"
              role="group"
              aria-label="Réglages des résultats"
            >
              <ResultSettingMenu
                id="desktop-result-grouping"
                class="w-40"
                label="Groupement"
                :current-value="resultGrouping"
                :options="groupingOptions"
                @select="setResultGrouping"
              />
              <ResultSettingMenu
                id="desktop-result-layout"
                class="w-32"
                label="Vue"
                :current-value="resultLayout"
                :options="layoutOptions"
                @select="setResultLayout"
              />
            </div>
          </div>
        </div>

        <SkeletonStatus
          v-if="pending || isResolvingInitialSearch"
          label="Recherche des séances compatibles…"
        >
          <ShowtimeGroupsSkeleton
            header="band"
            :layout="resultLayout === 'boxes' ? 'boxes' : 'lines'"
            :groups="3"
            :showtimes="3"
          />
        </SkeletonStatus>
        <EditorialStatePanel
          v-else-if="errorMessage"
          semantic="alert"
          size="tall"
          shadow="medium"
          class="search-state font-extrabold"
        >
          <template #icon
            ><AlertTriangle
              :size="32"
              class="text-primary"
              aria-hidden="true"
            /></template
          >
          <p class="max-w-lg">{{ errorMessage }}</p>
        </EditorialStatePanel>
        <WatchedReadiness v-else-if="results && discovery.blocked.value" />
        <EditorialStatePanel
          v-else-if="results && personalizedPending && watchlist.error.value"
          semantic="alert"
          size="tall"
          shadow="medium"
        >
          <p>{{ watchlist.error.value }}</p>
          <button
            type="button"
            class="mt-3 min-h-11 font-bold underline"
            @click="watchlist.retry"
          >
            Réessayer
          </button>
        </EditorialStatePanel>
        <SkeletonStatus
          v-else-if="results && personalizedPending"
          label="Chargement de votre watchlist…"
        >
          <ShowtimeGroupsSkeleton
            header="band"
            :layout="resultLayout === 'boxes' ? 'boxes' : 'lines'"
            :groups="3"
            :showtimes="3"
          />
        </SkeletonStatus>
        <EditorialStatePanel
          v-else-if="results && visibleResults.length === 0"
          size="tall"
          shadow="medium"
          class="search-state font-extrabold"
        >
          <template #icon
            ><CalendarSearch
              :size="30"
              class="text-muted"
              aria-hidden="true"
            /></template
          >
          <p>
            {{
              watchlistOnly ? 'Aucune séance de votre watchlist ne correspond à ces filtres.' : 'Aucune séance ne correspond à ce créneau et aux filtres sélectionnés.'
            }}
          </p>
          <button
            type="button"
            class="editorial-button mt-4"
            aria-controls="search-filters"
            @click="openTimeSlotEditor"
          >
            Modifier mon créneau
          </button>
          <button
            v-if="watchlistOnly"
            type="button"
            class="mt-3 min-h-11 font-bold underline"
            @click="watchlistOnly = false"
          >
            Afficher aussi les autres films
          </button>
        </EditorialStatePanel>
        <div v-else-if="results" class="space-y-8">
          <section
            v-for="section in resultSections"
            :key="section.key"
            :aria-label="section.title || undefined"
          >
            <h3 v-if="section.title" class="mb-4 text-xl font-black text-ink">
              {{ section.title }}
            </h3>
            <ShowtimeResults
              :results="section.results"
              :grouping="resultGrouping"
              :layout="resultLayout"
              scope="multi-theater"
              :selected-keys="selectedShowtimeKeys"
              :page-theater-ids="resultFilmTheaterIds"
              @toggle-selection="toggleShowtimeSelection"
            />
          </section>
        </div>
        <EditorialStatePanel
          v-else
          size="tall"
          shadow="medium"
          class="search-state font-extrabold"
        >
          <template #icon
            ><CalendarSearch :size="32" aria-hidden="true" /></template
          >
          <p>Définissez votre créneau pour voir les séances compatibles.</p>
        </EditorialStatePanel>
      </section>
    </div>
    <ShowtimeInspector :controller="showtimeInspector" />
  </main>
</template>
