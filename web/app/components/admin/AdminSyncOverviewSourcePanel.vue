<script setup lang="ts">
import { RefreshCw } from '@lucide/vue'
import type {
  AdminSyncRetry,
  AdminSyncSourceOverview,
  AdminSyncSourceRun,
} from '~/types/api'
import { hasAdminSyncLog } from '~/utils/adminSyncLog'
import {
  compareRuns,
  describeFailures,
  describeTrigger,
  failureLabel,
  formatRunHeading,
  runDuration,
} from '~/utils/adminSyncOverview'
import { describeAttention } from '~/utils/adminSyncOverviewRows'
import { formatCount } from '~/utils/adminTmdbReview'
import {
  formatPastRun,
  formatRunDate,
  formatScheduleDuration,
} from '~/utils/adminSyncScheduleTime'

const props = defineProps<{
  source: AdminSyncSourceOverview
  /** Null while loading. */
  runs: readonly AdminSyncSourceRun[] | null
  runsError: string
  retry: AdminSyncRetry | null
  /** To the minute. */
  now: number
}>()
const emit = defineEmits<{ retryRuns: [] }>()

/** A run chosen in the list, otherwise the last one. */
const chosenId = ref<string | null>(null)
watch(
  () => [props.source.target, props.source.last_run?.id],
  () => {
    chosenId.value = null
  },
)

const findRun = (id: string | undefined) =>
  props.runs?.find((run) => run.id === id) ?? null
const chosen = computed(() => findRun(chosenId.value ?? undefined))
const isLast = computed(
  () => !chosen.value || chosen.value.id === props.source.last_run?.id,
)
const run = computed(() =>
  isLast.value ? props.source.last_run : chosen.value,
)
const reference = computed(() => {
  if (!isLast.value) return findRun(run.value?.reference_id)
  return run.value?.state === 'succeeded' ? props.source.reference : null
})
const attention = computed(() => (isLast.value ? props.source.attention : []))
const alerts = computed(() =>
  isLast.value
    ? describeAttention(props.source, (instant) =>
        formatRunDate(Date.parse(instant)),
      )
    : [],
)
const lines = computed(() =>
  run.value?.outcome
    ? compareRuns(run.value, reference.value, attention.value)
    : [],
)
/** Only the runs list carries the log. */
const log = computed(() => findRun(run.value?.id)?.log)
const attempt = computed(() => {
  const count = run.value?.occurrence?.attempt
  return count === undefined ? '' : `, essai ${count + 1}/3`
})
const online = computed(() => {
  const { last_run: last, last_success: success } = props.source
  if (!isLast.value || last?.state !== 'failed' || !success?.outcome)
    return null
  const at = Date.parse(success.started_at)
  const { showtimes, cinemas } = success.outcome.sync
  const age = Math.max(0, props.now - at) / 1000
  return {
    at: formatRunDate(at),
    lines: [
      { label: 'Séances', value: formatCount(showtimes) },
      { label: 'Cinémas', value: formatCount(cinemas) },
      {
        label: 'Âge',
        value:
          age >= 48 * 3600
            ? `${Math.floor(age / 86_400)} jours`
            : age >= 7200
              ? `${Math.floor(age / 3600)} h`
              : formatScheduleDuration(Math.floor(age / 60) * 60),
      },
    ],
  }
})
const heading = 'font-mono text-[11px] leading-[15px] font-bold'
const cell =
  'py-[3px] pl-2.5 text-right font-mono text-xs leading-[18px] whitespace-nowrap'
</script>

<template>
  <div class="divide-y divide-line-hover text-[13px]">
    <div
      v-if="run?.state === 'failed'"
      class="border-l-6 border-l-primary bg-primary-soft px-3.5 py-3 [overflow-wrap:anywhere]"
    >
      <p class="text-[13.5px] font-bold text-primary">
        {{ describeFailures(isLast ? source.failures : 1) }} ·
        {{ failureLabel(run.error_code) }}
      </p>
      <p v-if="run.error_detail" class="mt-0.5 font-mono text-xs">
        {{ run.error_detail }}
      </p>
      <p v-if="isLast && retry" class="mt-0.5 font-mono text-xs font-bold">
        Nouvel essai à
        {{ formatPastRun(Date.parse(retry.at), now) }}
      </p>
    </div>
    <div
      v-else-if="alerts.length"
      class="max-h-64 space-y-2 overflow-y-auto border-l-6 border-l-[#f5c542] bg-[#fffbeb] px-3.5 py-3"
    >
      <div v-for="alert in alerts" :key="alert.title">
        <p class="text-[13.5px] font-bold">{{ alert.title }}</p>
        <p
          v-for="detail in alert.details"
          :key="detail"
          class="mt-0.5 font-mono text-xs"
        >
          {{ detail }}
        </p>
      </div>
    </div>

    <AdminSyncOverviewJournal
      v-if="log && hasAdminSyncLog(log)"
      :log="log"
      :attempt="attempt"
      :shown-detail="run?.error_detail ?? ''"
    />

    <section v-if="online" class="px-3.5 py-3">
      <table class="w-full leading-[18px]">
        <thead>
          <tr class="border-b-[1.5px] border-ink">
            <th scope="col" class="pb-1.5 text-left font-bold">
              Encore en ligne
            </th>
            <th scope="col" :class="cell">{{ online.at }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in online.lines" :key="item.label">
            <th scope="row" class="py-[3px] text-left font-normal">
              {{ item.label }}
            </th>
            <td class="font-bold" :class="cell">{{ item.value }}</td>
          </tr>
        </tbody>
      </table>
    </section>

    <section v-if="run && lines.length" class="px-3.5 py-3">
      <table class="w-full leading-[18px]">
        <thead>
          <tr class="border-b-[1.5px] border-ink align-bottom">
            <td />
            <th scope="col" :class="cell">{{ formatRunHeading(run, now) }}</th>
            <th scope="col" :class="cell">
              {{
                reference ? formatRunDate(Date.parse(reference.started_at)) : 'J−7 —'
              }}
            </th>
            <th scope="col" :class="cell">Écart</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in lines"
            :key="item.label"
            :class="{ 'border-t border-line': item.separated }"
          >
            <th scope="row" class="py-[3px] text-left font-normal">
              {{ item.label }}
            </th>
            <td class="font-bold" :class="cell">{{ item.current }}</td>
            <td :class="cell">{{ item.before }}</td>
            <td :class="cell">
              <span
                :class="{ 'bg-amber-200 px-1.5 py-px font-bold': item.flagged }"
                >{{
                  item.gap || (item.flagged ? item.current : '')
                }}</span
              >
            </td>
          </tr>
        </tbody>
      </table>
    </section>

    <div v-if="runsError" class="editorial-alert m-3.5 px-3 py-2" role="alert">
      <p>{{ runsError }}</p>
      <button
        type="button"
        class="inline-flex min-h-11 items-center gap-2 font-semibold underline underline-offset-2 xl:min-h-8"
        @click="emit('retryRuns')"
      >
        <RefreshCw :size="16" aria-hidden="true" />
        Réessayer
      </button>
    </div>
    <div v-else-if="!runs" class="px-3.5 py-3">
      <AdminSkeletonRows label="Chargement des exécutions…" :rows="4" />
    </div>
    <p v-else-if="!runs.length" class="px-3.5 py-6 text-center text-muted">
      Aucune exécution sur 30 jours.
    </p>
    <template v-else>
      <section class="px-3.5 py-3">
        <h3 class="mb-1.5" :class="heading">Séances, 4 semaines</h3>
        <AdminSyncOverviewChart :runs="runs" :now="now" />
      </section>
      <section class="py-3">
        <h3 class="mb-1.5 flex justify-between px-3.5" :class="heading">
          <span>Exécutions, 30 jours</span>
          <span>{{ runs.length }}</span>
        </h3>
        <ul>
          <li v-for="item in runs" :key="item.id">
            <button
              type="button"
              class="grid h-11 w-full grid-cols-[14px_82px_minmax(0,1fr)_auto_80px] items-center gap-[7px] px-3.5 text-left font-mono text-xs whitespace-nowrap hover:bg-accent-soft xl:h-[25px]"
              :class="{ 'bg-[#dde7db]': item.id === run?.id }"
              :aria-pressed="item.id === run?.id"
              @click="chosenId = item.id"
            >
              <AdminSyncOverviewIcon
                :state="item.state === 'skipped' ? 'empty' : item.state"
                :label="item.state === 'skipped' ? 'Ignorée' : undefined"
              />
              <span>{{ formatRunDate(Date.parse(item.started_at)) }}</span>
              <span
                class="truncate"
                :class="{ 'text-primary': item.state === 'failed' }"
                >{{
                  describeTrigger(item)
                }}</span
              >
              <span class="text-right">{{
                item.outcome
                  ? formatCount(item.outcome.sync.showtimes)
                  : '—'
              }}</span>
              <span class="text-right">{{ runDuration(item) }}</span>
            </button>
          </li>
        </ul>
      </section>
    </template>
  </div>
</template>
