<script setup lang="ts">
import { ArrowDown, ArrowLeft, ArrowUp, Check, X } from '@lucide/vue'
import type { UpcomingReviewFilter } from '~/types/api'
import { formatCount } from '~/utils/adminTmdbReview'
import {
  chosenDecision,
  normalizeUpcomingReviewSearch,
  parseUpcomingReviewRoute,
  upcomingReviewFilters,
  upcomingReviewRouteQuery,
  UPCOMING_REVIEW_PAGE_SIZE,
  UPCOMING_REVIEW_SEARCH_DELAY,
  type UpcomingReviewRouteState,
} from '~/utils/adminUpcomingMovies'
import {
  listPredatesSync,
  upcomingSyncView,
} from '~/utils/adminUpcomingSyncView'
import { parisDate } from '~/utils/adminUpcomingView'
import { createOverlayHistory } from '~/utils/overlayHistory'
import { queriesEqual } from '~/utils/routeQuery'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Revue des sorties - MesSeances' })

const route = useRoute()
const router = useRouter()
const api = useMesSeancesApi()
const wide = useMinWidth(1024)

// ------------------------------------------------------------------- list

const filters = computed(() => parseUpcomingReviewRoute(route.query))
const search = ref(filters.value.q)
const review = useAdminUpcomingMovies(api, async (page) => {
  await router.replace({
    query: upcomingReviewRouteQuery({ ...filters.value, page }, route.query),
  })
})
const { rows, summary, total, loading, loaded, canDecide, error } = review
const pageCount = computed(() =>
  Math.max(1, Math.ceil(total.value / UPCOMING_REVIEW_PAGE_SIZE)),
)
const cursor = useAdminUpcomingCursor(rows)
const { current, entry, position } = cursor
const listPosition = computed(() =>
  position.value < 0
    ? 0
    : (filters.value.page - 1) * UPCOMING_REVIEW_PAGE_SIZE + position.value + 1,
)
let searchTimer: ReturnType<typeof setTimeout> | undefined

function cancelSearch() {
  if (searchTimer !== undefined) clearTimeout(searchTimer)
  searchTimer = undefined
}

async function syncRoute() {
  cancelSearch()
  search.value = filters.value.q
  const query = upcomingReviewRouteQuery(filters.value, route.query)
  if (!queriesEqual(query, route.query)) {
    await router.replace({ query })
    return
  }
  cursor.reset()
  clearChecked()
  await review.load(filters.value)
}

function changeCriteria(criteria: Partial<UpcomingReviewRouteState>) {
  cancelSearch()
  void router.replace({
    query: upcomingReviewRouteQuery(
      {
        ...filters.value,
        q: normalizeUpcomingReviewSearch(search.value),
        ...criteria,
        page: 1,
      },
      route.query,
    ),
  })
}

function changeSearch(value: string) {
  search.value = value
  cancelSearch()
  searchTimer = setTimeout(() => {
    if (normalizeUpcomingReviewSearch(value) !== filters.value.q)
      changeCriteria({})
  }, UPCOMING_REVIEW_SEARCH_DELAY)
}

function changePage(page: number) {
  cancelSearch()
  void router.push({
    query: upcomingReviewRouteQuery({ ...filters.value, page }, route.query),
  })
}

// Going back from a film changes the history, not the criteria.
watch(
  () => route.query,
  (next, previous) => {
    if (!queriesEqual(next, previous)) void syncRoute()
  },
)

// ------------------------------------------------------------------- tabs

const tabs = computed(() =>
  upcomingReviewFilters
    .map((option) => ({
      ...option,
      count: summary.value?.filters[option.value] ?? null,
    }))
    // Synchronizations assess every film: this tab is an exception.
    .filter(
      ({ value, count }) =>
        value !== 'pending_assessment' ||
        !!count ||
        filters.value.filter === value,
    ),
)
const tablist = useTemplateRef<HTMLElement>('tablist')

/** Another tab keeps the search but not the narrower criteria. */
function selectTab(filter: UpcomingReviewFilter) {
  changeCriteria({ filter, group: null, short: false, reason: null })
}

function clickTab(filter: UpcomingReviewFilter, event: MouseEvent) {
  selectTab(filter)
  // Chosen with the pointer: the next key is for the list, not this tab.
  if (event.detail && event.currentTarget instanceof HTMLElement)
    event.currentTarget.blur()
}

function moveTab(event: KeyboardEvent, index: number) {
  const last = tabs.value.length - 1
  const next = {
    ArrowRight: index === last ? 0 : index + 1,
    ArrowLeft: index === 0 ? last : index - 1,
    Home: 0,
    End: last,
  }[event.key]
  if (next === undefined) return
  event.preventDefault()
  selectTab(tabs.value[next]!.value)
  void nextTick(() =>
    tablist.value?.querySelectorAll<HTMLElement>('[role="tab"]')[next]?.focus(),
  )
}

watch(
  () => filters.value.filter,
  () =>
    tablist.value
      ?.querySelector('[aria-selected="true"]')
      ?.scrollIntoView({ block: 'nearest', inline: 'center' }),
  { flush: 'post' },
)

const narrowed = computed(
  () =>
    !!filters.value.q ||
    !!filters.value.group ||
    filters.value.short ||
    !!filters.value.reason,
)
const emptyText = computed(() => {
  if (narrowed.value) return 'Aucune sortie ne correspond.'
  return {
    needs_review: 'Aucune sortie à examiner.',
    pending_assessment: 'Aucune sortie en attente.',
    approved: 'Aucune sortie gardée.',
    excluded: 'Aucune sortie exclue.',
    all: 'Aucune sortie.',
  }[filters.value.filter]
})

function clearCriteria() {
  search.value = ''
  changeCriteria({ group: null, short: false, reason: null })
}

// -------------------------------------------------------------- selection

const checked = ref(new Set<number>())
const lot = computed(() =>
  rows.value.filter((row) => checked.value.has(row.movie.tmdb_id)),
)
const confirming = ref(false)
const question = computed(() => {
  if (!confirming.value) return ''
  const count = lot.value.length
  return `Exclure ${formatCount(count)} ${count > 1 ? 'films' : 'film'} ?`
})

function check(ids: readonly number[], value: boolean) {
  confirming.value = false
  const next = new Set(checked.value)
  for (const id of ids) {
    if (value) next.add(id)
    else next.delete(id)
  }
  checked.value = next
}

function clearChecked() {
  confirming.value = false
  checked.value = new Set()
}

// A film that left the list leaves the batch, and batches need the table.
watch([rows, wide], () => {
  const ids = lot.value.map((row) => row.movie.tmdb_id)
  if (!wide.value) clearChecked()
  else if (ids.length !== checked.value.size) {
    confirming.value = false
    checked.value = new Set(ids)
  }
})

// -------------------------------------------------------------- decisions

const detailOpen = ref(false)
/** Announced only: the row shows it. */
const undone = ref('')

/** `explicit`: chosen on the film's own row, not on the current film. */
function choose(id: number, choice: 'approved' | 'excluded', explicit = false) {
  const film = rows.value.find((row) => row.movie.tmdb_id === id)
  if (!film || cursor.settling(id, explicit)) return
  // A choice that failed, or that someone else made, is not taken back.
  const decision =
    film.state === 'idle' || film.state === 'queued' || film.state === 'sending'
      ? chosenDecision(film.decision, choice)
      : choice
  if (!review.decide([id], decision)) return
  undone.value = ''
  cursor.guard(id)
  if (decision === 'unreviewed') {
    current.value = id
    cursor.followFocus()
  } else if (!cursor.advance(id)) detailOpen.value = false
}

function decideLot(choice: 'approved' | 'excluded') {
  const ids = lot.value.map((row) => row.movie.tmdb_id)
  if (!ids.length || !review.decide(ids, choice)) return
  undone.value = ''
  clearChecked()
  cursor.guard(null)
  cursor.advance(ids.at(-1)!)
}

/** Garder or Exclure, on the batch when there is one, else on the film. */
function act(choice: 'approved' | 'excluded') {
  if (!canDecide.value) return
  if (lot.value.length) {
    if (choice === 'approved') decideLot(choice)
    else confirming.value = true
  } else if (current.value !== null) choose(current.value, choice)
}

function undo() {
  const films = review.undo()
  if (!films.length) return
  undone.value = 'Décision annulée'
  const shown = films.find((id) =>
    rows.value.some((row) => row.movie.tmdb_id === id),
  )
  if (shown !== undefined) current.value = shown
  cursor.guard(null)
  cursor.followFocus()
}

function openFilm(id: number) {
  current.value = id
  detailOpen.value = true
}

function openProblem() {
  const [problem] = review.problems.value
  if (!problem) return
  const id = problem.movie.tmdb_id
  if (rows.value.some((row) => row.movie.tmdb_id === id)) openFilm(id)
  else
    void router.push({
      query: upcomingReviewRouteQuery({
        ...parseUpcomingReviewRoute({}),
        filter: 'all',
        q: String(id),
      }),
    })
}

// --------------------------------------------------------- synchronization

const sync = useAdminUpcomingSync(api)
const syncOpen = ref(false)
const now = ref(new Date())
const today = computed(() => parisDate(now.value))
const lastSyncAt = computed(() => summary.value?.last_sync_at ?? null)
const syncView = computed(() =>
  upcomingSyncView({
    job: sync.job.value,
    issue: sync.issue.value,
    pending: sync.pending.value,
    paused: sync.paused.value,
    lastSuccess: lastSyncAt.value,
    now: now.value,
  }),
)
const syncDisabled = computed(() =>
  syncView.value.action === 'start'
    ? !sync.canStart.value
    : !sync.canCheck.value,
)
const listed = computed(
  () =>
    sync.job.value?.state === 'succeeded' &&
    !sync.issue.value &&
    loaded.value &&
    !loading.value &&
    !error.value &&
    !listPredatesSync(lastSyncAt.value, sync.job.value),
)
let clock: ReturnType<typeof setInterval> | undefined
let listedJob = ''

function runSync() {
  if (syncView.value.action === 'start') void sync.start()
  else void sync.checkStatus()
}

watch(syncOpen, (open) => {
  if (open && !sync.running.value && !sync.paused.value && !sync.issue.value)
    void sync.checkStatus()
})
watch([sync.job, loading], ([job, reading]) => {
  now.value = new Date()
  if (reading || !job || job.started_at === listedJob) return
  if (!listPredatesSync(lastSyncAt.value, job)) return
  // Once per synchronization, whatever the list then says.
  listedJob = job.started_at
  void review.load()
})

// ---------------------------------------------------------- narrow screen

// The film replaces the list: Back returns to the list, where it was left.
const history = createOverlayHistory(
  import.meta.client ? window : undefined,
  'adminUpcomingFilm',
  () => {
    detailOpen.value = false
  },
)
let listScroll = 0

watch(detailOpen, async (open) => {
  if (wide.value) return
  if (open) {
    listScroll = window.scrollY
    history.show(String(current.value))
    await nextTick()
    window.scrollTo({ top: 0 })
  } else {
    history.hide()
    await nextTick()
    window.scrollTo({ top: listScroll })
  }
})
watch(current, async () => {
  if (!detailOpen.value || wide.value) return
  await nextTick()
  window.scrollTo({ top: 0 })
})

// --------------------------------------------------------------- keyboard

const toolbar = useTemplateRef<{ focus: () => void }>('toolbar')

useAdminUpcomingShortcuts(
  (shortcut) => {
    switch (shortcut) {
      case 'previous':
        return cursor.move(-1)
      case 'next':
        return cursor.move(1)
      case 'keep':
        return act('approved')
      case 'exclude':
        return act('excluded')
      case 'undo':
        return undo()
      case 'check':
        if (!wide.value || current.value === null) return false
        return check([current.value], !checked.value.has(current.value))
      case 'search':
        return toolbar.value?.focus()
      case 'confirm':
        if (!confirming.value) return false
        return decideLot('excluded')
      case 'escape':
        if (leaveSearchField()) return
        if (confirming.value) confirming.value = false
        else if (checked.value.size) clearChecked()
        else if (!wide.value && detailOpen.value) detailOpen.value = false
        else return false
        cursor.followFocus()
    }
  },
  () => syncOpen.value,
)

// ------------------------------------------------------------------ leave

function onBeforeUnload(event: BeforeUnloadEvent) {
  if (review.unsaved.value) event.preventDefault()
}

onBeforeRouteLeave(() => {
  const count = review.unsaved.value
  if (!count) return true
  return window.confirm(
    count > 1
      ? `${count} décisions ne sont pas enregistrées. Quitter la page ?`
      : 'Une décision n’est pas enregistrée. Quitter la page ?',
  )
})

onMounted(() => {
  window.addEventListener('beforeunload', onBeforeUnload)
  clock = setInterval(() => {
    now.value = new Date()
  }, 30_000)
  void syncRoute()
  void sync.checkStatus()
})
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', onBeforeUnload)
  clearInterval(clock)
  cancelSearch()
  history.dispose()
  sync.dispose()
  review.dispose()
})
</script>

<template>
  <main class="flex flex-col lg:h-[calc(100dvh-74px)] lg:min-h-[34rem]">
    <div
      class="flex flex-wrap items-center gap-x-3 border-b-2 border-ink px-4 pt-2 lg:gap-x-4 lg:px-6 lg:pt-1.5 xl:min-h-16 xl:flex-nowrap xl:pt-0"
      :class="detailOpen ? 'max-lg:hidden' : ''"
    >
      <NuxtLink
        to="/admin"
        class="inline-flex min-h-11 shrink-0 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary max-sm:w-6"
      >
        <ArrowLeft :size="16" class="shrink-0" aria-hidden="true" />
        <span class="max-sm:sr-only">Administration</span>
      </NuxtLink>
      <h1
        class="editorial-heading shrink-0 tracking-[-0.05em] whitespace-nowrap lg:text-[22px] min-[100rem]:text-[26px]"
      >
        Revue des sorties
      </h1>
      <AdminUpcomingSync
        v-model:open="syncOpen"
        class="ml-auto shrink-0 xl:order-2"
        :view="syncView"
        :disabled="syncDisabled"
        :listed="listed"
        @run="runSync"
      />
      <div
        ref="tablist"
        role="tablist"
        aria-label="État de revue"
        class="-mx-4 flex gap-1.5 overflow-x-auto px-4 pt-2 [scrollbar-width:none] max-xl:w-[calc(100%+2rem)] lg:-mx-6 lg:px-6 max-xl:lg:w-[calc(100%+3rem)] xl:order-1 xl:mx-0 xl:min-w-0 xl:self-end xl:px-0"
      >
        <button
          v-for="(tab, index) in tabs"
          :id="`upcoming-tab-${tab.value}`"
          :key="tab.value"
          type="button"
          role="tab"
          :aria-selected="filters.filter === tab.value"
          aria-controls="upcoming-panel"
          :tabindex="filters.filter === tab.value ? 0 : -1"
          class="flex min-h-11 shrink-0 cursor-pointer items-center gap-2 border-2 border-b-0 border-ink px-2.5 font-mono text-xs font-bold whitespace-nowrap transition-colors focus-visible:ring-inset focus-visible:ring-offset-0 min-[100rem]:px-3.5"
          :class="
            filters.filter === tab.value
              ? 'bg-ink text-white'
              : 'bg-surface text-ink hover:bg-highlight'
          "
          @click="clickTab(tab.value, $event)"
          @keydown="moveTab($event, index)"
        >
          {{ tab.label }}
          <span
            v-if="tab.count !== null"
            class="text-[11px] tabular-nums opacity-80"
            >{{
              formatCount(tab.count)
            }}</span
          >
        </button>
      </div>
    </div>

    <div
      id="upcoming-panel"
      role="tabpanel"
      :aria-labelledby="`upcoming-tab-${filters.filter}`"
      class="max-lg:[overflow-anchor:none] lg:grid lg:min-h-0 lg:flex-1 lg:grid-cols-[minmax(0,1fr)_352px] lg:overflow-hidden xl:grid-cols-[minmax(0,1fr)_372px] min-[100rem]:grid-cols-[minmax(0,1fr)_440px]"
    >
      <section
        aria-label="Liste"
        class="flex min-w-0 flex-col lg:min-h-0 lg:border-r-2 lg:border-ink"
        :class="detailOpen ? 'max-lg:hidden' : ''"
      >
        <AdminUpcomingToolbar
          ref="toolbar"
          :search="search"
          :criteria="filters"
          :summary="summary"
          @update:search="changeSearch"
          @change="changeCriteria"
        />
        <div
          v-if="error"
          class="editorial-alert m-4 flex flex-wrap items-center gap-3 p-3 lg:mx-6"
          role="alert"
        >
          <span class="min-w-0 flex-1">{{ error }}</span>
          <button
            type="button"
            class="editorial-button-outline"
            :disabled="loading"
            @click="review.load(filters)"
          >
            Actualiser la liste
          </button>
        </div>
        <AdminUpcomingTable
          :rows="rows"
          :summary="summary"
          :current="current"
          :checked="checked"
          :wide="wide"
          :loading="loading"
          :loaded="loaded"
          :disabled="!canDecide"
          :today="today"
          @open="openFilm"
          @check="check"
          @choose="(id, choice) => choose(id, choice, true)"
        >
          <div v-if="!error" class="p-4 lg:p-6">
            <EditorialStatePanel
              semantic="status"
              size="compact"
              shadow="small"
            >
              <p class="font-semibold">{{ emptyText }}</p>
              <button
                v-if="narrowed"
                type="button"
                class="editorial-button-outline"
                @click="clearCriteria"
              >
                Effacer les filtres
              </button>
              <button
                v-else-if="filters.filter !== 'all'"
                type="button"
                class="editorial-button-outline"
                @click="selectTab('all')"
              >
                Toutes les sorties
              </button>
            </EditorialStatePanel>
          </div>
        </AdminUpcomingTable>
        <AdminUpcomingFooter
          :checked="lot.length"
          :position="listPosition"
          :total="total"
          :page="filters.page"
          :pages="pageCount"
          :step="review.lastStep.value"
          :problems="review.problems.value"
          :notice="review.notice.value"
          :disabled="!canDecide"
          :loading="loading"
          @clear="clearChecked"
          @choose="act"
          @undo="undo"
          @problem="openProblem"
          @page="changePage"
        />
        <p class="sr-only" role="status">{{ undone }}</p>
      </section>

      <aside
        :aria-label="lot.length ? 'Sélection' : 'Film'"
        class="flex min-w-0 flex-col max-lg:min-h-[calc(100dvh-124px)] lg:min-h-0"
        :class="detailOpen ? '' : 'max-lg:hidden'"
      >
        <div
          class="flex min-h-12 items-center justify-between border-b-2 border-ink bg-[#f8f7f2] px-4 font-mono text-xs font-bold lg:hidden"
        >
          <button
            type="button"
            class="flex min-h-11 cursor-pointer items-center gap-2"
            @click="detailOpen = false"
          >
            <ArrowLeft :size="16" aria-hidden="true" />
            Liste
          </button>
          <span class="tabular-nums"
            >{{ formatCount(listPosition) }}
            / {{ formatCount(total) }}</span
          >
        </div>
        <div
          :key="lot.length ? 'lot' : (current ?? 'none')"
          class="flex-1 lg:min-h-0 lg:overflow-y-auto lg:overscroll-contain"
        >
          <AdminUpcomingLot
            v-if="lot.length"
            :entries="lot"
            :today="today"
            @remove="check([$event], false)"
          />
          <AdminUpcomingFilm
            v-else-if="entry"
            :entry="entry"
            :today="today"
            :disabled="loading"
            @retry="review.retry(entry.movie.tmdb_id)"
            @discard="review.discard(entry.movie.tmdb_id)"
          />
        </div>
        <AdminUpcomingConfirm
          v-if="question"
          :question="question"
          @confirm="decideLot('excluded')"
          @cancel="confirming = false"
        />
        <div
          v-else-if="entry && !lot.length"
          class="bg-canvas max-lg:sticky max-lg:bottom-0 max-lg:z-10"
        >
          <AdminUpcomingUndo
            v-if="review.lastStep.value"
            class="justify-between border-t-2 border-ink px-4 py-1 lg:hidden"
            :step="review.lastStep.value"
            :disabled="!canDecide"
            @undo="undo"
          />
          <AdminTmdbActionBar question="">
            <button
              type="button"
              class="lg:px-2 xl:px-2.5 min-[100rem]:px-4"
              :class="
                entry.decision === 'approved'
                  ? 'editorial-button-outline bg-highlight'
                  : 'editorial-button'
              "
              :aria-pressed="entry.decision === 'approved'"
              :disabled="!canDecide"
              @click="act('approved')"
            >
              <Check :size="14" aria-hidden="true" />
              {{ entry.decision === 'approved' ? 'Gardé' : 'Garder' }}
              <AdminTmdbKey label="G" />
            </button>
            <button
              type="button"
              class="editorial-button-danger lg:px-2 xl:px-2.5 min-[100rem]:px-4"
              :class="
                entry.decision === 'excluded' ? 'bg-primary text-white' : ''
              "
              :aria-pressed="entry.decision === 'excluded'"
              :disabled="!canDecide"
              @click="act('excluded')"
            >
              <X :size="14" aria-hidden="true" />
              {{ entry.decision === 'excluded' ? 'Exclu' : 'Exclure' }}
              <AdminTmdbKey label="E" />
            </button>
            <div class="ml-auto flex gap-1 max-lg:hidden min-[100rem]:gap-3">
              <button
                type="button"
                class="editorial-button-outline h-11 w-8 p-0 min-[100rem]:w-11"
                aria-label="Film précédent"
                :disabled="position <= 0"
                @click="cursor.move(-1)"
              >
                <ArrowUp :size="16" aria-hidden="true" />
              </button>
              <button
                type="button"
                class="editorial-button-outline h-11 w-8 p-0 min-[100rem]:w-11"
                aria-label="Film suivant"
                :disabled="position >= rows.length - 1"
                @click="cursor.move(1)"
              >
                <ArrowDown :size="16" aria-hidden="true" />
              </button>
            </div>
          </AdminTmdbActionBar>
        </div>
      </aside>
    </div>
  </main>
</template>
