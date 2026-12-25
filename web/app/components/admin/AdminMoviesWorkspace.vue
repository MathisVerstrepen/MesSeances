<script setup lang="ts">
import type { AdminMovieItem, AdminMovieTotals } from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import {
  adminMovieFocus,
  adminMovieShortcut,
  adminMovieShortcutAllowed,
  type AdminMovieShortcut,
} from '~/utils/adminMovieShortcuts'
import AdminMovieDialog from './AdminMovieDialog.vue'
import AdminMoviePanel from './AdminMoviePanel.vue'
import AdminMovieSelectionPanel from './AdminMovieSelectionPanel.vue'
import AdminMoviesToolbar from './AdminMoviesToolbar.vue'
import AdminMoviesGrid from './AdminMoviesGrid.client.vue'

const NARROW_VIEWPORT_QUERY = '(max-width: 1023px)'

const props = defineProps<{ drafts: AdminMovieDrafts }>()
const emit = defineEmits<{ saveAll: [] }>()

const api = useMesSeancesApi()
const route = useAdminMovieRoute()
const { state } = route

const narrowQuery = window.matchMedia(NARROW_VIEWPORT_QUERY)
const narrow = ref(narrowQuery.matches)
const panelOpen = ref(!narrowQuery.matches)
const currentId = ref<string | null>(null)
const selected = shallowRef<AdminMovieItem[]>([])
const totals = shallowRef<AdminMovieTotals | null>(null)
const toolbar = ref<InstanceType<typeof AdminMoviesToolbar> | null>(null)
const grid = ref<InstanceType<typeof AdminMoviesGrid> | null>(null)
const panel = ref<InstanceType<typeof AdminMoviePanel> | null>(null)

const current = computed(() =>
  currentId.value ? props.drafts.items.get(currentId.value) : undefined,
)
const selectedItems = computed(() =>
  selected.value.map((item) => props.drafts.items.get(item.id) ?? item),
)

function openMovie(id: string, clicked: boolean) {
  currentId.value = id
  if (!clicked) return
  grid.value?.deselect()
  panelOpen.value = true
}

function selectMovies(items: AdminMovieItem[]) {
  selected.value = items
  if (items.length) panelOpen.value = true
}

/** The panel follows the list: its first film, unless one of it is open. */
function onLoaded(items: AdminMovieItem[]) {
  if (narrow.value || items.some(({ id }) => id === currentId.value)) return
  currentId.value = items[0]?.id ?? null
}

async function refreshTotals() {
  try {
    const response = await api.adminMovies({
      limit: 1,
      offset: 0,
      override_status: 'all',
      sort: 'id',
      direction: 'asc',
      totals: true,
    })
    totals.value = response.totals ?? totals.value
  } catch {
    // The previous totals stay: the films themselves are saved.
  }
}

async function save(next: boolean) {
  const id = currentId.value
  if (!id || !props.drafts.drafts.has(id)) return
  const saved = await props.drafts.save(id)
  if (!saved) return
  onSaved([])
  if (next && currentId.value === id) grid.value?.step(1)
}

/** Follows a save: totals, dates, and the first film that failed. */
function onSaved(failed: readonly string[]) {
  void refreshTotals()
  grid.value?.refresh()
  const [first] = failed
  if (!first) return
  grid.value?.deselect()
  currentId.value = first
  panelOpen.value = true
}

function run(shortcut: AdminMovieShortcut) {
  if (shortcut.kind === 'step') grid.value?.step(shortcut.delta)
  else if (shortcut.kind === 'poster') panel.value?.pickPoster(shortcut.digit)
  else if (shortcut.kind === 'search') toolbar.value?.focusSearch()
  else if (shortcut.kind === 'toggle') grid.value?.toggleCurrent()
  else if (shortcut.kind === 'save-all') emit('saveAll')
  else if (panel.value) void save(true)
}

function onKeydown(event: KeyboardEvent) {
  const shortcut = adminMovieShortcut(event)
  if (
    !shortcut ||
    event.defaultPrevented ||
    document.querySelector('dialog[open]')
  )
    return
  // The column filters have their own keys.
  if (event.target instanceof Element && event.target.closest('.ag-popup'))
    return
  if (!adminMovieShortcutAllowed(shortcut, adminMovieFocus(event.target)))
    return
  event.preventDefault()
  if (!event.repeat || shortcut.kind === 'step') run(shortcut)
}

function onViewportChange() {
  narrow.value = narrowQuery.matches
  panelOpen.value = !narrow.value
  selected.value = []
  if (narrow.value) currentId.value = null
}

onMounted(() => {
  narrowQuery.addEventListener('change', onViewportChange)
  window.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  narrowQuery.removeEventListener('change', onViewportChange)
  window.removeEventListener('keydown', onKeydown)
})

defineExpose({ onSaved })
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3.5">
    <AdminMoviesToolbar
      ref="toolbar"
      :route="route"
      :totals="totals"
      :narrow="narrow"
      :panel-open="panelOpen"
      @toggle-panel="panelOpen = !panelOpen"
    />
    <div
      class="grid min-h-0 min-w-0 flex-1 gap-5 pb-[5px] lg:pr-[5px] lg:grid-rows-[minmax(0,1fr)]"
      :class="panelOpen && !narrow ? 'lg:grid-cols-[minmax(0,1fr)_clamp(480px,43vw,820px)]' : 'grid-cols-[minmax(0,1fr)]'"
    >
      <AdminMoviesGrid
        ref="grid"
        :key="String(narrow)"
        :route-state="state"
        :drafts="drafts"
        :current-id="currentId"
        :narrow="narrow"
        @change="route.updateFilters"
        @page="route.changePage"
        @open="openMovie"
        @select="selectMovies"
        @loaded="onLoaded"
        @totals="totals = $event"
      />
      <template v-if="!narrow && panelOpen">
        <AdminMovieSelectionPanel
          v-if="selectedItems.length"
          :items="selectedItems"
          :drafts="drafts"
          @deselect="grid?.deselect()"
        />
        <AdminMoviePanel
          v-else-if="current"
          ref="panel"
          :item="current"
          :drafts="drafts"
          :narrow="false"
          @step="grid?.step($event)"
          @save="save(false)"
          @save-next="save(true)"
        />
        <section
          v-else
          class="border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a]"
          aria-label="Aucun film ouvert"
        />
      </template>
    </div>
    <AdminMovieDialog
      v-if="narrow && current"
      :item="current"
      :drafts="drafts"
      @close="currentId = null"
      @save="save(false)"
    />
  </div>
</template>
