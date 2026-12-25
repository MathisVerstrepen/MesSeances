<script setup lang="ts">
import {
  CellStyleModule,
  ColumnApiModule,
  DateEditorModule,
  DateFilterModule,
  InfiniteRowModelModule,
  LocaleModule,
  NumberEditorModule,
  NumberFilterModule,
  PaginationModule,
  RenderApiModule,
  RowApiModule,
  RowSelectionModule,
  RowStyleModule,
  ScrollApiModule,
  TextEditorModule,
  TextFilterModule,
  TooltipModule,
  themeQuartz,
  type CellClickedEvent,
  type CellFocusedEvent,
  type ColDef,
  type FilterChangedEvent,
  type GridApi,
  type GridReadyEvent,
  type IDatasource,
  type IGetRowsParams,
  type PaginationChangedEvent,
  type SortChangedEvent,
  type SuppressKeyboardEventParams,
  type ValueSetterParams,
} from 'ag-grid-community'
import { AgGridVue } from 'ag-grid-vue3'
import { AlertTriangle, LoaderCircle, RefreshCw } from '@lucide/vue'
import AdminMoviesCell from './AdminMoviesCell.vue'
import {
  adminMovieFields,
  type AdminMovieField,
  type AdminMovieItem,
  type AdminMovieTotals,
} from '~/types/api'
import type { AdminMovieDrafts } from '~/composables/useAdminMovieDrafts'
import {
  ADMIN_MOVIE_PAGE_SIZE,
  UNREADABLE_ADMIN_MOVIE_INPUT,
  adminMovieFieldLabels,
  adminMovieFieldValue,
  adminMovieGridFilterModel,
  adminMovieQueryFromGrid,
  adminMovieRouteStateFromGrid,
  type AdminMovieDraftValue,
  type AdminMovieRouteState,
} from '~/utils/adminMovies'
import {
  adminMovieShortcut,
  isAdminMovieSaveShortcut,
} from '~/utils/adminMovieShortcuts'

const props = defineProps<{
  routeState: AdminMovieRouteState
  drafts: AdminMovieDrafts
  currentId: string | null
  /** Phone layout: a list without header, selection or cell editing. */
  narrow: boolean
}>()
const emit = defineEmits<{
  change: [state: AdminMovieRouteState]
  page: [page: number]
  open: [id: string, clicked: boolean]
  select: [items: AdminMovieItem[]]
  loaded: [items: AdminMovieItem[], total: number]
  totals: [totals: AdminMovieTotals]
}>()

const modules = [
  InfiniteRowModelModule,
  PaginationModule,
  RowSelectionModule,
  TextFilterModule,
  NumberFilterModule,
  DateFilterModule,
  TextEditorModule,
  NumberEditorModule,
  DateEditorModule,
  LocaleModule,
  ColumnApiModule,
  RenderApiModule,
  RowApiModule,
  ScrollApiModule,
  CellStyleModule,
  RowStyleModule,
  TooltipModule,
]

const ROW_HEIGHT = 40
const NARROW_ROW_HEIGHT = 58
const PAGINATION_HEIGHT = 44
const SELECTION_COLUMN = 'ag-Grid-SelectionColumn'
const CURRENT_ROW_CLASS = 'admin-movie-current'

const gridTheme = themeQuartz.withParams({
  accentColor: 'var(--color-ink)',
  backgroundColor: 'var(--color-surface)',
  borderColor: 'var(--color-ink)',
  browserColorScheme: 'light',
  foregroundColor: 'var(--color-ink)',
  headerBackgroundColor: 'var(--color-highlight)',
  headerTextColor: 'var(--color-ink)',
  headerFontFamily: 'ui-monospace, monospace',
  headerFontSize: 12,
  headerFontWeight: 800,
  headerRowBorder: { width: 2, color: 'var(--color-ink)' },
  headerColumnResizeHandleColor: 'transparent',
  oddRowBackgroundColor: 'var(--color-canvas)',
  rowHoverColor: 'color-mix(in srgb, var(--color-highlight) 30%, transparent)',
  selectedRowBackgroundColor:
    'color-mix(in srgb, var(--color-highlight) 30%, transparent)',
  rowBorder: { color: 'color-mix(in srgb, var(--color-ink) 22%, transparent)' },
  pinnedColumnBorder: false,
  cellHorizontalPadding: 8,
  checkboxSize: 18,
  checkboxBorderRadius: 0,
  checkboxBorderWidth: 2,
  checkboxUncheckedBorderColor: 'var(--color-ink)',
  checkboxCheckedBackgroundColor: 'var(--color-ink)',
  checkboxCheckedBorderColor: 'var(--color-ink)',
  paginationPanelHeight: PAGINATION_HEIGHT,
  fontFamily: 'ui-sans-serif, system-ui, sans-serif',
  fontSize: 13,
  spacing: 6,
  borderRadius: 0,
  wrapperBorder: false,
  wrapperBorderRadius: 0,
  inputBorder: { width: 2, color: 'var(--color-ink)' },
  inputBorderRadius: 0,
  inputFocusBorder: { width: 2, color: 'var(--color-accent)' },
  buttonBorder: { width: 2, color: 'var(--color-ink)' },
  buttonBorderRadius: 0,
  buttonBackgroundColor: 'var(--color-surface)',
  buttonTextColor: 'var(--color-ink)',
  buttonFontWeight: 700,
  buttonHoverBackgroundColor: 'var(--color-highlight)',
  popupShadow: '4px 4px 0 var(--color-ink)',
})

const localeText = {
  page: 'Page',
  more: 'Plus',
  to: 'à',
  of: 'sur',
  next: 'Suivant',
  last: 'Dernier',
  first: 'Premier',
  previous: 'Précédent',
  firstPage: 'Première page',
  previousPage: 'Page précédente',
  nextPage: 'Page suivante',
  lastPage: 'Dernière page',
  loadingOoo: 'Chargement…',
  noRowsToShow: 'Aucun film',
  filterOoo: 'Filtrer…',
  equals: 'Égal à',
  notEqual: 'Différent de',
  lessThan: 'Inférieur à',
  greaterThan: 'Supérieur à',
  inRange: 'Entre',
  contains: 'Contient',
  notContains: 'Ne contient pas',
  applyFilter: 'Appliquer',
  resetFilter: 'Réinitialiser',
  clearFilter: 'Effacer',
  blank: 'Vide',
  notBlank: 'Non vide',
  ariaRowToggleSelection: 'Cocher la ligne avec Espace',
  ariaChecked: 'cochée',
  ariaUnchecked: 'non cochée',
}

const numberFormatter = new Intl.NumberFormat('fr-FR')
const dateTimeFormatter = new Intl.DateTimeFormat('fr-FR', {
  dateStyle: 'short',
  timeStyle: 'short',
  timeZone: 'Europe/Paris',
})

const api = useMesSeancesApi()
const root = ref<HTMLElement | null>(null)
const gridApi = shallowRef<GridApi<AdminMovieItem> | null>(null)
const loadError = ref('')
const loading = ref(true)
const total = ref<number | null>(null)
let applyingGridState = false
let mounted = false
let followFocus = false
let awaitedIndex: number | null = null
let totalsLoaded = false
let requestSequence = 0
let activeRequest: AbortController | null = null

const context = {
  drafts: props.drafts,
  isCurrent: (id: string) => props.currentId === id,
}

// The list has no scroll area of its own on a phone: the page scrolls.
const narrowHeight = computed(() => {
  const start = (props.routeState.page - 1) * ADMIN_MOVIE_PAGE_SIZE
  const rows =
    total.value === null
      ? 8
      : Math.min(ADMIN_MOVIE_PAGE_SIZE, Math.max(3, total.value - start))
  return `${rows * NARROW_ROW_HEIGHT + PAGINATION_HEIGHT + 6}px`
})

function latest(item: AdminMovieItem): AdminMovieItem {
  return props.drafts.items.get(item.id) ?? item
}

function draftValue(item: AdminMovieItem, field: AdminMovieField) {
  return adminMovieFieldValue(
    latest(item),
    props.drafts.drafts.get(item.id),
    field,
  )
}

function metadataColumn(
  field: AdminMovieField,
  options: Partial<ColDef<AdminMovieItem>> = {},
): ColDef<AdminMovieItem> {
  return {
    colId: field,
    headerName: adminMovieFieldLabels[field],
    valueGetter: (params) =>
      params.data ? draftValue(params.data, field) : null,
    cellRenderer: AdminMoviesCell,
    cellRendererParams: { field },
    sortable: false,
    ...options,
  }
}

function inlineColumn(
  field: 'title' | 'runtime_minutes' | 'release_date',
  options: Partial<ColDef<AdminMovieItem>> = {},
): ColDef<AdminMovieItem> {
  const editor =
    field === 'runtime_minutes'
      ? 'agNumberCellEditor'
      : field === 'release_date'
        ? 'agDateStringCellEditor'
        : 'agTextCellEditor'
  return metadataColumn(field, {
    editable: (params) =>
      !props.narrow && !props.drafts.pending.has(params.data?.id ?? ''),
    cellEditor: editor,
    cellDataType:
      field === 'runtime_minutes'
        ? 'number'
        : field === 'release_date'
          ? 'dateString'
          : 'text',
    valueSetter: (params) => stageInlineValue(params, field),
    sortable: true,
    ...options,
  })
}

const posterColumn: ColDef<AdminMovieItem> = {
  colId: 'poster',
  headerName: '',
  width: 36,
  resizable: false,
  sortable: false,
  cellClass: 'admin-movie-poster-cell',
  cellRenderer: AdminMoviesCell,
  cellRendererParams: { kind: 'poster' },
}

const wideColumnDefs: ColDef<AdminMovieItem>[] = [
  { ...posterColumn, pinned: 'left', lockPinned: true },
  inlineColumn('title', {
    width: 296,
    minWidth: 200,
    pinned: 'left',
    lockPinned: true,
  }),
  {
    colId: 'showtime_count',
    headerName: 'Séances',
    headerTooltip: 'Séances à venir',
    width: 92,
    field: 'showtime_count',
    cellDataType: 'number',
    type: 'rightAligned',
    valueFormatter: (params) =>
      params.value === undefined ? '' : numberFormatter.format(params.value),
    sortable: true,
    sortingOrder: ['desc', 'asc'],
    filter: false,
    editable: false,
  },
  {
    colId: 'state',
    headerName: 'État',
    width: 92,
    sortable: false,
    cellRenderer: AdminMoviesCell,
    cellRendererParams: { kind: 'state' },
  },
  {
    colId: 'missing',
    headerName: 'Manque',
    headerTooltip: 'Champs vides',
    width: 150,
    sortable: false,
    cellRenderer: AdminMoviesCell,
    cellRendererParams: { kind: 'missing' },
  },
  metadataColumn('non_film', { width: 136 }),
  inlineColumn('runtime_minutes', {
    width: 96,
    filter: 'agNumberColumnFilter',
    filterParams: {
      filterOptions: ['inRange'],
      defaultOption: 'inRange',
      maxNumConditions: 1,
      buttons: ['apply', 'reset'],
      closeOnApply: true,
    },
  }),
  inlineColumn('release_date', {
    headerName: 'Sortie',
    headerTooltip: 'Date de sortie',
    width: 104,
    filter: 'agDateColumnFilter',
    filterParams: {
      filterOptions: ['inRange'],
      defaultOption: 'inRange',
      maxNumConditions: 1,
      buttons: ['apply', 'reset'],
      closeOnApply: true,
    },
  }),
  metadataColumn('genres', {
    width: 220,
    filter: 'agTextColumnFilter',
    filterParams: {
      filterOptions: ['contains'],
      defaultOption: 'contains',
      maxNumConditions: 1,
      buttons: ['apply', 'reset'],
      closeOnApply: true,
    },
  }),
  {
    colId: 'updated_at',
    headerName: 'Actualisé',
    width: 136,
    valueGetter: (params) =>
      params.data ? formatDateTime(latest(params.data).updated_at) : '',
    sortable: true,
  },
  { colId: 'id', headerName: 'ID', width: 80, field: 'id', sortable: true },
]

const narrowColumnDefs: ColDef<AdminMovieItem>[] = [
  { ...posterColumn, width: 44 },
  metadataColumn('title', { flex: 1 }),
  {
    colId: 'summary',
    width: 88,
    cellRenderer: AdminMoviesCell,
    cellRendererParams: { kind: 'summary' },
  },
]

const defaultColDef: ColDef<AdminMovieItem> = {
  suppressKeyboardEvent,
  suppressHeaderMenuButton: true,
}

const rowSelection = {
  mode: 'multiRow',
  checkboxes: true,
  headerCheckbox: false,
  enableClickSelection: false,
} as const

const selectionColumnDef = {
  pinned: 'left',
  lockPinned: true,
  width: 36,
  resizable: false,
  suppressHeaderMenuButton: true,
  cellClass: 'admin-movie-check-cell',
  suppressKeyboardEvent,
} as const

const rowClassRules = {
  [CURRENT_ROW_CLASS]: (params: { data?: AdminMovieItem }) =>
    params.data?.id !== undefined && params.data.id === props.currentId,
}

const datasource: IDatasource = {
  getRows(params: IGetRowsParams<AdminMovieItem>) {
    activeRequest?.abort()
    const controller = new AbortController()
    activeRequest = controller
    const sequence = ++requestSequence
    loadError.value = ''
    loading.value = true
    // The phone list has no column to carry the sort and filters of the URL.
    const query = adminMovieQueryFromGrid(
      props.routeState,
      props.narrow
        ? {
            startRow: params.startRow,
            endRow: params.endRow,
            sortModel: [
              {
                colId: props.routeState.sort,
                sort: props.routeState.direction,
              },
            ],
            filterModel: adminMovieGridFilterModel(props.routeState),
          }
        : params,
    )
    if (!totalsLoaded) query.totals = true
    const stale = () =>
      !mounted || controller.signal.aborted || sequence !== requestSequence
    void api
      .adminMovies(query, controller.signal)
      .then((response) => {
        if (stale()) return
        const items = response.items.map((item) => props.drafts.remember(item))
        loading.value = false
        total.value = response.total
        params.successCallback(items, response.total)
        if (response.totals) {
          totalsLoaded = true
          emit('totals', response.totals)
        }
        const awaited =
          awaitedIndex === null
            ? undefined
            : items[awaitedIndex - params.startRow]
        if (awaited) {
          awaitedIndex = null
          emit('open', awaited.id, false)
        } else emit('loaded', items, response.total)
      })
      .catch((error) => {
        if (stale()) return
        loading.value = false
        loadError.value = getFrenchAdminApiError(Object(error))
        params.failCallback()
      })
  },
  destroy() {
    activeRequest?.abort()
  },
}

function stageInlineValue(
  params: ValueSetterParams<AdminMovieItem>,
  field: AdminMovieField,
): boolean {
  if (!params.data) return false
  let value: AdminMovieDraftValue = params.newValue
  if (field === 'runtime_minutes') value = Number(value)
  if (field === 'release_date' && (value === '' || value === undefined))
    value = null
  props.drafts.stage(params.data.id, field, value)
  return true
}

/** Page shortcuts win over the grid, which would start editing the cell. */
function suppressKeyboardEvent(
  params: SuppressKeyboardEventParams<AdminMovieItem>,
): boolean {
  const shortcut = adminMovieShortcut(params.event)
  if (params.editing) return isAdminMovieSaveShortcut(shortcut)
  followFocus = ['PageUp', 'PageDown', 'Home', 'End'].includes(params.event.key)
  return shortcut !== null
}

function formatDateTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : dateTimeFormatter.format(date)
}

function onGridReady(event: GridReadyEvent<AdminMovieItem>) {
  gridApi.value = event.api
  fitTitleColumn()
  applyGridState(props.routeState)
  event.api.setGridOption('datasource', datasource)
  event.api.paginationGoToPage(props.routeState.page - 1)
  nextTick(() => {
    applyingGridState = false
  })
}

/** The title takes the width the other columns leave. */
function fitTitleColumn() {
  const currentApi = gridApi.value
  const width = root.value?.clientWidth
  if (!currentApi || !width || props.narrow) return
  const others = currentApi
    .getAllDisplayedColumns()
    .filter((column) => column.getColId() !== 'title')
    .reduce((sum, column) => sum + column.getActualWidth(), 0)
  const smallest = width < 900 ? 240 : 296
  currentApi.setColumnWidths([
    { key: 'title', newWidth: Math.max(smallest, width - others - 2) },
  ])
}

function applyGridState(state: AdminMovieRouteState) {
  const currentApi = gridApi.value
  if (!currentApi) return
  applyingGridState = true
  if (props.narrow) return
  currentApi.applyColumnState({
    defaultState: { sort: null },
    state: [{ colId: state.sort, sort: state.direction }],
  })
  currentApi.setFilterModel(adminMovieGridFilterModel(state))
}

function onSortOrFilterChanged(
  _event: SortChangedEvent<AdminMovieItem> | FilterChangedEvent<AdminMovieItem>,
) {
  if (applyingGridState || !gridApi.value) return
  const next = adminMovieRouteStateFromGrid(
    props.routeState,
    gridApi.value
      .getColumnState()
      .flatMap((column) =>
        column.sort ? [{ colId: column.colId, sort: column.sort }] : [],
      ),
    gridApi.value.getFilterModel(),
  )
  emit('change', next)
}

function onPaginationChanged(event: PaginationChangedEvent<AdminMovieItem>) {
  if (applyingGridState || !event.newPage || !gridApi.value) return
  const nextPage = gridApi.value.paginationGetCurrentPage() + 1
  if (nextPage !== props.routeState.page) emit('page', nextPage)
}

function onCellClicked(event: CellClickedEvent<AdminMovieItem>) {
  if (event.data && event.column.getColId() !== SELECTION_COLUMN)
    emit('open', event.data.id, true)
}

function onCellFocused(event: CellFocusedEvent<AdminMovieItem>) {
  if (!followFocus || event.rowIndex === null) return
  followFocus = false
  const item = gridApi.value?.getDisplayedRowAtIndex(event.rowIndex)?.data
  if (item) emit('open', item.id, false)
}

function onSelectionChanged() {
  emit(
    'select',
    (gridApi.value?.getSelectedNodes() ?? []).flatMap((node) =>
      node.data ? [node.data] : [],
    ),
  )
}

/** Opens the previous or next movie, across pages. */
function step(delta: -1 | 1): void {
  const currentApi = gridApi.value
  if (!currentApi || !total.value) return
  const first = currentApi.paginationGetCurrentPage() * ADMIN_MOVIE_PAGE_SIZE
  const last = Math.min(first + ADMIN_MOVIE_PAGE_SIZE, total.value) - 1
  const index = props.currentId
    ? (currentApi.getRowNode(props.currentId)?.rowIndex ?? null)
    : null
  const target =
    index === null || index < first || index > last ? first : index + delta
  if (target < 0 || target >= total.value) return
  const page = Math.floor(target / ADMIN_MOVIE_PAGE_SIZE)
  if (page !== currentApi.paginationGetCurrentPage())
    currentApi.paginationGoToPage(page)
  currentApi.ensureIndexVisible(target)
  const focused = currentApi.getFocusedCell()
  if (focused && root.value?.contains(document.activeElement))
    currentApi.setFocusedCell(target, focused.column)
  const item = currentApi.getDisplayedRowAtIndex(target)?.data
  awaitedIndex = item ? null : target
  if (item) emit('open', item.id, false)
}

/**
 * Ends a cell edit as leaving the cell would, and returns the edited movie.
 * An unreadable date or number is kept as an error instead of an empty value.
 */
function commitEdit(): string | null {
  const currentApi = gridApi.value
  const [cell] = currentApi?.getEditingCells() ?? []
  if (!currentApi || !cell) return null
  const id = currentApi.getDisplayedRowAtIndex(cell.rowIndex)?.data?.id
  const field = adminMovieFields.find((name) => name === cell.colId)
  const unreadable =
    root.value?.querySelector<HTMLInputElement>('.ag-cell-inline-editing input')
      ?.validity.badInput ?? false
  currentApi.stopEditing(unreadable)
  if (id && field && unreadable)
    props.drafts.stage(id, field, UNREADABLE_ADMIN_MOVIE_INPUT)
  currentApi.setFocusedCell(cell.rowIndex, cell.colId)
  return id ?? null
}

function toggleCurrent() {
  const node = props.currentId
    ? gridApi.value?.getRowNode(props.currentId)
    : undefined
  if (!props.narrow) node?.setSelected(!node.isSelected())
}

function deselect() {
  gridApi.value?.deselectAll()
}

function reload() {
  loadError.value = ''
  gridApi.value?.purgeInfiniteCache()
}

/** Dates are read by the grid itself: the other cells follow the drafts. */
function refresh() {
  gridApi.value?.refreshCells({ columns: ['updated_at'], force: true })
}

function markCurrentRow() {
  for (const row of root.value?.querySelectorAll('.ag-row') ?? [])
    row.classList.toggle(
      CURRENT_ROW_CLASS,
      row.getAttribute('row-id') === props.currentId,
    )
}

function dataFingerprint(state: AdminMovieRouteState): string {
  return JSON.stringify({ ...state, page: 1 })
}

/** Same films, whatever their order or page. */
function filterFingerprint(state: AdminMovieRouteState): string {
  return JSON.stringify({ ...state, page: 1, sort: '', direction: '' })
}

watch(
  () => props.routeState,
  (next, previous) => {
    const currentApi = gridApi.value
    if (!currentApi) return
    applyGridState(next)
    // A batch change must not reach films that left the list.
    if (filterFingerprint(next) !== filterFingerprint(previous)) deselect()
    if (dataFingerprint(next) !== dataFingerprint(previous)) {
      awaitedIndex = null
      currentApi.purgeInfiniteCache()
    }
    currentApi.paginationGoToPage(next.page - 1)
    nextTick(() => {
      applyingGridState = false
    })
  },
)
watch(() => props.currentId, markCurrentRow, { flush: 'post' })

onMounted(() => {
  mounted = true
})
onBeforeUnmount(() => {
  mounted = false
  activeRequest?.abort()
})

defineExpose({ commitEdit, step, toggleCurrent, deselect, refresh })
</script>

<template>
  <section
    class="flex min-h-0 min-w-0 flex-col border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a]"
    aria-label="Films"
    :aria-busy="loading"
  >
    <div
      v-if="loadError"
      class="flex flex-wrap items-center gap-2 border-b-2 border-primary bg-primary-soft px-3 py-2 text-sm text-primary"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p>{{ loadError }}</p>
      <button
        type="button"
        class="inline-flex min-h-8 items-center gap-1 font-semibold underline"
        @click="reload"
      >
        <RefreshCw :size="15" aria-hidden="true" />
        Réessayer
      </button>
    </div>
    <div
      ref="root"
      class="admin-movies-grid relative min-h-0 lg:flex-1"
      :class="narrow ? 'admin-movies-grid-narrow' : ''"
      :style="narrow ? { height: narrowHeight } : undefined"
    >
      <AgGridVue
        class="size-full"
        :theme="gridTheme"
        :modules="modules"
        :column-defs="narrow ? narrowColumnDefs : wideColumnDefs"
        :default-col-def="defaultColDef"
        :context="context"
        :locale-text="localeText"
        row-model-type="infinite"
        :cache-block-size="ADMIN_MOVIE_PAGE_SIZE"
        :pagination-page-size="ADMIN_MOVIE_PAGE_SIZE"
        :max-blocks-in-cache="4"
        :max-concurrent-datasource-requests="1"
        :pagination="true"
        :pagination-page-size-selector="false"
        :pagination-number-formatter="({ value }: { value: number }) => numberFormatter.format(value)"
        :row-height="narrow ? NARROW_ROW_HEIGHT : ROW_HEIGHT"
        :header-height="narrow ? 0 : 36"
        :row-selection="narrow ? undefined : rowSelection"
        :selection-column-def="selectionColumnDef"
        :row-class-rules="rowClassRules"
        :suppress-multi-sort="true"
        :get-row-id="({ data }: { data: AdminMovieItem }) => data.id"
        :enable-cell-text-selection="true"
        :tooltip-show-delay="400"
        @grid-ready="onGridReady"
        @grid-size-changed="fitTitleColumn"
        @sort-changed="onSortOrFilterChanged"
        @filter-changed="onSortOrFilterChanged"
        @pagination-changed="onPaginationChanged"
        @cell-clicked="onCellClicked"
        @cell-focused="onCellFocused"
        @selection-changed="onSelectionChanged"
      />
      <div
        v-if="total === null && loading"
        class="absolute inset-x-0 top-10 flex min-h-24 items-center justify-center gap-2 text-sm text-muted"
        role="status"
      >
        <LoaderCircle
          :size="18"
          class="text-accent motion-safe:animate-spin"
          aria-hidden="true"
        />
        Chargement des films…
      </div>
      <p
        v-else-if="total === 0 && !loading"
        class="absolute inset-x-0 top-10 grid min-h-24 place-items-center text-sm font-semibold"
        role="status"
      >
        Aucun film
      </p>
    </div>
  </section>
</template>

<style scoped>
.admin-movies-grid :deep(.ag-row.admin-movie-current) {
  background-color: color-mix(in srgb, var(--color-highlight) 55%, #fff);
}
.admin-movies-grid :deep(.ag-row.admin-movie-current)::after {
  content: "";
  position: absolute;
  inset: 0;
  z-index: 10;
  border: 2px solid var(--color-ink);
  pointer-events: none;
}
.admin-movies-grid :deep(.admin-movie-poster-cell),
.admin-movies-grid :deep(.admin-movie-check-cell) {
  display: flex;
  align-items: center;
  justify-content: center;
  padding-inline: 0;
}
.admin-movies-grid :deep(.ag-cell-wrapper),
.admin-movies-grid :deep(.ag-cell-value) {
  min-width: 0;
}
.admin-movies-grid :deep(.ag-paging-panel) {
  border-top: 2px solid var(--color-ink);
  color: var(--color-ink);
}
.admin-movies-grid-narrow :deep(.ag-row.admin-movie-current) {
  background-color: transparent;
}
.admin-movies-grid-narrow :deep(.ag-row.admin-movie-current)::after {
  border: 0;
}
.admin-movies-grid-narrow :deep(.ag-cell) {
  display: flex;
  align-items: center;
}
.admin-movies-grid-narrow :deep(.ag-cell-wrapper),
.admin-movies-grid-narrow :deep(.ag-cell-value) {
  flex: 1;
  width: 100%;
}
.admin-movies-grid-narrow :deep(.admin-movie-poster-cell .ag-cell-value) {
  display: flex;
  justify-content: center;
}
.admin-movies-grid-narrow :deep(.ag-header) {
  display: none;
}
.admin-movies-grid-narrow :deep(.ag-paging-panel) {
  justify-content: center;
}
</style>
