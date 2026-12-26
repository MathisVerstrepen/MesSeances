<script setup lang="ts">
import { AlertTriangle, LoaderCircle, RefreshCw } from '@lucide/vue'
import type {
  AdminTheaterGeocodingFailureCode,
  AdminTheaterGeocodingJob,
} from '~/types/api'
import { formatLocationDate, summarizeRun } from '~/utils/adminTheaterLocations'

const props = defineProps<{
  job: AdminTheaterGeocodingJob | null
  jobError: string
  starting: boolean
  /** The run ended while the page was open: its result is shown. */
  justEnded: boolean
  scope: { ambiguous: number; unsearched: number; total: number }
  loaded: boolean
  message: string
}>()
const emit = defineEmits<{ start: []; reload: [] }>()

const FAILURES = {
  run_failed: 'Géocodage incomplet : IGN n’a pas toujours répondu.',
  canceled: 'Géocodage interrompu.',
  internal_failure: 'Géocodage arrêté par une erreur interne.',
} satisfies Record<AdminTheaterGeocodingFailureCode, string>

const running = computed(() => props.job?.state === 'running')
const busy = computed(() => props.starting || running.value)
const failure = computed(() =>
  props.job?.state === 'failed'
    ? FAILURES[props.job.error_code ?? 'internal_failure']
    : '',
)
const buttonLabel = computed(() => {
  if (busy.value) return 'Géocodage…'
  const { unsearched, total } = props.scope
  if (!total) return 'Géocoder'
  return unsearched ? `Géocoder les ${total}` : `Relancer les ${total}`
})
const counters = computed(() => {
  const summary = props.job?.summary
  return summary
    ? [
        ['Traités', summary.selected],
        ['Trouvés', summary.matched],
        ['Ambigus', summary.ambiguous],
        ['Introuvables', summary.not_found],
        ['Échecs', summary.failed],
        ['Enregistrés', summary.written],
        ['Ignorés', summary.skipped],
      ]
    : []
})
</script>

<template>
  <div>
    <header class="flex flex-wrap items-center gap-x-5 gap-y-1 lg:min-h-12">
      <slot />
      <div
        class="flex w-full flex-wrap items-center justify-between gap-x-3.5 gap-y-1 sm:ml-auto sm:w-auto"
      >
        <p
          class="font-mono text-xs font-bold text-accent empty:hidden"
          role="status"
        >
          {{ message }}
        </p>
        <details v-if="job" class="group relative">
          <summary
            class="flex min-h-11 cursor-pointer list-none items-center font-mono text-xs font-bold underline underline-offset-4 hover:text-primary [&::-webkit-details-marker]:hidden"
          >
            <template v-if="running">IGN : en cours</template>
            <template v-else>
              IGN : {{ formatLocationDate(job.finished_at ?? job.started_at) }}
              <template v-if="justEnded && job.summary">
                · {{ summarizeRun(job) }}
              </template>
            </template>
          </summary>
          <div
            class="absolute top-full z-30 w-56 border-2 border-ink bg-surface p-3 shadow-[4px_4px_0_#27272a] sm:right-0"
          >
            <dl
              v-if="counters.length"
              class="grid grid-cols-[1fr_auto] gap-y-1 text-sm"
            >
              <template v-for="[ label, value ] in counters" :key="label">
                <dt>{{ label }}</dt>
                <dd class="text-right font-mono font-bold">{{ value }}</dd>
              </template>
            </dl>
            <p v-else class="text-sm text-muted">
              {{ running ? 'Résultat à la fin.' : 'Aucun détail.' }}
            </p>
          </div>
        </details>
        <button
          type="button"
          class="lg:mr-[3px]"
          :class="scope.unsearched || !scope.total ? 'editorial-button' : 'editorial-button-outline'"
          :disabled="busy || !loaded || !scope.total"
          @click="emit('start')"
        >
          <LoaderCircle
            v-if="busy"
            :size="16"
            class="motion-safe:animate-spin"
            aria-hidden="true"
          />
          <RefreshCw v-else :size="16" aria-hidden="true" />
          {{ buttonLabel }}
        </button>
      </div>
    </header>
    <div
      v-if="jobError || failure"
      class="editorial-alert mt-2 flex flex-wrap items-center gap-x-3 px-3 py-1"
      role="alert"
    >
      <AlertTriangle :size="18" class="shrink-0" aria-hidden="true" />
      <p>{{ jobError || failure }}</p>
      <button
        v-if="jobError || scope.total"
        type="button"
        class="inline-flex min-h-11 items-center gap-2 font-semibold underline underline-offset-2 disabled:opacity-50 lg:min-h-8"
        :disabled="busy"
        @click="jobError ? emit('reload') : emit('start')"
      >
        <RefreshCw :size="16" aria-hidden="true" />
        Réessayer
      </button>
    </div>
  </div>
</template>
