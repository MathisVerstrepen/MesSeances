<script setup lang="ts">
import { X } from '@lucide/vue'
import type { HistoryStatisticsResponse } from '~/types/api'
import { statisticsMaxSelections } from '~/utils/statistics'
import { statisticsParisToday } from '~/utils/statisticsHistory'

export interface WatchlistShowtimeHistoryMovie {
  slug: string
  title: string
  frenchReleaseDate?: string | null
  average: { text: string; label: string }
}

const props = defineProps<{
  movie: WatchlistShowtimeHistoryMovie | null
  panelTop: number
  panelHeight: number
}>()
const emit = defineEmits<{ close: [] }>()

const api = useMesSeancesApi()
const preferences = useCinemaPreferences()
const dialog = useTemplateRef('dialog')
const closeButton = useTemplateRef('closeButton')
const data = shallowRef<HistoryStatisticsResponse | null>(null)
const loading = ref(false)
const failure = ref('')
const today = ref(statisticsParisToday())
let controller: AbortController | undefined

// Same cinema scope as the weekly average. The history API filters at most
// 50 cinemas; larger selections fall back to every cinema, as labelled.
const theaters = computed(() => {
  const ids = [...preferences.favoriteTheaterIds.value]
  return ids.length <= statisticsMaxSelections ? ids : []
})
const scope = computed(() => {
  const count = theaters.value.length
  if (count === 0) return 'dans tous les cinémas'
  return count === 1
    ? 'dans votre cinéma favori'
    : `dans vos ${count} cinémas favoris`
})
// The router omits undefined query values from the link.
const statisticsLink = computed(() => ({
  path: '/statistiques',
  query: {
    period: 'all',
    film: props.movie?.slug,
    theater: theaters.value.length ? theaters.value : undefined,
  },
}))

function errorMessage(cause: unknown) {
  const code = getApiErrorCode(cause)
  if (code === 'history_busy')
    return 'Le service historique est occupé. Patientez un instant avant de réessayer.'
  if (code === 'history_query_timeout')
    return 'La recherche historique prend trop de temps. Réessayez.'
  if (getApiErrorStatus(cause) === 429)
    return 'Trop de demandes. Patientez un instant avant de réessayer.'
  return 'L’historique est temporairement indisponible. Réessayez plus tard.'
}

async function load() {
  controller?.abort()
  const movie = props.movie
  if (!movie) return
  const current = new AbortController()
  controller = current
  data.value = null
  failure.value = ''
  loading.value = true
  today.value = statisticsParisToday()
  try {
    const response = await api.historyStatistics(
      { period: 'all', film: movie.slug, theater: theaters.value },
      current.signal,
    )
    if (controller === current) data.value = response
  } catch (cause) {
    if (controller === current) failure.value = errorMessage(cause)
  } finally {
    if (controller === current) loading.value = false
  }
}

function stop() {
  controller?.abort()
  controller = undefined
  loading.value = false
}

watch(
  () => props.movie?.slug,
  async (slug) => {
    if (!slug) {
      stop()
      dialog.value?.close()
      return
    }
    void load()
    await nextTick()
    if (props.movie?.slug !== slug || !dialog.value) return
    if (!dialog.value.open) dialog.value.showModal()
    closeButton.value?.focus({ preventScroll: true })
  },
)
watch(theaters, (next, previous) => {
  if (props.movie && next.join() !== previous.join()) void load()
})
onBeforeUnmount(stop)

function backdrop(event: MouseEvent) {
  const element = event.currentTarget
  if (!(element instanceof HTMLDialogElement) || event.target !== element)
    return
  const rect = element.getBoundingClientRect()
  if (
    event.clientX < rect.left ||
    event.clientX > rect.right ||
    event.clientY < rect.top ||
    event.clientY > rect.bottom
  )
    emit('close')
}
</script>

<template>
  <dialog
    id="watchlist-showtime-history"
    ref="dialog"
    aria-labelledby="watchlist-showtime-history-heading"
    aria-describedby="watchlist-showtime-history-title"
    class="m-auto w-[calc(100%-2rem)] max-w-3xl flex-col overflow-hidden border-2 border-ink bg-surface p-0 text-ink shadow-lg backdrop:bg-black/60 open:flex"
    :style="{
      maxHeight: panelHeight ? `${panelHeight - 32}px` : 'calc(100dvh - 2rem)',
      top: `${panelTop + panelHeight / 2}px`,
      bottom: 'auto',
      transform: 'translateY(-50%)',
    }"
    @cancel.prevent="emit('close')"
    @click="backdrop"
  >
    <template v-if="movie">
      <div
        class="flex shrink-0 items-center justify-between gap-3 border-b border-ink/20 p-4"
      >
        <h2 id="watchlist-showtime-history-heading" class="account-heading">
          Séances par jour
        </h2>
        <button
          ref="closeButton"
          type="button"
          class="flex size-11 shrink-0 items-center justify-center hover:bg-subtle"
          aria-label="Fermer l’évolution des séances"
          @click="emit('close')"
        >
          <X :size="20" aria-hidden="true" />
        </button>
      </div>
      <div class="min-h-0 overflow-y-auto overscroll-contain p-4">
        <p
          id="watchlist-showtime-history-title"
          class="font-bold [overflow-wrap:anywhere]"
        >
          {{ movie.title }}
        </p>
        <p class="mt-1 text-sm">
          {{ movie.average.label }} : {{ movie.average.text }}.
        </p>
        <p class="mt-1 text-sm text-muted">
          Évolution depuis le début de la collecte, {{ scope }}.
        </p>
        <div class="mt-5">
          <SkeletonStatus
            v-if="loading"
            label="Chargement de l’évolution des séances…"
          >
            <div class="h-64 bg-subtle" />
          </SkeletonStatus>
          <div v-else-if="failure" role="alert" class="account-alert">
            <p>{{ failure }}</p>
            <button type="button" class="account-link mt-2" @click="load">
              Réessayer
            </button>
          </div>
          <p v-else-if="data && data.totals.showtimes === 0" class="text-sm">
            Aucune séance enregistrée pour ce film {{ scope }}.
          </p>
          <StatisticsLineChart
            v-else-if="data"
            :rows="data.daily_showtimes"
            :today="today"
            film
            :french-release-date="movie.frenchReleaseDate"
          />
        </div>
        <NuxtLink
          :to="statisticsLink"
          rel="nofollow"
          class="account-link mt-5 inline-block text-sm"
        >
          Voir toutes les statistiques du film
        </NuxtLink>
      </div>
    </template>
  </dialog>
</template>
