<script setup lang="ts">
import {
  Ban,
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  Pencil,
} from '@lucide/vue'
import type {
  PlanningBlock,
  PlanningBlockDraft,
  PlanningItem,
  PlanningView,
} from '~/types/planning'
import { todayInParis } from '~/utils/date'
import {
  blockLabel,
  blockRecurrenceLabel,
  formatClockLabel,
  PLANNING_VIEW_LABELS,
  PLANNING_VIEWS,
  planningInspectorItem,
  planningPeriodLabel,
  segmentsByDate,
  shiftPlanningDate,
  viewDates,
} from '~/utils/personalPlanning'
import {
  calendarDate,
  enumQueryValue,
  mergeOwnedQuery,
  queriesEqual,
  singularQueryValue,
} from '~/utils/routeQuery'

definePageMeta({ middleware: 'account-auth' })
useHead({ title: 'Mon planning - MesSeances' })

const OWNED_QUERY_KEYS = ['vue', 'date'] as const

const route = useRoute()
const router = useRouter()
const planning = usePersonalPlanning()
const account = useAccountSession()
const inspector = provideShowtimeInspector('personal-planning-inspector')
const today = ref(todayInParis())
const now = ref(Date.now())
const queryView = computed(() =>
  enumQueryValue(singularQueryValue(route.query.vue), PLANNING_VIEWS),
)
// Links without a view open the account's default view.
const view = computed<PlanningView>(
  () => queryView.value ?? planning.defaultView.value,
)
const date = computed(
  () => calendarDate(singularQueryValue(route.query.date)) ?? today.value,
)
const dates = computed(() => viewDates(view.value, date.value))
// Shown while swiping the time grid to them.
const previousDates = computed(() =>
  viewDates(view.value, shiftPlanningDate(view.value, date.value, -1)),
)
const nextDates = computed(() =>
  viewDates(view.value, shiftPlanningDate(view.value, date.value, 1)),
)
const segments = computed(() => segmentsByDate(planning.items.value))
const periodLabel = computed(() => planningPeriodLabel(view.value, date.value))
const selectedKey = computed(() => inspector.selected.value?.key ?? '')
const upcomingCount = computed(
  () =>
    planning.items.value.filter(
      (item) => Date.parse(item.start_time) > now.value,
    ).length,
)
const dialog = shallowRef<{
  block: PlanningBlock | null
  initial: PlanningBlockDraft
} | null>(null)
let clockTimer: number | undefined

// Showtimes of the visible period only: the panel closes when its showtime
// leaves the view or the planning.
useShowtimeInspectorItems(inspector, () => {
  const visible = new Set<string>()
  const items: PlanningItem[] = []
  for (const day of dates.value)
    for (const segment of segments.value.get(day) ?? [])
      if (!visible.has(segment.item.id)) {
        visible.add(segment.item.id)
        items.push(segment.item)
      }
  return items.map(planningInspectorItem)
})

function navigate(values: { vue?: PlanningView; date?: string }) {
  const nextView = values.vue ?? view.value
  const nextDate = values.date ?? date.value
  const query = mergeOwnedQuery(route.query, OWNED_QUERY_KEYS, {
    vue: nextView === planning.defaultView.value ? undefined : nextView,
    date: nextDate === today.value ? undefined : nextDate,
  })
  if (!queriesEqual(route.query, query)) void router.replace({ query })
}

// Selected default view; returns to the saved one when saving fails.
const defaultViewChoice = ref<PlanningView>(planning.defaultView.value)
watch(planning.defaultView, (value) => {
  defaultViewChoice.value = value
})

async function saveDefaultView() {
  const value = defaultViewChoice.value
  if (value === planning.defaultView.value) return
  // The view shown stays: pin it in the address before the default changes.
  if (!queryView.value)
    await router.replace({
      query: mergeOwnedQuery(route.query, ['vue'], { vue: view.value }),
    })
  if (!(await planning.saveDefaultView(value)))
    defaultViewChoice.value = planning.defaultView.value
}

function openItem(item: PlanningItem, event: MouseEvent) {
  inspector.open(planningInspectorItem(item), event)
}

function newBlock() {
  planning.clearActionError()
  dialog.value = {
    block: null,
    initial: {
      label: '',
      start: '09:00',
      end: '18:00',
      date: null,
      weekdays: [1, 2, 3, 4, 5],
    },
  }
}

function editBlock(block: PlanningBlock) {
  planning.clearActionError()
  dialog.value = { block, initial: { ...block } }
}

async function saveBlock(draft: PlanningBlockDraft) {
  const current = dialog.value
  if (!current) return
  if (await planning.saveBlock(draft, current.block?.id)) dialog.value = null
}

async function deleteBlock() {
  const block = dialog.value?.block
  if (!block) return
  if (await planning.removeBlock(block.id)) dialog.value = null
}

function tick() {
  now.value = Date.now()
  today.value = todayInParis()
  clockTimer = window.setTimeout(tick, 60_000 - (Date.now() % 60_000))
}

// Keep canonical, valid queries in the address bar, once in the browser. An
// explicit view stays: the default view is only known once loaded.
watch(
  () => route.query,
  (query) => {
    if (import.meta.server) return
    const canonical = mergeOwnedQuery(query, OWNED_QUERY_KEYS, {
      vue: queryView.value,
      date: date.value === today.value ? undefined : date.value,
    })
    if (!queriesEqual(query, canonical))
      void router.replace({ query: canonical })
  },
  { immediate: true },
)

onMounted(() => {
  planning.ensure()
  tick()
})
onBeforeUnmount(() => {
  if (clockTimer) window.clearTimeout(clockTimer)
})
</script>

<template>
  <AccountShell
    title="Mon planning"
    account-area
    back-to-account
    hide-explore
    hide-logout
    wide
    bare-on-phone
  >
    <!-- Phones fit everything on the title row: view menu and icon-only button. -->
    <template #title-actions>
      <div class="flex shrink-0 items-center gap-2">
        <PlanningViewMenu
          class="sm:hidden"
          :view="view"
          :disabled="!planning.ready.value"
          @select="navigate({ vue: $event })"
        />
        <button
          type="button"
          class="account-secondary shrink-0 max-sm:size-12 max-sm:px-0!"
          :disabled="!planning.ready.value || planning.atBlockLimit.value"
          @click="newBlock()"
        >
          <Ban :size="16" aria-hidden="true" />
          <span class="max-sm:sr-only">Banaliser des heures</span>
        </button>
      </div>
    </template>

    <div
      v-if="planning.ready.value"
      class="mb-4 flex flex-wrap items-center gap-x-4 gap-y-3"
      role="toolbar"
      aria-label="Affichage du planning"
    >
      <div
        class="flex border-2 border-ink max-sm:hidden"
        role="group"
        aria-label="Vue"
      >
        <button
          v-for="option in PLANNING_VIEWS"
          :key="option"
          type="button"
          class="min-h-11 border-r-2 border-ink px-3 font-mono text-xs font-black uppercase tracking-[0.06em] last:border-r-0 sm:px-4"
          :class="view === option ? 'bg-ink text-white' : 'bg-surface hover:bg-highlight'"
          :aria-pressed="view === option"
          @click="navigate({ vue: option })"
        >
          {{ PLANNING_VIEW_LABELS[option] }}
        </button>
      </div>
      <!-- Fixed width: the arrows stay in place whatever the period label. -->
      <div class="flex w-full items-center gap-2 sm:w-[30rem] sm:gap-3">
        <button
          type="button"
          class="inline-flex size-11 shrink-0 items-center justify-center border-2 border-ink bg-surface hover:bg-highlight"
          aria-label="Période précédente"
          @click="navigate({ date: shiftPlanningDate(view, date, -1) })"
        >
          <ChevronLeft :size="18" aria-hidden="true" />
        </button>
        <h2
          class="min-w-0 flex-1 text-center text-xl font-black capitalize leading-tight tracking-[-0.035em] text-balance sm:text-2xl"
          aria-live="polite"
        >
          {{ periodLabel }}
        </h2>
        <button
          type="button"
          class="inline-flex size-11 shrink-0 items-center justify-center border-2 border-ink bg-surface hover:bg-highlight"
          aria-label="Période suivante"
          @click="navigate({ date: shiftPlanningDate(view, date, 1) })"
        >
          <ChevronRight :size="18" aria-hidden="true" />
        </button>
      </div>
    </div>

    <div
      v-if="planning.error.value && !planning.ready.value"
      role="alert"
      class="account-alert mb-6 space-y-3"
    >
      <p>{{ planning.error.value }}</p>
      <button
        type="button"
        class="account-secondary"
        @click="planning.reload()"
      >
        Réessayer
      </button>
    </div>
    <div v-else-if="!planning.ready.value" :aria-busy="true">
      <p role="status">Chargement du planning…</p>
      <div
        class="mt-5 h-96 border-2 border-ink/20 bg-subtle motion-safe:animate-pulse"
        aria-hidden="true"
      />
    </div>
    <template v-else>
      <p
        v-if="planning.actionError.value && !dialog"
        role="alert"
        class="account-alert mb-4"
      >
        {{ planning.actionError.value }}
      </p>
      <div
        v-if="!upcomingCount"
        class="mb-4 flex flex-wrap items-center gap-x-4 gap-y-2 border-l-4 border-ink bg-[#f1efe8] p-4 text-sm"
      >
        <CalendarDays :size="18" class="shrink-0" aria-hidden="true" />
        <p class="min-w-0 flex-1">
          Aucune séance à venir. Ouvrez le détail d’une séance pour l’ajouter à
          votre planning.
        </p>
        <NuxtLink to="/planning" class="account-link"
          >Trouver une séance</NuxtLink
        >
      </div>

      <PersonalPlanningMonth
        v-if="view === 'mois'"
        class="max-sm:-mx-4 max-sm:border-x-0 max-sm:shadow-none"
        :dates="dates"
        :month="date.slice(0, 7)"
        :segments="segments"
        :blocks="planning.blocks.value"
        :today="today"
        :now="now"
        :selected-key="selectedKey"
        @open-item="openItem"
        @select-date="navigate({ vue: 'jour', date: $event })"
      />
      <PersonalPlanningTimeGrid
        v-else
        class="max-sm:-mx-4 max-sm:border-x-0 max-sm:shadow-none"
        :dates="dates"
        :previous-dates="previousDates"
        :next-dates="nextDates"
        :segments="segments"
        :blocks="planning.blocks.value"
        :today="today"
        :now="now"
        :selected-key="selectedKey"
        @open-item="openItem"
        @edit-block="editBlock"
        @page="navigate({ date: shiftPlanningDate(view, date, $event) })"
      />

      <section
        aria-labelledby="planning-blocks-heading"
        class="mt-10 border-t-2 border-ink pt-6"
      >
        <h2 id="planning-blocks-heading" class="account-heading">
          Heures indisponibles
        </h2>
        <ul
          v-if="planning.blocks.value.length"
          class="mt-4 divide-y-2 divide-ink/15"
        >
          <li
            v-for="block in planning.blocks.value"
            :key="block.id"
            class="flex min-h-14 items-center gap-3 py-2"
          >
            <span
              class="size-8 shrink-0 border-2 border-ink/40"
              :style="{ backgroundImage: 'repeating-linear-gradient(135deg, rgba(39, 39, 42, 0.25) 0 4px, transparent 4px 8px)' }"
              aria-hidden="true"
            />
            <div class="min-w-0 flex-1">
              <p class="truncate font-semibold">{{ blockLabel(block) }}</p>
              <p class="font-mono text-xs font-bold text-muted">
                {{ blockRecurrenceLabel(block) }} ·
                {{ formatClockLabel(block.start) }}–{{
                  formatClockLabel(block.end)
                }}
              </p>
            </div>
            <button
              type="button"
              class="account-secondary shrink-0"
              :aria-label="`Modifier ${blockLabel(block)}`"
              @click="editBlock(block)"
            >
              <Pencil :size="16" aria-hidden="true" />
              <span class="hidden sm:inline">Modifier</span>
            </button>
          </li>
        </ul>
        <p v-else class="mt-4 text-sm">
          Aucune heure banalisée. Utilisez « Banaliser des heures » pour
          indiquer vos indisponibilités.
        </p>
      </section>

      <section
        aria-labelledby="planning-default-view-heading"
        class="mt-10 grid gap-3 border-t-2 border-ink pt-6 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center"
      >
        <h2 id="planning-default-view-heading" class="account-heading">
          Vue par défaut
        </h2>
        <fieldset
          class="min-w-0 justify-self-start sm:justify-self-end"
          aria-labelledby="planning-default-view-heading"
          :disabled="planning.saving.value || account.writesBlocked.value"
          :aria-busy="planning.saving.value"
        >
          <div
            class="grid w-fit grid-cols-4 divide-x divide-ink border-2 border-ink bg-surface"
          >
            <label
              v-for="option in PLANNING_VIEWS"
              :key="option"
              class="relative cursor-pointer"
            >
              <input
                v-model="defaultViewChoice"
                type="radio"
                name="planning-default-view"
                :value="option"
                class="peer absolute inset-0 z-20 m-0 size-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
                @change="saveDefaultView"
              >
              <span
                class="flex min-h-11 min-w-11 items-center justify-center px-3 text-sm font-semibold whitespace-nowrap sm:px-4 peer-checked:bg-ink peer-checked:text-white peer-focus-visible:relative peer-focus-visible:z-10 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ink peer-disabled:cursor-not-allowed peer-disabled:opacity-55"
                >{{
                  PLANNING_VIEW_LABELS[option]
                }}</span
              >
            </label>
          </div>
        </fieldset>
      </section>
    </template>

    <PlanningBlockDialog
      v-if="dialog"
      :block="dialog.block"
      :initial="dialog.initial"
      :saving="planning.saving.value"
      :error="planning.actionError.value"
      @close="dialog = null"
      @save="saveBlock"
      @delete="deleteBlock"
    />
    <ShowtimeInspector :controller="inspector" />
  </AccountShell>
</template>
