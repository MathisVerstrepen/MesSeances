<script setup lang="ts">
import { AlertTriangle, Check, Minus, X } from '@lucide/vue'
import type {
  AdminSyncScheduleRow,
  SlotScale,
} from '~/utils/adminSyncSchedulePlan'
import { nextRowRuns } from '~/utils/adminSyncSchedulePlan'
import {
  describeHistory,
  historyCells,
  runTone,
  summarizeScheduleRun,
} from '~/utils/adminSyncScheduleRuns'
import {
  ADMIN_SYNC_WEEKDAYS,
  formatClock,
  formatNextRun,
  formatScheduleDuration,
  formatScheduleMargin,
  parseClockInput,
} from '~/utils/adminSyncScheduleTime'

const props = defineProps<{
  row: AdminSyncScheduleRow
  scale: SlotScale
  now: number
  checked: boolean
  open: boolean
  current: boolean
  separated: boolean
  saving: boolean
  toggleable: boolean
}>()
const emit = defineEmits<{
  open: []
  check: []
  toggle: []
  time: [time: string]
  focused: []
  /** The time field closed from the keyboard: the row takes the focus back. */
  typed: []
}>()

const entry = computed(() => props.row.entry)
const label = computed(() => `${props.row.name} ${timeLabel.value}`.trim())
const timeLabel = computed(() => {
  const { draft } = entry.value
  if (draft.kind !== 'cron') return draft.time || '—'
  const [first, ...others] = props.row.departures
  if (first === undefined) return 'Cron'
  return others.length
    ? `${formatClock(first)} +${others.length}`
    : formatClock(first)
})
const daysLabel = computed(() => {
  const { weekdays } = props.row
  if (weekdays?.length === ADMIN_SYNC_WEEKDAYS.length) return 'Tous les jours'
  const names = ADMIN_SYNC_WEEKDAYS.flatMap((day, index) =>
    weekdays?.includes(index) ? [day.label] : [],
  )
  return names.length ? names.join(', ') : 'Aucun jour'
})
const margin = computed(() => {
  const { row } = props
  if (entry.value.removed) return { text: 'Supprimée', tone: 'removed' }
  if (!row.available) return { text: 'Indisponible', tone: 'unavailable' }
  if (row.margin === null) return { text: '—', tone: 'none' }
  return {
    text: formatScheduleMargin(row.margin),
    tone: row.margin < 0 ? 'warning' : 'known',
  }
})
const marginClass = computed(() => {
  if (margin.value.tone === 'warning')
    return 'bg-amber-200 px-1.5 font-bold text-ink'
  if (margin.value.tone === 'unavailable')
    return 'bg-amber-200 px-1 text-[11px] font-bold text-ink'
  if (margin.value.tone === 'removed')
    return 'bg-primary px-1.5 font-bold text-white'
  return margin.value.tone === 'none' ? 'text-muted' : ''
})
const history = computed(
  () => entry.value.persisted?.history?.recent_runs ?? [],
)
const lastRun = computed(() =>
  summarizeScheduleRun(props.row.lastRun, props.now),
)
const nextRun = computed(() => {
  const [run] = props.row.active ? nextRowRuns(props.row, props.now, 1) : []
  return run === undefined ? '—' : formatNextRun(run, props.now)
})
const tone = computed(() => runTone(props.row.lastState))
const background = computed(() => {
  if (props.open || props.checked) return 'bg-[#dde7db]'
  if (entry.value.dirty || entry.value.removed) return 'bg-amber-50'
  return 'bg-surface hover:bg-accent-soft'
})

const typed = ref<string | null>(null)
const invalid = ref(false)
const timeInput = ref<HTMLInputElement | null>(null)

async function startTyping() {
  if (props.saving || entry.value.removed) return
  if (entry.value.draft.kind === 'cron') {
    emit('open')
    return
  }
  typed.value = entry.value.draft.time
  invalid.value = false
  await nextTick()
  timeInput.value?.select()
}

function stopTyping() {
  typed.value = null
}

function cancelTyping() {
  stopTyping()
  emit('typed')
}

function applyTyped(keepInvalid: boolean) {
  if (typed.value === null) return
  const time = parseClockInput(typed.value)
  if (time === null && keepInvalid) {
    invalid.value = true
    return
  }
  stopTyping()
  if (time !== null && time !== entry.value.draft.time) emit('time', time)
  if (keepInvalid) emit('typed')
}

/** An invalid time is kept as a change, which the save refuses with its error. */
function applyBeforeSave() {
  if (typed.value === null) return
  const time = parseClockInput(typed.value) ?? typed.value.trim()
  stopTyping()
  if (time !== entry.value.draft.time) emit('time', time)
  emit('typed')
}
</script>

<template>
  <div
    role="row"
    :data-schedule-key="row.key"
    :aria-label="label"
    :aria-selected="checked"
    :aria-current="open || undefined"
    :tabindex="current ? 0 : -1"
    class="grid scroll-mt-20 cursor-pointer grid-cols-(--plan-cols) items-center border-line text-[13px] not-last:border-b focus-visible:z-3 focus-visible:-outline-offset-2 focus-visible:outline-2 focus-visible:outline-accent focus-visible:ring-0"
    :class="[
      background,
      open ? 'shadow-[inset_4px_0_0_var(--color-ink)]' : '',
      separated ? 'border-t-2 border-t-ink' : '',
    ]"
    @click="emit('open')"
    @focus="emit('focused')"
  >
    <span
      role="gridcell"
      class="hidden h-full place-items-center @min-[800px]/plan:grid"
      @click.stop="emit('check')"
    >
      <span
        role="checkbox"
        class="grid size-[15px] place-items-center border-2 border-ink"
        :class="checked ? 'bg-ink text-white' : 'bg-surface'"
        :aria-checked="checked"
        :aria-label="`Sélectionner ${label}`"
      >
        <Check v-if="checked" :size="11" stroke-width="4" aria-hidden="true" />
      </span>
    </span>

    <span
      role="gridcell"
      class="self-end pl-2.5 font-mono text-[15px] font-bold @min-[800px]/plan:self-center @min-[800px]/plan:px-2 @min-[800px]/plan:text-[13px]"
      @click.stop
    >
      <input
        v-if="typed !== null"
        ref="timeInput"
        v-model="typed"
        type="text"
        inputmode="numeric"
        maxlength="6"
        autocomplete="off"
        class="h-7 w-full border-2 border-ink bg-surface text-center @min-[800px]/plan:h-[21px]"
        :class="{ 'border-primary text-primary': invalid }"
        :aria-label="`Heure de ${label}`"
        :aria-invalid="invalid"
        @keydown.enter.prevent.stop="applyTyped(true)"
        @keydown.esc.prevent.stop="cancelTyping"
        @keydown.ctrl.s="applyBeforeSave"
        @keydown.meta.s="applyBeforeSave"
        @blur="applyTyped(false)"
      >
      <button
        v-else
        type="button"
        tabindex="-1"
        class="relative before:absolute before:-inset-x-2.5 before:-inset-y-3 @min-[800px]/plan:before:hidden border-b-[1.5px] border-dashed border-line-hover leading-tight whitespace-nowrap hover:border-accent hover:text-accent"
        :class="{ 'line-through': entry.removed, 'text-muted': !row.active }"
        :aria-label="`Modifier l’heure de ${label}`"
        @click="startTyping"
      >
        {{ timeLabel }}
      </button>
    </span>

    <span
      role="gridcell"
      class="col-span-2 col-start-1 row-start-2 min-w-0 self-start pt-1 pl-2.5 @min-[800px]/plan:col-auto @min-[800px]/plan:row-auto @min-[800px]/plan:self-center @min-[800px]/plan:px-2 @min-[800px]/plan:pt-0"
    >
      <span
        v-if="entry.draft.kind === 'cron'"
        class="block truncate font-mono text-xs"
        :title="entry.draft.expression"
        >{{
          entry.draft.expression || '—'
        }}</span
      >
      <span v-else class="flex gap-0.5" role="img" :aria-label="daysLabel">
        <span
          v-for="(day, index) in ADMIN_SYNC_WEEKDAYS"
          :key="day.value"
          class="h-4 w-3.5 text-center font-mono text-[10px] leading-4 font-bold @min-[800px]/plan:w-[15px]"
          :class="row.weekdays?.includes(index) ? 'bg-ink text-white' : 'text-line-hover'"
          >{{
            day.letter
          }}</span
        >
      </span>
    </span>

    <span
      role="gridcell"
      class="col-span-2 col-start-2 row-start-1 flex min-w-0 items-center gap-1.5 self-end pl-2.5 text-sm font-bold @min-[800px]/plan:col-auto @min-[800px]/plan:row-auto @min-[800px]/plan:self-center @min-[800px]/plan:px-2 @min-[800px]/plan:text-[13px]"
      :class="{ 'text-muted': !row.active }"
    >
      <Check
        v-if="tone === 'success'"
        :size="14"
        stroke-width="2.5"
        class="shrink-0 text-accent"
        aria-label="Dernière exécution réussie"
      />
      <X
        v-else-if="tone === 'failure'"
        :size="14"
        stroke-width="2.5"
        class="shrink-0 text-primary"
        aria-label="Dernière exécution en échec"
      />
      <Minus v-else :size="14" class="shrink-0 text-muted" aria-hidden="true" />
      <span class="truncate" :title="row.name">{{ row.name }}</span>
    </span>

    <span
      role="gridcell"
      class="hidden h-6 @min-[800px]/plan:block"
      aria-label="Créneau"
    >
      <AdminSyncScheduleSlot :row="row" :scale="scale" />
    </span>

    <span
      role="gridcell"
      class="hidden px-2 text-right font-mono text-xs whitespace-nowrap @min-[800px]/plan:block"
      >{{
        row.median === null ? '—' : formatScheduleDuration(row.median)
      }}</span
    >

    <span
      role="gridcell"
      class="col-start-3 row-start-2 self-start pt-1 pl-2.5 text-right font-mono text-xs whitespace-nowrap @min-[800px]/plan:col-auto @min-[800px]/plan:row-auto @min-[800px]/plan:self-center @min-[800px]/plan:px-2 @min-[800px]/plan:pt-0"
    >
      <span class="inline-block" :class="marginClass">{{ margin.text }}</span>
    </span>

    <span
      role="gridcell"
      class="hidden px-2 @min-[1300px]/plan:block"
      :aria-label="describeHistory(history)"
    >
      <AdminSyncScheduleHistoryCells :cells="historyCells(history, now)" />
    </span>

    <span role="gridcell" class="hidden truncate px-2 @min-[1800px]/plan:block">
      <template v-if="lastRun">
        <span
          class="font-bold"
          :class="{
            'text-accent': lastRun.tone === 'success',
            'text-primary': lastRun.tone === 'failure',
          }"
          >{{
            lastRun.result
          }}</span
        >
        <span class="ml-1 font-mono text-xs">{{ lastRun.detail }}</span>
      </template>
      <span v-else class="text-muted">—</span>
    </span>

    <span
      role="gridcell"
      class="hidden px-2 font-mono text-xs whitespace-nowrap @min-[1800px]/plan:block"
      >{{
        nextRun
      }}</span
    >

    <span
      role="gridcell"
      class="col-start-4 row-span-2 row-start-1 h-full @min-[800px]/plan:col-auto @min-[800px]/plan:row-auto"
      @click.stop
    >
      <AdminSyncScheduleSwitch
        class="size-full"
        tabindex="-1"
        :checked="entry.draft.enabled"
        :label="`Active : ${label}`"
        :disabled="!toggleable"
        @toggle="emit('toggle')"
      />
    </span>

    <span
      v-if="entry.error"
      role="gridcell"
      class="col-span-full flex items-center gap-2 border-t border-primary-line bg-primary-soft px-2.5 py-1 text-xs font-semibold text-primary"
    >
      <AlertTriangle :size="14" class="shrink-0" aria-hidden="true" />
      {{ entry.error }}
    </span>
  </div>
</template>
