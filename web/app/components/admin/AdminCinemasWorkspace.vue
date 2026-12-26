<script setup lang="ts">
import type { AdminTheater } from '~/types/api'
import type { AdminCinemas } from '~/composables/useAdminCinemas'
import {
  type AdminCinemaChange,
  type AdminCinemaChanges,
  isInFlight,
  isSendable,
} from '~/composables/useAdminCinemaChanges'
import {
  ADMIN_CINEMA_VIEWS,
  cinemaCount,
  inCinemaView,
  namesOnlyCinema,
  searchCinemas,
  sortCinemas,
  type AdminCinemaRouteState,
  type AdminCinemaSort,
} from '~/utils/adminCinemaFilters'
import { cinemaFileMatcher, pastedLink } from '~/utils/adminCinemaFiles'
import { readCinemaPhoto, releaseCinemaPhoto } from '~/utils/adminCinemaPhotos'
import {
  adminCinemaShortcut,
  type AdminCinemaShortcut,
} from '~/utils/adminCinemaShortcuts'
import { adminMovieFocus } from '~/utils/adminMovieShortcuts'
import AdminCinemaFilePanel from './AdminCinemaFilePanel.vue'
import AdminCinemasToolbar from './AdminCinemasToolbar.vue'

const NARROW_VIEWPORT_QUERY = '(max-width: 1023px)'

const savedLabels = {
  photo: 'Photo enregistrée',
  link: 'Photo enregistrée',
  focus: 'Cadrage enregistré',
  remove: 'Photo supprimée',
}

const props = defineProps<{
  inventory: AdminCinemas
  store: AdminCinemaChanges
}>()
/** Whether there are photos to send for other cinemas than the open one. */
const batch = defineModel<boolean>('batch', { required: true })

const route = useRoute()
const { state, update, openOver, closeOver } = useAdminCinemaRoute()
const { items, byId, importsEnabled, loaded, loading, error } = props.inventory
const { changes, byCinema, inFlight, saved } = props.store

const narrowQuery = window.matchMedia(NARROW_VIEWPORT_QUERY)
const narrow = ref(narrowQuery.matches)
const toolbar =
  useTemplateRef<InstanceType<typeof AdminCinemasToolbar>>('toolbar')
const filePanel =
  useTemplateRef<InstanceType<typeof AdminCinemaFilePanel>>('filePanel')
const queueOpen = ref(false)
const currentChangeId = ref<number | null>(null)
/** Cinema shown although it no longer belongs to the view, such as just after a save. */
const kept = ref('')
const reading = ref<{ done: number; total: number } | null>(null)
const notice = ref('')
const dropping = ref(false)
const confirmation = shallowRef<{
  title: string
  text?: string
  names?: string[]
  action: string
  ready?: boolean
  run: () => void
} | null>(null)
let disposed = false

const found = computed(() =>
  searchCinemas(items.value, state.value.q, state.value.provider),
)
const counts = computed(() => {
  if (!loaded.value) return null
  const count = { missing: 0, small: 0, with: 0, all: 0 }
  for (const cinema of found.value)
    for (const view of ADMIN_CINEMA_VIEWS)
      if (inCinemaView(cinema, view)) count[view]++
  return count
})
const cinemas = computed(() => {
  const { view, sort, descending } = state.value
  const shown = found.value.filter((cinema) => inCinemaView(cinema, view))
  const extra = byId.value.get(kept.value)
  if (extra && !shown.includes(extra)) shown.push(extra)
  return sortCinemas(shown, sort, descending)
})
const photos = computed(() => state.value.view !== 'missing')

// Files without a cinema come first: they are the ones waiting for the user.
const queue = computed(() =>
  changes.value.toSorted(
    (a, b) => Number(a.cinema !== null) - Number(b.cinema !== null),
  ),
)
const currentChange = computed(() =>
  queue.value.find(({ id }) => id === currentChangeId.value),
)
const taken = computed(() => new Set(byCinema.value.keys()))

const openId = computed(() =>
  queueOpen.value ? (currentChange.value?.cinema ?? '') : state.value.cinema,
)
const openCinema = computed(() => byId.value.get(openId.value))
const openChange = computed(() =>
  queueOpen.value ? currentChange.value : byCinema.value.get(openId.value),
)
const position = computed(() =>
  queueOpen.value
    ? queue.value.findIndex(({ id }) => id === currentChangeId.value)
    : cinemas.value.findIndex(
        ({ theater_id: id }) => id === state.value.cinema,
      ),
)
const count = computed(() =>
  queueOpen.value ? queue.value.length : cinemas.value.length,
)
const failures = computed(() =>
  changes.value.filter(
    (change) => change.state === 'failed' && change.cinema !== openId.value,
  ),
)
const showQueue = computed(
  () =>
    !narrow.value &&
    (queueOpen.value ||
      changes.value.some(
        (change) =>
          change.state !== 'sending' &&
          (change.cinema === null || change.cinema !== openId.value),
      )),
)
watch(showQueue, (shown) => (batch.value = shown), { immediate: true })

const status = computed(() => {
  if (reading.value)
    return `Lecture ${reading.value.done + 1} / ${reading.value.total}`
  const sent = saved.value.length
  if (inFlight.value.length)
    return sent + inFlight.value.length > 1
      ? `Envoi ${sent + 1} / ${sent + inFlight.value.length}`
      : 'Envoi…'
  if (notice.value) return notice.value
  if (sent > 1) return `${cinemaCount(sent)} modifications enregistrées`
  const [last] = saved.value
  return last
    ? `${savedLabels[last.kind]} : ${byId.value.get(last.cinema)?.name ?? ''}`
    : ''
})

function open(cinema: string) {
  notice.value = ''
  if (cinema !== kept.value) kept.value = ''
  if (narrow.value && !state.value.cinema) openOver(cinema)
  else update({ cinema })
}

function openFirst() {
  const first = cinemas.value[0]?.theater_id ?? ''
  if (!narrow.value) update({ cinema: first })
}

function openQueue(id?: number) {
  notice.value = ''
  queueOpen.value = true
  currentChangeId.value = id ?? queue.value[0]?.id ?? null
}

function openFailure() {
  const [failed] = failures.value
  if (!failed) return
  if (!narrow.value) openQueue(failed.id)
  else if (failed.cinema) open(failed.cinema)
}

function changeFilters(patch: Partial<AdminCinemaRouteState>) {
  notice.value = ''
  queueOpen.value = false
  kept.value = ''
  update(patch)
  // The panel follows the list, unless its cinema is still in it.
  const listed = cinemas.value.some(
    ({ theater_id: id }) => id === state.value.cinema,
  )
  if (!listed) openFirst()
}

function resetFilters() {
  changeFilters({ q: '', provider: '' })
}

function changeSort(sort: AdminCinemaSort, descending: boolean) {
  update({ sort, descending })
}

/** What to open after the current row, read before a save changes the list. */
function following(delta: -1 | 1): () => void {
  if (queueOpen.value) {
    const next = queue.value[position.value + delta]
    return next ? () => (currentChangeId.value = next.id) : () => {}
  }
  const next = cinemas.value[position.value + delta]
  return next ? () => open(next.theater_id) : () => {}
}

function send(ids: number[], next?: () => void) {
  notice.value = ''
  void props.store.send(ids)
  next?.()
}

/** Sends changes, once the loss of the current photos is confirmed. */
function requestSend(list: AdminCinemaChange[], next?: () => void) {
  const ready = list.filter(isSendable)
  if (!ready.length) return
  const ids = ready.map(({ id }) => id)
  const replaced = ready.flatMap(({ kind, cinema }) => {
    const item = cinema === null ? undefined : byId.value.get(cinema)
    return (kind === 'photo' || kind === 'link') && item?.image
      ? [item.name]
      : []
  })
  if (!replaced.length) return send(ids, next)
  const several = replaced.length > 1
  confirmation.value = {
    title: several
      ? `Remplacer ${cinemaCount(replaced.length, 'photo')} ?`
      : 'Remplacer la photo ?',
    text: several
      ? 'Les photos actuelles ne seront pas conservées.'
      : `La photo actuelle de ${replaced[0]} ne sera pas conservée.`,
    names: several ? replaced : undefined,
    action: 'Remplacer',
    ready: true,
    run: () => send(ids, next),
  }
}

function save(next: boolean) {
  const change = openChange.value
  if (!change || !isSendable(change)) return
  requestSend([change], next ? following(1) : undefined)
}

function sendAll() {
  requestSend(changes.value)
}

function clearAll() {
  confirmation.value = {
    title: `Retirer ${cinemaCount(changes.value.length, 'modification')} ?`,
    text: 'Rien ne sera envoyé.',
    action: 'Tout retirer',
    run: props.store.clear,
  }
}

function removePhoto() {
  const cinema = openCinema.value
  if (!cinema?.image) return
  confirmation.value = {
    title: 'Supprimer la photo ?',
    text: `La photo de ${cinema.name} ne sera pas conservée.`,
    action: 'Supprimer',
    run: () => {
      const change = props.store.replace(cinema.theater_id, { kind: 'remove' })
      if (change) send([change.id])
    },
  }
}

function confirm() {
  const run = confirmation.value?.run
  confirmation.value = null
  run?.()
}

function cancelChange() {
  if (openChange.value) props.store.remove(openChange.value.id)
}

function setLink(url: string) {
  const cinema = openId.value
  const change = byCinema.value.get(cinema)
  if (!cinema) return
  if (!url) {
    if (change?.kind === 'link') props.store.remove(change.id)
  } else if (change?.kind !== 'link')
    props.store.replace(cinema, { kind: 'link', source: url })
  else if (!isInFlight(change))
    Object.assign(change, { source: url, state: 'ready', error: '' })
}

async function setFile(file: File) {
  const cinema = openId.value
  if (!cinema) return addFiles([file])
  notice.value = ''
  try {
    const photo = await readCinemaPhoto(file)
    if (disposed || !props.store.setPhoto(cinema, photo))
      releaseCinemaPhoto(photo)
  } catch (cause) {
    notice.value = cause instanceof Error ? cause.message : ''
  }
}

/** Adds files one by one: decoding several large photos at once is slow. */
async function addFiles(files: File[]) {
  if (!files.length || reading.value) return
  notice.value = ''
  const match = cinemaFileMatcher(items.value)
  reading.value = { done: 0, total: files.length }
  let first: number | undefined
  for (const file of files) {
    let added: AdminCinemaChange
    try {
      const photo = await readCinemaPhoto(file)
      if (disposed) return releaseCinemaPhoto(photo)
      added = props.store.addPhoto(photo, match(file.name)?.theater_id ?? null)
    } catch (cause) {
      if (disposed) return
      added = props.store.addUnreadable(
        file.name,
        cause instanceof Error ? cause.message : '',
      )
    }
    reading.value.done++
    if (first !== undefined) continue
    first = added.id
    openQueue(first)
  }
  reading.value = null
  // Files left to associate come first in the list.
  if (currentChangeId.value === first)
    currentChangeId.value = queue.value[0]?.id ?? null
}

function associate(cinema: string | null) {
  if (currentChange.value) props.store.associate(currentChange.value.id, cinema)
}

// The queue moves on by itself when a photo is sent or removed.
watch(queue, (list, previous) => {
  if (!queueOpen.value) return
  if (!list.length) {
    if (reading.value) return
    queueOpen.value = false
    if (!openCinema.value) openFirst()
    return
  }
  if (list.some(({ id }) => id === currentChangeId.value)) return
  const index = previous.findIndex(({ id }) => id === currentChangeId.value)
  currentChangeId.value =
    list[Math.min(Math.max(index, 0), list.length - 1)]?.id ?? null
})

// The open cinema keeps its row when a save makes it leave the view.
watch(
  () => openCinema.value,
  (cinema, previous) => {
    if (
      cinema &&
      previous?.theater_id === cinema.theater_id &&
      cinema.image_revision !== previous.image_revision
    )
      kept.value = cinema.theater_id
  },
  { flush: 'sync' },
)

async function refresh() {
  notice.value = ''
  await props.inventory.load()
}

async function start() {
  if (!(await props.inventory.load()) || disposed) return
  const { cinema } = state.value
  if (cinema && byId.value.has(cinema)) {
    if (cinemas.value.some(({ theater_id: id }) => id === cinema)) return
    if (namesOnlyCinema(route.query)) update({ view: 'all' })
    else kept.value = cinema
    return
  }
  if (cinema) {
    notice.value = 'Cinéma introuvable'
    update({ cinema: '' })
  }
  openFirst()
}

function run(shortcut: AdminCinemaShortcut) {
  if (shortcut.kind === 'step') following(shortcut.delta)()
  else if (shortcut.kind === 'save-next') save(!narrow.value)
  else if (shortcut.kind === 'send-all') sendAll()
  else if (queueOpen.value) filePanel.value?.focusSearch()
  else toolbar.value?.focusSearch()
}

/** Whether a dialog other than the phone panel covers the page. */
function covered(): boolean {
  return !!document.querySelector('dialog[open]:not([data-cinema-dialog])')
}

function onKeydown(event: KeyboardEvent) {
  const shortcut = adminCinemaShortcut(event)
  if (!shortcut || event.defaultPrevented) return
  // Ctrl+S never opens the browser's own dialog here, even when it sends nothing.
  if (shortcut.kind === 'send-all') event.preventDefault()
  if (covered()) return
  const saving = shortcut.kind === 'save-next' || shortcut.kind === 'send-all'
  const focus = adminMovieFocus(event.target)
  if (!saving && (narrow.value || focus === 'text' || focus === 'list')) return
  event.preventDefault()
  if (!event.repeat || shortcut.kind === 'step') run(shortcut)
}

function onPaste(event: ClipboardEvent) {
  if (covered() || !event.clipboardData) return
  const images = [...event.clipboardData.files].filter(({ type }) =>
    type.startsWith('image/'),
  )
  if (images.length) {
    event.preventDefault()
    receive(images)
    return
  }
  if (adminMovieFocus(event.target) === 'text') return
  const url = pastedLink(event.clipboardData.getData('text/plain'))
  if (!url || !openId.value) return
  event.preventDefault()
  if (importsEnabled.value) setLink(url)
  else notice.value = 'Import par lien indisponible'
}

/** One file is for the open cinema, several are a batch. */
function receive(files: File[]) {
  if (files.length === 1 && !(queueOpen.value && !openId.value))
    void setFile(files[0]!)
  else void addFiles(files)
}

const holdsFiles = (event: DragEvent) =>
  !!event.dataTransfer?.types.includes('Files')

function onDragOver(event: DragEvent) {
  if (!holdsFiles(event)) return
  // Without this, the browser would open the file instead of the page.
  event.preventDefault()
  dropping.value = !covered()
}

function onDragLeave(event: DragEvent) {
  if (!event.relatedTarget) dropping.value = false
}

function onDrop(event: DragEvent) {
  if (!holdsFiles(event)) return
  event.preventDefault()
  dropping.value = false
  const files = [...(event.dataTransfer?.files ?? [])]
  if (files.length && !covered()) receive(files)
}

function onViewportChange() {
  narrow.value = narrowQuery.matches
  if (narrow.value) {
    queueOpen.value = false
    update({ cinema: '' })
  } else if (!state.value.cinema) openFirst()
}

onMounted(() => {
  narrowQuery.addEventListener('change', onViewportChange)
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('paste', onPaste)
  window.addEventListener('dragover', onDragOver)
  window.addEventListener('dragleave', onDragLeave)
  window.addEventListener('drop', onDrop)
  void start()
})
onBeforeUnmount(() => {
  disposed = true
  narrowQuery.removeEventListener('change', onViewportChange)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('paste', onPaste)
  window.removeEventListener('dragover', onDragOver)
  window.removeEventListener('dragleave', onDragLeave)
  window.removeEventListener('drop', onDrop)
})

const panelProps = computed(() => {
  const cinema: AdminTheater | undefined = openCinema.value
  return cinema
    ? {
        cinema,
        change: openChange.value,
        importsEnabled: importsEnabled.value,
        batch: queueOpen.value,
        narrow: narrow.value,
        position: position.value,
        count: count.value,
      }
    : null
})
const panelEvents = {
  step: (delta: -1 | 1) => following(delta)(),
  back: closeOver,
  file: setFile,
  link: setLink,
  focus: (focus: Parameters<typeof props.store.setFocus>[1]) =>
    props.store.setFocus(openId.value, focus),
  cancel: cancelChange,
  remove: removePhoto,
  save,
  detach: () => associate(null),
  refresh,
}

defineExpose({ sendAll, clearAll })
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3.5">
    <AdminCinemasToolbar
      ref="toolbar"
      :state="state"
      :counts="counts"
      :queued="showQueue ? changes.length : null"
      :queue-open="queueOpen"
      :narrow="narrow"
      :loading="loading"
      @change="changeFilters"
      @queue="openQueue()"
      @files="addFiles"
      @refresh="refresh"
    />

    <div
      v-if="error"
      class="editorial-alert flex flex-wrap items-center justify-between gap-3 px-4 py-2"
      role="alert"
    >
      {{ error }}
      <button type="button" class="editorial-button-outline" @click="start">
        Réessayer
      </button>
    </div>

    <div
      class="grid min-h-0 min-w-0 flex-1 gap-[18px] lg:grid-cols-[380px_minmax(0,1fr)] xl:grid-cols-[470px_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)] lg:pr-[5px] lg:pb-[5px] min-[100rem]:grid-cols-[720px_minmax(0,1fr)] min-[100rem]:gap-5"
    >
      <section
        class="flex min-h-0 min-w-0 flex-col border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a] max-lg:self-start"
        aria-label="Liste"
      >
        <AdminCinemaQueueList
          v-if="queueOpen"
          :changes="queue"
          :cinemas="byId"
          :current="currentChangeId"
          @open="currentChangeId = $event"
          @remove="store.remove($event)"
        />
        <div
          v-else-if="!loaded && !error"
          class="grid flex-1 content-start gap-3 p-3.5"
          role="status"
        >
          <AdminSkeletonRows label="Chargement des cinémas…" :rows="10" />
        </div>
        <div
          v-else-if="!cinemas.length"
          class="flex flex-1 flex-col items-start gap-3 p-4 text-sm"
          role="status"
        >
          <template v-if="loaded">
            Aucun cinéma ne correspond aux filtres
            <button
              v-if="state.q || state.provider"
              type="button"
              class="editorial-button-outline"
              @click="resetFilters"
            >
              Réinitialiser les filtres
            </button>
          </template>
        </div>
        <AdminCinemaList
          v-else
          :key="state.view"
          :cinemas="cinemas"
          :current="state.cinema"
          :changes="byCinema"
          :photos="photos"
          :sort="state.sort"
          :descending="state.descending"
          @open="open"
          @sort="changeSort"
        />
        <div
          class="flex min-h-10 shrink-0 items-center justify-between gap-3 border-t-2 border-ink bg-surface px-3.5 py-1.5 font-mono text-xs font-bold max-lg:sticky max-lg:bottom-0"
        >
          <span class="whitespace-nowrap tabular-nums"
            ><template v-if="!narrow"
              >{{ cinemaCount(position + 1) }}
              /
            </template>{{ cinemaCount(count)
            }}<template v-if="narrow">
              cinéma{{ count > 1 ? 's' : '' }}</template
            ></span
          >
          <span class="flex min-w-0 items-center gap-3">
            <span class="truncate font-sans font-semibold" role="status">{{
              status
            }}</span>
            <button
              v-if="failures.length"
              type="button"
              class="shrink-0 cursor-pointer text-primary underline underline-offset-2"
              @click="openFailure"
            >
              {{ cinemaCount(failures.length, 'échec') }} · Voir
            </button>
          </span>
        </div>
      </section>

      <template v-if="!narrow">
        <AdminCinemaPanel
          v-if="panelProps"
          v-bind="panelProps"
          :class="{ 'outline-4 outline-offset-4 outline-accent outline-dashed': dropping }"
          v-on="panelEvents"
        />
        <AdminCinemaFilePanel
          v-else-if="queueOpen && currentChange"
          ref="filePanel"
          :change="currentChange"
          :cinemas="items"
          :taken="taken"
          :position="position"
          :count="count"
          @step="following($event)()"
          @associate="associate"
          @remove="cancelChange"
        />
        <section
          v-else
          class="border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a]"
          aria-label="Aucun cinéma ouvert"
        />
      </template>
    </div>

    <AdminCinemaDialog
      v-if="narrow && panelProps"
      :label="panelProps.cinema.name"
      @close="closeOver"
    >
      <AdminCinemaPanel v-bind="panelProps" v-on="panelEvents" />
    </AdminCinemaDialog>

    <AdminCinemaConfirmDialog
      v-if="confirmation"
      :title="confirmation.title"
      :text="confirmation.text"
      :names="confirmation.names"
      :action="confirmation.action"
      :ready="confirmation.ready"
      @cancel="confirmation = null"
      @confirm="confirm"
    />
  </div>
</template>
