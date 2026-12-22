<script setup lang="ts">
import type { TheaterActivityPreviewItem } from '~/types/api'
import {
  activityHistoryDate,
  activityObservationDay,
  activityTypeLabel,
} from '~/utils/cinemaActivity'
import { excludedScreenings } from '~/utils/nonFilm'
import { cinemaMovieTarget } from '~/utils/cinemaMovieTarget'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

const preferences = useCinemaPreferences()
const api = useMesSeancesApi()
const displayPreferences = useDisplayPreferences()
const excluded = computed(() =>
  excludedScreenings(displayPreferences.hiddenElsewhere.value),
)
const {
  favoriteTheaterIds,
  isInitialized,
  error: preferenceError,
} = preferences
const selection = computed(() => favoriteTheaterIds.value.join(','))
const mounted = ref(false)
const items = shallowRef<TheaterActivityPreviewItem[]>([])
const pending = ref(false)
const failed = ref(false)
const retryCount = ref(0)
const loading = computed(
  () => !mounted.value || preferences.isLoading.value || pending.value,
)

onMounted(() => {
  mounted.value = true
})

watch(
  [
    mounted,
    isInitialized,
    preferences.selectionScopeKey,
    selection,
    preferenceError,
    excluded,
    retryCount,
  ],
  async ([isMounted, isReady, , theaters, cinemaError], _, onCleanup) => {
    items.value = []
    failed.value = false
    pending.value = false
    if (!isMounted || !isReady || !theaters || cinemaError) return

    const request = new AbortController()
    const { signal } = request
    onCleanup(() => request.abort())
    pending.value = true
    try {
      const result = await api.theaterActivityPreview(
        favoriteTheaterIds.value,
        signal,
        excluded.value,
      )
      if (!signal.aborted) items.value = result
    } catch {
      if (!signal.aborted) failed.value = true
    } finally {
      if (!signal.aborted) pending.value = false
    }
  },
)

function retry() {
  if (preferenceError.value) void preferences.retrySynchronization()
  else retryCount.value++
}
</script>

<template>
  <HomeMovieSection
    title="Nouveau dans mes cinémas"
    :loading="loading"
    class="bg-[#f1efe8]"
  >
    <div
      v-if="preferenceError || failed"
      class="editorial-alert flex flex-wrap items-center justify-between gap-3 p-4"
    >
      <p role="alert">Impossible de charger les nouveautés de vos cinémas.</p>
      <button type="button" class="editorial-button-outline" @click="retry">
        Réessayer
      </button>
    </div>
    <div v-else-if="!selection" class="flex flex-wrap items-center gap-3">
      <p class="text-sm text-muted">
        Choisissez vos cinémas pour suivre les nouveautés de leur programmation.
      </p>
      <NuxtLink to="/cinemas" class="editorial-button-outline"
        >Choisir mes cinémas</NuxtLink
      >
    </div>
    <p v-else-if="!items.length" class="text-sm text-muted">
      Aucun ajout à la programmation détecté dans vos cinémas pour le moment.
    </p>
    <ul v-else class="grid gap-4 lg:grid-cols-2">
      <li v-for="item in items" :key="item.event_id" class="min-w-0">
        <HomeMoviePreviewCard
          :title="item.movie.title"
          :poster="item.movie.poster_url"
          :to="cinemaMovieTarget(item.movie.slug, item.theater.id)"
        >
          <p class="text-sm font-semibold">
            {{ activityTypeLabel(item.type) }} ·
            <time :datetime="item.detected_at">{{
              activityHistoryDate(activityObservationDay(item.detected_at))
            }}</time>
          </p>
          <TheaterName
            :name="theaterDisplayName(item.theater)"
            :provider="item.theater.provider"
            :theater-id="item.theater.id"
            :cinema-url="`/cinema/${encodeURIComponent(item.theater.slug)}?view=activity`"
            :movie-url="item.movie_url"
            :movie-title="item.movie.title"
            compact
            class="mt-1 text-sm text-muted"
          />
        </HomeMoviePreviewCard>
      </li>
    </ul>
  </HomeMovieSection>
</template>
