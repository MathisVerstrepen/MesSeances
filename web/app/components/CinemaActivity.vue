<script setup lang="ts">
import {
  AlertTriangle,
  CalendarDays,
  LoaderCircle,
  RefreshCw,
} from '@lucide/vue'
import type { TheaterActivityQuery, TheaterActivityResponse } from '~/types/api'
import { activityPageDepth } from '~/utils/activityPageDepth'
import { appendActivityItems, groupActivityItems } from '~/utils/cinemaActivity'
import { excludedScreenings } from '~/utils/nonFilm'

const props = defineProps<{ slug: string }>()
const api = useMesSeancesApi()
// Capture identity once. Parent keys this component by slug, never by date/view settings.
const activitySlug = props.slug
const PAGE_SIZE = 20
const displayPreferences = useDisplayPreferences()
// Special screenings the account hides everywhere; reduced ones stay here.
const excluded = computed(() =>
  excludedScreenings(displayPreferences.hiddenOnCinemaPages.value),
)
function pageQuery(cursor?: string): TheaterActivityQuery {
  return {
    limit: PAGE_SIZE,
    cursor,
    exclude_special_screenings: excluded.value || undefined,
  }
}
const response = ref<TheaterActivityResponse | null>(null)
const firstError = ref('')
const moreError = ref('')
const morePending = ref(false)
const depth = activityPageDepth(import.meta.client ? window.history : undefined)
const restoring = ref(false)
let restorePages = depth.target
let pagesLoaded = 1
let disposed = false
let requestId = 0
let initialController: AbortController | undefined
let moreController: AbortController | undefined

function invalidateRequests() {
  requestId++
  initialController?.abort()
  moreController?.abort()
}

// Register before async setup yields, including while the first request is pending.
onScopeDispose(() => {
  disposed = true
  invalidateRequests()
})
watch(() => props.slug, invalidateRequests, { flush: 'sync' })

function isCurrentRequest(id: number): boolean {
  return !disposed && props.slug === activitySlug && id === requestId
}

const initial = await useAsyncData(
  `cinema-activity:${activitySlug}`,
  async (_nuxtApp, { signal }) => {
    const id = ++requestId
    initialController?.abort()
    // A new first page replaces the walk that a pending continuation follows.
    moreController?.abort()
    morePending.value = false
    initialController = new AbortController()
    try {
      let page = await api.theaterActivity(
        activitySlug,
        pageQuery(),
        AbortSignal.any([signal, initialController.signal]),
      )
      let loadedPages = 1
      let continuationError = ''
      const cursors = new Set<string>()
      while (
        isCurrentRequest(id) &&
        loadedPages < restorePages &&
        page.next_cursor
      ) {
        const cursor = page.next_cursor
        if (cursors.has(cursor)) break
        cursors.add(cursor)
        try {
          const next = await api.theaterActivity(
            activitySlug,
            pageQuery(cursor),
            AbortSignal.any([signal, initialController.signal]),
          )
          if (!isCurrentRequest(id)) return { response: null, errorMessage: '' }
          page = { ...next, items: appendActivityItems(page.items, next.items) }
          loadedPages++
        } catch (cause) {
          continuationError = getFrenchActivityApiError(cause)
          break
        }
      }
      if (isCurrentRequest(id)) {
        restorePages = 1
        depth.record(loadedPages)
      }
      return {
        response: isCurrentRequest(id) ? page : null,
        errorMessage: '',
        loadedPages,
        continuationError,
      }
    } catch (cause) {
      return {
        response: null,
        errorMessage: isCurrentRequest(id)
          ? getFrenchActivityApiError(cause)
          : '',
      }
    } finally {
      if (isCurrentRequest(id)) restoring.value = false
    }
  },
  { lazy: true, watch: [excluded] },
)

watch(
  initial.data,
  (state) => {
    if (disposed || props.slug !== activitySlug || !state) return
    response.value = state.response
      ? {
          ...state.response,
          items: appendActivityItems([], state.response.items),
        }
      : null
    firstError.value = state.errorMessage
    pagesLoaded = state.loadedPages ?? 1
    moreError.value = state.continuationError ?? ''
  },
  { immediate: true },
)
const firstPending = computed(
  () =>
    restoring.value ||
    initial.status.value === 'pending' ||
    initial.status.value === 'idle',
)
onNuxtReady(() => {
  // Hydration can reuse the server's first page; replay history depth on the client.
  // Wait until hydration ends so refresh cannot reuse that cached first page.
  if (
    !disposed &&
    props.slug === activitySlug &&
    restorePages > 1 &&
    initial.status.value === 'success'
  ) {
    restoring.value = true
    void initial.refresh()
  }
})
const account = useAccountSession()
// A followed cinema shares the account feed's reading state, manual or not.
const reading = useTheaterActivityReading(
  () => response.value?.theater.id ?? '',
  () => response.value?.items ?? [],
)
const manualReading = computed(() => reading.mode.value === 'manual')
const groups = computed(() => {
  const items = response.value?.items ?? []
  if (!manualReading.value) return groupActivityItems(items)
  const states = reading.consulted.value
  return groupActivityItems(
    items.map((item) =>
      item.event_id in states
        ? { ...item, consulted: states[item.event_id] }
        : item,
    ),
  )
})
const visit = useActivityVisit(
  () => (response.value ? `theater:${response.value.theater.id}` : ''),
  () => response.value?.items ?? [],
  () =>
    !!response.value &&
    !firstPending.value &&
    !firstError.value &&
    (reading.mode.value === 'own' || reading.mode.value === 'auto'),
  () => reading.mode.value === 'auto',
)
function retryVisit() {
  if (reading.failed.value) void reading.retry()
  else visit.retry()
}

async function retryInitial() {
  if (disposed || props.slug !== activitySlug || firstPending.value) return
  await initial.refresh()
}

async function loadMore() {
  const cursor = response.value?.next_cursor
  if (!cursor || morePending.value || firstPending.value || disposed) return
  const id = ++requestId
  moreController = new AbortController()
  morePending.value = true
  moreError.value = ''
  try {
    const page = await api.theaterActivity(
      activitySlug,
      pageQuery(cursor),
      moreController.signal,
    )
    if (!isCurrentRequest(id) || response.value?.next_cursor !== cursor) return
    response.value = {
      ...response.value,
      items: appendActivityItems(response.value.items, page.items),
      next_cursor: page.next_cursor,
    }
    depth.record(++pagesLoaded)
  } catch (cause) {
    if (isCurrentRequest(id)) moreError.value = getFrenchActivityApiError(cause)
  } finally {
    if (isCurrentRequest(id)) morePending.value = false
  }
}
</script>

<template>
  <div
    id="cinema-activity"
    class="mt-8"
    :aria-busy="firstPending || morePending"
  >
    <div v-if="firstPending">
      <p role="status" aria-live="polite" class="sr-only">
        Chargement de l’activité…
      </p>
      <ActivityTimelineSkeleton />
    </div>
    <EditorialStatePanel
      v-else-if="firstError || !response"
      semantic="alert"
      size="compact"
      shadow="small"
      class="mx-auto max-w-3xl font-bold"
    >
      <template #icon
        ><AlertTriangle
          :size="30"
          class="text-primary"
          aria-hidden="true"
        /></template
      >
      <template #heading
        ><h3 class="text-2xl font-black">
          Impossible de charger l’activité
        </h3></template
      >
      <p>
        {{ firstError || 'Le service historique ne répond pas. Réessayez.' }}
      </p>
      <template #actions>
        <button type="button" class="editorial-button" @click="retryInitial">
          <RefreshCw :size="17" aria-hidden="true" />
          Réessayer
        </button>
      </template>
    </EditorialStatePanel>
    <template v-else>
      <EditorialStatePanel
        v-if="!response.coverage.history_started_at"
        size="compact"
        shadow="small"
        class="mx-auto max-w-3xl"
      >
        <template #icon
          ><CalendarDays :size="30" aria-hidden="true" /></template
        >
        <template #heading
          ><h3 class="text-2xl font-black">
            Historique en cours d’initialisation
          </h3></template
        >
        <p>
          L’historique commencera après la prochaine synchronisation de ce
          cinéma.
        </p>
      </EditorialStatePanel>
      <EditorialStatePanel
        v-else-if="response.items.length === 0"
        size="compact"
        shadow="small"
        class="mx-auto max-w-3xl"
      >
        <template #icon
          ><CalendarDays :size="30" aria-hidden="true" /></template
        >
        <template #heading
          ><h3 class="text-2xl font-black">
            Aucune nouvelle programmation détectée.
          </h3></template
        >
      </EditorialStatePanel>
      <ActivityTimeline
        v-else
        :groups="groups"
        :theater-id="response.theater.id"
        :date-heading-level="3"
        :previous-last-event-id="visit.previousLastEventID.value"
        :manual-reading="manualReading"
        :reading-disabled="!!reading.pending.value || account.writesBlocked.value"
        :reading-pending="reading.pending.value"
        label="Historique de la programmation"
        @toggle-consulted="reading.toggle"
      />
      <p
        v-if="reading.error.value"
        role="alert"
        class="mt-6 flex max-w-3xl items-start gap-3 border-l-2 border-primary pl-4 text-sm text-primary"
      >
        <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
        <span>{{ reading.error.value }}</span>
      </p>
      <ActivityVisitStatus
        v-if="response.items.length && !manualReading"
        :failed="visit.error.value || reading.failed.value"
        :shared="reading.mode.value === 'auto' ? 'theater' : undefined"
        @retry="retryVisit"
      />
      <div
        v-if="response.next_cursor"
        class="mt-8 flex flex-col items-start gap-4"
      >
        <p
          v-if="moreError"
          role="alert"
          class="flex max-w-3xl items-start gap-3 border-l-2 border-primary pl-4 text-sm text-primary"
        >
          <AlertTriangle :size="20" class="shrink-0" aria-hidden="true" />
          <span>Impossible de charger la suite. {{ moreError }}</span>
        </p>
        <button
          type="button"
          class="editorial-button-outline"
          :disabled="morePending"
          @click="loadMore"
        >
          <LoaderCircle
            v-if="morePending"
            :size="17"
            class="motion-safe:animate-spin"
            aria-hidden="true"
          />
          {{
            morePending ? 'Chargement…' : moreError ? 'Réessayer' : 'Afficher plus'
          }}
        </button>
        <p role="status" aria-live="polite" class="sr-only">
          {{ morePending ? 'Chargement de la suite de l’activité…' : '' }}
        </p>
      </div>
    </template>
  </div>
</template>
