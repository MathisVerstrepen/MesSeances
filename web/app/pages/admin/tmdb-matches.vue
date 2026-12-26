<script setup lang="ts">
import { ArrowLeft, RefreshCw } from '@lucide/vue'
import type { AdminTMDBMatchesTab } from '~/utils/adminTmdbMatches'
import { formatCount } from '~/utils/adminTmdbReview'
import { findRequestedFilm } from '~/utils/adminTmdbRoute'
import { singularQueryValue } from '~/utils/routeQuery'
import { createOverlayHistory } from '~/utils/overlayHistory'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Identités des films - MesSeances' })

const review = provideAdminTmdbReview()
const {
  unresolved,
  nonFilm,
  rejected,
  matched,
  groups,
  matchedTotal,
  matchedShown,
  matchedSearch,
  matchedPage,
  queue,
  current,
  detailOpen,
  sideOpen,
} = review
const {
  state,
  searchInput,
  selectTab,
  changeMatchedPage,
  changeFilter,
  showList,
  updateMatchedSearch,
} = useAdminTmdbRoute()

// A link can name the film to open: its list is known once read.
const route = useRoute()
const requestedFilm = ref(singularQueryValue(route.query.film) ?? '')
watch(
  () => singularQueryValue(route.query.film),
  (id) => {
    if (id) requestedFilm.value = id
  },
)
const requested = computed(() =>
  requestedFilm.value
    ? findRequestedFilm(requestedFilm.value, {
        unresolved: unresolved.items.value,
        nonFilm: nonFilm.items.value,
        rejected: rejected.items.value,
        groups: groups.items.value,
      })
    : null,
)
watch(requested, async (film) => {
  if (!film) return
  requestedFilm.value = ''
  review.clearSelected()
  current[film.tab] = film.key
  await showList(film)
  detailOpen.value = true
})
const requestedMissing = computed(
  () =>
    requestedFilm.value !== '' &&
    !requested.value &&
    [unresolved, nonFilm, rejected, groups].every((list) => list.loaded.value),
)
watch(requestedMissing, (missing) => {
  if (!missing) return
  requestedFilm.value = ''
  review.notice.value = 'Ce film n’est plus à identifier.'
})

const jobs = useAdminTmdbJobs(() => void review.refreshAll())
watch(jobs.running, (running) => {
  review.locked.value = running
})

const tabs = computed(() => [
  {
    value: 'unresolved' as const,
    label: 'Non résolus',
    count:
      unresolved.loaded.value && nonFilm.loaded.value
        ? unresolved.items.value.length + nonFilm.items.value.length
        : null,
  },
  {
    value: 'rejected' as const,
    label: 'Non-TMDB',
    count: rejected.loaded.value ? rejected.items.value.length : null,
  },
  {
    value: 'matched' as const,
    label: 'Associés TMDB',
    count: matchedTotal.value,
  },
  {
    value: 'groups' as const,
    label: 'Regroupements locaux',
    count: groups.loaded.value ? groups.items.value.length : null,
  },
])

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
  const list =
    event.currentTarget instanceof HTMLElement
      ? event.currentTarget.parentElement
      : null
  selectTab(tabs.value[next]!.value)
  void nextTick(() =>
    list?.querySelectorAll<HTMLElement>('[role="tab"]')[next]?.focus(),
  )
}

// Four tabs do not fit a narrow screen: the open one must be in view.
const tablist = useTemplateRef<HTMLElement>('tablist')

function revealTab() {
  tablist.value
    ?.querySelector('[aria-selected="true"]')
    ?.scrollIntoView({ block: 'nearest', inline: 'center' })
}

watch(() => state.value.tab, revealTab, { flush: 'post' })

const refreshing = ref(false)

async function refresh() {
  if (refreshing.value) return
  refreshing.value = true
  review.notice.value = ''
  await review.refreshAll()
  refreshing.value = false
}

// The matched films are read by page: only when shown, and again on a change.
let started = false

function applyRoute(tab: AdminTMDBMatchesTab) {
  const { search, matchedPage: page } = state.value
  const shown = tab === 'matched'
  const changed = search !== matchedSearch.value || page !== matchedPage.value
  const opened = shown && !matchedShown.value
  matchedShown.value = shown
  matchedSearch.value = search
  matchedPage.value = page
  if (changed) current.matched = null
  if (started && shown && (changed || opened)) void matched.refresh()
}

watch(state, (next, previous) => {
  if (next.tab !== previous.tab) {
    detailOpen.value = false
    sideOpen.value = false
  }
  applyRoute(next.tab)
})

// On a narrow screen the film replaces the list: Back returns to the list, at
// the place it was left.
const history = createOverlayHistory(
  import.meta.client ? window : undefined,
  'adminTmdbFilm',
  () => {
    sideOpen.value = false
    detailOpen.value = false
  },
)
let listScroll = 0

watch(detailOpen, async (open) => {
  if (window.matchMedia('(min-width: 1024px)').matches) return
  if (open) {
    listScroll = window.scrollY
    history.show(current[state.value.tab] ?? '')
    await nextTick()
    window.scrollTo({ top: 0 })
  } else {
    history.hide()
    await nextTick()
    window.scrollTo({ top: listScroll })
  }
})
watch(
  () => current[state.value.tab],
  async () => {
    if (!detailOpen.value) return
    await nextTick()
    if (!window.matchMedia('(min-width: 1024px)').matches)
      window.scrollTo({ top: 0 })
  },
)

function unsaved(): number {
  return queue.jobs.value.length
}

function onBeforeUnload(event: BeforeUnloadEvent) {
  if (unsaved()) event.preventDefault()
}

onBeforeRouteLeave(() => {
  const count = unsaved()
  if (!count) return true
  return window.confirm(
    count > 1
      ? `${count} décisions ne sont pas enregistrées. Quitter la page ?`
      : 'Une décision n’est pas enregistrée. Quitter la page ?',
  )
})

onMounted(async () => {
  window.addEventListener('beforeunload', onBeforeUnload)
  applyRoute(state.value.tab)
  started = true
  await review.loadAll(state.value.tab)
  revealTab()
})
onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', onBeforeUnload)
  history.dispose()
})
</script>

<template>
  <main class="flex flex-col lg:h-[calc(100dvh-74px)] lg:min-h-[34rem]">
    <div
      class="flex flex-wrap items-center gap-x-3 border-b-2 border-ink px-3 pt-2 sm:px-6 lg:gap-x-4 lg:pt-1.5 xl:min-h-16 xl:flex-nowrap xl:pt-0"
      :class="detailOpen ? 'max-lg:hidden' : ''"
    >
      <NuxtLink
        to="/admin"
        class="inline-flex min-h-11 shrink-0 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary max-sm:w-8"
      >
        <ArrowLeft :size="16" class="shrink-0" aria-hidden="true" />
        <span class="max-sm:sr-only">Administration</span>
      </NuxtLink>
      <h1
        class="editorial-heading shrink-0 tracking-[-0.05em] whitespace-nowrap lg:text-[22px] min-[100rem]:text-[26px]"
      >
        Identités des films
      </h1>
      <div class="ml-auto flex shrink-0 gap-2 xl:order-2 xl:gap-3">
        <AdminTmdbTasks :jobs="jobs" />
        <button
          type="button"
          class="editorial-button-outline size-11 p-0 lg:min-h-10 lg:size-10"
          aria-label="Actualiser les listes"
          :disabled="refreshing"
          @click="refresh"
        >
          <RefreshCw
            :size="16"
            :class="refreshing ? 'motion-safe:animate-spin' : ''"
            aria-hidden="true"
          />
        </button>
      </div>
      <div
        ref="tablist"
        role="tablist"
        aria-label="État des correspondances TMDB"
        class="-mx-3 flex gap-1.5 overflow-x-auto px-3 pt-2 [scrollbar-width:none] max-xl:w-[calc(100%+1.5rem)] sm:-mx-6 sm:px-6 max-xl:sm:w-[calc(100%+3rem)] xl:order-1 xl:mx-0 xl:min-w-0 xl:self-end xl:px-0"
      >
        <button
          v-for="(tab, index) in tabs"
          :id="`tmdb-matches-tab-${tab.value}`"
          :key="tab.value"
          type="button"
          role="tab"
          :aria-selected="state.tab === tab.value"
          aria-controls="tmdb-matches-panel"
          :tabindex="state.tab === tab.value ? 0 : -1"
          class="flex min-h-11 shrink-0 cursor-pointer items-center gap-2 border-2 border-b-0 border-ink px-2.5 font-mono text-xs font-bold whitespace-nowrap transition-colors focus-visible:ring-inset focus-visible:ring-offset-0 min-[100rem]:px-3.5"
          :class="
            state.tab === tab.value
              ? 'bg-ink text-white'
              : 'bg-surface text-ink hover:bg-highlight'
          "
          @click="selectTab(tab.value)"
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
      id="tmdb-matches-panel"
      role="tabpanel"
      :aria-labelledby="`tmdb-matches-tab-${state.tab}`"
      class="flex min-h-0 flex-1 flex-col"
    >
      <AdminTmdbUnresolvedView
        v-if="state.tab === 'unresolved'"
        :filter="state.filter"
        @update:filter="changeFilter"
      />
      <AdminTmdbRejectedView v-else-if="state.tab === 'rejected'" />
      <AdminTmdbMatchedView
        v-else-if="state.tab === 'matched'"
        :search="searchInput"
        :page="state.matchedPage"
        @search="updateMatchedSearch"
        @page="changeMatchedPage"
      />
      <AdminTmdbGroupsView v-else />
    </div>
  </main>
</template>
