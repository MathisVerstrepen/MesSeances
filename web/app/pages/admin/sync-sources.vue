<script setup lang="ts">
import {
  AlertTriangle,
  ArrowLeft,
  ArrowUpRight,
  RefreshCw,
  X,
} from '@lucide/vue'
import AdminSyncScheduleDrawer from '~/components/admin/AdminSyncScheduleDrawer.vue'
import {
  SYNC_ACTIVE_DELAY,
  SYNC_IDLE_DELAY,
  useAdminSyncSources,
} from '~/composables/useAdminSyncSources'
import type { Provider } from '~/types/api'
import {
  adminSyncSourceImpact,
  describeConnectorFailure,
  needsTypedCount,
  type AdminSyncSourceImpact,
} from '~/utils/adminSyncSourceActions'
import { countLabel } from '~/utils/adminTmdbReview'
import {
  readAdminSyncSourceShortcut,
  type AdminSyncSourceFocus,
} from '~/utils/adminSyncSourceShortcuts'
import {
  publishedCinemasByCity,
  type AdminSyncSourceRow,
} from '~/utils/adminSyncSources'

definePageMeta({ middleware: 'admin-auth' })
useHead({
  title: 'Cinémas sources - Administration - MesSeances',
  meta: [
    { name: 'robots', content: 'noindex, nofollow' },
    { name: 'referrer', content: 'no-referrer' },
  ],
})

const {
  response,
  showtimes,
  nextRuns,
  loading,
  loadError,
  actionError,
  notice,
  busy,
  rows,
  connectors,
  activity,
  syncing,
  load,
  loadNextRuns,
  readSync,
  run,
} = useAdminSyncSources(useMesSeancesApi())
const {
  connector,
  tab,
  search,
  chosenId,
  checked,
  missingCinema,
  scope,
  visible,
  current,
  checkedRows,
  toggleChecked,
  checkAll,
  isForeignRoute,
  applyRoute,
} = useAdminSyncSourceList(rows, connectors)

const route = useRoute()
const besideTable = useMinWidth(1280)
const now = ref(0)
const toolbar = useTemplateRef<{ focusSearch: () => void }>('toolbar')
/** What the drawer shows on a narrow screen, where nothing is beside. */
const drawer = ref<'record' | 'selection' | null>(null)
/** A cinema opened while others are selected takes the place of the selection. */
const recordOverSelection = ref(false)

interface PendingChange {
  rows: readonly AdminSyncSourceRow[]
  impact: AdminSyncSourceImpact
  enabled: boolean
  launches: readonly Provider[]
}
const pending = shallowRef<PendingChange | null>(null)

const cities = computed(() => publishedCinemasByCity(rows.value))
const selectionImpact = computed(() =>
  adminSyncSourceImpact(checkedRows.value, connectors.value),
)
const panel = computed<'record' | 'selection' | null>(() => {
  const selecting = checkedRows.value.length > 0
  if (!besideTable.value) {
    if (drawer.value === 'selection' && !selecting) return null
    return drawer.value === 'record' && !current.value ? null : drawer.value
  }
  if (selecting && !recordOverSelection.value) return 'selection'
  return current.value ? 'record' : null
})
const currentConnector = computed(() =>
  current.value?.state === 'chain'
    ? undefined
    : connectors.value.find(
        ({ provider }) => provider === current.value?.provider,
      ),
)
const currentPosition = computed(() => {
  const index = current.value ? visible.value.indexOf(current.value) : 0
  return { first: index <= 0, last: index >= visible.value.length - 1 }
})
/** A failure no enabled cinema explains: only the connector can show it. */
const unexplainedFailure = computed(() => {
  const chosen = connectors.value.find(
    ({ provider }) => provider === connector.value,
  )
  const [latest] = chosen?.failures ?? []
  if (!chosen || !latest) return null
  const explained = rows.value.some(
    (row) => row.provider === chosen.provider && row.state === 'blocked',
  )
  return explained
    ? null
    : {
        provider: chosen.provider,
        label: chosen.label,
        text: describeConnectorFailure(latest),
        detail: latest.detail ?? '',
      }
})

function rowElement(id: string): HTMLElement | null {
  return document.querySelector<HTMLElement>(
    `[data-source-id="${CSS.escape(id)}"]`,
  )
}

function open(row: AdminSyncSourceRow) {
  chosenId.value = row.id
  recordOverSelection.value = true
  if (!besideTable.value) drawer.value = 'record'
}

async function step(delta: -1 | 1, focusTable: boolean) {
  const index = current.value ? visible.value.indexOf(current.value) : -1
  const inTable = document.activeElement?.closest('[data-source-id]')
  // The first arrow enters the table on its current row.
  const row =
    focusTable && !inTable && !chosenId.value
      ? current.value
      : visible.value[index + delta]
  if (!row) return
  chosenId.value = row.id
  await nextTick()
  const element = rowElement(row.id)
  if (focusTable) element?.focus({ preventScroll: true })
  element?.scrollIntoView({ block: 'nearest' })
}

function check(row: AdminSyncSourceRow) {
  recordOverSelection.value = false
  toggleChecked(row)
}

function selectAll(all: boolean) {
  recordOverSelection.value = false
  checkAll(all)
}

function leavePanel() {
  if (besideTable.value) recordOverSelection.value = false
  else {
    drawer.value = null
    chosenId.value = ''
  }
}

async function apply(change: PendingChange) {
  const { rows: changed, enabled, launches } = change
  // A lone cinema stays open when its new state moves it in the list.
  if (changed.length === 1 && changed[0]) chosenId.value = changed[0].id
  if (await run({ rows: changed, enabled, launches })) {
    if (changed.length > 1 || checked.value.size) checkAll(false)
    if (drawer.value === 'selection') drawer.value = null
  }
  await readSync()
  schedulePoll()
}

/** Every change goes through here: some are confirmed first. */
function request(
  targets: readonly AdminSyncSourceRow[],
  enabled: boolean,
  launches: readonly Provider[] = [],
) {
  if (busy.value || pending.value) return
  const changed = targets.filter(
    (row) => row.state !== 'chain' && row.enabled !== enabled,
  )
  if (!changed.length) return
  const change = {
    rows: changed,
    impact: adminSyncSourceImpact(changed, connectors.value),
    enabled,
    launches,
  }
  if (!enabled || needsTypedCount(changed.length)) pending.value = change
  else void apply(change)
}

function confirmPending() {
  const change = pending.value
  pending.value = null
  if (change) void apply(change)
}

async function relaunch(provider: Provider) {
  await run({ rows: [], enabled: true, launches: [provider] })
  await readSync()
  schedulePoll()
}

function requestCurrent(enabled: boolean, sync = false) {
  const row = current.value
  if (row) request([row], enabled, sync ? [row.provider] : [])
}

function showCity() {
  if (!current.value) return
  connector.value = null
  tab.value = 'all'
  search.value = current.value.city
  drawer.value = null
}

function focusTable() {
  if (current.value) rowElement(current.value.id)?.focus()
}

function readFocus(target: EventTarget | null): AdminSyncSourceFocus {
  if (!(target instanceof Element)) return 'other'
  if (target.closest('input:not([type="checkbox"]), textarea, select'))
    return 'field'
  return target.closest('button, a, input') ? 'control' : 'other'
}

function cancel() {
  if (recordOverSelection.value && checkedRows.value.length)
    recordOverSelection.value = false
  else checkAll(false)
}

function runShortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || !response.value) return
  if (document.querySelector('dialog[open]')) return
  const shortcut = readAdminSyncSourceShortcut(event, readFocus(event.target))
  if (!shortcut) return
  event.preventDefault()
  const targets = checkedRows.value.length
    ? checkedRows.value
    : current.value
      ? [current.value]
      : []
  if (shortcut === 'previous') void step(-1, true)
  else if (shortcut === 'next') void step(1, true)
  else if (shortcut === 'search') toolbar.value?.focusSearch()
  else if (shortcut === 'check') {
    if (current.value) check(current.value)
  } else if (shortcut === 'check-all') selectAll(true)
  else if (shortcut === 'enable') request(targets, true)
  else if (shortcut === 'disable') request(targets, false)
  else cancel()
}

function openFromRoute() {
  const opened = applyRoute()
  if (!opened) return
  if (!besideTable.value) drawer.value = 'record'
  void nextTick(() =>
    rowElement(chosenId.value)?.scrollIntoView({ block: 'center' }),
  )
}

watch(
  () => route.query,
  () => {
    if (response.value && isForeignRoute()) openFromRoute()
  },
)
// Another list starts from its top.
watch([connector, tab, search], () => {
  document.querySelector('[data-source-list]')?.scrollTo({ top: 0 })
})

let pollTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false

function schedulePoll() {
  clearTimeout(pollTimer)
  if (disposed) return
  pollTimer = setTimeout(
    () => void poll(),
    syncing.value ? SYNC_ACTIVE_DELAY : SYNC_IDLE_DELAY,
  )
}

async function poll() {
  now.value = Date.now()
  if (document.visibilityState === 'visible') await readSync()
  schedulePoll()
}

async function start() {
  now.value = Date.now()
  await load()
  if (response.value) openFromRoute()
}

onMounted(() => {
  window.addEventListener('keydown', runShortcut)
  void start()
  void loadNextRuns()
  void poll()
})
onBeforeUnmount(() => {
  disposed = true
  clearTimeout(pollTimer)
  window.removeEventListener('keydown', runShortcut)
})
</script>

<template>
  <main
    class="flex flex-col px-4 pt-2.5 pb-6 lg:h-[calc(100dvh-74px)] lg:min-h-[480px] lg:px-6 lg:pb-3"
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
        Cinémas sources
      </h1>
      <p
        class="font-mono text-xs font-bold text-accent empty:hidden"
        role="status"
      >
        {{ notice }}
      </p>
      <nav class="ml-auto hidden gap-5.5 lg:flex" aria-label="Pages liées">
        <NuxtLink
          to="/admin/sync"
          class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary"
        >
          Synchronisations
          <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
        </NuxtLink>
        <NuxtLink
          to="/admin/sync-schedules"
          class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary"
        >
          Planification
          <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
        </NuxtLink>
      </nav>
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
        @click="start"
      >
        <RefreshCw :size="16" aria-hidden="true" />
        Réessayer
      </button>
    </div>

    <EditorialStatePanel
      v-if="!response && !loadError"
      class="mt-3"
      semantic="status"
      live="polite"
      size="compact"
      shadow="small"
    >
      <AdminSkeletonRows label="Chargement des cinémas sources…" :rows="6" />
    </EditorialStatePanel>

    <template v-else-if="response">
      <AdminSyncSourceConnectors
        v-model="connector"
        class="mt-1.5 shrink-0 max-lg:order-2 max-lg:mt-2.5"
        :connectors="connectors"
        :activity="activity"
        :now="now"
      />
      <AdminSyncSourceToolbar
        ref="toolbar"
        v-model:tab="tab"
        v-model:search="search"
        class="mt-2.5 shrink-0"
        :rows="scope"
        @leave="focusTable"
      >
        <button
          v-if="checkedRows.length && !besideTable"
          type="button"
          class="editorial-button-outline hidden shrink-0 sm:inline-flex max-lg:order-4 max-lg:mt-2.5 lg:h-[38px] lg:min-h-0 lg:py-0"
          @click="drawer = 'selection'"
        >
          {{ countLabel(checkedRows.length, 'sélectionné') }}
        </button>
      </AdminSyncSourceToolbar>

      <div
        v-if="actionError"
        class="editorial-alert mt-2.5 flex shrink-0 items-center gap-3 pl-3 max-lg:order-5"
        role="alert"
      >
        <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
        <p class="py-2">{{ actionError }}</p>
        <button
          type="button"
          class="ml-auto grid size-11 shrink-0 place-items-center lg:size-9"
          aria-label="Fermer"
          @click="actionError = ''"
        >
          <X :size="16" aria-hidden="true" />
        </button>
      </div>
      <p
        v-if="missingCinema"
        class="editorial-alert mt-2.5 shrink-0 px-3 py-2 max-lg:order-5"
        role="alert"
      >
        Cinéma introuvable : {{ missingCinema }}
      </p>
      <div
        v-if="unexplainedFailure"
        class="mt-2.5 flex shrink-0 flex-wrap items-center gap-x-4 border-2 border-primary lg:flex-nowrap bg-primary-soft px-3 text-[13px] max-lg:order-5"
      >
        <p
          class="min-w-0 py-2 [overflow-wrap:anywhere] lg:truncate"
          :title="unexplainedFailure.detail"
        >
          <b class="text-primary">{{ unexplainedFailure.label }} en échec</b>
          <span class="ml-2 font-mono text-xs"
            >{{ unexplainedFailure.text }}
            <span v-if="unexplainedFailure.detail" class="text-[#5f5f68]">{{
              unexplainedFailure.detail
            }}</span></span
          >
        </p>
        <span class="ml-auto flex items-center gap-4">
          <NuxtLink
            to="/admin/sync"
            class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary lg:min-h-9"
          >
            Journal
            <ArrowUpRight :size="13" stroke-width="2.25" aria-hidden="true" />
          </NuxtLink>
          <button
            type="button"
            class="inline-flex min-h-11 items-center gap-1.5 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary disabled:opacity-50 lg:min-h-9"
            :disabled="busy || activity.has(unexplainedFailure.provider)"
            @click="relaunch(unexplainedFailure.provider)"
          >
            <RefreshCw :size="14" aria-hidden="true" />
            Relancer
          </button>
        </span>
      </div>

      <div class="mt-2.5 flex min-h-0 flex-1 gap-4 max-lg:order-6">
        <AdminSyncSourceTable
          data-source-list
          :rows="visible"
          :adding="tab === 'new'"
          :cities="cities"
          :showtimes="showtimes?.theaters ?? null"
          :today="response.today"
          :checked="checked"
          :current-id="current?.id ?? null"
          :searching="!!search.trim()"
          @open="open"
          @check="check"
          @check-all="selectAll"
          @focused="chosenId = $event.id"
        />
        <component
          :is="besideTable ? 'aside' : AdminSyncScheduleDrawer"
          v-if="panel"
          :label="panel === 'selection' ? 'Sélection' : (current?.name ?? '')"
          :class="{
            'mr-[5px] mb-[5px] flex w-[372px] shrink-0 flex-col overflow-hidden border-2 border-ink bg-surface shadow-[5px_5px_0_#27272a] min-[100rem]:w-[436px]':
              besideTable,
          }"
          @close="leavePanel"
        >
          <AdminSyncSourceSelection
            v-if="panel === 'selection'"
            :class="{ 'h-full': !besideTable }"
            :rows="checkedRows"
            :impact="selectionImpact"
            :cities="cities"
            :next-runs="nextRuns"
            :busy="busy"
            :drawer="!besideTable"
            @back="leavePanel"
            @clear="checkAll(false)"
            @enable="request(checkedRows, true, $event)"
            @disable="request(checkedRows, false)"
          />
          <AdminSyncSourcePanel
            v-else-if="current"
            :class="{ 'h-full': !besideTable }"
            :row="current"
            :connector="currentConnector"
            :neighbours="cities.get(current.citySlug) ?? []"
            :showtimes="showtimes"
            :now="now"
            :busy="busy"
            :drawer="!besideTable"
            :position="currentPosition"
            :selected-count="besideTable ? checkedRows.length : 0"
            @step="step($event, false)"
            @back="leavePanel"
            @city="showCity"
            @enable="requestCurrent(true, $event)"
            @disable="requestCurrent(false, $event)"
            @relaunch="relaunch(current.provider)"
          />
        </component>
      </div>
    </template>

    <AdminSyncSourceDialog
      v-if="pending"
      :impact="pending.impact"
      :name="pending.rows[0]?.name ?? ''"
      :enabled="pending.enabled"
      :launches="pending.launches.length"
      @cancel="pending = null"
      @confirm="confirmPending"
    />
  </main>
</template>
