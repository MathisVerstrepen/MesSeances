<script setup lang="ts">
import { AlertTriangle, ArrowLeft, RefreshCw } from '@lucide/vue'
import AdminLocationSheet from '~/components/admin/AdminLocationSheet.vue'
import { useAdminTheaterLocations } from '~/composables/useAdminTheaterLocations'
import { useAdminTheaterPosition } from '~/composables/useAdminTheaterPosition'
import type { AdminTheaterPosition, Provider } from '~/types/api'
import { parseCinemaProvider } from '~/utils/adminCinemaFilters'
import {
  batchAction,
  filterLocations,
  followingId,
  formatMove,
  geocodingScope,
  isLongMove,
  isTrustedInBatch,
  moveDistanceKm,
  type AdminLocationReason,
  type AdminLocationView,
} from '~/utils/adminTheaterLocations'
import {
  CANDIDATE_SHORTCUTS,
  readLocationShortcut,
  type LocationShortcutFocus,
} from '~/utils/adminTheaterLocationShortcuts'
import { createOverlayHistory } from '~/utils/overlayHistory'
import {
  enumQueryValue,
  mergeOwnedQuery,
  queriesEqual,
  singularQueryValue,
} from '~/utils/routeQuery'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Localisations des cinémas - MesSeances' })

const api = useMesSeancesApi()
const route = useRoute()
const router = useRouter()

const {
  items,
  loaded,
  loading,
  loadError,
  job,
  jobError,
  starting,
  endedJobId,
  load,
  patch,
  loadJob,
  start,
  dispose,
} = useAdminTheaterLocations(api)

const view = ref<AdminLocationView>('todo')
const search = ref('')
const provider = ref<Provider | ''>('')
const reason = ref<AdminLocationReason>('')
const openId = ref<string | null>(null)
const focusedId = ref<string | null>(null)
const checked = ref(new Set<string>())
const message = ref('')
const unknownCinema = ref(false)
const confirmingMove = ref<{ next: boolean } | null>(null)
const besideList = ref(true)
const batchSaving = ref(false)
const batchProgress = ref(0)
const batchErrors = ref(new Map<string, string>())
const toolbar = useTemplateRef<{ focusSearch: () => void }>('toolbar')
const panel = useTemplateRef<{ focusTitle: () => void }>('panel')

const openItem = computed(
  () => items.value.find((item) => item.theater_id === openId.value) ?? null,
)
const position = useAdminTheaterPosition(api, openItem)
const { choice, point, saving, drafts } = position

const rows = computed(() =>
  filterLocations(
    items.value,
    {
      view: view.value,
      search: search.value,
      provider: provider.value,
      reason: reason.value,
    },
    openId.value,
  ),
)
const openIndex = computed(() =>
  rows.value.findIndex((row) => row.theater_id === openId.value),
)
const currentId = computed(() =>
  rows.value.some((row) => row.theater_id === focusedId.value)
    ? focusedId.value
    : (rows.value[0]?.theater_id ?? null),
)
const unsavedIds = computed(() => new Set(drafts.keys()))
const batchRows = computed(() =>
  rows.value.filter((row) => batchAction(row) !== null),
)
const checkedRows = computed(() =>
  batchRows.value.filter((row) => checked.value.has(row.theater_id)),
)
const batchOpen = computed(
  () => besideList.value && checkedRows.value.length > 0,
)
/** The map shows the filtered list; what is to be done has no position yet. */
const mapItems = computed(() =>
  openItem.value || view.value === 'todo' ? items.value : rows.value,
)
const emptyText = computed(() => {
  if (search.value || provider.value || reason.value)
    return 'Aucun cinéma pour ces filtres.'
  return view.value === 'todo'
    ? 'Tous les cinémas ont une position.'
    : 'Rien à vérifier.'
})

function findRow(id: string): HTMLElement | null {
  return document.querySelector<HTMLElement>(
    `[data-location-id="${CSS.escape(id)}"]`,
  )
}

async function focusRow(id: string) {
  focusedId.value = id
  await nextTick()
  const row = findRow(id)
  row?.focus({ preventScroll: true })
  row?.scrollIntoView({ block: 'nearest' })
}

function openCinema(id: string) {
  message.value = ''
  unknownCinema.value = false
  checked.value = new Set()
  focusedId.value = id
  openId.value = id
}

function closePanel() {
  const id = openId.value
  if (!id) return
  openId.value = null
  void focusRow(id)
}

function step(offset: number) {
  const ids = rows.value.map((row) => row.theater_id)
  const id = openId.value ? ids[openIndex.value + offset] : currentId.value
  if (!id) return
  openCinema(id)
  void focusRow(id)
}

/** The list keeps its tab stop on the last cinema when the next one opens. */
async function showSaved(
  saved: { id: string; change: Partial<AdminTheaterPosition> },
  next: boolean,
) {
  const name = openItem.value?.name ?? ''
  const following = next ? followingId(rows.value, saved.id) : saved.id
  // The next cinema of the list, not one the filters keep only while open.
  const active = document.activeElement
  if (next) openId.value = following
  patch(saved.id, saved.change)
  if (!next) position.settle()
  message.value = `${name} enregistré`
  await nextTick()
  if (following && openId.value === following) {
    focusedId.value = following
    findRow(following)?.scrollIntoView({ block: 'nearest' })
  }
  if (!active?.isConnected || document.activeElement === document.body) {
    if (openId.value) panel.value?.focusTitle()
    else if (currentId.value) void focusRow(currentId.value)
  }
  void load()
}

async function saveNow(next: boolean, confirmCurrent: boolean) {
  const saved = await position.save(confirmCurrent)
  if (saved === 'conflict') await load()
  else if (saved) await showSaved(saved, next)
}

function requestSave(next: boolean) {
  const item = openItem.value
  if (!item || saving.value || !point.value) return
  if (choice.value.kind === 'current') return requestVerify(next)
  if (isLongMove(item, point.value)) confirmingMove.value = { next }
  else void saveNow(next, false)
}

function requestVerify(next: boolean) {
  const item = openItem.value
  if (!item || saving.value || !item.updated_at) return
  if (item.check || (!item.published && item.latitude !== undefined))
    void saveNow(next, true)
}

function confirmMove() {
  const next = confirmingMove.value?.next ?? false
  confirmingMove.value = null
  void saveNow(next, false)
}

function toggleChecked(id: string) {
  if (batchSaving.value) return
  message.value = ''
  openId.value = null
  const next = new Set(checked.value)
  if (!next.delete(id)) next.add(id)
  checked.value = next
}

function toggleAll() {
  if (batchSaving.value) return
  const trusted = batchRows.value.filter(isTrustedInBatch)
  const all = trusted.every((row) => checked.value.has(row.theater_id))
  openId.value = null
  message.value = ''
  checked.value = new Set(
    all && checked.value.size ? [] : trusted.map((row) => row.theater_id),
  )
}

function startGeocoding() {
  message.value = ''
  void start()
}

watch(batchOpen, (open) => {
  if (!open) batchErrors.value = new Map()
})

/** One request per cinema: a refusal leaves the others saved. */
async function saveChecked() {
  if (batchSaving.value || !checkedRows.value.length) return
  const targets = [...checkedRows.value]
  const errors = new Map<string, string>()
  batchSaving.value = true
  batchProgress.value = 0
  batchErrors.value = errors
  message.value = ''
  const settled = new Map<string, Partial<AdminTheaterPosition>>()
  for (const item of targets) {
    const id = item.provider_theater_id
    const input = { expected_updated_at: item.updated_at ?? '' }
    try {
      const response =
        batchAction(item) === 'accept'
          ? await api.adminAcceptTheaterLocationSuggestion(
              item.provider,
              id,
              input,
            )
          : await api.adminVerifyTheaterLocation(item.provider, id, input)
      settled.set(item.theater_id, { updated_at: response.updated_at })
    } catch (cause) {
      errors.set(
        item.theater_id,
        getApiErrorStatus(cause) === 409
          ? 'Modifiée entre-temps : à revoir.'
          : getFrenchAdminApiError(cause),
      )
    }
    batchProgress.value += 1
  }
  await load()
  batchSaving.value = false
  batchErrors.value = new Map(errors)
  checked.value = new Set(errors.keys())
  const count = settled.size
  message.value = count
    ? `${count} ${count > 1 ? 'enregistrées' : 'enregistrée'}`
    : ''
  await nextTick()
  if (document.activeElement === document.body && currentId.value)
    void focusRow(currentId.value)
}

function readFocus(target: EventTarget | null): LocationShortcutFocus {
  if (!(target instanceof Element)) return 'other'
  if (target.closest('[data-location-map]')) return 'map'
  if (
    target.closest(
      'input:not([type="checkbox"]), textarea, select, [contenteditable]',
    )
  )
    return 'field'
  return target.closest('button, a, summary, input') ? 'control' : 'other'
}

function isBlockedByDialog(): boolean {
  return [...document.querySelectorAll('dialog[open]')].some(
    (dialog) => !dialog.querySelector('[data-location-map]'),
  )
}

function closeOrCancel() {
  if (checked.value.size) {
    if (!batchSaving.value) checked.value = new Set()
  } else if (openId.value && !position.cancelChoice()) closePanel()
}

function runShortcut(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  const shortcut = readLocationShortcut(event, readFocus(event.target))
  if (!shortcut) return
  // The browser never offers to save the page itself.
  if (shortcut === 'save') event.preventDefault()
  if (!loaded.value || isBlockedByDialog()) return
  const row = document.activeElement?.closest<HTMLElement>('[data-location-id]')
  if (shortcut === 'select' && !row) return
  event.preventDefault()
  const candidate = CANDIDATE_SHORTCUTS.findIndex((item) => item === shortcut)
  if (candidate >= 0) position.chooseCandidate(candidate)
  else if (shortcut === 'previous') step(-1)
  else if (shortcut === 'next') step(1)
  else if (shortcut === 'search') toolbar.value?.focusSearch()
  else if (shortcut === 'close') closeOrCancel()
  else if (shortcut === 'select') {
    const item = batchRows.value.find(
      (batchRow) => batchRow.theater_id === row?.dataset.locationId,
    )
    if (item) toggleChecked(item.theater_id)
  } else if (shortcut === 'open') {
    if (currentId.value) openCinema(currentId.value)
    void nextTick(() => panel.value?.focusTitle())
  } else if (batchOpen.value) void saveChecked()
  else requestSave(shortcut === 'save-next')
}

/** What is to be done, or every cinema when nothing is. */
function firstView(): AdminLocationView {
  return items.value.some((item) => item.issue) ? 'todo' : 'all'
}

function requestedView(): AdminLocationView | undefined {
  return enumQueryValue(singularQueryValue(route.query.view), [
    'todo',
    'check',
    'all',
  ])
}

// The address names the open cinema, the source and the list, so that other admin pages
// can link to them and a reload comes back here.
const ownedQuery = computed(() =>
  mergeOwnedQuery(route.query, ['cinema', 'source', 'view'], {
    cinema: openId.value ?? undefined,
    source: provider.value || undefined,
    // An open cinema brings its own list.
    view: openId.value || view.value === firstView() ? undefined : view.value,
  }),
)
watch(ownedQuery, (query) => {
  if (loaded.value && !queriesEqual(query, route.query))
    void router.replace({ query })
})

/** Shows the cinema of the address, in the list that holds it. */
function openRequested(): boolean {
  const id = singularQueryValue(route.query.cinema)
  if (!id) return false
  const item = items.value.find((candidate) => candidate.theater_id === id)
  unknownCinema.value = !item
  if (!item) return false
  view.value = item.issue ? 'todo' : item.check ? 'check' : 'all'
  openCinema(id)
  void nextTick(() => {
    const row = findRow(id)
    const list = row?.closest('[role="grid"]')
    // Only the list moves, not the page.
    if (row && list) list.scrollTop = row.offsetTop - list.clientHeight / 2
  })
  return true
}

const stopFirstLoad = watch(loaded, () => {
  stopFirstLoad()
  provider.value = parseCinemaProvider(singularQueryValue(route.query.source))
  if (openRequested()) return
  view.value = requestedView() ?? firstView()
})

watch(
  () => route.query.cinema,
  (id) => {
    if (loaded.value && id && id !== openId.value) openRequested()
  },
)
watch(
  () => route.query.view,
  () => {
    const requested = requestedView()
    if (loaded.value && requested && !openId.value) view.value = requested
  },
)
watch(view, () => {
  reason.value = ''
  checked.value = new Set()
  if (openItem.value && !drafts.has(openItem.value.theater_id)) {
    const kept = filterLocations(items.value, {
      view: view.value,
      search: '',
      provider: '',
      reason: '',
    })
    if (!kept.includes(openItem.value)) openId.value = null
  }
})
/** A cinema that left the schedule closes; its row left the list. */
watch(items, () => {
  if (openId.value && !openItem.value) openId.value = null
})

// Back closes the cinema on a narrow screen.
const history = createOverlayHistory(
  import.meta.client ? window : undefined,
  'adminLocation',
  () => {
    openId.value = null
  },
)
const sheetOpen = computed(() => !besideList.value && openItem.value !== null)
watch(sheetOpen, (open) => {
  if (open) history.show(openId.value ?? '')
  else history.hide()
})

const LEAVE_MESSAGE = 'Un point choisi n’est pas enregistré. Quitter la page ?'
function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (drafts.size || batchSaving.value) event.preventDefault()
}
onBeforeRouteLeave(
  () => !(drafts.size || batchSaving.value) || window.confirm(LEAVE_MESSAGE),
)

/** A run may have started after a synchronization. */
function refreshWhenVisible() {
  if (document.visibilityState === 'visible') void loadJob()
}

let wide: MediaQueryList | undefined
const readWidth = () => {
  besideList.value = wide?.matches ?? true
}
onMounted(() => {
  wide = window.matchMedia('(min-width: 1024px)')
  wide.addEventListener('change', readWidth)
  readWidth()
  window.addEventListener('keydown', runShortcut)
  window.addEventListener('beforeunload', warnBeforeUnload)
  document.addEventListener('visibilitychange', refreshWhenVisible)
  void load()
  void loadJob()
})
onBeforeUnmount(() => {
  dispose()
  position.dispose()
  history.dispose()
  wide?.removeEventListener('change', readWidth)
  window.removeEventListener('keydown', runShortcut)
  window.removeEventListener('beforeunload', warnBeforeUnload)
  document.removeEventListener('visibilitychange', refreshWhenVisible)
})
</script>

<template>
  <main
    class="flex flex-col px-4 pt-2 pb-5 lg:h-[calc(100dvh-74px)] lg:min-h-[560px] lg:px-6"
  >
    <AdminLocationsHeader
      class="shrink-0"
      :job="job"
      :job-error="jobError"
      :starting="starting"
      :just-ended="job !== null && job.id === endedJobId"
      :scope="geocodingScope(items)"
      :loaded="loaded"
      :message="message"
      @start="startGeocoding"
      @reload="loadJob"
    >
      <NuxtLink
        to="/admin"
        class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold text-ink underline underline-offset-4 hover:text-primary"
      >
        <ArrowLeft :size="16" aria-hidden="true" />
        Administration
      </NuxtLink>
      <h1
        class="w-full editorial-heading text-2xl leading-[1.05] tracking-[-0.05em] sm:w-auto lg:text-[28px]"
      >
        Localisations des cinémas
      </h1>
    </AdminLocationsHeader>

    <div
      v-if="loadError || unknownCinema"
      class="editorial-alert mt-2 flex shrink-0 flex-wrap items-center gap-x-3 px-3 py-1"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p>{{ loadError || 'Ce cinéma n’existe pas ou plus.' }}</p>
      <button
        v-if="loadError"
        type="button"
        class="inline-flex min-h-11 items-center gap-2 font-semibold underline underline-offset-2 disabled:opacity-50 lg:min-h-8"
        :disabled="loading"
        @click="load"
      >
        <RefreshCw :size="16" aria-hidden="true" />
        Réessayer
      </button>
    </div>

    <EditorialStatePanel
      v-if="!loaded && !loadError"
      class="mt-3"
      semantic="status"
      live="polite"
      size="compact"
      shadow="small"
    >
      <AdminSkeletonRows label="Chargement des cinémas…" :rows="6" />
    </EditorialStatePanel>

    <template v-else-if="loaded">
      <AdminLocationsToolbar
        ref="toolbar"
        v-model:view="view"
        v-model:search="search"
        v-model:provider="provider"
        v-model:reason="reason"
        class="mt-2 mb-3.5 shrink-0"
        :items="items"
      />
      <div
        class="grid min-h-0 flex-1 gap-5 pr-[5px] lg:grid-cols-[minmax(0,42fr)_minmax(0,58fr)]"
      >
        <AdminLocationsTable
          :rows="rows"
          :view="view"
          :open-id="openId"
          :current-id="currentId"
          :checked="checked"
          :unsaved="unsavedIds"
          :saving="batchSaving"
          class="self-start lg:max-h-full lg:self-stretch"
          @open="openCinema"
          @focused="focusedId = $event"
          @check="toggleChecked"
          @check-all="toggleAll"
        >
          <template #empty>{{ emptyText }}</template>
        </AdminLocationsTable>

        <LazyAdminLocationBatch
          v-if="batchOpen"
          class="border-2 border-ink shadow-[5px_5px_0_#27272a]"
          :rows="batchRows"
          :checked="checked"
          :saving="batchSaving"
          :progress="batchProgress"
          :errors="batchErrors"
          @check="toggleChecked"
          @clear="checked = new Set()"
          @save="saveChecked"
        />
        <component
          :is="besideList ? 'div' : AdminLocationSheet"
          v-else-if="besideList || sheetOpen"
          :label="openItem?.name ?? ''"
          :class="besideList ? 'flex min-h-0 min-w-0 border-2 border-ink shadow-[5px_5px_0_#27272a]' : ''"
          @close="closePanel"
        >
          <AdminLocationPanel
            ref="panel"
            :class="besideList ? 'flex-1' : 'min-h-dvh'"
            :items="mapItems"
            :open="openItem"
            :position="position"
            :has-previous="openIndex > 0"
            :has-next="openIndex < rows.length - 1"
            :stacked="!besideList"
            @open="openCinema"
            @step="step"
            @close="closePanel"
            @save="requestSave"
            @verify="requestVerify"
          />
        </component>
      </div>
    </template>

    <AdminLocationMoveDialog
      v-if="confirmingMove && openItem"
      :name="openItem.name"
      :distance="formatMove(moveDistanceKm(openItem, point) ?? 0)"
      @cancel="confirmingMove = null"
      @confirm="confirmMove"
    />
  </main>
</template>
