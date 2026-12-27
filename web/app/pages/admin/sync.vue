<script setup lang="ts">
import {
  AlertTriangle,
  ArrowLeft,
  ArrowUpRight,
  LoaderCircle,
  RefreshCw,
} from '@lucide/vue'
import AdminSyncScheduleDrawer from '~/components/admin/AdminSyncScheduleDrawer.vue'
import { useAdminSyncOverview } from '~/composables/useAdminSyncOverview'
import type { AdminSyncTarget, Provider } from '~/types/api'
import {
  matchesOverviewFilter,
  matchesOverviewSearch,
  problemsFirst,
  readSource,
  sourceName,
  type SyncOverviewFilter,
} from '~/utils/adminSyncOverview'
import {
  planSyncs,
  readActivity,
  readDurations,
  targetName,
} from '~/utils/adminSyncOverviewPlan'
import { announceResult, buildOverviewRow } from '~/utils/adminSyncOverviewRows'
import { readOverviewShortcut } from '~/utils/adminSyncOverviewShortcuts'
import {
  formatPastRun,
  formatScheduleDuration,
} from '~/utils/adminSyncScheduleTime'

definePageMeta({ middleware: 'admin-auth' })
useHead({ title: 'Synchronisation des séances - MesSeances' })

type PanelView = Provider | 'run' | null

const MINUTE = 60_000
/** The address follows once the arrows stop. */
const URL_DELAY = 300

const api = useMesSeancesApi()
const route = useRoute()
const router = useRouter()
const {
  sources,
  current,
  loaded,
  loading,
  loadError,
  launching,
  launchError,
  openRuns,
  runsError,
  openSourceRuns,
  retryRuns,
  refresh,
  launch,
  follow,
  pause,
  dispose,
} = useAdminSyncOverview(api)

const now = ref(0)
const filter = useAdminQueryFilter<SyncOverviewFilter>('filter', [
  'all',
  'failed',
  'attention',
])
const search = ref('')
const view = ref<PanelView>(null)
const focusedKey = ref<Provider | null>(null)
const confirmingAll = ref(false)
const besideTable = ref(true)
const announcement = ref('')
const panelTitle = useTemplateRef<HTMLElement>('panelTitle')
const toolbar = useTemplateRef<{ focusSearch: () => void }>('toolbar')

/** Dates and curves do not need the seconds. */
const minute = computed(() => Math.floor(now.value / MINUTE) * MINUTE)
const durations = computed(() => readDurations(sources.value))
const plan = computed(() =>
  planSyncs(current.value, durations.value, now.value),
)
const active = computed(
  () => plan.value.job !== null || plan.value.queue.length > 0,
)
const allRequested = computed(
  () =>
    plan.value.all || plan.value.queue.some((item) => item.target === 'all'),
)

/** During a run of every source, the table follows its order. */
const ordered = computed(() =>
  plan.value.all ? sources.value : problemsFirst(sources.value),
)
const rows = computed(() =>
  ordered.value
    .filter(
      (source) =>
        matchesOverviewFilter(source, filter.value) &&
        matchesOverviewSearch(source, search.value),
    )
    .map((source) => buildOverviewRow(source, plan.value)),
)
const lastProblem = computed(() =>
  plan.value.all
    ? null
    : (rows.value.findLast((row) => ['failed', 'attention'].includes(row.tone))
        ?.key ?? null),
)
const openKey = computed(() => (view.value === 'run' ? null : view.value))
const openedSource = computed(
  () => sources.value.find((item) => item.target === openKey.value) ?? null,
)
const openActivity = computed(() =>
  openKey.value ? readActivity(plan.value, openKey.value) : null,
)
const openRetry = computed(
  () =>
    current.value?.retries.find((retry) => retry.target === openKey.value) ??
    null,
)
const currentKey = computed(() => {
  const keys = rows.value.map((row) => row.key)
  return (
    [focusedKey.value, openKey.value].find(
      (key) => key && keys.includes(key),
    ) ??
    keys[0] ??
    null
  )
})
const panelOpen = computed(
  () => openedSource.value !== null || (view.value === 'run' && active.value),
)
const panelName = computed(() => {
  if (openedSource.value) return sourceName(openedSource.value.target)
  return plan.value.job ? targetName(plan.value.job.target) : 'File d’attente'
})
const clock = (instant: number) => formatPastRun(instant, instant)
const activityLabel = computed(() => {
  const activity = openActivity.value
  if (activity?.kind === 'running')
    return `En cours ${formatScheduleDuration(activity.step.seconds ?? 0)}`
  if (activity?.kind === 'queued')
    return `File ${activity.waiting.position} · vers ${clock(activity.waiting.startsAt)}`
  if (activity?.kind === 'pending')
    return activity.step.startsAt === null
      ? 'En attente'
      : `Vers ${clock(activity.step.startsAt)}`
  return ''
})

let urlTimer: ReturnType<typeof setTimeout> | undefined
/** The panel on narrow screens has its own history entry. */
let pushed = false
/** That entry is written only after the route's session check. */
let opening: Promise<unknown> | undefined
let closing = false

function sourceQuery(source: Provider | null) {
  const { source: _, ...query } = route.query
  return { query: source ? { ...query, source } : query }
}

function writeAddress(source: Provider | null) {
  clearTimeout(urlTimer)
  if (!besideTable.value) {
    urlTimer = undefined
    if (source && !pushed) {
      pushed = true
      opening = router.push(sourceQuery(source))
    } else void router.replace(sourceQuery(source))
    return
  }
  urlTimer = setTimeout(() => {
    urlTimer = undefined
    if (readSource(route.query.source) !== source)
      void router.replace(sourceQuery(source))
  }, URL_DELAY)
}

function show(next: PanelView) {
  view.value = next
  openSourceRuns(next === 'run' ? null : next)
}

async function focusTitle() {
  await nextTick()
  panelTitle.value?.focus()
}

function openSource(source: Provider, focusPanel = false) {
  show(source)
  focusedKey.value = source
  writeAddress(source)
  if (focusPanel || !besideTable.value) void focusTitle()
}

function openRun() {
  show('run')
  if (besideTable.value) writeAddress(null)
  else void focusTitle()
}

async function focusRow(key: Provider | null) {
  if (!key) return
  focusedKey.value = key
  await nextTick()
  document
    .querySelector<HTMLElement>(`[data-source-key="${CSS.escape(key)}"]`)
    ?.focus()
}

/** Only on narrow screens: beside the table the panel always stays. */
async function closePanel() {
  if (closing) return
  closing = true
  // Going back before the entry exists would leave the page.
  await opening
  closing = false
  const key = openKey.value
  show(null)
  if (pushed) {
    pushed = false
    router.back()
  } else if (route.query.source !== undefined) writeAddress(null)
  void focusRow(key)
}

/** What the panel shows when nothing was asked for. */
function showDefault() {
  if (!besideTable.value) show(null)
  else if (active.value) show('run')
  else show(ordered.value[0]?.target ?? null)
}

async function start(target: AdminSyncTarget) {
  const origin = document.activeElement
  const started = await launch(target)
  if (!started) return
  now.value = Date.now()
  const waiting = plan.value.queue.find((item) => item.target === target)
  announcement.value = waiting
    ? `${targetName(target)} : file d’attente, position ${waiting.position}.`
    : `${targetName(target)} : lancée.`
  if (target === 'all') openRun()
  await nextTick()
  // The button gives way to a state: the focus goes back beside it.
  if (origin instanceof HTMLElement && origin.isConnected) return
  if (document.activeElement !== document.body) return
  if (view.value === target && !focusInTable) panelTitle.value?.focus()
  else void focusRow(readSource(target))
}

let focusInTable = false
function trackFocus(event: FocusEvent) {
  focusInTable =
    event.target instanceof Element &&
    event.target.closest('[data-source-key]') !== null
}

function confirmAll() {
  confirmingAll.value = false
  void start('all')
}

async function loadSchedules() {
  return (await api.adminSyncSchedules()).schedules
}

function moveTo(step: number) {
  const keys = rows.value.map((row) => row.key)
  const index = currentKey.value ? keys.indexOf(currentKey.value) : -1
  const inTable = document.activeElement?.closest('[data-source-key]')
  // The first arrow enters the table on its current row.
  const key =
    inTable || (besideTable.value && openKey.value)
      ? keys[index + step]
      : currentKey.value
  if (!key) return
  if (besideTable.value) openSource(key)
  void focusRow(key)
}

function readFocus(target: EventTarget | null) {
  if (!(target instanceof Element)) return 'other'
  if (target.closest('input, textarea, select, [contenteditable]'))
    return 'field'
  return target.closest('button, a') ? 'control' : 'other'
}

function runShortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || !loaded.value) return
  const shortcut = readOverviewShortcut(event, readFocus(event.target))
  if (!shortcut || document.querySelector('dialog[open]')) return
  event.preventDefault()
  const inTable = document.activeElement?.closest('[data-source-key]')
  const key = inTable ? currentKey.value : openKey.value
  if (shortcut === 'previous') moveTo(-1)
  else if (shortcut === 'next') moveTo(1)
  else if (shortcut === 'search') toolbar.value?.focusSearch()
  else if (shortcut === 'table') void focusRow(currentKey.value)
  else if (shortcut === 'panel') {
    if (currentKey.value) openSource(currentKey.value, true)
  } else if (
    key &&
    !event.repeat &&
    readActivity(plan.value, key).kind === 'idle'
  )
    void start(key)
}

/** The page opens on the source of the address, otherwise on what matters. */
let settled = false
watch(loaded, () => {
  if (settled) return
  settled = true
  const source = readSource(route.query.source)
  if (source) {
    show(source)
    focusedKey.value = source
  } else showDefault()
})

/** Back, forward, or a link to another source. */
watch(
  () => route.query.source,
  (value) => {
    if (!settled || urlTimer !== undefined) return
    const source = readSource(value)
    if (source === openKey.value) return
    if (source) {
      show(source)
      focusedKey.value = source
    } else {
      pushed = false
      if (!besideTable.value && view.value !== 'run') {
        const key = openKey.value
        show(null)
        void focusRow(key)
      }
    }
  },
)

let lastTarget: AdminSyncTarget | null = null
watch([active, () => plan.value.job?.target], ([, target]) => {
  lastTarget = target ?? lastTarget
  // The detail of a finished run gives way to its result.
  if (active.value || view.value !== 'run') return
  const source = readSource(lastTarget)
  if (besideTable.value && source) show(source)
  else showDefault()
})

/** The progress bar may leave with the focus. */
watch(active, async () => {
  const held = document.activeElement !== document.body
  await nextTick()
  if (held && document.activeElement === document.body)
    panelTitle.value?.focus()
})

watch(sources, (latest, earlier) => {
  const before = new Map(
    earlier.map((source) => [source.target, source.last_run?.id]),
  )
  const finished = latest.filter(
    (source) =>
      before.has(source.target) &&
      before.get(source.target) !== source.last_run?.id,
  )
  if (finished.length)
    announcement.value = finished.map(announceResult).join(' ')
})

let clockTimer: ReturnType<typeof setInterval> | undefined
let wide: MediaQueryList | undefined

function readWidth() {
  const beside = wide?.matches ?? true
  if (beside === besideTable.value) return
  besideTable.value = beside
  pushed = false
  if (settled && !openKey.value) showDefault()
}

function followVisibility() {
  now.value = Date.now()
  if (document.visibilityState === 'visible') follow()
  else pause()
}

onMounted(() => {
  now.value = Date.now()
  wide = window.matchMedia('(min-width: 1280px)')
  wide.addEventListener('change', readWidth)
  readWidth()
  window.addEventListener('keydown', runShortcut)
  document.addEventListener('focusin', trackFocus)
  document.addEventListener('visibilitychange', followVisibility)
  clockTimer = setInterval(() => {
    now.value = Date.now()
  }, 1000)
  followVisibility()
})

onBeforeUnmount(() => {
  dispose()
  clearTimeout(urlTimer)
  clearInterval(clockTimer)
  wide?.removeEventListener('change', readWidth)
  window.removeEventListener('keydown', runShortcut)
  document.removeEventListener('focusin', trackFocus)
  document.removeEventListener('visibilitychange', followVisibility)
})
</script>

<template>
  <main
    class="flex flex-col px-4 pt-2.5 pb-3 lg:h-[calc(100dvh-74px)] lg:min-h-[480px] lg:px-6"
  >
    <header
      class="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 lg:min-h-11"
    >
      <AdminMenu />
      <h1
        class="w-full editorial-heading text-2xl leading-[1.05] tracking-[-0.05em] max-sm:order-1 sm:w-auto lg:text-[28px]"
      >
        Synchronisation des séances
      </h1>
      <div class="ml-auto flex items-center gap-x-3.5">
        <NuxtLink
          to="/admin/sync-schedules"
          class="inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary"
        >
          Planification
          <ArrowUpRight :size="16" aria-hidden="true" />
        </NuxtLink>
        <NuxtLink
          to="/admin/sync-sources"
          class="hidden min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary sm:inline-flex"
        >
          Cinémas sources
          <ArrowUpRight :size="16" aria-hidden="true" />
        </NuxtLink>
      </div>
      <button
        v-if="loaded && !allRequested"
        type="button"
        class="editorial-button-outline max-sm:order-2 max-sm:mt-1 max-sm:w-full lg:h-9 lg:min-h-0 lg:px-3 lg:py-0"
        :disabled="launching.has('all')"
        @click="confirmingAll = true"
      >
        <RefreshCw :size="16" aria-hidden="true" />
        Tout synchroniser
      </button>
    </header>

    <p class="sr-only" role="status">{{ announcement }}</p>

    <div
      v-if="loadError || launchError"
      class="editorial-alert mt-2 flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 px-3 py-1"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p>{{ launchError || loadError }}</p>
      <button
        v-if="loadError"
        type="button"
        class="inline-flex min-h-11 items-center gap-2 font-semibold underline underline-offset-2 disabled:opacity-50 lg:min-h-8"
        :disabled="loading"
        @click="refresh"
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
      <AdminSkeletonRows
        label="Chargement de l’état de synchronisation…"
        :rows="6"
      />
    </EditorialStatePanel>

    <template v-else-if="loaded">
      <AdminSyncOverviewToolbar
        ref="toolbar"
        v-model:filter="filter"
        v-model:search="search"
        class="mt-2.5 mb-2.5 shrink-0 lg:mt-1.5"
        :sources="sources"
      >
        <AdminSyncOverviewProgress
          v-if="active"
          :plan="plan"
          :open="view === 'run'"
          @open="openRun"
        />
      </AdminSyncOverviewToolbar>

      <div class="flex min-h-0 flex-1 gap-4">
        <AdminSyncOverviewTable
          :rows="rows"
          :last-problem="lastProblem"
          :open-key="openKey"
          :current-key="currentKey"
          :now="minute"
          :launching="launching"
          @open="openSource($event)"
          @launch="start($event)"
          @focused="focusedKey = $event"
        />

        <component
          :is="besideTable ? 'aside' : AdminSyncScheduleDrawer"
          v-if="panelOpen"
          :label="panelName"
          :aria-label="panelName"
          :class="{
            'w-[392px] shrink-0 overflow-y-auto border-2 border-ink bg-surface min-[1600px]:w-[460px]':
              besideTable,
          }"
          @close="closePanel"
        >
          <div
            class="sticky top-0 z-10 flex min-h-14 items-center gap-2 border-b-2 border-ink bg-highlight px-3.5 xl:min-h-[46px]"
          >
            <button
              v-if="!besideTable"
              type="button"
              class="-ml-3 grid size-11 shrink-0 place-items-center hover:text-primary"
              aria-label="Retour"
              @click="closePanel"
            >
              <ArrowLeft :size="18" aria-hidden="true" />
            </button>
            <h2
              ref="panelTitle"
              tabindex="-1"
              class="editorial-heading min-w-0 truncate text-[19px] focus:outline-none"
            >
              {{ panelName }}
            </h2>
            <template v-if="openedSource">
              <button
                v-if="openActivity?.kind === 'idle'"
                type="button"
                class="ml-auto inline-flex h-11 shrink-0 items-center gap-1.5 border-2 border-ink bg-ink px-2.5 font-mono text-xs font-bold text-white hover:bg-surface hover:text-ink disabled:opacity-50 xl:h-[30px]"
                :disabled="launching.has(openedSource.target)"
                @click="start(openedSource.target)"
              >
                <LoaderCircle
                  v-if="launching.has(openedSource.target)"
                  :size="14"
                  class="motion-safe:animate-spin"
                  aria-hidden="true"
                />
                <RefreshCw v-else :size="14" aria-hidden="true" />
                Relancer
              </button>
              <p
                v-else
                class="ml-auto font-mono text-xs font-bold whitespace-nowrap"
              >
                {{ activityLabel }}
              </p>
            </template>
            <p
              v-else-if="plan.job"
              class="ml-auto font-mono text-xs font-bold whitespace-nowrap"
            >
              {{ plan.job.trigger === 'manual' ? 'Manuelle' : 'Planifiée' }},
              {{ clock(Date.parse(plan.job.started_at)) }}
            </p>
          </div>
          <AdminSyncOverviewSourcePanel
            v-if="openedSource"
            :source="openedSource"
            :runs="openRuns"
            :runs-error="runsError"
            :retry="openRetry"
            :now="minute"
            @retry-runs="retryRuns"
          />
          <AdminSyncOverviewRunPanel
            v-else
            :plan="plan"
            @open="openSource($event)"
          />
        </component>
      </div>
    </template>

    <AdminSyncOverviewAllDialog
      v-if="confirmingAll"
      :plan="plan"
      :durations="durations"
      :now="now"
      :load-schedules="loadSchedules"
      @cancel="confirmingAll = false"
      @confirm="confirmAll"
    />
  </main>
</template>
