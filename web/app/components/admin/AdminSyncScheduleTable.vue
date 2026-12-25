<script setup lang="ts">
import { Check, Minus, Plus, X } from '@lucide/vue'
import type { AdminSyncScheduleTarget } from '~/types/api'
import {
  slotScale,
  type AdminSyncScheduleEntry,
  type AdminSyncScheduleRow,
} from '~/utils/adminSyncSchedulePlan'
import { historyCells, type RunSummary } from '~/utils/adminSyncScheduleRuns'

export interface UnscheduledSource {
  key: string
  target: AdminSyncScheduleTarget
  name: string
  lastRun: RunSummary | null
}

const props = defineProps<{
  /** Every schedule: the strip and the scale do not follow the filters. */
  rows: readonly AdminSyncScheduleRow[]
  visibleRows: readonly AdminSyncScheduleRow[]
  sources: readonly UnscheduledSource[]
  sourcesError: string
  weekday: number | null
  checked: ReadonlySet<string>
  openKey: string | null
  currentKey: string | null
  now: number
  saving: boolean
  toggleable: (entry: AdminSyncScheduleEntry) => boolean
}>()
const emit = defineEmits<{
  open: [key: string]
  add: [time: string]
  plan: [target: AdminSyncScheduleTarget]
  check: [key: string]
  checkAll: []
  toggle: [entry: AdminSyncScheduleEntry]
  time: [entry: AdminSyncScheduleEntry, time: string]
  focused: [key: string]
  typed: [key: string]
  retrySources: []
}>()

const scale = computed(() => slotScale(props.rows))
const allChecked = computed(
  () =>
    props.visibleRows.length > 0 &&
    props.visibleRows.every((row) => props.checked.has(row.key)),
)
/** Rows that follow more than an hour without any departure. */
const separated = computed(() => {
  const keys = new Set<string>()
  props.visibleRows.forEach((row, index) => {
    const previous = props.visibleRows[index - 1]?.departures.at(-1)
    const start = row.departures[0]
    if (previous !== undefined && start !== undefined && start - previous > 60)
      keys.add(row.key)
  })
  return keys
})
const emptyHistory = historyCells([], 0)
</script>

<template>
  <div
    class="@container/plan relative min-w-0 flex-1 self-start border-2 border-ink bg-surface lg:max-h-full lg:overflow-y-auto"
  >
    <AdminSyncScheduleStrip
      class="top-0 z-6 hidden @min-[800px]/plan:block lg:sticky"
      :rows="rows"
      :weekday="weekday"
      :open-key="openKey"
      @open="emit('open', $event)"
      @add="emit('add', $event)"
    />
    <div
      role="grid"
      aria-label="Planifications"
      aria-multiselectable="true"
      class="[--plan-cols:62px_minmax(0,1fr)_auto_54px] @min-[800px]/plan:[--plan-cols:32px_72px_138px_180px_minmax(0,1fr)_92px_104px_60px] @min-[1300px]/plan:[--plan-cols:32px_72px_138px_196px_minmax(0,1fr)_92px_104px_176px_60px] @min-[1800px]/plan:[--plan-cols:32px_72px_138px_196px_minmax(0,1fr)_92px_104px_176px_244px_116px_60px]"
    >
      <div
        role="row"
        class="top-[46px] z-5 hidden h-[30px] grid-cols-(--plan-cols) items-center border-b-2 border-ink bg-highlight font-mono text-[11px] font-bold whitespace-nowrap @min-[800px]/plan:grid lg:sticky"
      >
        <span role="columnheader" class="grid h-full place-items-center">
          <button
            type="button"
            role="checkbox"
            class="grid size-[15px] place-items-center border-2 border-ink"
            :class="allChecked ? 'bg-ink text-white' : 'bg-surface'"
            :aria-checked="allChecked ? true : checked.size ? 'mixed' : false"
            aria-label="Tout sélectionner"
            @click="emit('checkAll')"
          >
            <Check
              v-if="allChecked"
              :size="11"
              stroke-width="4"
              aria-hidden="true"
            />
            <Minus
              v-else-if="checked.size"
              :size="11"
              stroke-width="4"
              aria-hidden="true"
            />
          </button>
        </span>
        <span
          role="columnheader"
          aria-sort="ascending"
          class="px-2"
          title="Europe/Paris"
          >Heure ↑</span
        >
        <span role="columnheader" class="px-2">Jours</span>
        <span role="columnheader" class="px-2">Source</span>
        <span
          role="columnheader"
          class="relative h-full overflow-hidden text-[10.5px] leading-[26px]"
          aria-label="Créneau"
        >
          Départ
          <span
            v-for="(tick, index) in scale.ticks"
            :key="tick"
            class="absolute top-0 pl-1"
            :class="index === scale.ticks.length - 1 ? '-translate-x-full pr-1' : '@max-[960px]/plan:hidden'"
            :style="{ left: `${(tick / scale.minutes) * 100}%` }"
            >{{ tick }}
            min</span
          >
        </span>
        <span
          role="columnheader"
          class="px-2 text-right"
          title="Durée médiane sur 14 jours"
          >Durée</span
        >
        <span
          role="columnheader"
          class="px-2 text-right"
          title="Temps restant avant le départ suivant après l’exécution la plus longue des 14 derniers jours"
          >Marge</span
        >
        <span
          role="columnheader"
          class="hidden px-2 text-right @min-[1300px]/plan:block"
          >14 dernières</span
        >
        <span role="columnheader" class="hidden px-2 @min-[1800px]/plan:block"
          >Dernière exécution</span
        >
        <span role="columnheader" class="hidden px-2 @min-[1800px]/plan:block"
          >Prochaine</span
        >
        <span role="columnheader" class="px-2">Active</span>
      </div>

      <AdminSyncScheduleRow
        v-for="row in visibleRows"
        :key="row.key"
        class="h-auto auto-rows-[29px] @min-[800px]/plan:auto-rows-[minmax(24px,auto)]"
        :row="row"
        :scale="scale"
        :now="now"
        :checked="checked.has(row.key)"
        :open="row.key === openKey"
        :current="row.key === currentKey"
        :separated="separated.has(row.key)"
        :saving="saving"
        :toggleable="toggleable(row.entry)"
        @open="emit('open', row.key)"
        @check="emit('check', row.key)"
        @toggle="emit('toggle', row.entry)"
        @time="emit('time', row.entry, $event)"
        @focused="emit('focused', row.key)"
        @typed="emit('typed', row.key)"
      />

      <div
        v-for="(source, index) in sources"
        :key="source.key"
        role="row"
        :data-schedule-key="source.key"
        :aria-label="`${source.name}, sans planification`"
        :tabindex="source.key === currentKey ? 0 : -1"
        class="grid min-h-[58px] scroll-mt-20 grid-cols-[minmax(0,1fr)_auto] items-center border-line text-[13px] not-last:border-b focus-visible:-outline-offset-2 focus-visible:outline-2 focus-visible:outline-accent focus-visible:ring-0 @min-[800px]/plan:min-h-6 @min-[800px]/plan:grid-cols-(--plan-cols)"
        :class="{ 'border-t-2 border-t-ink': index === 0 && visibleRows.length }"
        @focus="emit('focused', source.key)"
      >
        <span
          role="gridcell"
          class="hidden px-2 font-mono text-xs text-muted @min-[800px]/plan:col-start-2 @min-[800px]/plan:block"
          >—</span
        >
        <span
          role="gridcell"
          class="flex min-w-0 items-center gap-1.5 px-2.5 text-sm font-bold @min-[800px]/plan:col-start-4 @min-[800px]/plan:px-2 @min-[800px]/plan:text-[13px]"
        >
          <Check
            v-if="source.lastRun?.tone === 'success'"
            :size="14"
            stroke-width="2.5"
            class="shrink-0 text-accent"
            aria-label="Dernière exécution réussie"
          />
          <X
            v-else-if="source.lastRun?.tone === 'failure'"
            :size="14"
            stroke-width="2.5"
            class="shrink-0 text-primary"
            aria-label="Dernière exécution en échec"
          />
          <Minus
            v-else
            :size="14"
            class="shrink-0 text-muted"
            aria-hidden="true"
          />
          <span class="truncate">{{ source.name }}</span>
        </span>
        <span
          role="gridcell"
          class="hidden h-6 @min-[800px]/plan:block"
          aria-label="Créneau"
        >
          <AdminSyncScheduleSlot :row="null" :scale="scale" />
        </span>
        <span
          role="gridcell"
          class="hidden px-2 text-right font-mono text-xs text-muted @min-[800px]/plan:block"
          >—</span
        >
        <span
          role="gridcell"
          class="hidden px-2 text-right font-mono text-xs text-muted @min-[800px]/plan:block"
          >—</span
        >
        <span
          role="gridcell"
          class="hidden px-2 @min-[1300px]/plan:block"
          aria-label="Aucune exécution planifiée"
        >
          <AdminSyncScheduleHistoryCells :cells="emptyHistory" />
        </span>
        <span
          role="gridcell"
          class="hidden truncate px-2 @min-[1800px]/plan:block"
        >
          <template v-if="source.lastRun">
            <span
              class="font-bold"
              :class="{
                'text-accent': source.lastRun.tone === 'success',
                'text-primary': source.lastRun.tone === 'failure',
              }"
              >{{
                source.lastRun.result
              }}</span
            >
            <span class="ml-1 font-mono text-xs">{{
              source.lastRun.detail
            }}</span>
          </template>
          <button
            v-else-if="sourcesError"
            type="button"
            class="font-semibold text-primary underline underline-offset-2"
            :title="sourcesError"
            @click="emit('retrySources')"
          >
            Non chargée, réessayer
          </button>
          <span v-else class="text-muted">—</span>
        </span>
        <span
          role="gridcell"
          class="px-2.5 @min-[800px]/plan:-col-end-1 @min-[800px]/plan:px-2 @min-[1800px]/plan:col-start-10 @min-[1800px]/plan:col-end-12"
        >
          <button
            type="button"
            tabindex="-1"
            class="inline-flex h-11 items-center gap-1 border-2 border-ink bg-surface px-3 font-mono text-[11px] font-bold enabled:hover:bg-highlight disabled:opacity-50 @min-[800px]/plan:h-5 @min-[800px]/plan:border-[1.5px] @min-[800px]/plan:px-1.5"
            :disabled="saving"
            :aria-label="`Planifier ${source.name}`"
            @click="emit('plan', source.target)"
          >
            <Plus :size="11" stroke-width="3" aria-hidden="true" />
            <span class="@min-[800px]/plan:hidden @min-[1800px]/plan:inline"
              >Planifier</span
            >
          </button>
        </span>
      </div>
    </div>
    <p
      v-if="!visibleRows.length && !sources.length"
      class="px-4 py-10 text-center text-sm text-muted"
    >
      Aucune planification.
    </p>
  </div>
</template>
