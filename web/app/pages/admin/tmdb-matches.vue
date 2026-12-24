<script setup lang="ts">
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  ExternalLink,
  GitMerge,
  Layers3,
  LoaderCircle,
  RefreshCw,
  Trash2,
  X,
} from '@lucide/vue'
import type {
  AdminLocalMovieGroup,
  AdminLocalMovieGroupsResponse,
  AdminLocalMovieSource,
  AdminPendingMatch,
  AdminPendingMatchesFilter,
  AdminPendingMatchesResponse,
  AdminTMDBCandidate,
  AdminTMDBMetadataRefreshResponse,
  AdminTMDBMetadataRefreshSummary,
  AdminTMDBRerunSummary,
  AdminTMDBRerunResponse,
  Provider,
} from '~/types/api'
import {
  DEFAULT_MISSED_LOCAL_GROUPING_THRESHOLD,
  findMissedLocalGroupMerges,
  findMissedLocalGroupings,
  loadLocalMovieGroupCatalog,
  localMovieGroupTitle,
  loadPendingMatchCatalog,
  MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES,
  MISSED_LOCAL_GROUPING_THRESHOLDS,
  rankLocalMovieGroups,
  type MissedLocalGroupMerge,
  type MissedLocalGrouping,
} from '~/utils/adminLocalMovieGroups'
import {
  ADMIN_TMDB_MATCH_SEARCH_DEBOUNCE_MS,
  adminPendingMatchesForFilter,
  adminPendingMatchStatusLabel,
  adminReplacementTMDBId,
  adminTMDBMatchedSearch,
  adminTMDBMetadataRefreshPresentation,
  adminTMDBRerunPresentation,
  shouldRefreshAdminTMDBRerunLists,
  adminTMDBMatchesTab,
  type AdminTMDBMatchesTab,
  adminTMDBSearchURL,
  shouldRefreshAdminTMDBMatchLists,
} from '~/utils/adminTmdbMatches'
import { formatRuntime } from '~/utils/formats'
import {
  mergeOwnedQuery,
  positiveSafeInteger,
  queriesEqual,
  singularQueryValue,
} from '~/utils/routeQuery'

definePageMeta({ middleware: 'admin-auth' })

const PAGE_SIZE = 20
const METADATA_REFRESH_POLL_DELAY = 2000
const RERUN_POLL_DELAY = 2000
const OWNED_QUERY_KEYS = [
  'tab',
  'q',
  'page',
  'rejected_page',
  'matched_page',
  'groups_page',
  'non_film',
] as const
const MATCH_TABS = [
  {
    value: 'unresolved',
    label: 'Non résolus',
    title: 'Films sans identité TMDB résolue',
  },
  { value: 'rejected', label: 'Non-TMDB', title: 'Films marqués Non-TMDB' },
  { value: 'matched', label: 'Associés TMDB', title: 'Films associés à TMDB' },
  {
    value: 'groups',
    label: 'Regroupements locaux',
    title: 'Regroupements locaux',
  },
] as const satisfies ReadonlyArray<{
  value: AdminTMDBMatchesTab
  label: string
  title: string
}>
const api = useMesSeancesApi()
const route = useRoute()
const router = useRouter()

const result = ref<AdminPendingMatchesResponse | null>(null)
const rejectedResult = ref<AdminPendingMatchesResponse | null>(null)
const matchedResult = ref<AdminPendingMatchesResponse | null>(null)
const groupsResult = ref<AdminLocalMovieGroupsResponse | null>(null)
const offset = ref(0)
const rejectedOffset = ref(0)
const matchedOffset = ref(0)
const groupsOffset = ref(0)
const pending = ref(true)
const rejectedPending = ref(true)
const matchedPending = ref(true)
const groupsPending = ref(true)
const matchesError = ref('')
const rejectedError = ref('')
const matchedError = ref('')
const groupsError = ref('')
const groupCatalog = ref<AdminLocalMovieGroup[]>([])
const groupCatalogPending = ref(true)
const groupCatalogError = ref('')
const groupCatalogLoadedCount = ref(0)
const missedGroupingsOpen = ref(false)
const missedGroupingThreshold = ref<number>(
  DEFAULT_MISSED_LOCAL_GROUPING_THRESHOLD,
)
const rejectedCatalog = ref<AdminPendingMatch[]>([])
const rejectedCatalogLoaded = ref(false)
const rejectedCatalogPending = ref(false)
const rejectedCatalogError = ref('')
const rejectedCatalogLoadedCount = ref(0)
const selectedGroups = ref<Record<string, AdminLocalMovieGroup>>({})
const groupMergeTargetId = ref('')
const groupMergeConfirmation = ref(false)
const groupMergePending = ref(false)
const groupMergeError = ref('')
const missedGroupMergesOpen = ref(false)
const missedGroupMergeThreshold = ref<number>(
  DEFAULT_MISSED_LOCAL_GROUPING_THRESHOLD,
)
const selectionSidebarOpen = ref(false)
const selectionSidebar = ref<HTMLElement | null>(null)
const selectionSidebarClose = ref<HTMLButtonElement | null>(null)
const selectionReopen = ref<HTMLButtonElement | null>(null)
let selectionTrigger: HTMLElement | null = null
const errorMessage = ref('')
const groupingError = ref('')
const rerunError = ref('')
const rerunStatus = ref<AdminTMDBRerunResponse | null>(null)
const rerunStatusPending = ref(false)
const rerunSummary = ref<AdminTMDBRerunSummary | null>(null)
const metadataRefreshError = ref('')
const metadataRefreshSummary = ref<AdminTMDBMetadataRefreshSummary | null>(null)
const metadataRefreshStatus = ref<AdminTMDBMetadataRefreshResponse | null>(null)
const metadataRefreshStatusPending = ref(false)
const selectedCandidates = ref<Record<string, number>>({})
const manualTmdbIds = ref<Record<string, string | number>>({})
const replacementTmdbIds = ref<Record<string, string | number>>({})
const matchedSearchInput = ref('')
const matchedSearch = ref('')
const selectedSources = ref<Record<string, AdminPendingMatch>>({})
const primarySourceKey = ref('')
const activeMutation = ref('')
const activeMutationKind = ref<
  'candidate' | 'manual' | 'reject' | 'correction' | 'unmatch' | ''
>('')
const mergePending = ref(false)
const addMembersPending = ref('')
const unmergePending = ref('')
const rerunPending = ref(false)
const metadataRefreshPending = ref(false)
const rejectConfirmation = ref('')
const correctionConfirmation = ref('')
const unmatchConfirmation = ref('')
const unmergeConfirmation = ref('')
const matchesPosterVersion = ref(0)
const groupsPosterVersion = ref(0)
let matchesRequestId = 0
let rejectedRequestId = 0
let matchedRequestId = 0
let groupsRequestId = 0
let groupCatalogRequestId = 0
let rejectedCatalogRequestId = 0
let isMounted = false
let scrollAfterLoad = false
let scrollRejectedAfterLoad = false
let scrollMatchedAfterLoad = false
let lastLoadPage = 0
let lastLoadNonFilm = false
let lastLoadRejectedPage = 0
let lastLoadMatchedPage = 0
let lastLoadMatchedSearch: string | undefined
let lastLoadGroupsPage = 0
let rerunPollTimer: ReturnType<typeof setTimeout> | undefined
let observedRunningRerunStartedAt: string | null = null
const refreshedRerunStartedAts = new Set<string>()
let metadataRefreshPollTimer: ReturnType<typeof setTimeout> | undefined
let matchedSearchTimer: ReturnType<typeof setTimeout> | undefined
let observedRunningMetadataRefreshStartedAt: string | null = null
const refreshedMetadataRefreshStartedAts = new Set<string>()

// Undecided sessions that are not films (talks, shows, activities) replace the
// unresolved films in the first tab.
const nonFilmOnly = ref(false)
const page = computed(() => Math.floor(offset.value / PAGE_SIZE) + 1)
const rejectedPage = computed(
  () => Math.floor(rejectedOffset.value / PAGE_SIZE) + 1,
)
const matchedPage = computed(
  () => Math.floor(matchedOffset.value / PAGE_SIZE) + 1,
)
const groupsPage = computed(
  () => Math.floor(groupsOffset.value / PAGE_SIZE) + 1,
)
const canGoNext = computed(
  () => (result.value?.items.length ?? 0) === PAGE_SIZE,
)
const canRejectedGoNext = computed(
  () => (rejectedResult.value?.items.length ?? 0) === PAGE_SIZE,
)
const canMatchedGoNext = computed(
  () => (matchedResult.value?.items.length ?? 0) === PAGE_SIZE,
)
const canGroupsGoNext = computed(
  () => (groupsResult.value?.items.length ?? 0) === PAGE_SIZE,
)
const selectedSourceList = computed(() => Object.values(selectedSources.value))
const rankedGroups = computed(() =>
  rankLocalMovieGroups(
    groupCatalog.value,
    selectedSourceList.value.map((source) => source.source_title),
  ),
)
const showMissedGroupings = computed(
  () => activeTab.value === 'rejected' && missedGroupingsOpen.value,
)
const missedGroupingsRefreshing = computed(
  () => rejectedCatalogPending.value || groupCatalogPending.value,
)
// While catalogs rebuild after a mutation, keep the previous suggestions
// rendered (with actions disabled) so the panel does not collapse and reset scroll.
const missedGroupings = computed<MissedLocalGrouping<AdminPendingMatch>[]>(
  (previous) => {
    if (rejectedCatalogError.value || groupCatalogError.value) return []
    if (missedGroupingsRefreshing.value) return previous ?? []
    return rejectedCatalogLoaded.value
      ? findMissedLocalGroupings(
          rejectedCatalog.value,
          groupCatalog.value,
          missedGroupingThreshold.value,
        )
      : []
  },
)
const selectedGroupList = computed(() => Object.values(selectedGroups.value))
const canMergeGroups = computed(
  () =>
    selectedGroupList.value.length >= 2 &&
    Boolean(
      groupMergeTargetId.value &&
        selectedGroups.value[groupMergeTargetId.value],
    ),
)
const missedGroupMerges = computed<MissedLocalGroupMerge[]>((previous) => {
  if (groupCatalogError.value) return []
  if (groupCatalogPending.value) return previous ?? []
  return findMissedLocalGroupMerges(
    groupCatalog.value,
    missedGroupMergeThreshold.value,
  )
})
const canMerge = computed(
  () =>
    selectedSourceList.value.length >= 2 &&
    Boolean(
      primarySourceKey.value && selectedSources.value[primarySourceKey.value],
    ),
)
const metadataRefreshJob = computed(
  () => metadataRefreshStatus.value?.job ?? null,
)
const metadataRefreshRunning = computed(
  () => metadataRefreshJob.value?.state === 'running',
)
const metadataRefreshLoading = computed(
  () => metadataRefreshPending.value || metadataRefreshRunning.value,
)
const rerunRunning = computed(() => rerunStatus.value?.job?.state === 'running')
const rerunLoading = computed(() => rerunPending.value || rerunRunning.value)
const anyMutation = computed(() =>
  Boolean(
    activeMutation.value ||
      mergePending.value ||
      groupMergePending.value ||
      addMembersPending.value ||
      unmergePending.value ||
      rerunPending.value ||
      rerunRunning.value ||
      rerunStatusPending.value ||
      metadataRefreshPending.value ||
      metadataRefreshStatusPending.value ||
      metadataRefreshRunning.value,
  ),
)
const activeTab = ref<AdminTMDBMatchesTab>('unresolved')
const activeMatchSection = computed(() => {
  if (activeTab.value === 'rejected') {
    return {
      title: MATCH_TABS[1].title,
      items: adminPendingMatchesForFilter(
        rejectedResult.value?.items ?? [],
        'rejected',
      ),
      result: rejectedResult.value,
      pending: rejectedPending.value,
      error: rejectedError.value,
      offset: rejectedOffset.value,
      page: rejectedPage.value,
      canGoNext: canRejectedGoNext.value,
      load: loadRejectedMatches,
      changePage: changeRejectedPage,
    }
  }
  if (activeTab.value === 'matched') {
    return {
      title: MATCH_TABS[2].title,
      items: adminPendingMatchesForFilter(
        matchedResult.value?.items ?? [],
        'matched',
      ),
      result: matchedResult.value,
      pending: matchedPending.value,
      error: matchedError.value,
      offset: matchedOffset.value,
      page: matchedPage.value,
      canGoNext: canMatchedGoNext.value,
      load: loadMatchedMatches,
      changePage: changeMatchedPage,
    }
  }
  return {
    title: nonFilmOnly.value
      ? 'Séances hors films sans regroupement'
      : MATCH_TABS[0].title,
    items: adminPendingMatchesForFilter(
      result.value?.items ?? [],
      'unresolved',
    ),
    result: result.value,
    pending: pending.value,
    error: matchesError.value,
    offset: offset.value,
    page: page.value,
    canGoNext: canGoNext.value,
    load: loadMatches,
    changePage,
  }
})

function sourceKey(source: AdminLocalMovieSource): string {
  return `${source.source_provider}:${source.source_movie_id}`
}

function domKey(source: AdminLocalMovieSource): string {
  return sourceKey(source).replace(/[^a-zA-Z0-9_-]/g, '-')
}

function sameSource(
  left: AdminLocalMovieSource | null,
  right: AdminLocalMovieSource,
): boolean {
  return (
    left?.source_provider === right.source_provider &&
    left.source_movie_id === right.source_movie_id
  )
}

async function loadMatches(background = false) {
  const currentRequest = ++matchesRequestId
  if (!background) pending.value = true
  matchesError.value = ''
  rejectConfirmation.value = ''
  try {
    const response = await api.adminPendingMatches(
      nonFilmOnly.value ? 'non_film' : 'unresolved',
      PAGE_SIZE,
      offset.value,
    )
    if (currentRequest !== matchesRequestId) return
    matchesPosterVersion.value += 1
    result.value = response
    const nextSelectedCandidates: Record<string, number> = {}
    for (const match of response.items) {
      const key = sourceKey(match)
      const selectedCandidate = selectedCandidates.value[key]
      if (match.status === 'rejected') continue
      if (
        selectedCandidate !== undefined &&
        match.candidates.some((candidate) => candidate.id === selectedCandidate)
      ) {
        nextSelectedCandidates[key] = selectedCandidate
      } else if (match.candidates.length === 1) {
        nextSelectedCandidates[key] = match.candidates[0]!.id
      }
    }
    selectedCandidates.value = nextSelectedCandidates
    if (scrollAfterLoad) {
      scrollAfterLoad = false
      window.scrollTo({ top: 0, behavior: 'smooth' })
    }
  } catch (error) {
    if (currentRequest === matchesRequestId) {
      if (!background) result.value = null
      matchesError.value = getFrenchAdminApiError(error)
    }
  } finally {
    if (!background && currentRequest === matchesRequestId)
      pending.value = false
  }
}

async function loadRejectedMatches(background = false) {
  const currentRequest = ++rejectedRequestId
  if (!background) rejectedPending.value = true
  rejectedError.value = ''
  invalidateRejectedCatalog()
  try {
    const response = await api.adminPendingMatches(
      'rejected',
      PAGE_SIZE,
      rejectedOffset.value,
    )
    if (currentRequest !== rejectedRequestId) return
    matchesPosterVersion.value += 1
    rejectedResult.value = response
    if (scrollRejectedAfterLoad) {
      scrollRejectedAfterLoad = false
      document
        .getElementById('rejected-matches-title')
        ?.scrollIntoView({ behavior: 'smooth' })
    }
  } catch (error) {
    if (currentRequest === rejectedRequestId) {
      if (!background) rejectedResult.value = null
      rejectedError.value = getFrenchAdminApiError(error)
    }
  } finally {
    if (!background && currentRequest === rejectedRequestId)
      rejectedPending.value = false
  }
}

async function loadMatchedMatches(background = false) {
  const currentRequest = ++matchedRequestId
  if (!background) matchedPending.value = true
  matchedError.value = ''
  correctionConfirmation.value = ''
  unmatchConfirmation.value = ''
  replacementTmdbIds.value = {}
  try {
    const response = await api.adminPendingMatches(
      'matched',
      PAGE_SIZE,
      matchedOffset.value,
      matchedSearch.value || undefined,
    )
    if (currentRequest !== matchedRequestId) return
    matchesPosterVersion.value += 1
    matchedResult.value = response
    if (scrollMatchedAfterLoad) {
      scrollMatchedAfterLoad = false
      document
        .getElementById('tmdb-match-tabs')
        ?.scrollIntoView({ behavior: 'smooth' })
    }
  } catch (error) {
    if (currentRequest === matchedRequestId) {
      if (!background) matchedResult.value = null
      matchedError.value = getFrenchAdminApiError(error)
    }
  } finally {
    if (!background && currentRequest === matchedRequestId)
      matchedPending.value = false
  }
}

async function loadGroups(background = false) {
  const currentRequest = ++groupsRequestId
  if (!background) groupsPending.value = true
  groupsError.value = ''
  unmergeConfirmation.value = ''
  try {
    const response = await api.adminLocalMovieGroups(
      PAGE_SIZE,
      groupsOffset.value,
    )
    if (currentRequest !== groupsRequestId) return
    groupsPosterVersion.value += 1
    groupsResult.value = response
  } catch (error) {
    if (currentRequest === groupsRequestId) {
      if (!background) groupsResult.value = null
      groupsError.value = getFrenchAdminApiError(error)
    }
  } finally {
    if (!background && currentRequest === groupsRequestId)
      groupsPending.value = false
  }
}

async function refreshGroupCatalog() {
  if (!isMounted) return
  const currentRequest = ++groupCatalogRequestId
  const isCurrent = () => isMounted && currentRequest === groupCatalogRequestId
  // Never offer old groups while a mutation/resource refresh is rebuilding the catalog.
  groupCatalog.value = []
  groupCatalogPending.value = true
  groupCatalogError.value = ''
  groupCatalogLoadedCount.value = 0
  try {
    const groups = await loadLocalMovieGroupCatalog(
      (limit, offset) => api.adminLocalMovieGroups(limit, offset),
      isCurrent,
      (count) => {
        groupCatalogLoadedCount.value = count
      },
    )
    if (isCurrent() && groups) {
      groupCatalog.value = groups
      syncGroupMergeSelection(groups)
    }
  } catch (error) {
    if (isCurrent()) groupCatalogError.value = getFrenchAdminApiError(error)
  } finally {
    if (isCurrent()) groupCatalogPending.value = false
  }
}

async function loadRejectedCatalog() {
  if (!isMounted) return
  const currentRequest = ++rejectedCatalogRequestId
  const isCurrent = () =>
    isMounted && currentRequest === rejectedCatalogRequestId
  rejectedCatalog.value = []
  rejectedCatalogLoaded.value = false
  rejectedCatalogPending.value = true
  rejectedCatalogError.value = ''
  rejectedCatalogLoadedCount.value = 0
  try {
    const loadedMatches: AdminPendingMatch[] = []
    for (const status of ['rejected', 'non_film'] as const) {
      const matches = await loadPendingMatchCatalog(
        (limit, offset) => api.adminPendingMatches(status, limit, offset),
        isCurrent,
        (count) => {
          rejectedCatalogLoadedCount.value = loadedMatches.length + count
        },
      )
      if (!matches) return
      loadedMatches.push(...matches)
    }
    if (isCurrent()) {
      matchesPosterVersion.value += 1
      rejectedCatalog.value = loadedMatches
      rejectedCatalogLoaded.value = true
    }
  } catch (error) {
    if (isCurrent()) rejectedCatalogError.value = getFrenchAdminApiError(error)
  } finally {
    if (isCurrent()) rejectedCatalogPending.value = false
  }
}

// The full catalog of films without TMDB page is only fetched while suggestions are visible.
function invalidateRejectedCatalog() {
  if (missedGroupingsOpen.value) {
    void loadRejectedCatalog()
    return
  }
  rejectedCatalogRequestId += 1
  rejectedCatalog.value = []
  rejectedCatalogLoaded.value = false
  rejectedCatalogPending.value = false
  rejectedCatalogError.value = ''
}

function toggleMissedGroupings() {
  missedGroupingsOpen.value = !missedGroupingsOpen.value
  if (
    missedGroupingsOpen.value &&
    !rejectedCatalogLoaded.value &&
    !rejectedCatalogPending.value
  )
    void loadRejectedCatalog()
}

function refreshMissedGroupings() {
  void refreshGroupCatalog()
  void loadRejectedCatalog()
}

// Drop groups that disappeared and use fresh members for those that remain.
function syncGroupMergeSelection(groups: readonly AdminLocalMovieGroup[]) {
  if (!selectedGroupList.value.length) return
  const fresh = new Map(groups.map((group) => [group.local_movie_id, group]))
  const next: Record<string, AdminLocalMovieGroup> = {}
  for (const id of Object.keys(selectedGroups.value)) {
    const group = fresh.get(id)
    if (group) next[id] = group
  }
  selectedGroups.value = next
  if (!next[groupMergeTargetId.value]) groupMergeTargetId.value = ''
  if (Object.keys(next).length < 2) groupMergeConfirmation.value = false
}

function toggleGroupMergeSelection(group: AdminLocalMovieGroup) {
  if (anyMutation.value) return
  const id = group.local_movie_id
  const next = { ...selectedGroups.value }
  if (next[id]) {
    delete next[id]
    if (groupMergeTargetId.value === id) groupMergeTargetId.value = ''
  } else {
    next[id] = group
    if (!groupMergeTargetId.value) groupMergeTargetId.value = id
  }
  selectedGroups.value = next
  groupMergeConfirmation.value = false
  groupMergeError.value = ''
}

function clearGroupMergeSelection() {
  selectedGroups.value = {}
  groupMergeTargetId.value = ''
  groupMergeConfirmation.value = false
  groupMergeError.value = ''
}

function selectMissedGroupMerge(suggestion: MissedLocalGroupMerge) {
  if (anyMutation.value || groupCatalogPending.value) return
  selectedGroups.value = Object.fromEntries(
    suggestion.groups.map(({ group }) => [group.local_movie_id, group]),
  )
  groupMergeTargetId.value = suggestion.suggestedTarget.local_movie_id
  groupMergeConfirmation.value = false
  groupMergeError.value = ''
  nextTick(() =>
    document
      .getElementById('group-merge-panel')
      ?.scrollIntoView({ behavior: 'smooth', block: 'start' }),
  )
}

async function mergeSelectedGroups() {
  if (!canMergeGroups.value || anyMutation.value) return
  const targetId = groupMergeTargetId.value
  const sourceIds = selectedGroupList.value
    .map((group) => group.local_movie_id)
    .filter((id) => id !== targetId)
  groupMergePending.value = true
  errorMessage.value = ''
  groupMergeError.value = ''
  try {
    await api.adminMergeLocalMovieGroups(targetId, {
      local_movie_ids: sourceIds,
    })
    clearGroupMergeSelection()
    await refreshResources()
  } catch (error) {
    if (getApiErrorStatus(error) === 404) {
      errorMessage.value =
        'Un des regroupements n’existe plus. Les listes ont été actualisées.'
      await refreshResources()
    } else {
      await handleMutationError(error)
    }
    groupMergeError.value = errorMessage.value
    groupMergeConfirmation.value = false
  } finally {
    groupMergePending.value = false
  }
}

function refreshLocalGroups() {
  void refreshGroupCatalog()
  return loadGroups()
}

function adminQuery(
  nextPage = page.value,
  nextRejectedPage = rejectedPage.value,
  nextMatchedPage = matchedPage.value,
  nextGroupsPage = groupsPage.value,
  nextTab = activeTab.value,
  nextSearch = matchedSearch.value,
  nextNonFilmOnly = nonFilmOnly.value,
) {
  return mergeOwnedQuery(route.query, OWNED_QUERY_KEYS, {
    tab: nextTab === 'unresolved' ? undefined : nextTab,
    q: nextSearch || undefined,
    page: nextPage === 1 ? undefined : String(nextPage),
    rejected_page:
      nextRejectedPage === 1 ? undefined : String(nextRejectedPage),
    matched_page: nextMatchedPage === 1 ? undefined : String(nextMatchedPage),
    groups_page: nextGroupsPage === 1 ? undefined : String(nextGroupsPage),
    non_film: nextNonFilmOnly ? '1' : undefined,
  })
}

function hydrateRoute() {
  const requestedTab = adminTMDBMatchesTab(singularQueryValue(route.query.tab))
  const requestedSearch = adminTMDBMatchedSearch(
    singularQueryValue(route.query.q),
  )
  const requestedNonFilmOnly = singularQueryValue(route.query.non_film) === '1'
  const requestedPage =
    positiveSafeInteger(singularQueryValue(route.query.page)) ?? 1
  const requestedRejectedPage =
    positiveSafeInteger(singularQueryValue(route.query.rejected_page)) ?? 1
  const requestedMatchedPage =
    positiveSafeInteger(singularQueryValue(route.query.matched_page)) ?? 1
  const requestedGroupsPage =
    positiveSafeInteger(singularQueryValue(route.query.groups_page)) ?? 1
  const nextOffset = (requestedPage - 1) * PAGE_SIZE
  const nextRejectedOffset = (requestedRejectedPage - 1) * PAGE_SIZE
  const nextMatchedOffset = (requestedMatchedPage - 1) * PAGE_SIZE
  const nextGroupsOffset = (requestedGroupsPage - 1) * PAGE_SIZE
  const safePage = Number.isSafeInteger(nextOffset) ? requestedPage : 1
  const safeRejectedPage = Number.isSafeInteger(nextRejectedOffset)
    ? requestedRejectedPage
    : 1
  const safeMatchedPage = Number.isSafeInteger(nextMatchedOffset)
    ? requestedMatchedPage
    : 1
  const safeGroupsPage = Number.isSafeInteger(nextGroupsOffset)
    ? requestedGroupsPage
    : 1
  clearMatchedSearchTimer()
  matchedSearchInput.value = requestedSearch
  activeTab.value = requestedTab
  matchedSearch.value = requestedSearch
  nonFilmOnly.value = requestedNonFilmOnly
  offset.value = (safePage - 1) * PAGE_SIZE
  rejectedOffset.value = (safeRejectedPage - 1) * PAGE_SIZE
  matchedOffset.value = (safeMatchedPage - 1) * PAGE_SIZE
  groupsOffset.value = (safeGroupsPage - 1) * PAGE_SIZE
  return adminQuery(
    safePage,
    safeRejectedPage,
    safeMatchedPage,
    safeGroupsPage,
    requestedTab,
    requestedSearch,
    requestedNonFilmOnly,
  )
}

async function applyRoute() {
  const canonicalQuery = hydrateRoute()
  if (!queriesEqual(route.query, canonicalQuery)) {
    await router.replace({ query: canonicalQuery })
    return
  }
  const loads: Promise<void>[] = []
  if (page.value !== lastLoadPage || nonFilmOnly.value !== lastLoadNonFilm) {
    lastLoadPage = page.value
    lastLoadNonFilm = nonFilmOnly.value
    loads.push(loadMatches())
  }
  if (rejectedPage.value !== lastLoadRejectedPage) {
    lastLoadRejectedPage = rejectedPage.value
    loads.push(loadRejectedMatches())
  }
  if (
    matchedPage.value !== lastLoadMatchedPage ||
    matchedSearch.value !== lastLoadMatchedSearch
  ) {
    lastLoadMatchedPage = matchedPage.value
    lastLoadMatchedSearch = matchedSearch.value
    loads.push(loadMatchedMatches())
  }
  if (groupsPage.value !== lastLoadGroupsPage) {
    lastLoadGroupsPage = groupsPage.value
    loads.push(loadGroups())
  }
  await Promise.all(loads)
}

// Mutation refreshes keep current lists rendered so the review scroll position survives.
async function refreshResources() {
  void refreshGroupCatalog()
  await Promise.all([
    loadMatches(true),
    loadRejectedMatches(true),
    loadMatchedMatches(true),
    loadGroups(true),
  ])
  const nextPage =
    !matchesError.value && offset.value > 0 && result.value?.items.length === 0
      ? page.value - 1
      : page.value
  const nextRejectedPage =
    !rejectedError.value &&
    rejectedOffset.value > 0 &&
    rejectedResult.value?.items.length === 0
      ? rejectedPage.value - 1
      : rejectedPage.value
  const nextMatchedPage =
    !matchedError.value &&
    matchedOffset.value > 0 &&
    matchedResult.value?.items.length === 0
      ? matchedPage.value - 1
      : matchedPage.value
  const nextGroupsPage =
    !groupsError.value &&
    groupsOffset.value > 0 &&
    groupsResult.value?.items.length === 0
      ? groupsPage.value - 1
      : groupsPage.value
  if (
    nextPage !== page.value ||
    nextRejectedPage !== rejectedPage.value ||
    nextMatchedPage !== matchedPage.value ||
    nextGroupsPage !== groupsPage.value
  ) {
    await router.replace({
      query: adminQuery(
        nextPage,
        nextRejectedPage,
        nextMatchedPage,
        nextGroupsPage,
      ),
    })
  }
}

async function refreshAfterDecision() {
  void refreshGroupCatalog()
  await Promise.all([
    loadMatches(true),
    loadRejectedMatches(true),
    loadMatchedMatches(true),
  ])
  const nextPage =
    !matchesError.value && offset.value > 0 && result.value?.items.length === 0
      ? page.value - 1
      : page.value
  const nextRejectedPage =
    !rejectedError.value &&
    rejectedOffset.value > 0 &&
    rejectedResult.value?.items.length === 0
      ? rejectedPage.value - 1
      : rejectedPage.value
  const nextMatchedPage =
    !matchedError.value &&
    matchedOffset.value > 0 &&
    matchedResult.value?.items.length === 0
      ? matchedPage.value - 1
      : matchedPage.value
  if (
    nextPage !== page.value ||
    nextRejectedPage !== rejectedPage.value ||
    nextMatchedPage !== matchedPage.value
  ) {
    await router.replace({
      query: adminQuery(nextPage, nextRejectedPage, nextMatchedPage),
    })
  }
}

async function refreshMatchesAfterRerun() {
  void refreshGroupCatalog()
  clearMergeSelection()
  offset.value = 0
  lastLoadPage = 1
  const canonicalQuery = adminQuery(1, rejectedPage.value, matchedPage.value)
  if (!queriesEqual(route.query, canonicalQuery))
    await router.replace({ query: canonicalQuery })
  await Promise.all([
    loadMatches(),
    loadRejectedMatches(true),
    loadMatchedMatches(true),
  ])
}

function clearRerunPolling() {
  if (rerunPollTimer !== undefined) {
    clearTimeout(rerunPollTimer)
    rerunPollTimer = undefined
  }
}

function scheduleRerunPolling() {
  clearRerunPolling()
  if (!isMounted || !rerunRunning.value) return
  rerunPollTimer = setTimeout(() => {
    rerunPollTimer = undefined
    void loadTMDBRerunStatus()
  }, RERUN_POLL_DELAY)
}

function applyTMDBRerunStatus(response: AdminTMDBRerunResponse) {
  const job = response.job
  const shouldRefresh = shouldRefreshAdminTMDBRerunLists(
    observedRunningRerunStartedAt,
    job,
    refreshedRerunStartedAts,
  )
  const presentation = adminTMDBRerunPresentation(job)
  rerunStatus.value = response
  rerunSummary.value = presentation.summary
  rerunError.value = presentation.error
  observedRunningRerunStartedAt = presentation.running
    ? (job?.started_at ?? null)
    : null
  if (shouldRefresh && job) {
    refreshedRerunStartedAts.add(job.started_at)
    void refreshMatchesAfterRerun()
  }
}

async function loadTMDBRerunStatus(): Promise<AdminTMDBRerunResponse | null> {
  if (rerunStatusPending.value) return null
  clearRerunPolling()
  rerunStatusPending.value = true
  try {
    const response = await api.adminTMDBRerunStatus()
    if (!isMounted) return null
    applyTMDBRerunStatus(response)
    return response
  } catch (error) {
    if (isMounted) rerunError.value = getFrenchAdminApiError(error)
    return null
  } finally {
    if (isMounted) {
      rerunStatusPending.value = false
      scheduleRerunPolling()
    }
  }
}

async function rerunTMDBMatches() {
  if (anyMutation.value) return
  clearRerunPolling()
  const previousJobStartedAt = rerunStatus.value?.job?.started_at
  rerunPending.value = true
  rerunError.value = ''
  rerunSummary.value = null
  try {
    const response = await api.adminRerunTMDBMatches()
    if (isMounted) applyTMDBRerunStatus(response)
  } catch (error) {
    if (!isMounted) return
    const message = getFrenchAdminApiError(error)
    // Recover a running job even if the start response was lost.
    const response = await loadTMDBRerunStatus()
    if (!isMounted) return
    const recoveredJob = response?.job
    if (recoveredJob && recoveredJob.started_at !== previousJobStartedAt) {
      if (
        recoveredJob.state !== 'running' &&
        !refreshedRerunStartedAts.has(recoveredJob.started_at)
      ) {
        refreshedRerunStartedAts.add(recoveredJob.started_at)
        await refreshMatchesAfterRerun()
      }
      return
    }
    if (recoveredJob?.state !== 'running') rerunError.value = message
  } finally {
    if (isMounted) {
      rerunPending.value = false
      scheduleRerunPolling()
    }
  }
}

function clearMetadataRefreshPolling() {
  if (metadataRefreshPollTimer !== undefined) {
    clearTimeout(metadataRefreshPollTimer)
    metadataRefreshPollTimer = undefined
  }
}

function scheduleMetadataRefreshPolling() {
  clearMetadataRefreshPolling()
  if (!isMounted || !metadataRefreshRunning.value) return
  metadataRefreshPollTimer = setTimeout(() => {
    metadataRefreshPollTimer = undefined
    void loadTMDBMetadataRefreshStatus(true)
  }, METADATA_REFRESH_POLL_DELAY)
}

function applyTMDBMetadataRefreshStatus(
  response: AdminTMDBMetadataRefreshResponse,
) {
  const nextJob = response.job
  const shouldRefreshLists = shouldRefreshAdminTMDBMatchLists(
    observedRunningMetadataRefreshStartedAt,
    nextJob,
    refreshedMetadataRefreshStartedAts,
  )
  const presentation = adminTMDBMetadataRefreshPresentation(nextJob)

  metadataRefreshStatus.value = response
  metadataRefreshSummary.value = presentation.summary
  metadataRefreshError.value = presentation.error
  observedRunningMetadataRefreshStartedAt = presentation.running
    ? (nextJob?.started_at ?? null)
    : null

  if (shouldRefreshLists && nextJob) {
    refreshedMetadataRefreshStartedAts.add(nextJob.started_at)
    void refreshGroupCatalog()
    void Promise.all([
      loadMatches(true),
      loadRejectedMatches(true),
      loadMatchedMatches(true),
    ])
  }
}

async function loadTMDBMetadataRefreshStatus(
  fromPolling = false,
): Promise<AdminTMDBMetadataRefreshResponse | null> {
  if (metadataRefreshStatusPending.value) return null
  if (!fromPolling) clearMetadataRefreshPolling()
  metadataRefreshStatusPending.value = true
  try {
    const response = await api.adminTMDBMetadataRefreshStatus()
    if (!isMounted) return null
    applyTMDBMetadataRefreshStatus(response)
    return response
  } catch (error) {
    if (isMounted) metadataRefreshError.value = getFrenchAdminApiError(error)
    return null
  } finally {
    if (isMounted) {
      metadataRefreshStatusPending.value = false
      scheduleMetadataRefreshPolling()
    }
  }
}

async function refreshTMDBMetadata() {
  if (anyMutation.value || metadataRefreshStatusPending.value) return
  clearMetadataRefreshPolling()
  metadataRefreshPending.value = true
  metadataRefreshError.value = ''
  try {
    const response = await api.adminRefreshTMDBMetadata()
    if (!isMounted) return
    applyTMDBMetadataRefreshStatus(response)
  } catch (error) {
    if (!isMounted) return
    if (getApiErrorStatus(error) === 409) {
      const conflictMessage = getFrenchAdminApiError(error)
      const response = await loadTMDBMetadataRefreshStatus()
      if (response && response.job?.state !== 'running')
        metadataRefreshError.value = conflictMessage
      return
    }
    metadataRefreshError.value = getFrenchAdminApiError(error)
  } finally {
    if (isMounted) {
      metadataRefreshPending.value = false
      scheduleMetadataRefreshPolling()
    }
  }
}

function clearMergeSelection() {
  closeSelectionSidebar()
  selectedSources.value = {}
  primarySourceKey.value = ''
}

function closeSelectionSidebar() {
  const restoreFocus = selectionSidebar.value?.contains(document.activeElement)
  selectionSidebarOpen.value = false
  if (restoreFocus) {
    nextTick(() => {
      if (
        selectionTrigger?.isConnected &&
        !selectionTrigger.matches(':disabled')
      ) {
        selectionTrigger.focus({ preventScroll: true })
      } else {
        const target =
          selectionReopen.value ?? document.getElementById('tmdb-matches-panel')
        target?.focus({ preventScroll: true })
      }
    })
  }
}

function reopenSelectionSidebar(event: MouseEvent) {
  if (event.currentTarget instanceof HTMLElement)
    selectionTrigger = event.currentTarget
  selectionSidebarOpen.value = true
  nextTick(() => selectionSidebarClose.value?.focus({ preventScroll: true }))
}

function handleSelectionEscape(event: KeyboardEvent) {
  if (event.key === 'Escape' && selectionSidebarOpen.value) {
    event.preventDefault()
    closeSelectionSidebar()
  }
}

function toggleMergeSelection(match: AdminPendingMatch, event?: Event) {
  if (match.status === 'matched' || anyMutation.value) return
  const key = sourceKey(match)
  if (selectedSources.value[key]) {
    removeMergeSelection(match)
    return
  }
  selectedSources.value = { ...selectedSources.value, [key]: match }
  groupingError.value = ''
  if (event?.currentTarget instanceof HTMLElement)
    selectionTrigger = event.currentTarget
  selectionSidebarOpen.value = true
}

function removeMergeSelection(match: AdminPendingMatch) {
  // Also used after TMDB approval while the mutation lock is still held.
  const key = sourceKey(match)
  if (!selectedSources.value[key]) return
  const next = { ...selectedSources.value }
  delete next[key]
  selectedSources.value = next
  if (primarySourceKey.value === key) primarySourceKey.value = ''
  if (!Object.keys(next).length) closeSelectionSidebar()
}

async function handleMutationError(cause: unknown) {
  errorMessage.value = getFrenchAdminApiError(cause)
  if (getApiErrorStatus(cause) === 409) {
    clearMergeSelection()
    await refreshResources()
  }
}

async function approveWithTmdbId(
  match: AdminPendingMatch,
  tmdbId: number,
  kind: 'candidate' | 'manual',
) {
  if (anyMutation.value || match.status === 'rejected') return
  const key = sourceKey(match)
  activeMutation.value = key
  activeMutationKind.value = kind
  errorMessage.value = ''
  try {
    await api.adminApproveMatch(
      match.source_provider,
      match.source_movie_id,
      tmdbId,
    )
    if (kind === 'manual') delete manualTmdbIds.value[key]
    removeMergeSelection(match)
    await refreshAfterDecision()
  } catch (error) {
    await handleMutationError(error)
  } finally {
    activeMutation.value = ''
    activeMutationKind.value = ''
  }
}

async function approve(match: AdminPendingMatch) {
  const tmdbId = selectedCandidates.value[sourceKey(match)]
  if (tmdbId) await approveWithTmdbId(match, tmdbId, 'candidate')
}

function manualTmdbId(match: AdminPendingMatch): number | null {
  const value = String(manualTmdbIds.value[sourceKey(match)] ?? '').trim()
  if (!/^\d+$/.test(value)) return null
  const tmdbId = Number(value)
  return Number.isSafeInteger(tmdbId) && tmdbId > 0 ? tmdbId : null
}

async function assignManual(match: AdminPendingMatch) {
  const tmdbId = manualTmdbId(match)
  if (tmdbId !== null) await approveWithTmdbId(match, tmdbId, 'manual')
}

function replacementTmdbId(match: AdminPendingMatch): number | null {
  if (!match.current_match) return null
  return adminReplacementTMDBId(
    replacementTmdbIds.value[sourceKey(match)],
    match.current_match.id,
  )
}

function requestCorrection(match: AdminPendingMatch) {
  if (
    anyMutation.value ||
    match.status !== 'matched' ||
    replacementTmdbId(match) === null
  )
    return
  correctionConfirmation.value = sourceKey(match)
}

function clearCorrection(match: AdminPendingMatch) {
  const key = sourceKey(match)
  delete replacementTmdbIds.value[key]
  if (correctionConfirmation.value === key) correctionConfirmation.value = ''
}

async function correctMatch(match: AdminPendingMatch) {
  const tmdbId = replacementTmdbId(match)
  if (
    anyMutation.value ||
    match.status !== 'matched' ||
    tmdbId === null ||
    !match.updated_at
  )
    return
  const key = sourceKey(match)
  activeMutation.value = key
  activeMutationKind.value = 'correction'
  errorMessage.value = ''
  try {
    await api.adminCorrectMatch(match.source_provider, match.source_movie_id, {
      tmdb_id: tmdbId,
      expected_updated_at: match.updated_at,
    })
    clearCorrection(match)
    await loadMatchedMatches(true)
  } catch (error) {
    if (getApiErrorStatus(error) === 409) clearCorrection(match)
    await handleMutationError(error)
  } finally {
    activeMutation.value = ''
    activeMutationKind.value = ''
  }
}

async function unmatchMatch(match: AdminPendingMatch) {
  if (anyMutation.value || match.status !== 'matched' || !match.updated_at)
    return
  const key = sourceKey(match)
  activeMutation.value = key
  activeMutationKind.value = 'unmatch'
  errorMessage.value = ''
  try {
    await api.adminUnmatchMatch(match.source_provider, match.source_movie_id, {
      expected_updated_at: match.updated_at,
    })
    unmatchConfirmation.value = ''
    await refreshAfterDecision()
  } catch (error) {
    if (getApiErrorStatus(error) === 409) unmatchConfirmation.value = ''
    await handleMutationError(error)
  } finally {
    activeMutation.value = ''
    activeMutationKind.value = ''
  }
}

async function reject(match: AdminPendingMatch) {
  if (anyMutation.value || match.status === 'rejected') return
  const key = sourceKey(match)
  activeMutation.value = key
  activeMutationKind.value = 'reject'
  errorMessage.value = ''
  try {
    await api.adminRejectMatch(match.source_provider, match.source_movie_id)
    await refreshAfterDecision()
  } catch (error) {
    await handleMutationError(error)
  } finally {
    activeMutation.value = ''
    activeMutationKind.value = ''
  }
}

async function mergeSelectedSources() {
  if (!canMerge.value || anyMutation.value) return
  const primary = selectedSources.value[primarySourceKey.value]
  if (!primary) return
  mergePending.value = true
  errorMessage.value = ''
  groupingError.value = ''
  try {
    await api.adminCreateLocalMovieGroup({
      members: selectedSourceList.value.map(
        ({ source_provider, source_movie_id }) => ({
          source_provider,
          source_movie_id,
        }),
      ),
      primary: {
        source_provider: primary.source_provider,
        source_movie_id: primary.source_movie_id,
      },
    })
    clearMergeSelection()
    await refreshResources()
  } catch (error) {
    await handleMutationError(error)
    groupingError.value = errorMessage.value
  } finally {
    mergePending.value = false
  }
}

async function addSelectedSourcesToGroup(group: AdminLocalMovieGroup) {
  const outcome = await addSourcesToGroup(selectedSourceList.value, group)
  if (outcome === 'added') clearMergeSelection()
  else if (outcome === 'failed') groupingError.value = errorMessage.value
}

async function addSourcesToGroup(
  sources: readonly AdminPendingMatch[],
  group: AdminLocalMovieGroup,
): Promise<'added' | 'failed' | 'skipped'> {
  if (
    !sources.length ||
    anyMutation.value ||
    groupCatalogPending.value ||
    groupCatalogError.value ||
    !groupCatalog.value.some(
      (item) => item.local_movie_id === group.local_movie_id,
    )
  )
    return 'skipped'
  addMembersPending.value = group.local_movie_id
  errorMessage.value = ''
  groupingError.value = ''
  try {
    await api.adminAddLocalMovieMembers(group.local_movie_id, {
      members: sources.map(({ source_provider, source_movie_id }) => ({
        source_provider,
        source_movie_id,
      })),
    })
    for (const source of sources) removeMergeSelection(source)
    await refreshResources()
    return 'added'
  } catch (error) {
    if (getApiErrorStatus(error) === 404) {
      errorMessage.value =
        'Ce regroupement n’existe plus. Les listes ont été actualisées.'
      await refreshResources()
    } else {
      await handleMutationError(error)
    }
    return 'failed'
  } finally {
    addMembersPending.value = ''
  }
}

function selectMissedGrouping(
  suggestion: MissedLocalGrouping<AdminPendingMatch>,
  event?: Event,
) {
  if (anyMutation.value || missedGroupingsRefreshing.value) return
  selectedSources.value = Object.fromEntries(
    suggestion.members.map(({ source }) => [sourceKey(source), source]),
  )
  primarySourceKey.value = ''
  groupingError.value = ''
  if (event?.currentTarget instanceof HTMLElement)
    selectionTrigger = event.currentTarget
  selectionSidebarOpen.value = true
  nextTick(() => selectionSidebarClose.value?.focus({ preventScroll: true }))
}

async function addMissedGroupingToGroup(
  suggestion: MissedLocalGrouping<AdminPendingMatch>,
) {
  if (!suggestion.group || missedGroupingsRefreshing.value) return
  await addSourcesToGroup(
    suggestion.members.map(({ source }) => source),
    suggestion.group,
  )
}

async function unmerge(group: AdminLocalMovieGroup) {
  if (anyMutation.value) return
  unmergePending.value = group.local_movie_id
  errorMessage.value = ''
  try {
    await api.adminUnmergeLocalMovie(group.local_movie_id)
    await refreshResources()
  } catch (error) {
    if (getApiErrorStatus(error) === 404) {
      errorMessage.value =
        'Ce regroupement avait déjà été supprimé. Les listes ont été actualisées.'
      await refreshResources()
    } else {
      await handleMutationError(error)
    }
  } finally {
    unmergePending.value = ''
    unmergeConfirmation.value = ''
  }
}

function clearMatchedSearchTimer() {
  if (matchedSearchTimer !== undefined) {
    clearTimeout(matchedSearchTimer)
    matchedSearchTimer = undefined
  }
}

function updateMatchedSearch() {
  clearMatchedSearchTimer()
  matchedSearchTimer = setTimeout(() => {
    matchedSearchTimer = undefined
    const search = adminTMDBMatchedSearch(matchedSearchInput.value)
    if (search === matchedSearch.value) return
    void router.replace({
      query: adminQuery(
        page.value,
        rejectedPage.value,
        1,
        groupsPage.value,
        activeTab.value,
        search,
      ),
    })
  }, ADMIN_TMDB_MATCH_SEARCH_DEBOUNCE_MS)
}

function changePage(nextOffset: number) {
  if (
    pending.value ||
    anyMutation.value ||
    nextOffset < 0 ||
    nextOffset === offset.value
  )
    return
  scrollAfterLoad = true
  router.push({ query: adminQuery(Math.floor(nextOffset / PAGE_SIZE) + 1) })
}

function toggleNonFilmOnly() {
  if (pending.value || anyMutation.value) return
  router.push({
    query: adminQuery(
      1,
      rejectedPage.value,
      matchedPage.value,
      groupsPage.value,
      activeTab.value,
      matchedSearch.value,
      !nonFilmOnly.value,
    ),
  })
}

function changeRejectedPage(nextOffset: number) {
  if (
    rejectedPending.value ||
    anyMutation.value ||
    nextOffset < 0 ||
    nextOffset === rejectedOffset.value
  )
    return
  scrollRejectedAfterLoad = true
  router.push({
    query: adminQuery(page.value, Math.floor(nextOffset / PAGE_SIZE) + 1),
  })
}

function changeMatchedPage(nextOffset: number) {
  if (
    matchedPending.value ||
    anyMutation.value ||
    nextOffset < 0 ||
    nextOffset === matchedOffset.value
  )
    return
  scrollMatchedAfterLoad = true
  router.push({
    query: adminQuery(
      page.value,
      rejectedPage.value,
      Math.floor(nextOffset / PAGE_SIZE) + 1,
    ),
  })
}

function changeGroupsPage(nextOffset: number) {
  if (
    groupsPending.value ||
    anyMutation.value ||
    nextOffset < 0 ||
    nextOffset === groupsOffset.value
  )
    return
  router.push({
    query: adminQuery(
      page.value,
      rejectedPage.value,
      matchedPage.value,
      Math.floor(nextOffset / PAGE_SIZE) + 1,
    ),
  })
}

function selectTab(tab: AdminTMDBMatchesTab) {
  if (tab === activeTab.value) return
  router.push({
    query: adminQuery(
      page.value,
      rejectedPage.value,
      matchedPage.value,
      groupsPage.value,
      tab,
    ),
  })
}

function selectAdjacentTab(event: KeyboardEvent, index: number) {
  let nextIndex: number | undefined
  if (event.key === 'ArrowRight') nextIndex = (index + 1) % MATCH_TABS.length
  else if (event.key === 'ArrowLeft')
    nextIndex = (index - 1 + MATCH_TABS.length) % MATCH_TABS.length
  else if (event.key === 'Home') nextIndex = 0
  else if (event.key === 'End') nextIndex = MATCH_TABS.length - 1
  if (nextIndex === undefined) return
  const tab = MATCH_TABS[nextIndex]
  if (!tab) return
  event.preventDefault()
  selectTab(tab.value)
  const currentTarget = event.currentTarget
  if (!(currentTarget instanceof HTMLElement)) return
  const tabs =
    currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>(
      '[role="tab"]',
    )
  nextTick(() => tabs?.[nextIndex]?.focus())
}

function candidateRuntime(candidate: AdminTMDBCandidate): string {
  return formatRuntime(candidate.runtime_minutes ?? 0)
}

function candidateScore(candidate: AdminTMDBCandidate): string {
  return candidate.score !== undefined
    ? `${Math.round(candidate.score * 100)} %`
    : 'Non renseigné'
}

function providerLabel(provider: Provider): string {
  const labels = {
    ugc: 'UGC',
    kinepolis: 'Kinepolis',
    pathe: 'Pathé',
    cgr: 'CGR',
    megarama: 'Megarama',
    cineville: 'Cinéville',
    mk2: 'MK2',
    cinewest: 'Cinewest',
    grandecran: 'Grand Ecran',
    noecinemas: 'Noé Cinémas',
    veo: 'Véo Cinémas',
    majestic: 'Majestic Cinémas',
    cineode: 'Cinéode',
    cinemovida: 'Ciné-Movida',
    ocine: 'Ociné',
    ticketingcine: 'TicketingCiné',
    scare: 'SCARE',
    webedia: 'Webedia',
    cotecine: 'Cotecine',
    cinedigital: 'Ciné Digital',
    notrebilletterie: 'Notre-Billetterie',
    cinemasites: 'Sites de cinémas',
    arinasoft: 'ArinaSoft',
  } satisfies Record<Provider, string>
  return labels[provider]
}

watch(
  () => route.query,
  () => {
    if (isMounted) applyRoute()
  },
)
onMounted(() => {
  isMounted = true
  void applyRoute()
  void refreshGroupCatalog()
  void loadTMDBMetadataRefreshStatus()
  void loadTMDBRerunStatus()
  window.addEventListener('keydown', handleSelectionEscape)
})
onBeforeUnmount(() => {
  isMounted = false
  groupCatalogRequestId += 1
  rejectedCatalogRequestId += 1
  window.removeEventListener('keydown', handleSelectionEscape)
  clearMatchedSearchTimer()
  clearMetadataRefreshPolling()
  clearRerunPolling()
})
useHead({ title: 'Identités des films - MesSeances' })
</script>

<template>
  <main class="mx-auto max-w-[1800px] px-4 py-8 sm:px-6 sm:py-10 lg:px-8">
    <div
      class="flex flex-col gap-4 border-b-2 border-ink pb-6 sm:flex-row sm:items-center sm:justify-between"
    >
      <div>
        <NuxtLink
          to="/admin"
          class="mb-2 inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold text-ink underline underline-offset-4 hover:text-primary"
        >
          <ArrowLeft :size="16" aria-hidden="true" />
          Administration
        </NuxtLink>
        <h1 class="editorial-title">Identités des films</h1>
      </div>
    </div>

    <div
      v-if="errorMessage"
      class="editorial-alert mt-6 flex items-start gap-3 p-4"
      role="alert"
    >
      <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
      <p class="flex-1">{{ errorMessage }}</p>
      <button
        type="button"
        class="font-semibold underline underline-offset-2"
        :disabled="anyMutation"
        @click="errorMessage = ''"
      >
        Fermer
      </button>
    </div>

    <section
      class="mt-7 border-b-2 border-ink pb-7"
      aria-labelledby="tmdb-metadata-title"
    >
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 id="tmdb-metadata-title" class="editorial-heading">
          Métadonnées TMDB associées
        </h2>
        <button
          type="button"
          class="editorial-button"
          :disabled="pending || anyMutation || metadataRefreshStatusPending"
          @click="refreshTMDBMetadata"
        >
          <LoaderCircle
            v-if="metadataRefreshLoading"
            :size="17"
            class="animate-spin"
            aria-hidden="true"
          />
          <RefreshCw v-else :size="17" aria-hidden="true" />
          {{
            metadataRefreshLoading ? 'Actualisation en cours…' : 'Actualiser toutes les métadonnées TMDB'
          }}
        </button>
      </div>

      <p class="sr-only" role="status" aria-live="polite">
        {{
          metadataRefreshLoading ? 'Actualisation des métadonnées TMDB en cours pour tous les films associés.' : ''
        }}
      </p>
      <div
        v-if="metadataRefreshError"
        class="editorial-alert mt-4 flex items-start gap-3 p-4"
        role="alert"
      >
        <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
        <p class="flex-1">{{ metadataRefreshError }}</p>
        <button
          type="button"
          class="font-semibold underline underline-offset-2"
          :disabled="anyMutation"
          @click="metadataRefreshError = ''"
        >
          Fermer
        </button>
      </div>
      <div
        v-if="metadataRefreshSummary"
        class="mt-4 border-l-4 p-4 text-sm text-ink"
        :class="metadataRefreshSummary.failed > 0 ? 'border-primary bg-primary-soft' : 'border-ink bg-highlight/30'"
        role="status"
        aria-live="polite"
      >
        <p class="font-semibold">
          {{
            metadataRefreshSummary.failed > 0 ? 'Actualisation terminée avec des erreurs.' : 'Actualisation terminée.'
          }}
        </p>
        <p class="mt-1">
          {{ metadataRefreshSummary.processed }} traité(s),
          {{ metadataRefreshSummary.updated }} mis à jour,
          {{ metadataRefreshSummary.unchanged }} inchangé(s),
          {{ metadataRefreshSummary.failed }} en erreur.
        </p>
      </div>
    </section>

    <div class="mt-7">
      <div
        id="tmdb-match-tabs"
        class="flex gap-2 overflow-x-auto border-b-2 border-ink"
        role="tablist"
        aria-label="État des correspondances TMDB"
      >
        <button
          v-for="(tab, index) in MATCH_TABS"
          :id="`tmdb-matches-tab-${tab.value}`"
          :key="tab.value"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab.value"
          aria-controls="tmdb-matches-panel"
          :tabindex="activeTab === tab.value ? 0 : -1"
          class="min-h-11 shrink-0 border-2 border-b-0 border-ink px-4 py-3 font-mono text-xs font-bold transition-colors"
          :class="activeTab === tab.value ? 'bg-ink text-white' : 'bg-surface text-ink hover:bg-highlight'"
          @click="selectTab(tab.value)"
          @keydown="selectAdjacentTab($event, index)"
        >
          {{ tab.label }}
        </button>
      </div>

      <section
        id="tmdb-matches-panel"
        class="pt-6"
        role="tabpanel"
        tabindex="0"
        :aria-labelledby="`tmdb-matches-tab-${activeTab}`"
      >
        <template v-if="activeTab !== 'groups'">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <h2 class="editorial-heading">
              {{ activeMatchSection.title }}
            </h2>
            <div class="flex flex-wrap items-center gap-3">
              <button
                v-if="activeTab === 'unresolved'"
                type="button"
                :class="nonFilmOnly ? 'editorial-button' : 'editorial-button-outline'"
                :aria-pressed="nonFilmOnly"
                title="Conférences, spectacles, activités et projections spéciales, à regrouper entre elles"
                :disabled="pending || anyMutation"
                @click="toggleNonFilmOnly"
              >
                Séances hors films
              </button>
              <button
                v-if="activeTab === 'unresolved' && !nonFilmOnly"
                type="button"
                class="editorial-button"
                :disabled="pending || anyMutation"
                @click="rerunTMDBMatches"
              >
                <LoaderCircle
                  v-if="rerunLoading"
                  :size="17"
                  class="animate-spin"
                  aria-hidden="true"
                />
                <RefreshCw v-else :size="17" aria-hidden="true" />
                {{
                  rerunLoading ? 'Relance en cours…' : 'Relancer les films non résolus'
                }}
              </button>
              <button
                v-if="activeTab === 'rejected'"
                type="button"
                :class="missedGroupingsOpen ? 'editorial-button' : 'editorial-button-outline'"
                :aria-pressed="missedGroupingsOpen"
                aria-controls="missed-groupings"
                @click="toggleMissedGroupings"
              >
                <GitMerge :size="17" aria-hidden="true" />
                Regroupements locaux manqués
              </button>
              <button
                type="button"
                class="inline-flex items-center gap-2 text-sm font-semibold text-accent disabled:opacity-50"
                :disabled="activeMatchSection.pending || anyMutation"
                @click="activeMatchSection.load()"
              >
                <RefreshCw
                  :size="16"
                  :class="activeMatchSection.pending ? 'animate-spin' : ''"
                  aria-hidden="true"
                />
                Actualiser
              </button>
            </div>
          </div>

          <label
            v-if="activeTab === 'matched'"
            for="matched-search"
            class="mt-4 block max-w-xl text-sm font-semibold text-ink"
          >
            Rechercher un film associé
            <input
              id="matched-search"
              v-model="matchedSearchInput"
              class="editorial-field mt-1.5"
              type="search"
              maxlength="1024"
              autocomplete="off"
              @input="updateMatchedSearch"
            >
          </label>

          <template v-if="activeTab === 'unresolved'">
            <p class="sr-only" role="status" aria-live="polite">
              {{
                rerunLoading ? 'Relance TMDB en cours pour tous les films non résolus.' : ''
              }}
            </p>
            <div
              v-if="rerunError"
              class="editorial-alert mt-4 flex items-start gap-3 p-4"
              role="alert"
            >
              <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
              <p class="flex-1">{{ rerunError }}</p>
              <button
                type="button"
                class="font-semibold underline underline-offset-2"
                :disabled="anyMutation"
                @click="rerunError = ''"
              >
                Fermer
              </button>
            </div>
            <div
              v-if="rerunSummary"
              class="mt-4 border-l-4 p-4 text-sm text-ink"
              :class="rerunSummary.failed > 0 ? 'border-primary bg-primary-soft' : 'border-ink bg-highlight/30'"
              role="status"
              aria-live="polite"
            >
              <p class="font-semibold">
                {{
                  rerunSummary.failed > 0 ? 'Relance terminée avec des erreurs.' : 'Relance terminée.'
                }}
              </p>
              <p class="mt-1">
                {{ rerunSummary.processed }} traité(s),
                {{ rerunSummary.matched }} associé(s),
                {{ rerunSummary.review_required }} à vérifier,
                {{ rerunSummary.unmatched }} sans correspondance,
                {{ rerunSummary.reused }} réutilisé(s),
                {{ rerunSummary.failed }} en erreur.
              </p>
            </div>
          </template>

          <div
            v-if="selectedSourceList.length && !selectionSidebarOpen"
            class="sticky top-2 z-20 mt-4 flex items-center justify-between gap-3 border-2 border-ink bg-surface p-3 shadow-[3px_3px_0_#27272a]"
          >
            <span class="text-sm font-semibold"
              >{{ selectedSourceList.length }}
              film(s) sélectionné(s)</span
            >
            <button
              ref="selectionReopen"
              type="button"
              class="editorial-button-outline"
              aria-controls="local-group-selection-sidebar"
              :aria-expanded="selectionSidebarOpen"
              @click="reopenSelectionSidebar"
            >
              Voir les regroupements
            </button>
          </div>

          <section
            v-if="showMissedGroupings"
            id="missed-groupings"
            class="mt-4"
            aria-labelledby="missed-groupings-title"
            :aria-busy="rejectedCatalogPending || groupCatalogPending"
          >
            <div
              class="flex flex-wrap items-end justify-between gap-4 border-2 border-ink bg-highlight/30 p-4"
            >
              <div class="min-w-0 max-w-3xl">
                <h3
                  id="missed-groupings-title"
                  class="font-mono text-xs font-bold text-ink"
                >
                  Regroupements locaux possibles manqués
                </h3>
                <p class="mt-1 text-sm text-ink">
                  Films Non-TMDB et séances hors films (conférences, spectacles,
                  activités) non regroupés dont les titres se ressemblent, ou
                  ressemblent à un regroupement existant. Vérifiez chaque
                  suggestion avant de l’appliquer.
                </p>
              </div>
              <div class="flex flex-wrap items-end gap-3">
                <label
                  for="missed-grouping-threshold"
                  class="text-sm font-semibold text-ink"
                >
                  Similarité minimale
                  <select
                    id="missed-grouping-threshold"
                    v-model.number="missedGroupingThreshold"
                    class="editorial-field mt-1.5 w-28"
                  >
                    <option
                      v-for="threshold in MISSED_LOCAL_GROUPING_THRESHOLDS"
                      :key="threshold"
                      :value="threshold"
                    >
                      {{ Math.round(threshold * 100) }} %
                    </option>
                  </select>
                </label>
                <button
                  type="button"
                  class="inline-flex min-h-11 items-center gap-2 text-sm font-semibold text-accent disabled:opacity-50"
                  :disabled="rejectedCatalogPending || groupCatalogPending || anyMutation"
                  @click="refreshMissedGroupings"
                >
                  <RefreshCw
                    :size="16"
                    :class="rejectedCatalogPending || groupCatalogPending ? 'animate-spin' : ''"
                    aria-hidden="true"
                  />
                  Actualiser
                </button>
              </div>
            </div>

            <div
              v-if="rejectedCatalogError || groupCatalogError"
              class="editorial-alert mt-4 flex items-start gap-3 p-4"
              role="alert"
            >
              <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
              <div>
                <p class="font-semibold">
                  Analyse des regroupements incomplète.
                </p>
                <p class="mt-1">
                  {{ rejectedCatalogError || groupCatalogError }}
                </p>
                <button
                  type="button"
                  class="mt-2 font-semibold underline"
                  :disabled="anyMutation"
                  @click="refreshMissedGroupings"
                >
                  Réessayer
                </button>
              </div>
            </div>
            <EditorialStatePanel
              v-else-if="(missedGroupingsRefreshing || !rejectedCatalogLoaded) && !missedGroupings.length"
              class="mt-4"
              semantic="status"
              live="polite"
              size="compact"
              shadow="small"
            >
              <LoaderCircle
                :size="28"
                class="animate-spin text-accent"
                aria-hidden="true"
              />
              <p>
                Analyse des films sans fiche TMDB…
                {{ rejectedCatalogLoadedCount }} film(s) et
                {{ groupCatalogLoadedCount }} regroupement(s) chargé(s).
              </p>
            </EditorialStatePanel>
            <EditorialStatePanel
              v-else-if="!missedGroupings.length"
              class="mt-4"
              size="compact"
              shadow="small"
            >
              <Check :size="30" class="text-accent" aria-hidden="true" />
              <p>
                Aucun regroupement manqué parmi
                {{ rejectedCatalog.length }} film(s) sans fiche TMDB à
                {{ Math.round(missedGroupingThreshold * 100) }} % de similarité.
              </p>
            </EditorialStatePanel>
            <template v-else>
              <p class="mt-4 text-sm text-muted" role="status">
                <template v-if="missedGroupingsRefreshing">
                  Actualisation des suggestions…
                </template>
                <template v-else>
                  {{ missedGroupings.length }}
                  suggestion(s) parmi
                  {{ rejectedCatalog.length }}
                  film(s) sans fiche TMDB, de la plus à la moins probable.
                </template>
              </p>
              <ul
                class="mt-3 grid grid-cols-1 gap-4 lg:grid-cols-2"
                aria-label="Regroupements locaux possibles manqués"
              >
                <li
                  v-for="suggestion in missedGroupings"
                  :key="suggestion.key"
                  class="flex min-w-0 flex-col border-2 border-ink bg-surface p-4 shadow-[4px_4px_0_#27272a] sm:p-5"
                >
                  <div
                    class="flex items-start justify-between gap-3 border-b-2 border-ink pb-3"
                  >
                    <div class="min-w-0">
                      <p class="font-mono text-xs font-bold text-ink">
                        {{
                          suggestion.group ? 'Regroupement existant' : 'Nouveau regroupement'
                        }}
                      </p>
                      <h4
                        class="mt-1 text-sm font-semibold leading-snug text-ink wrap-anywhere"
                      >
                        {{
                          suggestion.groupTitle ?? suggestion.members[0]?.source.source_title
                        }}
                      </h4>
                      <p
                        v-if="suggestion.group"
                        class="mt-0.5 break-all text-xs text-muted"
                      >
                        {{ suggestion.group.local_movie_id }} ·
                        {{ suggestion.group.members.length }} membre(s)
                      </p>
                    </div>
                    <span
                      class="shrink-0 border-2 border-ink bg-highlight px-2 py-0.5 font-mono text-xs font-bold text-ink"
                      >{{ Math.round(suggestion.score * 100) }}
                      %</span
                    >
                  </div>

                  <p class="mt-3 font-mono text-xs font-bold text-ink">
                    {{
                      suggestion.group ? 'Films à ajouter' : 'Films à regrouper'
                    }}
                  </p>
                  <ul
                    class="mt-1 divide-y divide-ink/30"
                    :aria-label="`Films de la suggestion ${suggestion.groupTitle ?? suggestion.members[0]?.source.source_title}`"
                  >
                    <li
                      v-for="{ source, similarity } in suggestion.members"
                      :key="sourceKey(source)"
                      class="flex min-w-0 items-center gap-3 py-2"
                    >
                      <div
                        class="aspect-[2/3] w-10 shrink-0 overflow-hidden border border-ink bg-canvas"
                      >
                        <PosterImage
                          :src="source.source_poster_url"
                          :alt="`Affiche ${providerLabel(source.source_provider)} de ${source.source_title}`"
                          sizes="40px"
                          :reset-key="matchesPosterVersion"
                          class="h-full w-full"
                          image-class="h-full w-full object-cover"
                          fallback-variant="icon-only"
                          fallback-class="text-muted"
                          :fallback-icon-size="15"
                          :fallback-text="null"
                        />
                      </div>
                      <div class="min-w-0 flex-1 text-xs leading-tight">
                        <p class="font-semibold text-ink wrap-anywhere">
                          {{ source.source_title }}
                        </p>
                        <p class="mt-0.5 text-muted wrap-anywhere">
                          <BrandedText
                            :text="providerLabel(source.source_provider)"
                          />
                          · {{ source.source_movie_id }} ·
                          {{ formatRuntime(source.source_runtime_minutes) }}
                        </p>
                        <a
                          v-if="source.source_detail_url"
                          :href="source.source_detail_url"
                          target="_blank"
                          rel="noopener noreferrer"
                          class="mt-1 inline-flex items-center gap-1 font-semibold text-accent hover:underline"
                          :aria-label="`Voir ${source.source_title} sur ${providerLabel(source.source_provider)}, ouverture dans un nouvel onglet`"
                          ><BrandedText
                            :text="`Voir sur ${providerLabel(source.source_provider)}`"
                            decorative
                          /><ExternalLink :size="12" aria-hidden="true" /></a
                        >
                      </div>
                      <span class="shrink-0 text-xs text-muted"
                        >{{ Math.round(similarity * 100) }}
                        %</span
                      >
                    </li>
                  </ul>

                  <div
                    v-if="suggestion.group"
                    class="mt-2 border-t border-ink/30 pt-2"
                  >
                    <p class="font-mono text-xs font-bold text-ink">
                      Déjà dans le regroupement
                    </p>
                    <ul class="mt-1 space-y-0.5 text-xs text-muted">
                      <li
                        v-for="member in suggestion.group.members"
                        :key="sourceKey(member)"
                        class="wrap-anywhere"
                      >
                        <span class="font-semibold text-ink">{{
                          providerLabel(member.source_provider)
                        }}</span>
                        : {{ member.source_title ?? member.source_movie_id
                        }}<span v-if="member.source_runtime_minutes">
                          ·
                          {{
                            formatRuntime(member.source_runtime_minutes)
                          }}</span
                        ><span v-if="!member.available"> (indisponible)</span>
                      </li>
                    </ul>
                  </div>

                  <p
                    v-if="suggestion.runtimeGap !== null && suggestion.runtimeGap > MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES"
                    class="mt-3 flex items-start gap-2 text-xs font-semibold text-primary"
                  >
                    <AlertTriangle
                      :size="15"
                      class="shrink-0"
                      aria-hidden="true"
                    />
                    Écart de durée de
                    {{ formatRuntime(suggestion.runtimeGap) }} entre les films à
                    regrouper.
                  </p>

                  <div
                    class="mt-auto flex flex-wrap items-center gap-2 border-t border-ink/30 pt-4"
                  >
                    <button
                      v-if="suggestion.group"
                      type="button"
                      class="editorial-button"
                      :disabled="anyMutation || missedGroupingsRefreshing"
                      :aria-label="`Ajouter ${suggestion.members.length} film(s) à ${suggestion.groupTitle} (${suggestion.group.local_movie_id})`"
                      @click="addMissedGroupingToGroup(suggestion)"
                    >
                      <LoaderCircle
                        v-if="addMembersPending === suggestion.group.local_movie_id"
                        :size="17"
                        class="animate-spin"
                        aria-hidden="true"
                      />
                      <Layers3 v-else :size="17" aria-hidden="true" />
                      Ajouter au regroupement
                    </button>
                    <button
                      type="button"
                      :class="suggestion.group ? 'editorial-button-outline' : 'editorial-button'"
                      :disabled="anyMutation || missedGroupingsRefreshing"
                      aria-controls="local-group-selection-sidebar"
                      @click="selectMissedGrouping(suggestion, $event)"
                    >
                      <GitMerge :size="17" aria-hidden="true" />
                      {{
                        suggestion.group ? 'Ajuster la sélection' : 'Sélectionner pour regrouper'
                      }}
                    </button>
                  </div>
                </li>
              </ul>
            </template>
          </section>

          <template v-else>
            <div
              v-if="activeMatchSection.error"
              class="editorial-alert mt-4 flex items-start gap-3 p-4"
              role="alert"
            >
              <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
              <div>
                <p>{{ activeMatchSection.error }}</p>
                <button
                  type="button"
                  class="mt-2 font-semibold underline"
                  @click="activeMatchSection.load()"
                >
                  Réessayer
                </button>
              </div>
            </div>
            <EditorialStatePanel
              v-else-if="activeMatchSection.pending"
              class="mt-4"
              semantic="status"
              live="polite"
              size="compact"
              shadow="small"
            >
              <AdminSkeletonRows
                label="Chargement des films…"
                row-class="h-24"
              />
            </EditorialStatePanel>
            <template v-else-if="activeMatchSection.result">
              <EditorialStatePanel
                v-if="!activeMatchSection.items.length"
                class="mt-4"
                size="compact"
                shadow="small"
              >
                <Check :size="30" class="text-accent" aria-hidden="true" />
                <p>
                  {{
                    activeTab === 'matched' && matchedSearch ? 'Aucun film associé ne correspond à cette recherche.' : 'Aucun film à traiter.'
                  }}
                </p>
              </EditorialStatePanel>
              <ul
                v-else
                class="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-2"
                :aria-label="activeMatchSection.title"
              >
                <li
                  v-for="match in activeMatchSection.items"
                  :key="sourceKey(match)"
                  class="min-w-0 border-2 border-ink bg-surface p-4 shadow-[4px_4px_0_#27272a] sm:p-5"
                  :class="match.status === 'rejected' ? '' : 'lg:col-span-2'"
                >
                  <div
                    class="mb-4 flex flex-wrap items-center justify-between gap-3 border-b-2 border-ink pb-3"
                  >
                    <label
                      v-if="match.status !== 'matched'"
                      class="flex min-h-11 cursor-pointer items-center gap-2 text-sm font-semibold text-ink"
                      :for="`merge-${domKey(match)}`"
                    >
                      <input
                        :id="`merge-${domKey(match)}`"
                        type="checkbox"
                        class="size-4 accent-ink"
                        :checked="Boolean(selectedSources[sourceKey(match)])"
                        :disabled="anyMutation"
                        @change="toggleMergeSelection(match, $event)"
                      >
                      Sélectionner pour un regroupement local
                    </label>
                    <button
                      v-if="selectedSources[sourceKey(match)] && !selectionSidebarOpen"
                      type="button"
                      class="min-h-11 text-sm font-semibold text-accent underline underline-offset-2"
                      aria-controls="local-group-selection-sidebar"
                      :aria-expanded="selectionSidebarOpen"
                      @click="reopenSelectionSidebar"
                    >
                      Voir les regroupements
                    </button>
                    <span
                      class="border-2 border-ink px-2 py-0.5 font-mono text-xs font-bold text-ink"
                      :class="match.status === 'review_required' || match.status === 'matched' ? 'bg-highlight' : 'bg-canvas'"
                      >{{
                        adminPendingMatchStatusLabel(match)
                      }}</span
                    >
                  </div>

                  <div
                    class="grid min-w-0 gap-5"
                    :class="match.status === 'rejected' ? '' : 'lg:grid-cols-[14rem_minmax(0,1fr)] lg:gap-6'"
                  >
                    <section
                      class="min-w-0"
                      :aria-labelledby="`source-title-${domKey(match)}`"
                    >
                      <p class="mb-2 font-mono text-xs font-bold text-ink">
                        <BrandedText
                          :text="`Source ${providerLabel(match.source_provider)}`"
                        />
                      </p>
                      <div class="flex min-w-0 gap-3">
                        <div
                          class="aspect-[2/3] w-20 shrink-0 overflow-hidden border-2 border-ink bg-canvas sm:w-24 lg:w-20"
                        >
                          <PosterImage
                            :src="match.source_poster_url"
                            :alt="`Affiche ${providerLabel(match.source_provider)} de ${match.source_title}`"
                            sizes="(min-width: 1024px) 80px, (min-width: 640px) 96px, 80px"
                            :reset-key="matchesPosterVersion"
                            class="h-full w-full"
                            image-class="h-full w-full object-cover"
                            fallback-class="gap-1 px-2 text-center text-[11px] font-medium leading-tight text-muted"
                            :fallback-icon-size="24"
                          />
                        </div>
                        <div class="min-w-0 flex-1">
                          <h3
                            :id="`source-title-${domKey(match)}`"
                            class="line-clamp-3 text-sm font-semibold leading-snug text-ink"
                          >
                            {{ match.source_title }}
                          </h3>
                          <dl class="mt-2 space-y-1 text-xs text-muted">
                            <div>
                              <dt class="sr-only">Durée source</dt>
                              <dd>
                                {{
                                  formatRuntime(match.source_runtime_minutes)
                                }}
                              </dd>
                            </div>
                            <div class="break-all">
                              <dt class="inline">
                                <BrandedText
                                  :text="`ID ${providerLabel(match.source_provider)} :`"
                                />
                              </dt>
                              <dd class="inline">
                                {{ match.source_movie_id }}
                              </dd>
                            </div>
                          </dl>
                          <div class="mt-3 flex flex-col items-start gap-2">
                            <a
                              v-if="match.source_detail_url"
                              :href="match.source_detail_url"
                              target="_blank"
                              rel="noopener noreferrer"
                              class="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline"
                              :aria-label="`Voir sur ${providerLabel(match.source_provider)}, ouverture dans un nouvel onglet`"
                              ><BrandedText
                                :text="`Voir sur ${providerLabel(match.source_provider)}`"
                                decorative
                              /><ExternalLink
                                :size="13"
                                aria-hidden="true"
                              /></a
                            >
                            <a
                              v-if="adminTMDBSearchURL(match.source_title)"
                              :href="adminTMDBSearchURL(match.source_title)"
                              target="_blank"
                              rel="noopener noreferrer"
                              class="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline"
                              aria-label="TMDB, ouverture dans un nouvel onglet"
                              >TMDB
                              <ExternalLink
                                :size="13"
                                class="shrink-0"
                                aria-hidden="true"
                              /></a
                            >
                          </div>
                        </div>
                      </div>
                    </section>

                    <section
                      v-if="match.status === 'matched' && match.current_match"
                      class="min-w-0"
                      :aria-labelledby="`current-tmdb-title-${domKey(match)}`"
                    >
                      <p class="mb-2 font-mono text-xs font-bold text-ink">
                        TMDB actuel
                      </p>
                      <div class="flex min-w-0 gap-3">
                        <div
                          class="aspect-[2/3] w-20 shrink-0 overflow-hidden border-2 border-ink bg-canvas sm:w-24"
                        >
                          <PosterImage
                            :src="match.current_match.poster_url"
                            :alt="`Affiche TMDB de ${match.current_match.title}`"
                            sizes="(min-width: 640px) 96px, 80px"
                            :reset-key="matchesPosterVersion"
                            class="h-full w-full"
                            image-class="h-full w-full object-cover"
                            fallback-class="gap-1 px-2 text-center text-[11px] font-medium leading-tight text-muted"
                            :fallback-icon-size="24"
                          />
                        </div>
                        <div class="min-w-0 flex-1">
                          <h3
                            :id="`current-tmdb-title-${domKey(match)}`"
                            class="line-clamp-2 text-sm font-semibold leading-snug text-ink"
                          >
                            {{ match.current_match.title }}
                          </h3>
                          <p
                            class="mt-1 line-clamp-2 text-xs leading-snug text-muted"
                          >
                            Titre original :
                            {{
                              match.current_match.original_title || 'non renseigné'
                            }}
                          </p>
                          <dl class="mt-2 space-y-1 text-xs text-muted">
                            <div>
                              <dt class="inline">ID TMDB :</dt>
                              <dd class="inline">
                                {{ match.current_match.id }}
                              </dd>
                            </div>
                            <div>
                              <dt class="sr-only">Durée TMDB</dt>
                              <dd>
                                {{ candidateRuntime(match.current_match) }}
                              </dd>
                            </div>
                            <div>
                              <dt class="inline">Score :</dt>
                              <dd class="inline">
                                {{ candidateScore(match.current_match) }}
                              </dd>
                            </div>
                          </dl>
                          <a
                            v-if="match.current_match.detail_url"
                            :href="match.current_match.detail_url"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline"
                            >Voir sur TMDB
                            <ExternalLink :size="13" aria-hidden="true" /></a
                          >
                        </div>
                      </div>
                    </section>

                    <fieldset
                      v-else-if="match.status !== 'rejected'"
                      class="min-w-0"
                      :disabled="anyMutation"
                    >
                      <legend class="mb-2 font-mono text-xs font-bold text-ink">
                        Candidats TMDB
                      </legend>
                      <div
                        v-if="match.candidates.length"
                        class="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-5"
                      >
                        <div
                          v-for="candidate in match.candidates"
                          :key="candidate.id"
                          class="min-w-0 border-2 border-ink p-3 transition-colors focus-within:ring-2 focus-within:ring-ink focus-within:ring-offset-2"
                          :class="selectedCandidates[sourceKey(match)] === candidate.id ? 'bg-highlight/40' : 'bg-surface hover:bg-canvas'"
                        >
                          <label
                            :for="`candidate-${domKey(match)}-${candidate.id}`"
                            class="flex min-w-0 cursor-pointer items-start gap-2.5"
                          >
                            <input
                              :id="`candidate-${domKey(match)}-${candidate.id}`"
                              v-model="selectedCandidates[sourceKey(match)]"
                              type="radio"
                              :name="`candidate-${domKey(match)}`"
                              :value="candidate.id"
                              class="mt-1 shrink-0 accent-ink"
                            >
                            <span
                              class="aspect-[2/3] w-20 shrink-0 overflow-hidden border-2 border-ink bg-canvas sm:w-24 lg:w-20"
                            >
                              <PosterImage
                                :src="candidate.poster_url"
                                :alt="`Affiche TMDB de ${candidate.title}`"
                                sizes="(min-width: 1024px) 80px, (min-width: 640px) 96px, 80px"
                                :reset-key="matchesPosterVersion"
                                class="h-full w-full"
                                image-class="h-full w-full object-cover"
                                fallback-class="gap-1 px-2 text-center text-[11px] font-medium leading-tight text-muted"
                                :fallback-icon-size="24"
                              />
                            </span>
                            <span class="min-w-0 flex-1"
                              ><span
                                class="line-clamp-2 text-sm font-semibold leading-snug text-ink"
                                >{{
                                  candidate.title
                                }}</span
                              ><span
                                class="mt-1 line-clamp-2 text-xs leading-snug text-muted"
                                >Titre original :
                                {{
                                  candidate.original_title || 'non renseigné'
                                }}</span
                              ><span
                                class="mt-2 block space-y-1 text-xs text-muted"
                                ><span class="block"
                                  >ID TMDB : {{ candidate.id }}</span
                                ><span class="block">{{
                                  candidateRuntime(candidate)
                                }}</span><span class="block"
                                  >Score : {{ candidateScore(candidate) }}</span
                                ></span
                              ></span
                            >
                          </label>
                          <a
                            v-if="candidate.detail_url"
                            :href="candidate.detail_url"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="mt-2 inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline"
                            >Voir sur TMDB
                            <ExternalLink :size="13" aria-hidden="true" /></a
                          >
                        </div>
                      </div>
                      <p
                        v-else
                        class="border-l-4 border-ink bg-canvas p-4 text-sm text-ink"
                      >
                        Aucun candidat enregistré.
                      </p>
                    </fieldset>
                  </div>

                  <div
                    v-if="match.status !== 'rejected' && match.status !== 'matched'"
                    class="mt-4 grid gap-4 border-t border-ink/30 pt-4 xl:grid-cols-[auto_minmax(18rem,1fr)_auto] xl:items-end"
                  >
                    <button
                      type="button"
                      class="editorial-button"
                      :disabled="!selectedCandidates[sourceKey(match)] || anyMutation"
                      @click="approve(match)"
                    >
                      <LoaderCircle
                        v-if="activeMutation === sourceKey(match) && activeMutationKind === 'candidate'"
                        :size="17"
                        class="animate-spin"
                        aria-hidden="true"
                      /><Check v-else :size="17" aria-hidden="true" />Valider le
                      candidat
                    </button>
                    <form
                      class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-end"
                      @submit.prevent="assignManual(match)"
                    >
                      <div class="min-w-0 flex-1">
                        <label
                          :for="`manual-tmdb-${domKey(match)}`"
                          class="mb-1.5 block text-sm font-semibold text-ink"
                          >Identifiant TMDB</label
                        ><input
                          :id="`manual-tmdb-${domKey(match)}`"
                          v-model="manualTmdbIds[sourceKey(match)]"
                          class="editorial-field"
                          type="number"
                          min="1"
                          max="9007199254740991"
                          step="1"
                          inputmode="numeric"
                          :disabled="anyMutation"
                        >
                      </div>
                      <button
                        type="submit"
                        class="editorial-button shrink-0"
                        :disabled="manualTmdbId(match) === null || anyMutation"
                      >
                        <LoaderCircle
                          v-if="activeMutation === sourceKey(match) && activeMutationKind === 'manual'"
                          :size="17"
                          class="animate-spin"
                          aria-hidden="true"
                        /><Check v-else :size="17" aria-hidden="true" />Associer
                        cet identifiant TMDB
                      </button>
                    </form>
                    <div
                      v-if="rejectConfirmation === sourceKey(match)"
                      class="flex flex-col gap-2 sm:flex-row sm:items-center lg:justify-end"
                    >
                      <span class="text-sm font-semibold text-primary"
                        >Marquer ce film comme Non-TMDB ?</span
                      ><button
                        type="button"
                        class="editorial-button-danger"
                        :disabled="anyMutation"
                        @click="reject(match)"
                      >
                        Confirmer
                      </button><button
                        type="button"
                        class="editorial-button-outline"
                        :disabled="anyMutation"
                        @click="rejectConfirmation = ''"
                      >
                        Annuler
                      </button>
                    </div>
                    <div
                      v-else
                      class="flex flex-col gap-2 sm:flex-row sm:items-center xl:justify-self-end"
                    >
                      <NuxtLink
                        :to="{ path: '/admin/movies', query: { q: match.source_title } }"
                        class="editorial-button-outline"
                        title="Location, privatisation, jeu, atelier… : choisir le type de séance dans l’éditeur des films. La séance quitte alors cette file."
                      >
                        Pas un film…
                      </NuxtLink>
                      <button
                        type="button"
                        class="editorial-button-danger"
                        :disabled="anyMutation"
                        @click="rejectConfirmation = sourceKey(match)"
                      >
                        <X :size="16" aria-hidden="true" />
                        Aucun résultat TMDB
                      </button>
                    </div>
                  </div>

                  <div
                    v-else-if="match.status === 'matched' && match.current_match"
                    class="mt-4 border-t border-ink/30 pt-4"
                  >
                    <form
                      v-if="correctionConfirmation !== sourceKey(match)"
                      class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-end"
                      @submit.prevent="requestCorrection(match)"
                    >
                      <div class="min-w-0 flex-1">
                        <label
                          :for="`replacement-tmdb-${domKey(match)}`"
                          class="mb-1.5 block text-sm font-semibold text-ink"
                          >Nouvel identifiant TMDB</label
                        ><input
                          :id="`replacement-tmdb-${domKey(match)}`"
                          v-model="replacementTmdbIds[sourceKey(match)]"
                          class="editorial-field"
                          type="number"
                          min="1"
                          max="9007199254740991"
                          step="1"
                          inputmode="numeric"
                          :disabled="anyMutation"
                        >
                      </div>
                      <button
                        type="submit"
                        class="editorial-button shrink-0"
                        :disabled="replacementTmdbId(match) === null || !match.updated_at || anyMutation"
                      >
                        Remplacer l’identifiant TMDB
                      </button>
                    </form>
                    <div
                      v-else
                      class="flex flex-col gap-3 border-2 border-ink bg-highlight/30 p-3 sm:flex-row sm:items-center sm:justify-between"
                      role="group"
                      :aria-label="`Confirmer le remplacement TMDB pour ${match.source_title}`"
                    >
                      <p class="text-sm font-semibold text-ink">
                        Remplacer l’ID TMDB {{ match.current_match.id }} par
                        {{ replacementTmdbId(match) }} ?
                      </p>
                      <div class="flex flex-wrap gap-2">
                        <button
                          type="button"
                          class="editorial-button"
                          :disabled="anyMutation"
                          @click="correctMatch(match)"
                        >
                          <LoaderCircle
                            v-if="activeMutation === sourceKey(match) && activeMutationKind === 'correction'"
                            :size="17"
                            class="animate-spin"
                            aria-hidden="true"
                          /><Check
                            v-else
                            :size="17"
                            aria-hidden="true"
                          />Confirmer
                        </button>
                        <button
                          type="button"
                          class="editorial-button-outline"
                          :disabled="anyMutation"
                          @click="clearCorrection(match)"
                        >
                          Annuler
                        </button>
                      </div>
                    </div>
                    <div
                      v-if="unmatchConfirmation === sourceKey(match)"
                      class="mt-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-end"
                      role="group"
                      :aria-label="`Confirmer le passage en Non-TMDB pour ${match.source_title}`"
                    >
                      <span class="text-sm font-semibold text-primary"
                        >Détacher l’ID TMDB {{ match.current_match.id }} et
                        marquer ce film comme Non-TMDB ?</span
                      ><button
                        type="button"
                        class="editorial-button-danger"
                        :disabled="anyMutation"
                        @click="unmatchMatch(match)"
                      >
                        <LoaderCircle
                          v-if="activeMutation === sourceKey(match) && activeMutationKind === 'unmatch'"
                          :size="17"
                          class="animate-spin"
                          aria-hidden="true"
                        />Confirmer
                      </button><button
                        type="button"
                        class="editorial-button-outline"
                        :disabled="anyMutation"
                        @click="unmatchConfirmation = ''"
                      >
                        Annuler
                      </button>
                    </div>
                    <div v-else class="mt-3 flex justify-end">
                      <button
                        type="button"
                        class="editorial-button-danger"
                        :disabled="!match.updated_at || anyMutation"
                        title="Mauvaise fiche TMDB (autre production, homonyme) : la source garde sa propre page, à regrouper ensuite."
                        @click="unmatchConfirmation = sourceKey(match)"
                      >
                        <X :size="16" aria-hidden="true" />
                        Marquer Non-TMDB
                      </button>
                    </div>
                  </div>
                </li>
              </ul>
            </template>

            <nav
              v-if="!activeMatchSection.pending && !activeMatchSection.error && (activeMatchSection.offset > 0 || activeMatchSection.canGoNext)"
              class="mt-8 grid grid-cols-2 items-center justify-center gap-4 border-t-2 border-ink pt-6 sm:flex"
              :aria-label="`Pagination de ${activeMatchSection.title.toLocaleLowerCase('fr')}`"
            >
              <button
                type="button"
                class="editorial-button-outline"
                :disabled="activeMatchSection.offset === 0 || anyMutation"
                @click="activeMatchSection.changePage(activeMatchSection.offset - PAGE_SIZE)"
              >
                Précédent
              </button>
              <span
                class="order-first col-span-2 min-w-0 text-center text-sm wrap-anywhere text-muted sm:order-none"
                aria-live="polite"
                >Page {{ activeMatchSection.page }}</span
              >
              <button
                type="button"
                class="editorial-button-outline"
                :disabled="!activeMatchSection.canGoNext || anyMutation"
                @click="activeMatchSection.changePage(activeMatchSection.offset + PAGE_SIZE)"
              >
                Suivant
              </button>
            </nav>
          </template>
        </template>
        <section
          v-if="activeTab === 'groups'"
          aria-labelledby="local-groups-title"
        >
          <div class="flex flex-wrap items-center justify-between gap-3">
            <h2 id="local-groups-title" class="editorial-heading">
              Regroupements locaux
            </h2>
            <div class="flex flex-wrap items-center gap-3">
              <button
                type="button"
                :class="missedGroupMergesOpen ? 'editorial-button' : 'editorial-button-outline'"
                :aria-pressed="missedGroupMergesOpen"
                aria-controls="missed-group-merges"
                @click="missedGroupMergesOpen = !missedGroupMergesOpen"
              >
                <GitMerge :size="17" aria-hidden="true" />
                Fusions de regroupements manquées
              </button>
              <button
                type="button"
                class="inline-flex items-center gap-2 text-sm font-semibold text-accent disabled:opacity-50"
                :disabled="groupsPending || anyMutation"
                @click="refreshLocalGroups"
              >
                <RefreshCw
                  :size="16"
                  :class="groupsPending ? 'animate-spin' : ''"
                  aria-hidden="true"
                />
                Actualiser
              </button>
            </div>
          </div>

          <section
            v-if="selectedGroupList.length"
            id="group-merge-panel"
            class="sticky top-20 z-20 mt-4 scroll-mt-24 border-2 border-ink bg-surface p-4 shadow-[3px_3px_0_#27272a]"
            aria-labelledby="group-merge-title"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h3 id="group-merge-title" class="font-semibold text-ink">
                Fusion de regroupements ({{ selectedGroupList.length }})
              </h3>
              <button
                type="button"
                class="min-h-11 text-sm font-semibold text-muted underline underline-offset-2"
                :disabled="anyMutation"
                @click="clearGroupMergeSelection"
              >
                Effacer
              </button>
            </div>
            <fieldset class="mt-2" :disabled="anyMutation">
              <legend class="text-sm text-muted">
                Regroupement conservé : son identifiant et sa source principale
                sont gardés, les autres regroupements sont supprimés après
                transfert de leurs films.
              </legend>
              <ul class="mt-2 flex flex-wrap gap-2">
                <li
                  v-for="group in selectedGroupList"
                  :key="group.local_movie_id"
                  class="flex min-w-0 items-center border-2 border-ink"
                  :class="groupMergeTargetId === group.local_movie_id ? 'bg-highlight/40' : 'bg-canvas'"
                >
                  <label
                    class="flex min-h-11 min-w-0 cursor-pointer items-center gap-2 py-1 pr-1 pl-3 text-sm"
                  >
                    <input
                      v-model="groupMergeTargetId"
                      type="radio"
                      name="group-merge-target"
                      :value="group.local_movie_id"
                      class="shrink-0 accent-ink"
                      @change="groupMergeConfirmation = false"
                    >
                    <span class="min-w-0 wrap-anywhere"
                      ><span class="font-semibold">{{
                        localMovieGroupTitle(group)
                      }}</span>
                      <span class="text-xs text-muted">
                        · {{ group.local_movie_id }} ·
                        {{ group.members.length }}
                        film(s)</span
                      ></span
                    >
                  </label>
                  <button
                    type="button"
                    class="flex size-11 shrink-0 items-center justify-center text-ink hover:text-primary"
                    :aria-label="`Retirer ${group.local_movie_id} de la fusion`"
                    @click="toggleGroupMergeSelection(group)"
                  >
                    <X :size="18" aria-hidden="true" />
                  </button>
                </li>
              </ul>
            </fieldset>
            <div
              v-if="groupMergeError"
              class="editorial-alert mt-3 flex items-start gap-3 p-3"
              role="alert"
            >
              <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
              <p>{{ groupMergeError }}</p>
            </div>
            <div
              v-if="groupMergeConfirmation && canMergeGroups"
              class="mt-3 flex flex-col gap-3 border-2 border-primary bg-primary-soft p-3 sm:flex-row sm:items-center sm:justify-between"
              role="group"
              aria-label="Confirmer la fusion des regroupements"
            >
              <p class="text-sm font-semibold text-primary">
                Fusionner {{ selectedGroupList.length - 1 }} regroupement(s)
                dans
                {{ groupMergeTargetId }} ? Les regroupements absorbés seront
                supprimés.
              </p>
              <div class="flex flex-wrap gap-2">
                <button
                  type="button"
                  class="editorial-button-danger"
                  :disabled="anyMutation"
                  @click="mergeSelectedGroups"
                >
                  <LoaderCircle
                    v-if="groupMergePending"
                    :size="17"
                    class="animate-spin"
                    aria-hidden="true"
                  /><Check v-else :size="17" aria-hidden="true" />Confirmer
                </button>
                <button
                  type="button"
                  class="editorial-button-outline"
                  :disabled="anyMutation"
                  @click="groupMergeConfirmation = false"
                >
                  Annuler
                </button>
              </div>
            </div>
            <div v-else class="mt-3 flex flex-wrap items-center gap-3">
              <button
                type="button"
                class="editorial-button"
                :disabled="!canMergeGroups || anyMutation"
                @click="groupMergeConfirmation = true"
              >
                <Layers3 :size="17" aria-hidden="true" />
                Fusionner les regroupements
              </button>
              <p v-if="selectedGroupList.length < 2" class="text-sm text-muted">
                Sélectionnez au moins deux regroupements.
              </p>
              <p v-else-if="!groupMergeTargetId" class="text-sm text-muted">
                Choisissez le regroupement conservé.
              </p>
            </div>
          </section>

          <section
            v-if="missedGroupMergesOpen"
            id="missed-group-merges"
            class="mt-4"
            aria-labelledby="missed-group-merges-title"
            :aria-busy="groupCatalogPending"
          >
            <div
              class="flex flex-wrap items-end justify-between gap-4 border-2 border-ink bg-highlight/30 p-4"
            >
              <div class="min-w-0 max-w-3xl">
                <h3
                  id="missed-group-merges-title"
                  class="font-mono text-xs font-bold text-ink"
                >
                  Fusions de regroupements possibles manquées
                </h3>
                <p class="mt-1 text-sm text-ink">
                  Regroupements locaux distincts dont les films ont des titres
                  proches, probablement le même film. Vérifiez chaque suggestion
                  avant de fusionner.
                </p>
              </div>
              <div class="flex flex-wrap items-end gap-3">
                <label
                  for="missed-group-merge-threshold"
                  class="text-sm font-semibold text-ink"
                >
                  Similarité minimale
                  <select
                    id="missed-group-merge-threshold"
                    v-model.number="missedGroupMergeThreshold"
                    class="editorial-field mt-1.5 w-28"
                  >
                    <option
                      v-for="threshold in MISSED_LOCAL_GROUPING_THRESHOLDS"
                      :key="threshold"
                      :value="threshold"
                    >
                      {{ Math.round(threshold * 100) }} %
                    </option>
                  </select>
                </label>
                <button
                  type="button"
                  class="inline-flex min-h-11 items-center gap-2 text-sm font-semibold text-accent disabled:opacity-50"
                  :disabled="groupCatalogPending || anyMutation"
                  @click="refreshGroupCatalog"
                >
                  <RefreshCw
                    :size="16"
                    :class="groupCatalogPending ? 'animate-spin' : ''"
                    aria-hidden="true"
                  />
                  Actualiser
                </button>
              </div>
            </div>

            <div
              v-if="groupCatalogError"
              class="editorial-alert mt-4 flex items-start gap-3 p-4"
              role="alert"
            >
              <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
              <div>
                <p class="font-semibold">
                  Analyse des regroupements incomplète.
                </p>
                <p class="mt-1">{{ groupCatalogError }}</p>
                <button
                  type="button"
                  class="mt-2 font-semibold underline"
                  :disabled="anyMutation"
                  @click="refreshGroupCatalog"
                >
                  Réessayer
                </button>
              </div>
            </div>
            <EditorialStatePanel
              v-else-if="groupCatalogPending && !missedGroupMerges.length"
              class="mt-4"
              semantic="status"
              live="polite"
              size="compact"
              shadow="small"
            >
              <LoaderCircle
                :size="28"
                class="animate-spin text-accent"
                aria-hidden="true"
              />
              <p>
                Analyse des regroupements…
                {{ groupCatalogLoadedCount }} chargé(s).
              </p>
            </EditorialStatePanel>
            <EditorialStatePanel
              v-else-if="!missedGroupMerges.length"
              class="mt-4"
              size="compact"
              shadow="small"
            >
              <Check :size="30" class="text-accent" aria-hidden="true" />
              <p>
                Aucune fusion manquée parmi
                {{ groupCatalog.length }} regroupement(s) à
                {{ Math.round(missedGroupMergeThreshold * 100) }} % de
                similarité.
              </p>
            </EditorialStatePanel>
            <template v-else>
              <p class="mt-4 text-sm text-muted" role="status">
                <template v-if="groupCatalogPending">
                  Actualisation des suggestions…
                </template>
                <template v-else>
                  {{ missedGroupMerges.length }}
                  suggestion(s) parmi
                  {{ groupCatalog.length }}
                  regroupement(s), de la plus à la moins probable.
                </template>
              </p>
              <ul
                class="mt-3 grid grid-cols-1 gap-4 lg:grid-cols-2"
                aria-label="Fusions de regroupements possibles manquées"
              >
                <li
                  v-for="suggestion in missedGroupMerges"
                  :key="suggestion.key"
                  class="flex min-w-0 flex-col border-2 border-ink bg-surface p-4 shadow-[4px_4px_0_#27272a] sm:p-5"
                >
                  <div
                    class="flex items-start justify-between gap-3 border-b-2 border-ink pb-3"
                  >
                    <div class="min-w-0">
                      <p class="font-mono text-xs font-bold text-ink">
                        {{ suggestion.groups.length }} regroupements similaires
                      </p>
                      <h4
                        class="mt-1 text-sm font-semibold leading-snug text-ink wrap-anywhere"
                      >
                        {{ suggestion.groups[0]?.title }}
                      </h4>
                    </div>
                    <span
                      class="shrink-0 border-2 border-ink bg-highlight px-2 py-0.5 font-mono text-xs font-bold text-ink"
                      >{{ Math.round(suggestion.score * 100) }}
                      %</span
                    >
                  </div>
                  <ul
                    class="divide-y divide-ink/30"
                    :aria-label="`Regroupements de la suggestion ${suggestion.groups[0]?.title}`"
                  >
                    <li
                      v-for="{ group, title, similarity } in suggestion.groups"
                      :key="group.local_movie_id"
                      class="py-3"
                    >
                      <div class="flex items-start justify-between gap-3">
                        <div class="min-w-0">
                          <p
                            class="text-sm font-semibold text-ink wrap-anywhere"
                          >
                            {{ title }}
                          </p>
                          <p class="mt-0.5 break-all text-xs text-muted">
                            {{ group.local_movie_id }}
                            <span
                              v-if="group.local_movie_id === suggestion.suggestedTarget.local_movie_id"
                              class="ml-1 font-semibold text-accent"
                              >· conservé par défaut</span
                            >
                          </p>
                        </div>
                        <span class="shrink-0 text-xs text-muted"
                          >{{ Math.round(similarity * 100) }}
                          %</span
                        >
                      </div>
                      <ul class="mt-1 space-y-0.5 text-xs text-muted">
                        <li
                          v-for="member in group.members"
                          :key="sourceKey(member)"
                          class="wrap-anywhere"
                        >
                          <span class="font-semibold text-ink">{{
                            providerLabel(member.source_provider)
                          }}</span>
                          : {{ member.source_title ?? member.source_movie_id
                          }}<span v-if="member.source_runtime_minutes">
                            ·
                            {{
                              formatRuntime(member.source_runtime_minutes)
                            }}</span
                          ><span v-if="!member.available"> (indisponible)</span>
                        </li>
                      </ul>
                    </li>
                  </ul>
                  <p
                    v-if="suggestion.runtimeGap !== null && suggestion.runtimeGap > MISSED_LOCAL_GROUPING_RUNTIME_GAP_MINUTES"
                    class="mt-1 flex items-start gap-2 text-xs font-semibold text-primary"
                  >
                    <AlertTriangle
                      :size="15"
                      class="shrink-0"
                      aria-hidden="true"
                    />
                    Écart de durée de
                    {{ formatRuntime(suggestion.runtimeGap) }} entre les films
                    disponibles.
                  </p>
                  <div class="mt-auto border-t border-ink/30 pt-4">
                    <button
                      type="button"
                      class="editorial-button"
                      :disabled="anyMutation || groupCatalogPending"
                      aria-controls="group-merge-panel"
                      @click="selectMissedGroupMerge(suggestion)"
                    >
                      <GitMerge :size="17" aria-hidden="true" />
                      Sélectionner pour fusionner
                    </button>
                  </div>
                </li>
              </ul>
            </template>
          </section>

          <template v-else>
            <div
              v-if="groupsError"
              class="editorial-alert mt-4 flex items-start gap-3 p-4"
              role="alert"
            >
              <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
              <div>
                <p>{{ groupsError }}</p>
                <button
                  type="button"
                  class="mt-2 font-semibold underline"
                  @click="refreshLocalGroups"
                >
                  Réessayer
                </button>
              </div>
            </div>
            <EditorialStatePanel
              v-else-if="groupsPending"
              class="mt-4"
              semantic="status"
              live="polite"
              size="compact"
              shadow="small"
            >
              <AdminSkeletonRows
                label="Chargement des regroupements…"
                row-class="h-24"
              />
            </EditorialStatePanel>
            <EditorialStatePanel
              v-else-if="!groupsResult?.items.length"
              class="mt-4"
              size="compact"
              shadow="small"
            >
              <Layers3 :size="30" class="text-muted" aria-hidden="true" />
              <p>Aucun regroupement local.</p>
            </EditorialStatePanel>
            <ul
              v-else
              class="mt-3 grid gap-3 xl:grid-cols-2 2xl:grid-cols-3"
              aria-label="Regroupements locaux actifs"
            >
              <li
                v-for="group in groupsResult.items"
                :key="group.local_movie_id"
                class="overflow-hidden border-2 border-ink shadow-[3px_3px_0_#27272a]"
                :class="selectedGroups[group.local_movie_id] ? 'bg-highlight/30' : 'bg-surface'"
              >
                <div
                  class="flex flex-wrap items-start justify-between gap-2 px-3 py-2.5"
                >
                  <div class="min-w-0 text-xs">
                    <div class="-ml-3 flex min-w-0 items-center">
                      <label
                        class="flex size-11 shrink-0 cursor-pointer items-center justify-center"
                        :for="`group-merge-${group.local_movie_id}`"
                      >
                        <input
                          :id="`group-merge-${group.local_movie_id}`"
                          type="checkbox"
                          class="size-4 accent-ink"
                          :checked="Boolean(selectedGroups[group.local_movie_id])"
                          :disabled="anyMutation"
                          @change="toggleGroupMergeSelection(group)"
                        ><span class="sr-only"
                          >Sélectionner {{ group.local_movie_id }} pour une
                          fusion</span
                        >
                      </label>
                      <h3 class="text-sm font-semibold text-ink wrap-anywhere">
                        {{ localMovieGroupTitle(group) }}
                      </h3>
                    </div>
                    <p class="break-all text-muted">
                      {{ group.local_movie_id }}
                    </p>
                    <p class="mt-0.5 text-muted">
                      Primaire :
                      {{ providerLabel(group.primary.source_provider) }} ·
                      {{ group.primary.source_movie_id }}
                    </p>
                    <p v-if="group.metadata_source" class="mt-0.5 text-muted">
                      Métadonnées :
                      {{
                        providerLabel(group.metadata_source.source_provider)
                      }} ·
                      {{ group.metadata_source.source_movie_id }}
                      <span
                        v-if="!sameSource(group.metadata_source, group.primary)"
                        class="font-semibold text-ink"
                        >(repli)</span
                      >
                    </p>
                    <p v-else class="mt-0.5 font-semibold text-primary">
                      Aucune source disponible
                    </p>
                  </div>
                  <div class="flex flex-wrap items-center justify-end gap-1.5">
                    <template
                      v-if="unmergeConfirmation === group.local_movie_id"
                    >
                      <span class="text-xs font-semibold text-primary"
                        >Dissocier ?</span
                      >
                      <button
                        type="button"
                        class="editorial-button-danger min-h-8 px-2.5 py-1 max-sm:min-h-11"
                        :disabled="anyMutation"
                        @click="unmerge(group)"
                      >
                        <LoaderCircle
                          v-if="unmergePending === group.local_movie_id"
                          :size="14"
                          class="inline animate-spin"
                          aria-hidden="true"
                        />
                        Confirmer
                      </button>
                      <button
                        type="button"
                        class="editorial-button-outline min-h-8 px-2.5 py-1 max-sm:min-h-11"
                        :disabled="anyMutation"
                        @click="unmergeConfirmation = ''"
                      >
                        Annuler
                      </button>
                    </template>
                    <button
                      v-else
                      type="button"
                      class="editorial-button-danger min-h-8 px-2 py-1 max-sm:min-h-11"
                      :disabled="anyMutation"
                      @click="unmergeConfirmation = group.local_movie_id"
                    >
                      <Trash2 :size="14" aria-hidden="true" />
                      Dissocier
                    </button>
                  </div>
                </div>
                <ul
                  class="divide-y divide-ink/30 border-t-2 border-ink"
                  :aria-label="`Membres de ${group.local_movie_id}`"
                >
                  <li
                    v-for="member in group.members"
                    :key="sourceKey(member)"
                    class="flex min-w-0 items-center gap-2 px-3 py-2"
                    :class="member.available ? '' : 'bg-canvas text-muted'"
                  >
                    <div
                      class="aspect-[2/3] w-8 shrink-0 overflow-hidden border border-ink bg-canvas"
                    >
                      <PosterImage
                        :src="member.source_poster_url"
                        :alt="`Affiche de ${member.source_title ?? member.source_movie_id}`"
                        sizes="32px"
                        :reset-key="groupsPosterVersion"
                        class="h-full w-full"
                        image-class="h-full w-full object-cover"
                        fallback-variant="icon-only"
                        fallback-class="text-muted"
                        :fallback-icon-size="15"
                        :fallback-text="null"
                      />
                    </div>
                    <div class="min-w-0 flex-1 text-xs leading-tight">
                      <p class="truncate font-semibold text-ink">
                        {{ member.source_title ?? 'Source indisponible' }}
                      </p>
                      <p class="mt-0.5 truncate text-muted">
                        {{ providerLabel(member.source_provider) }} ·
                        {{ member.source_movie_id
                        }}<span v-if="member.source_runtime_minutes">
                          ·
                          {{
                            formatRuntime(member.source_runtime_minutes)
                          }}</span
                        >
                      </p>
                    </div>
                    <div
                      class="shrink-0 text-right text-[11px] font-semibold leading-tight"
                    >
                      <p
                        v-if="sameSource(member, group.primary)"
                        class="text-accent"
                      >
                        Primaire
                      </p>
                      <p
                        :class="member.available ? 'text-accent' : 'text-primary'"
                      >
                        {{ member.available ? 'Disponible' : 'Indisponible' }}
                      </p>
                    </div>
                  </li>
                </ul>
              </li>
            </ul>

            <nav
              v-if="!groupsPending && !groupsError && (groupsOffset > 0 || canGroupsGoNext)"
              class="mt-5 grid grid-cols-2 items-center justify-center gap-4 sm:flex"
              aria-label="Pagination des regroupements locaux"
            >
              <button
                type="button"
                class="editorial-button-outline"
                :disabled="groupsOffset === 0 || anyMutation"
                @click="changeGroupsPage(groupsOffset - PAGE_SIZE)"
              >
                Précédent
              </button>
              <span
                class="order-first col-span-2 min-w-0 text-center text-sm wrap-anywhere text-muted sm:order-none"
                aria-live="polite"
                >Page {{ groupsPage }}</span
              >
              <button
                type="button"
                class="editorial-button-outline"
                :disabled="!canGroupsGoNext || anyMutation"
                @click="changeGroupsPage(groupsOffset + PAGE_SIZE)"
              >
                Suivant
              </button>
            </nav>
          </template>
        </section>
      </section>
    </div>

    <aside
      v-if="selectionSidebarOpen && selectedSourceList.length"
      id="local-group-selection-sidebar"
      ref="selectionSidebar"
      class="fixed inset-y-0 right-0 z-50 w-full overflow-y-auto overscroll-contain border-l-2 border-ink bg-canvas p-4 text-ink shadow-[-8px_0_0_#27272a] sm:max-w-[29rem] sm:p-6"
      aria-labelledby="merge-selection-title"
    >
      <div class="flex items-start justify-between gap-3">
        <h2 id="merge-selection-title" class="editorial-heading">
          Sélection pour regroupement ({{ selectedSourceList.length }})
        </h2>
        <button
          ref="selectionSidebarClose"
          type="button"
          class="editorial-button-outline size-11 shrink-0 p-0"
          aria-label="Fermer la sélection pour regroupement"
          @click="closeSelectionSidebar"
        >
          <X :size="20" aria-hidden="true" />
        </button>
      </div>

      <div
        v-if="groupingError"
        class="editorial-alert mt-4 flex items-start gap-3 p-4"
        role="alert"
      >
        <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
        <p>{{ groupingError }} Vérifiez la sélection puis réessayez.</p>
      </div>

      <fieldset class="mt-4" :disabled="anyMutation">
        <legend class="text-sm font-semibold">
          Source principale du nouveau regroupement
        </legend>
        <ul class="mt-2 divide-y divide-ink/30">
          <li
            v-for="match in selectedSourceList"
            :key="sourceKey(match)"
            class="flex items-center gap-2 py-2 text-sm"
          >
            <label
              class="flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-2"
            >
              <input
                v-model="primarySourceKey"
                type="radio"
                name="local-primary"
                :value="sourceKey(match)"
                class="shrink-0 accent-ink"
              >
              <span class="min-w-0 wrap-anywhere"
                ><span class="font-semibold">{{ match.source_title }}</span>
                · {{ providerLabel(match.source_provider) }}</span
              >
            </label>
            <button
              type="button"
              class="flex size-11 shrink-0 items-center justify-center text-ink hover:text-primary"
              :aria-label="`Retirer ${match.source_title}`"
              @click="removeMergeSelection(match)"
            >
              <X :size="18" aria-hidden="true" />
            </button>
          </li>
        </ul>
      </fieldset>
      <div class="mt-3 flex flex-wrap items-center gap-3">
        <button
          type="button"
          class="editorial-button"
          :disabled="!canMerge || anyMutation"
          @click="mergeSelectedSources"
        >
          <LoaderCircle
            v-if="mergePending"
            :size="17"
            class="animate-spin"
            aria-hidden="true"
          />
          <Layers3 v-else :size="17" aria-hidden="true" />
          Créer le regroupement
        </button>
        <button
          type="button"
          class="min-h-11 text-sm font-semibold text-muted underline underline-offset-2"
          :disabled="anyMutation"
          @click="clearMergeSelection"
        >
          Effacer
        </button>
      </div>
      <p v-if="selectedSourceList.length < 2" class="mt-2 text-sm text-muted">
        Sélectionnez au moins deux films pour créer un regroupement.
      </p>
      <p v-else-if="!primarySourceKey" class="mt-2 text-sm text-muted">
        Choisissez la source principale du nouveau regroupement.
      </p>

      <section
        class="mt-6 border-t-2 border-ink pt-5"
        aria-labelledby="ranked-local-groups-title"
        :aria-busy="groupCatalogPending"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 id="ranked-local-groups-title" class="font-semibold">
            Regroupements par similarité
          </h3>
          <button
            type="button"
            class="min-h-11 text-sm font-semibold text-accent underline underline-offset-2"
            :disabled="groupCatalogPending || anyMutation"
            @click="refreshGroupCatalog"
          >
            Actualiser
          </button>
        </div>
        <div
          v-if="groupCatalogError"
          class="editorial-alert mt-3 p-4"
          role="alert"
        >
          <p class="flex items-start gap-2 font-semibold">
            <AlertTriangle
              :size="18"
              class="shrink-0"
              aria-hidden="true"
            />Liste des regroupements incomplète.
          </p>
          <p class="mt-2 text-sm">{{ groupCatalogError }}</p>
          <button
            type="button"
            class="mt-2 min-h-11 font-semibold underline"
            :disabled="anyMutation"
            @click="refreshGroupCatalog"
          >
            Réessayer
          </button>
        </div>
        <div
          v-else-if="groupCatalogPending"
          class="mt-3"
          role="status"
          aria-live="polite"
        >
          <p class="text-sm">
            Chargement de tous les regroupements…
            {{ groupCatalogLoadedCount }} chargé(s).
          </p>
          <div class="mt-3 space-y-3" aria-hidden="true">
            <div
              v-for="index in 3"
              :key="index"
              class="skeleton h-28 border-t border-ink/30"
            />
          </div>
        </div>
        <p v-else-if="!rankedGroups.length" class="mt-3 text-sm text-muted">
          Aucun regroupement local. Sélectionnez deux films pour en créer un.
        </p>
        <template v-else>
          <p class="mt-1 text-sm text-muted" role="status">
            {{ rankedGroups.length }} regroupement(s)
          </p>
          <ul
            class="mt-3 divide-y-2 divide-ink"
            aria-label="Regroupements locaux par similarité"
          >
            <li
              v-for="{ group, title, score } in rankedGroups"
              :key="group.local_movie_id"
              class="py-4"
            >
              <div class="flex items-start justify-between gap-3">
                <h4 class="min-w-0 font-semibold wrap-anywhere">{{ title }}</h4>
                <span class="shrink-0 text-xs text-muted"
                  >{{ Math.round(score * 100) }}
                  % similarité</span
                >
              </div>
              <p class="mt-1 break-all text-xs text-muted">
                {{ group.local_movie_id }}
              </p>
              <ul
                class="mt-2 space-y-1 text-sm"
                :aria-label="`Membres de ${group.local_movie_id}`"
              >
                <li
                  v-for="member in group.members"
                  :key="sourceKey(member)"
                  class="wrap-anywhere"
                >
                  <span class="font-semibold">{{
                    providerLabel(member.source_provider)
                  }}</span>
                  : {{ member.source_title ?? member.source_movie_id
                  }}<span v-if="!member.available" class="text-muted">
                    (indisponible)</span
                  >
                </li>
              </ul>
              <button
                type="button"
                class="editorial-button-outline mt-3 w-full"
                :disabled="anyMutation || groupCatalogPending"
                :aria-label="`Ajouter la sélection à ${title} (${group.local_movie_id})`"
                @click="addSelectedSourcesToGroup(group)"
              >
                <LoaderCircle
                  v-if="addMembersPending === group.local_movie_id"
                  :size="17"
                  class="animate-spin"
                  aria-hidden="true"
                />
                <Layers3 v-else :size="17" aria-hidden="true" />
                {{
                  addMembersPending === group.local_movie_id ? 'Ajout en cours…' : `Ajouter la sélection (${selectedSourceList.length})`
                }}
              </button>
            </li>
          </ul>
        </template>
      </section>
    </aside>
  </main>
</template>
