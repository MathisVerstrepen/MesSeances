<script setup lang="ts">
import {
  AlertTriangle,
  ArrowLeft,
  ArrowUpRight,
  Check,
  LoaderCircle,
  RefreshCw,
  Save,
  Undo2,
  X,
} from '@lucide/vue'
import {
  SYNC_SCHEDULES_REFRESH_DELAY,
  useAdminSyncSchedules,
} from '~/composables/useAdminSyncSchedules'
import AdminSyncScheduleDrawer from '~/components/admin/AdminSyncScheduleDrawer.vue'
import type { AdminSyncScheduleTarget } from '~/types/api'
import {
  buildAdminSyncScheduleRows,
  matchesScheduleFilter,
  matchesScheduleSearch,
  nextRowRuns,
  runsOnWeekday,
  spaceScheduleTimes,
  unscheduledTargets,
  type AdminSyncScheduleEntry,
  type AdminSyncScheduleFilter,
  type AdminSyncScheduleRow,
} from '~/utils/adminSyncSchedulePlan'
import { summarizeSourceRun } from '~/utils/adminSyncScheduleRuns'
import {
  readScheduleShortcut,
  type AdminSyncScheduleShortcut,
} from '~/utils/adminSyncScheduleShortcuts'
import {
  ADMIN_SYNC_SCHEDULE_TARGET_LABELS,
  ADMIN_SYNC_SCHEDULE_TARGETS,
  isAdminSyncScheduleProvider,
} from '~/utils/adminSyncScheduleTargets'
import {
  formatNextRun,
  shiftScheduleDraft,
} from '~/utils/adminSyncScheduleTime'
import {
  selectLatestProviderRun,
  type AdminSyncScheduleDraft,
import { mergeOwnedQuery, singularQueryValue } from '~/utils/routeQuery'
} from '~/utils/adminSyncSchedules'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Planification des synchronisations - MesSeances' })

const {
  entries,
  availableTargets,
  loaded,
  loading,
  loadError,
  syncStatus,
  syncStatusError,
  saving,
  saveResult,
  pendingEntries,
  loadSyncStatus,
  refresh,
  load,
  canToggle,
  edit,
  add,
  remove,
  restore,
  restoreAll,
  save,
  dispose,
} = useAdminSyncSchedules(useMesSeancesApi())

const now = ref(0)
const route = useRoute()
const router = useRouter()
const filter = useAdminQueryFilter<AdminSyncScheduleFilter>('filter', [
  'all',
  'failed',
  'overlap',
  'disabled',
  'unscheduled',
])
const weekday = ref<number | null>(null)
const search = ref('')
const checked = ref(new Set<string>())
const openKey = ref<string | null>(null)
/** Time of a schedule whose source is still to be chosen; '' without a time. */
const addingAt = ref<string | null>(null)
const focusedKey = ref<string | null>(null)
const confirmingDeletion = ref(false)
const besideTable = ref(true)
const panelTitle = useTemplateRef<HTMLElement>('panelTitle')
const sourceSelect = useTemplateRef<HTMLSelectElement>('sourceSelect')
const toolbar = useTemplateRef<{ focusSearch: () => void }>('toolbar')

const rows = computed(() =>
  buildAdminSyncScheduleRows(entries.value, availableTargets.value),
)
const openRow = computed(
  () => rows.value.find((row) => row.key === openKey.value) ?? null,
)
const panelOpen = computed(
  () => openRow.value !== null || addingAt.value !== null,
)

/** Rows being worked on stay in sight, whatever the filters. */
function isKept(row: AdminSyncScheduleRow): boolean {
  return (
    row.key === openKey.value ||
    checked.value.has(row.key) ||
    row.entry.dirty ||
    row.entry.removed
  )
}

const visibleRows = computed(() =>
  rows.value.filter(
    (row) =>
      isKept(row) ||
      (matchesScheduleFilter(row, filter.value) &&
        (weekday.value === null || runsOnWeekday(row, weekday.value)) &&
        matchesScheduleSearch(row.name, search.value)),
  ),
)
const unscheduled = computed(() =>
  unscheduledTargets(entries.value).map((target) => ({
    key: `source-${target}`,
    target,
    name: ADMIN_SYNC_SCHEDULE_TARGET_LABELS[target],
    lastRun: isAdminSyncScheduleProvider(target)
      ? summarizeSourceRun(
          target,
          selectLatestProviderRun(
            target,
            syncStatus.value?.job ?? null,
            syncStatus.value?.runs ?? [],
          ),
          now.value,
        )
      : null,
  })),
)
const visibleSources = computed(() =>
  ['all', 'unscheduled'].includes(filter.value) && weekday.value === null
    ? unscheduled.value.filter((source) =>
        matchesScheduleSearch(source.name, search.value),
      )
    : [],
)
const visibleKeys = computed(() => [
  ...visibleRows.value.map((row) => row.key),
  ...visibleSources.value.map((source) => source.key),
])
const currentKey = computed(() =>
  focusedKey.value && visibleKeys.value.includes(focusedKey.value)
    ? focusedKey.value
    : (visibleKeys.value[0] ?? null),
)
const checkedRows = computed(() =>
  rows.value.filter((row) => checked.value.has(row.key)),
)
const nextRun = computed(() => {
  const runs = rows.value.flatMap((row) => {
    const [at] = row.active ? nextRowRuns(row, now.value, 1) : []
    return at === undefined ? [] : [{ at, name: row.name }]
  })
  return runs.sort((left, right) => left.at - right.at)[0] ?? null
})
const removedSchedules = computed(() =>
  rows.value
    .filter((row) => row.entry.removed)
    .map((row) => ({
      key: row.key,
      label: `${row.name} ${row.entry.draft.time || row.entry.draft.expression}`,
    })),
)

const plural = (count: number, word: string) =>
  `${count} ${word}${count > 1 ? 's' : ''}`

function findRowElement(key: string): HTMLElement | null {
  return document.querySelector<HTMLElement>(
    `[data-schedule-key="${CSS.escape(key)}"]`,
  )
}

/** Rows move when their time changes: the focus follows. */
async function focusRow(key: string) {
  focusedKey.value = key
  await nextTick()
  findRowElement(key)?.focus()
}

async function openSchedule(key: string, focusPanel = false) {
  addingAt.value = null
  openKey.value = key
  focusedKey.value = key
  if (!focusPanel) return
  await nextTick()
  panelTitle.value?.focus()
}

async function startAdding(time = '') {
  if (saving.value || !loaded.value) return
  openKey.value = null
  addingAt.value = time
  await nextTick()
  sourceSelect.value?.focus()
}

function plan(target: AdminSyncScheduleTarget, time = '') {
  const entry = add(target, time)
  if (entry) void openSchedule(entry.key, true)
}

function planChosenSource(event: Event) {
  if (!(event.target instanceof HTMLSelectElement)) return
  const { value } = event.target
  const target = ADMIN_SYNC_SCHEDULE_TARGETS.find((item) => item === value)
  if (target) plan(target, addingAt.value ?? '')
}

function closePanel() {
  const key = openKey.value
  const focusInside =
    panelTitle.value?.closest('aside')?.contains(document.activeElement) ??
    false
  openKey.value = null
  addingAt.value = null
  if (key && focusInside) void focusRow(key)
}

function removeRow(entry: AdminSyncScheduleEntry) {
  const { key, persisted } = entry
  remove(entry)
  if (!persisted) {
    checked.value.delete(key)
    if (openKey.value === key) openKey.value = null
  }
}

function toggle(entry: AdminSyncScheduleEntry) {
  edit(entry, { enabled: !entry.draft.enabled })
}

function shift(row: AdminSyncScheduleRow, minutes: number) {
  const { entry } = row
  const draft = shiftScheduleDraft(entry.draft, minutes)
  if (draft !== entry.draft) edit(entry, draft)
}

function toggleChecked(key: string) {
  if (!checked.value.delete(key)) checked.value.add(key)
}

function toggleAll() {
  const keys = visibleRows.value.map((row) => row.key)
  const all = keys.every((key) => checked.value.has(key))
  checked.value = new Set(all ? [] : keys)
}

function enableChecked(enabled: boolean) {
  for (const { entry } of checkedRows.value) edit(entry, { enabled })
}

function shiftChecked(minutes: number) {
  for (const row of checkedRows.value) shift(row, minutes)
}

function spaceChecked() {
  const drafts: Map<string, AdminSyncScheduleDraft> = spaceScheduleTimes(
    checkedRows.value,
  )
  for (const { key, entry } of checkedRows.value) {
    const draft = drafts.get(key)
    if (draft) edit(entry, draft)
  }
}

function removeChecked() {
  for (const { entry } of checkedRows.value) removeRow(entry)
}

/** What had the focus when the save was asked for: fields lock meanwhile. */
let saveOrigin: Element | null = null

async function returnFocus() {
  await nextTick()
  if (
    document.activeElement === document.body &&
    saveOrigin instanceof HTMLElement &&
    saveOrigin.isConnected
  )
    saveOrigin.focus({ preventScroll: true })
}

async function saveAll() {
  await save()
  void returnFocus()
  const refused = rows.value.find((row) => row.entry.error)
  if (!refused) return
  await nextTick()
  findRowElement(refused.key)?.scrollIntoView({ block: 'nearest' })
}

function requestSave() {
  if (saving.value || !pendingEntries.value.length) return
  saveOrigin = document.activeElement
  if (removedSchedules.value.length) confirmingDeletion.value = true
  else void saveAll()
}

function confirmDeletion() {
  confirmingDeletion.value = false
  void saveAll()
}

function cancelChanges() {
  restoreAll()
  if (openKey.value && !openRow.value) openKey.value = null
}

function moveTo(step: number) {
  const keys = visibleKeys.value
  const active = document.activeElement?.closest('[data-schedule-key]')
  const index = currentKey.value ? keys.indexOf(currentKey.value) : -1
  // The first arrow enters the table on its current row.
  const key = active || openKey.value ? keys[index + step] : currentKey.value
  if (!key) return
  const isSchedule = rows.value.some((row) => row.key === key)
  if (openKey.value && isSchedule) void openSchedule(key)
  void focusRow(key)
}

function readFocus(target: EventTarget | null) {
  if (!(target instanceof Element)) return 'other'
  if (target.closest('input, textarea, select, [contenteditable]'))
    return 'field'
  return target.closest('button, a') ? 'control' : 'other'
}

/** The save also works in the panel when it is a dialog, not in another one. */
function isBlockedByDialog(shortcut: AdminSyncScheduleShortcut) {
  return [...document.querySelectorAll('dialog[open]')].some(
    (dialog) => shortcut !== 'save' || !dialog.contains(panelTitle.value),
  )
}

function runShortcut(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  const shortcut = readScheduleShortcut(event, readFocus(event.target))
  // The browser never offers to save the page itself.
  if (shortcut === 'save') event.preventDefault()
  if (!shortcut || !loaded.value || isBlockedByDialog(shortcut)) return
  const row = rows.value.find((item) => item.key === currentKey.value)
  const inTable = document.activeElement?.closest('[data-schedule-key]')
  if (shortcut === 'close') {
    if (panelOpen.value) closePanel()
    else checked.value = new Set()
    return
  }
  event.preventDefault()
  if (shortcut === 'previous') moveTo(-1)
  else if (shortcut === 'next') moveTo(1)
  else if (shortcut === 'add') void startAdding()
  else if (shortcut === 'search') toolbar.value?.focusSearch()
  else if (shortcut === 'save') requestSave()
  else if (shortcut === 'open') {
    const source = visibleSources.value.find(
      (item) => item.key === currentKey.value,
    )
    if (row) void openSchedule(row.key, true)
    else if (source) plan(source.target)
  } else if (row && (inTable || openKey.value === row.key)) {
    if (shortcut === 'select') toggleChecked(row.key)
    else if (shortcut === 'toggle') toggle(row.entry)
    else {
      shift(row, shortcut === 'later' ? 5 : -5)
      if (inTable) void focusRow(row.key)
    }
  }
}

function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (pendingEntries.value.length) event.preventDefault()
}

onBeforeRouteLeave(
  () =>
    !pendingEntries.value.length ||
    window.confirm(
      'Des modifications ne sont pas enregistrées. Quitter la page ?',
    ),
)

/** Selected or open rows that no longer exist are forgotten. */
watch(rows, (current) => {
  const keys = new Set(current.map((row) => row.key))
  if ([...checked.value].some((key) => !keys.has(key)))
    checked.value = new Set([...checked.value].filter((key) => keys.has(key)))
  if (openKey.value && !keys.has(openKey.value)) openKey.value = null
})
/** Opens the schedule, or shows the source, that the address names once. */
async function openRequested() {
  const key = singularQueryValue(route.query.schedule)
  if (!key || !loaded.value) return
  const planned = rows.value.some((row) => row.key === key)
  if (!planned) {
    weekday.value = null
    search.value = ''
  }
  await router.replace({
    query: mergeOwnedQuery(
      route.query,
      planned ? ['schedule'] : ['schedule', 'filter'],
      {},
    ),
  })
  if (!visibleKeys.value.includes(key) && !planned) return
  await focusRow(key)
  if (planned) void openSchedule(key, true)
}
watch([loaded, () => route.query.schedule], () => void openRequested())


let refreshTimer: ReturnType<typeof setInterval> | undefined
let wide: MediaQueryList | undefined
const readWidth = () => {
  besideTable.value = wide?.matches ?? true
}

function refreshUnlessBusy() {
  now.value = Date.now()
  const typing = readFocus(document.activeElement) === 'field'
  if (document.visibilityState === 'visible' && !typing) void refresh()
}

onMounted(() => {
  now.value = Date.now()
  wide = window.matchMedia('(min-width: 1280px)')
  wide.addEventListener('change', readWidth)
  readWidth()
  window.addEventListener('keydown', runShortcut)
  window.addEventListener('beforeunload', warnBeforeUnload)
  refreshTimer = setInterval(refreshUnlessBusy, SYNC_SCHEDULES_REFRESH_DELAY)
  void refresh()
})

onBeforeUnmount(() => {
  dispose()
  clearInterval(refreshTimer)
  wide?.removeEventListener('change', readWidth)
  window.removeEventListener('keydown', runShortcut)
  window.removeEventListener('beforeunload', warnBeforeUnload)
})
</script>

<template>
  <main
    class="flex flex-col px-4 pt-2.5 pb-3 lg:h-[calc(100dvh-74px)] lg:min-h-[480px] lg:px-6"
  >
    <header
      class="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 lg:min-h-11"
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
        Planification des synchronisations
      </h1>
      <div
        v-if="loaded"
        class="flex flex-wrap items-center gap-x-1.5 gap-y-2 sm:ml-auto sm:gap-x-3"
      >
        <p
          v-if="saveResult"
          class="inline-flex items-center gap-1 font-mono text-xs font-bold"
          role="status"
        >
          <span
            v-if="saveResult.saved"
            class="inline-flex items-center gap-1 text-accent"
          >
            <Check :size="14" aria-hidden="true" />
            {{ plural(saveResult.saved, 'enregistrée') }}
          </span>
          <span v-if="saveResult.refused" class="text-primary">{{
            plural(saveResult.refused, 'refusée')
          }}</span>
        </p>
        <template v-if="pendingEntries.length">
          <p
            class="flex h-11 items-center border-2 border-ink bg-amber-200 px-2.5 font-mono text-xs font-bold lg:h-9"
            role="status"
          >
            {{ plural(pendingEntries.length, 'modification') }}
          </p>
          <button
            type="button"
            class="editorial-button-outline px-2.5 max-sm:[&_svg]:hidden sm:px-3 lg:h-9 lg:min-h-0 lg:py-0"
            :disabled="saving"
            @click="cancelChanges"
          >
            <Undo2 :size="16" aria-hidden="true" />
            Annuler
          </button>
          <button
            type="button"
            class="editorial-button px-2.5 max-sm:[&_svg]:hidden sm:px-3 lg:h-9 lg:min-h-0 lg:py-0"
            :disabled="saving"
            @click="requestSave"
          >
            <LoaderCircle
              v-if="saving"
              :size="16"
              class="motion-safe:animate-spin"
              aria-hidden="true"
            />
            <Save v-else :size="16" aria-hidden="true" />
            {{ saving ? 'Enregistrement…' : 'Enregistrer' }}
          </button>
        </template>
        <template v-else>
          <p v-if="nextRun" class="font-mono text-xs font-bold">
            <span class="text-muted">Prochaine</span>
            {{ formatNextRun(nextRun.at, now) }} {{ nextRun.name }}
          </p>
          <NuxtLink
            to="/admin/sync"
            class="hidden min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary lg:inline-flex"
          >
            Synchronisations
            <ArrowUpRight :size="16" aria-hidden="true" />
          </NuxtLink>
          <NuxtLink
            to="/admin/sync-sources"
            class="hidden min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary lg:inline-flex"
          >
            Cinémas sources
            <ArrowUpRight :size="16" aria-hidden="true" />
          </NuxtLink>
        </template>
      </div>
    </header>

    <div
      v-if="loadError"
      class="editorial-alert mt-2 flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 px-3 py-1"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p>{{ loadError }}</p>
      <button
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
      <AdminSkeletonRows label="Chargement des planifications…" :rows="6" />
    </EditorialStatePanel>

    <template v-else-if="loaded">
      <AdminSyncScheduleBulkBar
        v-if="checked.size"
        class="mt-1.5 mb-2.5 shrink-0"
        :count="checked.size"
        :saving="saving"
        @enable="enableChecked"
        @shift="shiftChecked"
        @space="spaceChecked"
        @remove="removeChecked"
        @clear="checked = new Set()"
      />
      <AdminSyncScheduleToolbar
        v-else
        ref="toolbar"
        v-model:filter="filter"
        v-model:weekday="weekday"
        v-model:search="search"
        class="mt-1.5 mb-2.5 shrink-0"
        :rows="rows"
        :unscheduled-count="unscheduled.length"
        :saving="saving"
        @add="startAdding()"
      />

      <div class="flex min-h-0 flex-1 gap-4">
        <AdminSyncScheduleTable
          :rows="rows"
          :visible-rows="visibleRows"
          :sources="visibleSources"
          :sources-error="syncStatusError"
          :weekday="weekday"
          :checked="checked"
          :open-key="openKey"
          :current-key="currentKey"
          :now="now"
          :saving="saving"
          :toggleable="canToggle"
          @open="openSchedule($event)"
          @add="startAdding"
          @plan="plan($event)"
          @check="toggleChecked"
          @check-all="toggleAll"
          @toggle="toggle"
          @time="(entry, time) => edit(entry, { time })"
          @focused="focusedKey = $event"
          @typed="focusRow"
          @retry-sources="loadSyncStatus"
        />

        <component
          :is="besideTable ? 'aside' : AdminSyncScheduleDrawer"
          v-if="panelOpen"
          :label="openRow?.name ?? 'Nouvelle planification'"
          :class="{
            'mr-[5px] mb-[5px] w-[400px] shrink-0 self-start overflow-y-auto border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a] max-h-[calc(100%-5px)]':
              besideTable,
          }"
          @close="closePanel"
        >
          <div
            class="sticky top-0 z-10 flex items-center gap-2 border-b-2 border-ink bg-highlight py-1 pr-1 pl-3.5"
          >
            <h2
              ref="panelTitle"
              tabindex="-1"
              class="editorial-heading min-w-0 truncate text-lg focus:outline-none"
            >
              {{ openRow?.name ?? 'Nouvelle planification' }}
            </h2>
            <button
              type="button"
              class="ml-auto grid size-11 shrink-0 place-items-center hover:text-primary xl:size-9"
              aria-label="Fermer"
              @click="closePanel"
            >
              <X :size="18" aria-hidden="true" />
            </button>
          </div>
          <AdminSyncSchedulePanel
            v-if="openRow"
            :row="openRow"
            :rows="rows"
            :now="now"
            :saving="saving"
            :toggleable="canToggle(openRow.entry)"
            @open="openSchedule($event)"
            @add="plan(openRow.target)"
            @edit="edit(openRow.entry, $event)"
            @remove="removeRow(openRow.entry)"
            @restore="restore(openRow.entry)"
          />
          <div v-else class="px-3.5 py-4">
            <label for="schedule-source" class="text-sm font-semibold"
              >Source</label
            >
            <select
              id="schedule-source"
              ref="sourceSelect"
              class="editorial-field mt-2"
              @change="planChosenSource"
            >
              <option value="">Choisir</option>
              <option
                v-for="target in ADMIN_SYNC_SCHEDULE_TARGETS"
                :key="target"
                :value="target"
              >
                {{ ADMIN_SYNC_SCHEDULE_TARGET_LABELS[target] }}
              </option>
            </select>
            <p v-if="addingAt" class="mt-3 font-mono text-sm font-bold">
              {{ addingAt }}
            </p>
          </div>
        </component>
      </div>
    </template>

    <AdminSyncScheduleDeleteDialog
      v-if="confirmingDeletion"
      :schedules="removedSchedules"
      @cancel="confirmingDeletion = false"
      @confirm="confirmDeletion"
    />
  </main>
</template>
