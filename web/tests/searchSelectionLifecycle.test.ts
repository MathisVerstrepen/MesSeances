import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { isBroadTheaterSelection } from '../app/utils/cinemaSelection.ts'
import ts from 'typescript'
import { computed, effectScope, nextTick, reactive, ref, watch } from 'vue'
import type { Ref } from 'vue'
import type { LocationQuery } from 'vue-router'
import type { SlotQuery, SlotResult } from '../app/types/api.ts'
import type { ShowtimeResultViewModel } from '../app/types/showtimeResults.ts'
import type { SlotSearch } from '../app/utils/publicAnalytics.ts'
import * as date from '../app/utils/date.ts'
import * as routeQuery from '../app/utils/routeQuery.ts'
import * as showtimeFilters from '../app/utils/showtimeFilters.ts'
import * as specialSessions from '../app/utils/specialSessions.ts'
import * as showtimeResults from '../app/utils/showtimeResults.ts'
import { partitionWatchlistResults } from '../app/utils/watchlistResults.ts'
import { buildCompleteSearchShareTarget } from '../app/utils/searchShareTarget.ts'
import { absoluteSiteUrl } from '../app/utils/siteUrl.ts'
import { isValidShortLinkTarget } from '../app/utils/shortLinkTarget.ts'

// Execute the page's actual setup and route watchers without mounting Nuxt or a DOM.
const source = await readFile(
  new URL('../app/pages/recherche.vue', import.meta.url),
  'utf8',
)
const script = source.match(/<script setup lang="ts">([\s\S]*?)<\/script>/)![1]!
const parsed = ts.createSourceFile(
  'recherche.ts',
  script,
  ts.ScriptTarget.Latest,
  true,
)
const withoutImports = parsed.statements
  .filter((statement) => !ts.isImportDeclaration(statement))
  .map((statement) => statement.getFullText(parsed))
  .join('\n')
const compiled = ts.transpileModule(withoutImports, {
  compilerOptions: { target: ts.ScriptTarget.ESNext },
}).outputText
const submitDisabledExpression = source.match(
  /<button\s+type="submit"[\s\S]*?:disabled="([^"]+)"/,
)?.[1]
assert.ok(submitDisabledExpression, 'Search submit button must bind disabled')
const evaluateSubmitDisabled = new Function(
  'pending',
  'isLoading',
  'isInitialized',
  'draftTheaterIds',
  'draftBroadScope',
  'hasValidSelectedDate',
  `return (${submitDisabledExpression})`,
)

interface PageState {
  form: {
    language: string
    date: string
    allowOverlap: boolean
    special: string
  }
  draftTheaterIds: Ref<string[]>
  draftBroadScope: Ref<boolean>
  hasValidSelectedDate: Ref<boolean>
  isLoading: Ref<boolean>
  isTheaterListOpen: Ref<boolean>
  pending: Ref<boolean>
  selectedOnly: Ref<boolean>
  watchlistOnly: Ref<boolean>
  selectedCount: Ref<number>
  visibleResults: Ref<ShowtimeResultViewModel[]>
  shareTarget: Ref<string | null>
  isFilterSheetOpen: Ref<boolean>
  timeRange: Ref<{ focusStart: () => void } | null>
  openTimeSlotEditor: (event: MouseEvent) => void
  isResolvingInitialSearch: Ref<boolean>
  initializePreferences: () => Promise<void>
  canonicalizeShowtimeSelection: () => Promise<void>
  setSelectedOnly: (event: { target: { checked: boolean } }) => Promise<void>
  setAllowOverlap: () => Promise<void>
  toggleShowtimeSelection: (key: string) => Promise<void>
  clearShowtimeSelection: () => Promise<void>
  errorMessage: Ref<string>
  setResultGrouping: (grouping: string) => Promise<void>
  setResultLayout: (layout: string) => Promise<void>
  submitSearch: () => Promise<void>
  toggleSearchTheater: (theaterId: string) => void
  nearbyRadiusModel: Ref<number>
  startNearby: () => void
}

type NearbyFixture = ReturnType<typeof nearbyFixture>

// "Autour de moi" as the page sees it: nearby cinemas nearest first.
function nearbyFixture() {
  return {
    theaters: ref<{ id: string; available_dates: string[] }[]>([]),
    distances: ref(new Map<string, number>()),
    status: ref<'idle' | 'active'>('idle'),
    starts: 0,
  }
}

function locate(
  nearby: NearbyFixture,
  rows: [string, number][],
  status: 'idle' | 'active' = 'active',
) {
  nearby.status.value = status
  nearby.distances.value = new Map(rows)
  nearby.theaters.value = rows.map(([id]) => ({
    id,
    available_dates: [id === 'other' ? '2026-09-14' : '2026-09-13'],
  }))
}

const searchQuery = {
  theaters: 'ugc-25',
  date: '2026-09-13',
  start_after: '18:00',
  finish_before: '23:30',
}
const response: SlotResult[] = [12, 13].map((id, index) => ({
  showtime: {
    provider: 'ugc',
    id: `ugc-showing-${id}`,
    movie: {
      slug: `film-${id}`,
      title: `Film ${id}`,
      original_language: null,
      runtime_minutes: 90,
      updated_at: '2026-09-13T00:00:00Z',
    },
    start_time: `2026-09-13T${18 + index * 2}:00:00+02:00`,
    end_time: `2026-09-13T${20 + index * 2}:00:00+02:00`,
    estimated_end_time: null,
    estimated_end_ads_minutes: null,
    language: 'VF',
    format: '2D',
    room: '',
    booking_url: null,
  },
  theater: { provider: 'ugc', id: 'ugc-25', name: 'UGC', city: 'Lille' },
  poster_url: null,
  backdrop_url: null,
  effective_start_time: `2026-09-13T${18 + index * 2}:00:00+02:00`,
  effective_end_time: `2026-09-13T${20 + index * 2}:00:00+02:00`,
  buffer_ads_minutes: 15,
  slack_before_minutes: 0,
  slack_after_minutes: 0,
}))

function harness(
  query: LocationQuery,
  searchSlot: (query: SlotQuery) => Promise<SlotResult[]> = async () =>
    response,
  nearby = nearbyFixture(),
) {
  const route = reactive({ query })
  const navigate = async ({ query: nextQuery }: { query: LocationQuery }) => {
    route.query = nextQuery
  }
  let searchCalls = 0
  const slotSearches: SlotSearch[] = []
  const activeTheaterIds = ref(['ugc-25', 'ugc-46', 'ugc-45'])
  const isInitialized = ref(true)
  const selectionScopeKey = ref(0)
  const theaters = ref([
    { id: 'ugc-25', available_dates: ['2026-09-13'] },
    { id: 'ugc-46', available_dates: ['2026-09-13'] },
    { id: 'ugc-45', available_dates: ['2026-09-13'] },
    { id: 'other', available_dates: ['2026-09-14'] },
  ])
  const searchActionBarVisible = ref(false)
  let unmount = () => {}
  const watchlist = {
    owner: ref(''),
    ready: ref(false),
    scopeKey: ref(0),
    slugs: ref(new Set<string>()),
  }
  const bindings = {
    useWatchedDiscovery: () => ({
      key: ref('public'),
      personal: ref(false),
      blocked: ref(false),
      hide: ref(false),
      filter: <T>(items: T[]) => items,
    }),
    useDisplayPreferences: () => ({ hidesElsewhere: () => false }),
    isBroadTheaterSelection,
    ...date,
    ...routeQuery,
    ...showtimeFilters,
    ...specialSessions,
    ...showtimeResults,
    partitionWatchlistResults,
    useWatchlist: () => watchlist,
    provideShowtimeInspector: () => ({
      panelId: 'showtime-inspector',
      isOpen: () => false,
      open: () => {},
    }),
    computed,
    reactive,
    ref,
    watch,
    nextTick,
    buildCompleteSearchShareTarget,
    absoluteSiteUrl,
    useRoute: () => route,
    useState: () => searchActionBarVisible,
    useRouter: () => ({ replace: navigate, push: navigate }),
    useMesSeancesApi: () => ({
      searchSlot: (query: SlotQuery) => {
        searchCalls++
        return searchSlot(query)
      },
    }),
    useNearbyTheaterSelection: () => ({
      active: computed(() => nearby.theaters.value.length > 0),
      status: nearby.status,
      distances: nearby.distances,
      selection: { activeTheaters: nearby.theaters },
      start: () => {
        nearby.starts++
      },
    }),
    usePublicSearchAnalytics: () => ({
      slotSearch: (search: SlotSearch) => slotSearches.push(search),
    }),
    usePageCinemaSelection: () => ({
      theaters,
      activeTheaterIds,
      activeTheaters: ref([
        { id: 'ugc-25', available_dates: ['2026-09-13'] },
        { id: 'ugc-46', available_dates: ['2026-09-13'] },
        { id: 'ugc-45', available_dates: ['2026-09-13'] },
      ]),
      isInitialized,
      selectionScopeKey,
      isLoading: ref(false),
      error: ref(''),
      initialize: async () => {},
      isSharedSelectionDifferent: ref(false),
    }),
    useRuntimeConfig: () => ({ public: { siteUrl: 'https://messeances.fr' } }),
    useSeoMeta: () => {},
    useHead: () => {},
    onMounted: () => {},
    onBeforeUnmount: (callback: () => void) => {
      unmount = callback
    },
    document: { removeEventListener: () => {} },
    getFrenchApiError: () => 'Recherche impossible',
  }
  const scope = effectScope()
  // SAFETY: The setup wrapper explicitly returns these page bindings; lifecycle tests exercise their runtime shape.
  const page = scope.run(() =>
    new Function(
      ...Object.keys(bindings),
      `${compiled}\nreturn { form, draftTheaterIds, draftBroadScope, hasValidSelectedDate, isLoading, isTheaterListOpen, pending, selectedOnly, watchlistOnly, selectedCount, visibleResults, shareTarget, isFilterSheetOpen, timeRange, openTimeSlotEditor, isResolvingInitialSearch, initializePreferences, canonicalizeShowtimeSelection, setSelectedOnly, setAllowOverlap, toggleShowtimeSelection, clearShowtimeSelection, setResultGrouping, setResultLayout, submitSearch, toggleSearchTheater, errorMessage, nearbyRadiusModel, startNearby }`,
    )(...Object.values(bindings)),
  ) as PageState
  return {
    page,
    route,
    activeTheaterIds,
    isInitialized,
    selectionScopeKey,
    theaters,
    searchActionBarVisible,
    unmount: () => unmount(),
    watchlist,
    isSubmitDisabled: () =>
      evaluateSubmitDisabled(
        page.pending.value,
        page.isLoading.value,
        isInitialized.value,
        page.draftTheaterIds.value,
        page.draftBroadScope.value,
        page.hasValidSelectedDate.value,
      ),
    stop: () => scope.stop(),
    searchCalls: () => searchCalls,
    slotSearches,
  }
}

test('empty-result desktop recovery only focuses the existing editor, preserving every criterion and request', async () => {
  const f = harness(
    { ...searchQuery, language: 'VOSTFR', format: '2D', include_ads: '0' },
    async () => [],
  )
  try {
    await f.page.initializePreferences()
    await nextTick()
    f.page.watchlistOnly.value = true
    let focusCalls = 0
    f.page.timeRange.value = {
      focusStart: () => {
        focusCalls++
      },
    }
    const before = JSON.stringify({
      query: f.route.query,
      form: f.page.form,
      theaters: f.page.draftTheaterIds.value,
      broad: f.page.draftBroadScope.value,
      watchlist: f.page.watchlistOnly.value,
      selected: f.page.selectedOnly.value,
      share: f.page.shareTarget.value,
    })
    const requests = f.searchCalls()
    assert.equal(f.page.visibleResults.value.length, 0)
    // SAFETY: Desktop recovery does not read event fields; native Event suffices for this branch.
    f.page.openTimeSlotEditor(new Event('click') as MouseEvent)
    await nextTick()
    assert.equal(focusCalls, 1)
    assert.equal(f.page.isFilterSheetOpen.value, false)
    assert.equal(f.searchCalls(), requests)
    assert.equal(
      JSON.stringify({
        query: f.route.query,
        form: f.page.form,
        theaters: f.page.draftTheaterIds.value,
        broad: f.page.draftBroadScope.value,
        watchlist: f.page.watchlistOnly.value,
        selected: f.page.selectedOnly.value,
        share: f.page.shareTarget.value,
      }),
      before,
    )
  } finally {
    f.stop()
  }
})

test('watchlist updates only private projection, preserves share selection and never refetches', async () => {
  const f = harness(searchQuery)
  try {
    await f.page.initializePreferences()
    await nextTick()
    const calls = f.searchCalls()
    const share = f.page.shareTarget.value
    const query = JSON.stringify(f.route.query)
    f.watchlist.owner.value = 'alice'
    assert.deepEqual(f.page.visibleResults.value, [])
    f.watchlist.slugs.value = new Set(['film-13'])
    f.watchlist.ready.value = true
    assert.deepEqual(
      f.page.visibleResults.value.map((item) => item.movieSlug),
      ['film-13', 'film-12'],
    )
    f.page.watchlistOnly.value = true
    assert.deepEqual(
      f.page.visibleResults.value.map((item) => item.movieSlug),
      ['film-13'],
    )
    assert.equal(f.page.shareTarget.value, share)
    assert.equal(JSON.stringify(f.route.query), query)
    assert.equal(f.searchCalls(), calls)
    f.watchlist.slugs.value = new Set()
    assert.equal(f.page.visibleResults.value.length, 0)
    f.watchlist.owner.value = ''
    f.watchlist.scopeKey.value++
    assert.equal(f.page.watchlistOnly.value, false)
    assert.equal(f.page.visibleResults.value.length, 2)
    assert.equal(f.searchCalls(), calls)
  } finally {
    f.stop()
  }
})

test('complete empty theater marker searches catalog IDs despite saved preferences and shares the marker', async () => {
  const requests: SlotQuery[] = []
  const h = harness({ ...searchQuery, theaters: '' }, async (query) => {
    requests.push(query)
    return response
  })
  try {
    await h.page.initializePreferences()
    await nextTick()
    assert.equal(requests.length, 1)
    assert.equal(requests[0]?.theaters, 'ugc-25,ugc-46,ugc-45,other')
    assert.equal(h.route.query.theaters, '')
    assert.equal(
      new URL(
        h.page.shareTarget.value!,
        'https://messeances.fr',
      ).searchParams.get('theaters'),
      '',
    )
    assert.deepEqual(h.page.draftTheaterIds.value, [])
  } finally {
    h.stop()
  }
})

test('fresh empty scope submits catalog IDs without changing selection; empty partial draft stays invalid', async () => {
  const requests: SlotQuery[] = []
  const h = harness({}, async (query) => {
    requests.push(query)
    return response
  })
  try {
    h.activeTheaterIds.value = []
    await h.page.initializePreferences()
    assert.equal(h.isSubmitDisabled(), false)
    await h.page.submitSearch()
    await nextTick()
    assert.equal(h.route.query.theaters, '')
    assert.equal(requests[0]?.theaters, 'ugc-25,ugc-46,ugc-45,other')
    assert.deepEqual(h.page.draftTheaterIds.value, [])
    h.route.query = {}
    h.activeTheaterIds.value = ['ugc-25']
    await nextTick()
    assert.equal(h.isSubmitDisabled(), false)
    h.page.toggleSearchTheater('ugc-25')
    assert.equal(h.isSubmitDisabled(), true)
    const before = requests.length
    await h.page.submitSearch()
    assert.equal(requests.length, before)
    assert.equal(h.route.query.theaters, undefined)
  } finally {
    h.stop()
  }
})

test('broad fresh and restored searches compute first ten in catalog order without truncating scope', async (context) => {
  const catalog = Array.from({ length: 13 }, (_, index) => ({
    id: `cinema-${13 - index}`,
    available_dates: [searchQuery.date],
  }))
  const allIds = catalog.map((theater) => theater.id)
  for (const mode of [
    'fresh-empty',
    'fresh-full',
    'restored-empty',
    'restored-full',
    'subset',
  ] as const) {
    const requests: SlotQuery[] = []
    const subset = allIds.slice(1)
    const restoredIds =
      mode === 'subset' ? subset : mode === 'restored-full' ? allIds : []
    const h = harness(
      mode.startsWith('fresh')
        ? {}
        : {
            ...searchQuery,
            theaters: restoredIds.join(','),
          },
      async (query) => {
        requests.push(query)
        return response
      },
    )
    context.after(h.stop)
    h.theaters.value = catalog
    h.activeTheaterIds.value = mode === 'fresh-empty' ? [] : allIds
    const savedIds = [...h.activeTheaterIds.value]
    await h.page.initializePreferences()
    if (mode.startsWith('fresh')) await h.page.submitSearch()
    await settle()
    assert.equal(requests.length, 1, mode)
    assert.equal(
      requests[0]?.theaters,
      (mode === 'subset' ? subset : allIds.slice(0, 10)).join(','),
      mode,
    )
    assert.deepEqual(h.activeTheaterIds.value, savedIds, mode)
    assert.equal(
      h.route.query.theaters,
      mode.startsWith('fresh') ? '' : restoredIds.join(','),
      mode,
    )
  }
})

test('a position located here checks the nearby cinemas within the radius and searches them as a selection', async (context) => {
  const requests: SlotQuery[] = []
  const nearby = nearbyFixture()
  const h = harness(
    {},
    async (query) => {
      requests.push(query)
      return response
    },
    nearby,
  )
  context.after(h.stop)
  h.activeTheaterIds.value = []
  await h.page.initializePreferences()
  assert.equal(h.page.draftBroadScope.value, true)

  locate(nearby, [
    ['ugc-46', 1.2],
    ['ugc-25', 8],
    ['other', 18],
  ])
  await nextTick()
  assert.equal(h.page.draftBroadScope.value, false)
  assert.deepEqual(h.page.draftTheaterIds.value, ['ugc-46', 'ugc-25'])
  assert.equal(h.page.nearbyRadiusModel.value, 10)
  assert.equal(h.page.isTheaterListOpen.value, true)

  h.page.nearbyRadiusModel.value = 25
  assert.deepEqual(h.page.draftTheaterIds.value, ['ugc-46', 'ugc-25', 'other'])
  h.page.toggleSearchTheater('other')
  await h.page.submitSearch()
  await settle()
  assert.equal(h.route.query.theaters, 'ugc-46,ugc-25')
  assert.equal(requests.at(-1)?.theaters, 'ugc-46,ugc-25')

  // "Toute la France" turns the mode off and returns to every cinema.
  nearby.theaters.value = []
  await nextTick()
  assert.equal(h.page.draftBroadScope.value, true)
  assert.deepEqual(h.page.draftTheaterIds.value, [])
})

test('a remembered position fills a fresh form, keeps a restored search and widens the radius to show it', async (context) => {
  const nearby = nearbyFixture()
  locate(
    nearby,
    [
      ['ugc-46', 3],
      ['ugc-25', 12],
    ],
    'idle',
  )
  const h = harness(searchQuery, undefined, nearby)
  context.after(h.stop)
  h.activeTheaterIds.value = []
  await h.page.initializePreferences()
  await settle()
  assert.deepEqual(h.page.draftTheaterIds.value, ['ugc-25'])
  assert.equal(h.page.nearbyRadiusModel.value, 25)
  assert.equal(h.page.isTheaterListOpen.value, false)

  h.route.query = {}
  await settle()
  assert.deepEqual(h.page.draftTheaterIds.value, ['ugc-46'])
  assert.equal(h.page.nearbyRadiusModel.value, 10)

  // A broad restored search keeps "Tous les cinémas" until asked.
  h.route.query = { ...searchQuery, theaters: '' }
  await settle()
  assert.equal(h.page.draftBroadScope.value, true)
  h.page.startNearby()
  assert.equal(nearby.starts, 0)
  assert.deepEqual(h.page.draftTheaterIds.value, ['ugc-46'])
  assert.equal(h.page.isTheaterListOpen.value, true)
})

test('saved cinemas keep their list whatever the nearby state', async (context) => {
  const nearby = nearbyFixture()
  const h = harness({}, undefined, nearby)
  context.after(h.stop)
  await h.page.initializePreferences()
  locate(nearby, [['other', 2]])
  await nextTick()
  assert.equal(h.page.draftBroadScope.value, false)
  assert.deepEqual(h.page.draftTheaterIds.value, ['ugc-25', 'ugc-46', 'ugc-45'])
})

test('empty catalog blocks broad restored request instead of sending nationwide', async (context) => {
  const h = harness({ ...searchQuery, theaters: '', date: date.todayInParis() })
  context.after(h.stop)
  h.theaters.value = []
  h.activeTheaterIds.value = []
  await h.page.initializePreferences()
  await settle()
  assert.equal(h.searchCalls(), 0)
  assert.equal(h.page.pending.value, false)
  assert.match(h.page.errorMessage.value, /Aucun cinéma disponible/)
})

test('prompt clearance follows form visibility through submit, filter editing, bare route, restoration and unmount', async (context) => {
  const h = harness({})
  context.after(h.stop)
  assert.equal(h.searchActionBarVisible.value, true)
  await h.page.initializePreferences()
  await h.page.submitSearch()
  await settle()
  assert.equal(h.searchActionBarVisible.value, false)
  const appliedQuery = { ...h.route.query }
  h.page.isFilterSheetOpen.value = true
  assert.equal(h.searchActionBarVisible.value, true)
  h.page.isFilterSheetOpen.value = false
  assert.equal(h.searchActionBarVisible.value, false)
  h.route.query = {}
  await settle()
  assert.equal(h.searchActionBarVisible.value, true)
  h.route.query = appliedQuery
  await settle()
  assert.equal(h.searchActionBarVisible.value, false)
  h.route.query = {}
  await settle()
  h.unmount()
  assert.equal(h.searchActionBarVisible.value, false)
  const restored = harness(searchQuery)
  context.after(restored.stop)
  assert.equal(restored.searchActionBarVisible.value, false)
  await restored.page.initializePreferences()
  assert.equal(restored.searchActionBarVisible.value, false)
})

test('search submit button preserves loading, initialization and date guards for broad and selected scope', async (context) => {
  for (const theaterIds of [[], ['ugc-25']]) {
    const h = harness({})
    context.after(h.stop)
    h.activeTheaterIds.value = theaterIds
    await h.page.initializePreferences()
    assert.equal(h.isSubmitDisabled(), false)

    for (const guard of [h.page.pending, h.page.isLoading]) {
      guard.value = true
      assert.equal(h.isSubmitDisabled(), true)
      guard.value = false
      assert.equal(h.isSubmitDisabled(), false)
    }

    h.isInitialized.value = false
    assert.equal(h.isSubmitDisabled(), true)
    h.isInitialized.value = true
    assert.equal(h.isSubmitDisabled(), false)

    const validDate = h.page.form.date
    h.page.form.date = ''
    assert.equal(h.isSubmitDisabled(), true)
    h.page.form.date = validDate
    assert.equal(h.isSubmitDisabled(), false)
  }
})

test('incomplete, repeated, and malformed nationwide route scope remains invalid', async () => {
  for (const query of [
    { theaters: '', date: searchQuery.date },
    { ...searchQuery, theaters: ['', ''] },
    { ...searchQuery, theaters: ',' },
  ]) {
    const h = harness(query)
    try {
      await h.page.initializePreferences()
      assert.equal(h.searchCalls(), 0)
    } finally {
      h.stop()
    }
  }
})

test('selection invalidation fences a pending search without rewriting its URL until selection resolves', async () => {
  let resolve!: (value: SlotResult[]) => void
  const pending = new Promise<SlotResult[]>((yes) => {
    resolve = yes
  })
  const f = harness({ ...searchQuery }, () => pending)
  try {
    const initialized = f.page.initializePreferences()
    await nextTick()
    f.isInitialized.value = false
    f.activeTheaterIds.value = []
    f.selectionScopeKey.value++
    assert.equal(f.route.query.theaters, 'ugc-25')
    resolve(response)
    await initialized
    assert.equal(f.page.visibleResults.value.length, 0)
    assert.equal(f.page.pending.value, false)
  } finally {
    f.stop()
  }
})

test('theater filter starts collapsed and supports a draft subset of saved theaters', async (context) => {
  const { page, route, stop } = harness({})
  context.after(stop)

  await page.initializePreferences()
  assert.equal(page.isTheaterListOpen.value, false)
  assert.deepEqual(page.draftTheaterIds.value, ['ugc-25', 'ugc-46', 'ugc-45'])

  page.toggleSearchTheater('ugc-46')
  page.toggleSearchTheater('ugc-45')
  assert.deepEqual(page.draftTheaterIds.value, ['ugc-25'])

  page.toggleSearchTheater('ugc-46')
  assert.deepEqual(page.draftTheaterIds.value, ['ugc-25', 'ugc-46'])

  await page.submitSearch()
  assert.equal(route.query.theaters, 'ugc-25,ugc-46')
})

async function settle() {
  await nextTick()
  await nextTick()
}

test('overlap option preserves selections and loaded results while selected-only still takes priority', async (context) => {
  const overlapping = response.map((result) => ({
    ...result,
    effective_start_time: response[0]!.effective_start_time,
    showtime: {
      ...result.showtime,
      start_time: response[0]!.showtime.start_time,
    },
  }))
  const { page, route, stop, searchCalls } = harness(
    { ...searchQuery, selected: 'u12' },
    async () => overlapping,
  )
  context.after(stop)
  await page.initializePreferences()
  assert.equal(page.form.allowOverlap, false)
  assert.equal(page.visibleResults.value.length, 1)
  page.form.language = 'VOSTFR'
  page.isFilterSheetOpen.value = true
  const beforeOverlap = { ...route.query }
  page.form.allowOverlap = true
  await page.setAllowOverlap()
  await settle()
  assert.equal(route.query.allow_overlap, '1')
  assert.equal(route.query.selected, 'u12')
  assert.equal(page.visibleResults.value.length, 2)
  assert.equal(searchCalls(), 1)
  assert.equal(page.form.language, 'VOSTFR')
  assert.equal(page.isFilterSheetOpen.value, true)
  const shared = page.shareTarget.value!
  assert.equal(isValidShortLinkTarget(shared), true)
  assert.equal(
    new URL(shared, 'https://messeances.fr').searchParams.get('allow_overlap'),
    '1',
  )

  // History navigation updates just the overlap filter, retaining other drafts.
  const withOverlap = { ...route.query }
  route.query = beforeOverlap
  await settle()
  assert.equal(page.form.allowOverlap, false)
  assert.equal(page.visibleResults.value.length, 1)
  route.query = withOverlap
  await settle()
  assert.equal(page.form.allowOverlap, true)
  assert.equal(page.visibleResults.value.length, 2)
  assert.equal(page.form.language, 'VOSTFR')
  assert.equal(page.isFilterSheetOpen.value, true)

  await page.setSelectedOnly({ target: { checked: true } })
  await settle()
  assert.equal(page.visibleResults.value.length, 1)
  await page.setSelectedOnly({ target: { checked: false } })
  await settle()
  await page.toggleShowtimeSelection('ugc:ugc-showing-13')
  await settle()
  assert.equal(page.selectedCount.value, 2)
  page.form.allowOverlap = false
  await page.setAllowOverlap()
  await settle()
  assert.equal(route.query.allow_overlap, undefined)
  assert.equal(page.selectedCount.value, 2)
  await page.toggleShowtimeSelection('ugc:ugc-showing-13')
  await settle()
  assert.equal(page.visibleResults.value.length, 1)
  assert.equal(searchCalls(), 1)
})

test('overlap state hydrates from links, canonicalizes malformed flags and resets on a bare route', async (context) => {
  for (const flag of ['1', '0', 'true', ['1', '1']]) {
    const { page, route, stop } = harness({
      ...searchQuery,
      allow_overlap: flag,
    })
    context.after(stop)
    await page.initializePreferences()
    await settle()
    assert.equal(page.form.allowOverlap, flag === '1')
    assert.equal(route.query.allow_overlap, flag === '1' ? '1' : undefined)
    route.query = {}
    await settle()
    assert.equal(page.form.allowOverlap, false)
    assert.equal(page.shareTarget.value, null)
  }
})

test('special session filter is requested, shared, hydrated and reset', async (context) => {
  const requests: Array<string | undefined> = []
  const { page, route, stop } = harness({ ...searchQuery }, async (query) => {
    requests.push(query.special)
    return response
  })
  context.after(stop)
  await page.initializePreferences()
  await settle()
  assert.equal(page.form.special, 'ALL')
  page.form.special = 'debate'
  await page.submitSearch()
  await settle()
  assert.equal(route.query.special, 'debate')
  assert.deepEqual(requests, [undefined, 'debate'])
  const shared = page.shareTarget.value!
  assert.equal(isValidShortLinkTarget(shared), true)
  assert.equal(
    new URL(shared, 'https://messeances.fr').searchParams.get('special'),
    'debate',
  )

  // An unknown value is dropped and searches every session.
  route.query = { ...searchQuery, special: 'true' }
  await settle()
  assert.equal(page.form.special, 'ALL')
  assert.equal(route.query.special, undefined)

  route.query = { ...searchQuery, special: 'debate' }
  await settle()
  assert.equal(page.form.special, 'debate')
  route.query = {}
  await settle()
  assert.equal(page.form.special, 'ALL')
})

test('shared selected-only state survives loading and validates only after results arrive', async (context) => {
  let resolveSearch!: (results: SlotResult[]) => void
  const search = new Promise<SlotResult[]>((resolve) => {
    resolveSearch = resolve
  })
  const { page, route, stop, searchCalls } = harness(
    { ...searchQuery, selected: 'u12,u99', selected_only: '1' },
    () => search,
  )
  context.after(stop)
  const initialization = page.initializePreferences()
  await settle()
  await page.canonicalizeShowtimeSelection()
  assert.equal(page.pending.value, true)
  assert.equal(page.selectedCount.value, 0)
  assert.equal(route.query.selected, 'u12,u99')
  assert.equal(route.query.selected_only, '1')
  const loadingShare = new URL(page.shareTarget.value!, 'https://messeances.fr')
  assert.equal(loadingShare.searchParams.get('selected'), 'u12,u99')
  assert.equal(loadingShare.searchParams.get('selected_only'), '1')

  resolveSearch(response)
  await initialization
  await settle()
  assert.equal(route.query.selected, 'u12')
  assert.equal(page.selectedOnly.value, true)
  assert.deepEqual(
    page.visibleResults.value.map((result) => result.key),
    ['ugc:ugc-showing-12'],
  )
  assert.equal(
    new URL(page.shareTarget.value!, 'https://messeances.fr').searchParams.get(
      'selected',
    ),
    'u12',
  )
  assert.equal(searchCalls(), 1)
})

test('complete route search stays in loading state until initial results resolve', async (context) => {
  let resolveSearch!: (results: SlotResult[]) => void
  const search = new Promise<SlotResult[]>((resolve) => {
    resolveSearch = resolve
  })
  const { page, stop } = harness(searchQuery, () => search)
  context.after(stop)

  assert.equal(page.isResolvingInitialSearch.value, true)
  const initialization = page.initializePreferences()
  await settle()
  assert.equal(page.isResolvingInitialSearch.value, true)
  assert.equal(page.pending.value, true)

  resolveSearch(response)
  await initialization
  assert.equal(page.isResolvingInitialSearch.value, false)
  assert.equal(page.pending.value, false)
})

test('toggle and same-search navigation preserve selections, draft filters and mobile sheet without refetching', async (context) => {
  const { page, route, stop, searchCalls } = harness({
    ...searchQuery,
    selected: 'u12',
    campaign: 'test',
  })
  context.after(stop)
  await page.initializePreferences()
  page.form.language = 'VOSTFR'
  page.isFilterSheetOpen.value = true
  await page.setSelectedOnly({ target: { checked: true } })
  await settle()
  assert.equal(route.query.selected_only, '1')
  assert.equal(route.query.campaign, 'test')
  assert.equal(page.form.language, 'VOSTFR')
  assert.equal(page.isFilterSheetOpen.value, true)
  assert.equal(page.visibleResults.value.length, 1)

  // Simulate back/forward navigation changing only selection display state.
  const enabledQuery = { ...route.query }
  route.query = { ...route.query, selected_only: '0' }
  await settle()
  assert.equal(route.query.selected_only, undefined)
  assert.equal(route.query.selected, 'u12')
  assert.equal(page.visibleResults.value.length, 2)
  route.query = enabledQuery
  await settle()
  assert.equal(page.selectedOnly.value, true)
  page.isFilterSheetOpen.value = false
  await page.setResultGrouping('chronological')
  await page.setResultLayout('boxes')
  await settle()
  assert.equal(route.query.selected_only, '1')
  assert.equal(route.query.selected, 'u12')
  assert.equal(searchCalls(), 1)
})

test('clearing or deselecting the last session removes selected-only mode and restores results', async (context) => {
  for (const clear of [true, false]) {
    const { page, route, stop } = harness({
      ...searchQuery,
      selected: 'u12',
      selected_only: '1',
    })
    context.after(stop)
    await page.initializePreferences()
    if (clear) await page.clearShowtimeSelection()
    else await page.toggleShowtimeSelection('ugc:ugc-showing-12')
    await settle()
    assert.equal(route.query.selected, undefined)
    assert.equal(route.query.selected_only, undefined)
    assert.equal(page.selectedCount.value, 0)
    assert.equal(page.selectedOnly.value, false)
    assert.equal(page.visibleResults.value.length, 2)
    await page.toggleShowtimeSelection('ugc:ugc-showing-13')
    await settle()
    assert.equal(page.selectedOnly.value, false)
  }
})

test('absent, stale and malformed selections or flags canonicalize to the normal view', async (context) => {
  for (const selection of [
    { selected_only: '1' },
    { selected: 'u99', selected_only: '1' },
    { selected: 'invalid', selected_only: '1' },
    { selected: 'u12', selected_only: 'true' },
    { selected: 'u12', selected_only: ['1', '1'] },
  ]) {
    const { page, route, stop } = harness({ ...searchQuery, ...selection })
    context.after(stop)
    await page.initializePreferences()
    await settle()
    assert.equal(route.query.selected_only, undefined)
    assert.equal(page.selectedOnly.value, false)
    assert.equal(page.visibleResults.value.length, 2)
  }
})

test('VOF hydrates, submits and shares as one scalar while preserving selection-reset semantics', async (context) => {
  const requests: SlotQuery[] = []
  const { page, route, stop } = harness(
    {
      ...searchQuery,
      language: 'VOF',
      selected: 'u12',
      selected_only: '1',
      campaign: 'test',
    },
    async (query) => {
      requests.push(query)
      return response
    },
  )
  context.after(stop)
  await page.initializePreferences()
  await settle()
  assert.equal(page.form.language, 'VOF')
  assert.equal(route.query.language, 'VOF')
  assert.equal(requests.at(-1)?.language, 'VOF')
  assert.deepEqual(
    new URL(
      page.shareTarget.value!,
      'https://messeances.fr',
    ).searchParams.getAll('language'),
    ['VOF'],
  )
  assert.equal(isValidShortLinkTarget(page.shareTarget.value!), true)
  await page.submitSearch()
  await settle()
  assert.equal(route.query.selected, 'u12')
  assert.equal(route.query.selected_only, '1')

  page.form.language = 'VF'
  await page.submitSearch()
  await settle()
  assert.equal(route.query.selected, undefined)
  assert.equal(route.query.selected_only, undefined)
  assert.equal(requests.at(-1)?.language, 'VF')
  await page.toggleShowtimeSelection('ugc:ugc-showing-12')
  await page.setSelectedOnly({ target: { checked: true } })
  await settle()
  page.form.language = 'VOF'
  await page.submitSearch()
  await settle()
  assert.equal(route.query.language, 'VOF')
  assert.equal(route.query.campaign, 'test')
  assert.equal(route.query.selected, undefined)
  assert.equal(route.query.selected_only, undefined)
  assert.equal(requests.at(-1)?.language, 'VOF')
  assert.deepEqual(
    new URL(
      page.shareTarget.value!,
      'https://messeances.fr',
    ).searchParams.getAll('language'),
    ['VOF'],
  )
})

test('changed search submission and bare-route navigation clear both selection query keys', async (context) => {
  const { page, route, stop, slotSearches } = harness({
    ...searchQuery,
    selected: 'u12',
    selected_only: '1',
  })
  context.after(stop)
  await page.initializePreferences()
  // A search opened from a link is measured once, as such.
  assert.deepEqual(
    slotSearches.map(({ submitted, language }) => [submitted, language]),
    [[false, 'ALL']],
  )
  await page.submitSearch()
  assert.equal(route.query.selected_only, '1')
  // An unchanged search that does not run again is not measured.
  assert.equal(slotSearches.length, 1)
  page.form.language = 'VF'
  await page.submitSearch()
  await settle()
  assert.deepEqual(
    slotSearches.map(({ submitted, language }) => [submitted, language]),
    [
      [false, 'ALL'],
      [true, 'VF'],
    ],
  )
  assert.equal(slotSearches[1]?.results, response.length)
  assert.equal(route.query.selected, undefined)
  assert.equal(route.query.selected_only, undefined)
  route.query = { selected: 'u12', selected_only: '1' }
  await settle()
  assert.deepEqual(route.query, {})
  assert.equal(page.selectedCount.value, 0)
})
