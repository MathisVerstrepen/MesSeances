<script setup lang="ts">
import {
  AlertTriangle,
  ArrowUpRight,
  Check,
  Minus,
  Plus,
  RotateCcw,
  Trash2,
  X,
} from '@lucide/vue'
import type { AdminSyncScheduleKind, AdminSyncWeekday } from '~/types/api'
import {
  freeScheduleSlots,
  nextRowRuns,
  type AdminSyncScheduleRow,
} from '~/utils/adminSyncSchedulePlan'
import { listAttempts } from '~/utils/adminSyncScheduleRuns'
import { isAdminSyncScheduleProvider } from '~/utils/adminSyncScheduleTargets'
import {
  ADMIN_SYNC_WEEKDAYS,
  readClock,
  formatClock,
  formatRunDay,
  formatScheduleMargin,
  parisTime,
  parseClockInput,
  shiftScheduleDraft,
} from '~/utils/adminSyncScheduleTime'
import {
  validateAdminSyncScheduleDraft,
  type AdminSyncScheduleDraft,
} from '~/utils/adminSyncSchedules'

const props = defineProps<{
  row: AdminSyncScheduleRow
  rows: readonly AdminSyncScheduleRow[]
  now: number
  saving: boolean
  toggleable: boolean
}>()
const emit = defineEmits<{
  open: [key: string]
  add: []
  edit: [changes: Partial<AdminSyncScheduleDraft>]
  remove: []
  restore: []
}>()

const KINDS: { value: AdminSyncScheduleKind; label: string }[] = [
  { value: 'daily', label: 'Quotidien' },
  { value: 'weekly', label: 'Hebdo' },
  { value: 'cron', label: 'Cron' },
]
const entry = computed(() => props.row.entry)
const draft = computed(() => entry.value.draft)
const locked = computed(() => props.saving || entry.value.removed)
/** The runs of a source; the TMDB tasks have none there. */
const journalLink = computed(() =>
  isAdminSyncScheduleProvider(props.row.target)
    ? `/admin/sync?source=${props.row.target}`
    : '/admin/sync',
)
const siblings = computed(() =>
  props.rows.filter((row) => row.target === props.row.target),
)

function siblingLabel({ entry: sibling, departures }: AdminSyncScheduleRow) {
  const { kind, weekdays } = sibling.draft
  const [start, ...others] = departures
  if (kind === 'cron' && (start === undefined || others.length)) return 'Cron'
  if (start === undefined) return 'Nouvelle'
  const time = formatClock(start)
  const [day, ...otherDays] = weekdays
  if (kind !== 'weekly' || !day) return time
  const short = ADMIN_SYNC_WEEKDAYS.find((item) => item.value === day)?.short
  return `${short?.toLowerCase()}.${otherDays.length ? ` +${otherDays.length}` : ''} ${time}`
}

const touched = ref(false)
const typedTime = ref('')
watch(
  () => props.row.key,
  () => {
    touched.value = false
  },
)
watch(
  () => [props.row.key, draft.value.time],
  () => {
    typedTime.value = draft.value.time
  },
  { immediate: true },
)
const validation = computed(() => validateAdminSyncScheduleDraft(draft.value))
const fieldErrors = computed(() =>
  touched.value || entry.value.error ? validation.value.errors : {},
)

function applyTime() {
  const time = parseClockInput(typedTime.value) ?? typedTime.value.trim()
  typedTime.value = time
  touched.value = true
  if (time !== draft.value.time) emit('edit', { time })
}

function applyExpression(event: Event) {
  if (event.target instanceof HTMLInputElement)
    emit('edit', { expression: event.target.value })
}

function toggleWeekday(day: AdminSyncWeekday) {
  touched.value = true
  const { weekdays } = draft.value
  emit('edit', {
    weekdays: weekdays.includes(day)
      ? weekdays.filter((other) => other !== day)
      : [...weekdays, day],
  })
}

const previousTime = computed(() => {
  const schedule = entry.value.persisted?.schedule
  return schedule &&
    schedule.kind !== 'cron' &&
    schedule.time !== draft.value.time
    ? schedule.time
    : ''
})

function endAfter(seconds: number | null): string {
  const start = props.row.departures[0]
  return seconds === null || start === undefined
    ? '—'
    : formatClock(start + seconds / 60)
}

const slots = computed(() =>
  draft.value.kind === 'cron' || locked.value
    ? []
    : freeScheduleSlots(props.rows, props.row),
)
const nextRuns = computed(() => nextRowRuns(props.row, props.now, 5))
const nextRunsNote = computed(() => {
  if (draft.value.kind === 'cron' && entry.value.dirty)
    return 'Enregistrez pour afficher les dates.'
  return validation.value.valid ? 'Aucun horaire disponible.' : '—'
})
const recentRuns = computed(
  () => entry.value.persisted?.history?.recent_runs ?? [],
)
const attempts = computed(() => listAttempts(recentRuns.value, 6))
const attemptsNote = computed(() => {
  if (!isAdminSyncScheduleProvider(props.row.target))
    return 'Résultats non enregistrés pour cette tâche.'
  return 'Aucune exécution enregistrée.'
})
/** Only the current state matters: an old failure is in the list. */
const lastError = computed(() => attempts.value[0]?.error ?? null)
const title = 'mb-1.5 font-mono text-[11px] font-bold'
const small =
  'h-11 border-2 border-ink bg-surface px-2.5 font-mono text-xs font-bold enabled:hover:bg-highlight disabled:cursor-not-allowed disabled:opacity-50 xl:h-10'
</script>

<template>
  <div class="divide-y divide-line-hover text-[13px]">
    <div
      class="flex flex-wrap gap-1.5 px-3.5 py-3"
      role="group"
      aria-label="Planifications de la source"
    >
      <button
        v-for="sibling in siblings"
        :key="sibling.key"
        type="button"
        class="h-11 border-2 border-ink px-2 font-mono text-xs font-bold xl:h-[30px]"
        :class="sibling.key === row.key ? 'bg-ink text-white' : 'bg-surface hover:bg-highlight'"
        :aria-pressed="sibling.key === row.key"
        @click="emit('open', sibling.key)"
      >
        {{ siblingLabel(sibling) }}
      </button>
      <button
        type="button"
        class="inline-flex h-11 items-center gap-1 border-2 border-ink bg-surface px-2 font-mono text-xs font-bold enabled:hover:bg-highlight disabled:opacity-50 xl:h-[30px]"
        :disabled="saving"
        @click="emit('add')"
      >
        <Plus :size="13" aria-hidden="true" />
        Ajouter
      </button>
    </div>

    <div
      v-if="entry.error && validation.valid"
      class="flex items-start gap-2 bg-primary-soft px-3.5 py-3 font-semibold text-primary"
    >
      <AlertTriangle :size="16" class="mt-px shrink-0" aria-hidden="true" />
      <p>{{ entry.error }}</p>
    </div>
    <p
      v-if="!row.available"
      class="flex items-start gap-2 bg-highlight/30 px-3.5 py-3"
    >
      <AlertTriangle :size="16" class="mt-px shrink-0" aria-hidden="true" />
      Cette synchronisation est temporairement indisponible. Les planifications
      désactivées restent modifiables.
    </p>

    <fieldset class="px-3.5 py-3" :disabled="locked">
      <legend class="sr-only">Horaire</legend>
      <div class="flex items-center justify-between font-bold">
        Active
        <AdminSyncScheduleSwitch
          class="-mr-2 h-11 w-12 xl:-my-2 xl:h-8"
          label="Active"
          :checked="draft.enabled"
          :disabled="!toggleable"
          @toggle="emit('edit', { enabled: !draft.enabled })"
        />
      </div>
      <div class="mt-3 flex" role="group" aria-label="Fréquence">
        <button
          v-for="kind in KINDS"
          :key="kind.value"
          type="button"
          class="h-11 flex-1 border-2 border-ink font-mono text-xs font-bold not-first:-ml-0.5 focus-visible:z-1 disabled:opacity-50 xl:h-9"
          :class="draft.kind === kind.value ? 'bg-highlight' : 'bg-surface enabled:hover:bg-highlight/50'"
          :aria-pressed="draft.kind === kind.value"
          @click="emit('edit', { kind: kind.value })"
        >
          {{ kind.label }}
        </button>
      </div>

      <template v-if="draft.kind !== 'cron'">
        <div class="mt-3 flex flex-wrap items-center gap-2">
          <input
            id="schedule-time"
            v-model="typedTime"
            type="text"
            inputmode="numeric"
            maxlength="6"
            autocomplete="off"
            placeholder="00:00"
            title="Europe/Paris"
            aria-label="Heure"
            class="h-11 w-[110px] border-2 border-ink bg-surface text-center font-mono text-lg font-bold disabled:opacity-50 xl:h-10"
            :class="{ 'border-primary': fieldErrors.time }"
            :aria-invalid="Boolean(fieldErrors.time)"
            :aria-describedby="fieldErrors.time ? 'schedule-time-error' : undefined"
            @change="applyTime"
            @keydown.enter.prevent="applyTime"
            @keydown.ctrl.s="applyTime"
            @keydown.meta.s="applyTime"
          >
          <button
            v-for="minutes in [-5, 5]"
            :key="minutes"
            type="button"
            :class="small"
            :disabled="readClock(draft.time) === null"
            :aria-label="minutes < 0 ? 'Avancer de 5 minutes' : 'Retarder de 5 minutes'"
            @click="emit('edit', shiftScheduleDraft(draft, minutes))"
          >
            {{ minutes < 0 ? '−5' : '+5' }}
          </button>
          <span v-if="previousTime" class="font-mono text-xs text-muted"
            >avant {{ previousTime }}</span
          >
        </div>
        <p
          v-if="fieldErrors.time"
          id="schedule-time-error"
          class="mt-1.5 font-semibold text-primary"
        >
          {{ fieldErrors.time }}
        </p>
      </template>

      <template v-if="draft.kind === 'weekly'">
        <div class="mt-3 flex" role="group" aria-label="Jours">
          <button
            v-for="day in ADMIN_SYNC_WEEKDAYS"
            :key="day.value"
            type="button"
            class="h-11 min-w-0 flex-1 border-2 border-ink font-mono text-[11px] font-bold not-first:-ml-0.5 focus-visible:z-1 disabled:opacity-50 xl:h-10"
            :class="draft.weekdays.includes(day.value) ? 'bg-highlight' : 'bg-surface enabled:hover:bg-highlight/50'"
            :aria-pressed="draft.weekdays.includes(day.value)"
            :aria-label="day.label"
            @click="toggleWeekday(day.value)"
          >
            {{ day.short }}
          </button>
        </div>
        <p
          v-if="fieldErrors.weekdays"
          class="mt-1.5 font-semibold text-primary"
          role="alert"
        >
          {{ fieldErrors.weekdays }}
        </p>
      </template>

      <template v-if="draft.kind === 'cron'">
        <input
          type="text"
          autocomplete="off"
          spellcheck="false"
          placeholder="0 4 * * *"
          aria-label="Expression cron"
          title="Minute, heure, jour du mois, mois, jour de la semaine"
          class="mt-3 h-11 w-full border-2 border-ink bg-surface px-3 font-mono text-base font-bold disabled:opacity-50 xl:h-10 xl:text-sm"
          :class="{ 'border-primary': fieldErrors.expression }"
          :value="draft.expression"
          :aria-invalid="Boolean(fieldErrors.expression)"
          :aria-describedby="fieldErrors.expression ? 'schedule-cron-error' : undefined"
          @input="applyExpression"
          @blur="touched = true"
        >
        <p
          v-if="fieldErrors.expression"
          id="schedule-cron-error"
          class="mt-1.5 font-semibold text-primary"
        >
          {{ fieldErrors.expression }}
        </p>
      </template>
    </fieldset>

    <section class="px-3.5 py-3" aria-labelledby="schedule-slot-title">
      <h3 id="schedule-slot-title" :class="title">Créneau</h3>
      <dl class="grid gap-1">
        <div class="flex items-baseline justify-between gap-3">
          <dt>Fin habituelle</dt>
          <dd class="font-mono text-xs">{{ endAfter(row.median) }}</dd>
        </div>
        <div class="flex items-baseline justify-between gap-3">
          <dt>Fin au plus tard, 14 jours</dt>
          <dd class="font-mono text-xs">{{ endAfter(row.longest) }}</dd>
        </div>
        <div class="flex items-baseline justify-between gap-3">
          <dt>Marge</dt>
          <dd class="text-right font-mono text-xs font-bold">
            <span v-if="row.simultaneous.length" class="bg-amber-200 px-1.5"
              >même heure que {{ row.simultaneous.join(', ') }}</span
            >
            <span
              v-else-if="row.margin !== null"
              :class="{ 'bg-amber-200 px-1.5': row.margin < 0 }"
              >{{
                formatScheduleMargin(row.margin)
              }}</span
            >
            <template v-else>—</template>
          </dd>
        </div>
      </dl>
      <div v-if="slots.length" class="mt-2.5 flex flex-wrap items-center gap-2">
        <span class="font-mono text-[11px] font-bold">Libres</span>
        <button
          v-for="slot in slots"
          :key="slot"
          type="button"
          class="h-11 border-[1.5px] border-ink bg-surface px-3 font-mono text-[11px] font-bold hover:bg-highlight xl:h-[26px] xl:px-1.5"
          :aria-label="`Choisir ${slot}`"
          @click="emit('edit', { time: slot })"
        >
          {{ slot }}
        </button>
      </div>
    </section>

    <section class="px-3.5 py-3" aria-labelledby="schedule-next-title">
      <h3 id="schedule-next-title" :class="title">
        {{ row.active ? 'Prochaines exécutions' : 'Prévisualisation' }}
      </h3>
      <ol v-if="nextRuns.length" class="grid gap-1">
        <li v-for="run in nextRuns" :key="run">
          <time
            class="flex items-baseline justify-between gap-3"
            :datetime="new Date(run).toISOString()"
          >
            {{ formatRunDay(run) }}
            <span class="font-mono text-xs">{{
              formatClock(parisTime(run).minute)
            }}</span>
          </time>
        </li>
      </ol>
      <p v-else class="text-muted">{{ nextRunsNote }}</p>
    </section>

    <section
      v-if="entry.persisted"
      class="px-3.5 py-3"
      aria-labelledby="schedule-last-title"
    >
      <h3 id="schedule-last-title" :class="title">Dernières exécutions</h3>
      <ol v-if="attempts.length" class="grid gap-1">
        <li
          v-for="attempt in attempts"
          :key="attempt.id"
          class="flex items-center gap-2.5"
        >
          <Check
            v-if="attempt.tone === 'success'"
            :size="14"
            class="shrink-0 text-accent"
            aria-hidden="true"
          />
          <X
            v-else-if="attempt.tone === 'failure'"
            :size="14"
            class="shrink-0 text-primary"
            aria-hidden="true"
          />
          <Minus
            v-else
            :size="14"
            class="shrink-0 text-muted"
            aria-hidden="true"
          />
          <span class="font-mono text-xs whitespace-nowrap">{{
            attempt.at
          }}</span>
          <span class="min-w-0">{{ attempt.label }}</span>
          <span class="ml-auto font-mono text-xs whitespace-nowrap">{{
            attempt.duration
          }}</span>
        </li>
      </ol>
      <p v-else class="text-muted">{{ attemptsNote }}</p>
      <div v-if="lastError" class="editorial-alert mt-2 px-2.5 py-2">
        <p class="text-[13px] font-bold">{{ lastError.label }}</p>
        <p
          v-if="lastError.detail"
          class="font-mono text-[11px] [overflow-wrap:anywhere]"
        >
          {{ lastError.detail }}
        </p>
      </div>
      <NuxtLink
        :to="journalLink"
        class="mt-1 inline-flex min-h-11 items-center gap-1 font-mono text-xs font-bold underline underline-offset-4 hover:text-primary xl:mt-2 xl:min-h-0"
      >
        Journal
        <ArrowUpRight :size="14" aria-hidden="true" />
      </NuxtLink>
    </section>

    <div class="grid gap-2 px-3.5 py-3">
      <button
        v-if="entry.persisted && (entry.dirty || entry.removed)"
        type="button"
        class="editorial-button-outline xl:h-9 xl:min-h-0 xl:py-0"
        :disabled="saving"
        @click="emit('restore')"
      >
        <RotateCcw :size="16" aria-hidden="true" />
        Rétablir
      </button>
      <button
        v-if="!entry.removed"
        type="button"
        class="editorial-button-danger xl:h-9 xl:min-h-0 xl:py-0"
        :disabled="saving"
        @click="emit('remove')"
      >
        <Trash2 :size="16" aria-hidden="true" />
        Supprimer la planification
      </button>
      <p v-else class="text-center font-semibold text-primary" role="status">
        Supprimée au prochain enregistrement.
      </p>
    </div>
  </div>
</template>
