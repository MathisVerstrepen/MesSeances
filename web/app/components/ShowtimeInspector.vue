<script setup lang="ts">
import {
  AlertTriangle,
  CalendarCheck,
  CalendarPlus,
  CalendarX,
  Clock3,
  Film,
  X,
} from '@lucide/vue'
import type { ShowtimeInspectorController } from '~/composables/useShowtimeInspector'
import {
  formatLongDate,
  formatParisTime,
  parisCalendarDate,
  todayInParis,
} from '~/utils/date'
import { formatRuntime } from '~/utils/formats'
import { languageLabel } from '~/utils/showtimeFilters'
import { roomName } from '~/utils/premiumRooms'
import { safeBackdropUrl } from '~/utils/safeImageUrl'
import { sessionNotes } from '~/utils/sessionLabels'
import { inspectorLinks } from '~/utils/showtimeInspector'
import { showtimeTimingState } from '~/utils/showtimeTiming'

const props = defineProps<{
  controller: ShowtimeInspectorController
}>()

const route = useRoute()
const now = useShowtimeClock()
const item = computed(() => props.controller.selected.value)
const notes = computed(() =>
  item.value
    ? sessionNotes({
        advance_screening: item.value.advanceScreening,
        labels: item.value.labels,
      })
    : [],
)
const titleId = computed(() => `${props.controller.panelId}-title`)
const timingState = computed(() =>
  item.value
    ? showtimeTimingState(item.value.advertisedStartTime, now.value)
    : 'upcoming',
)
const dateLabel = computed(() =>
  item.value
    ? formatLongDate(
        item.value.serviceDate ??
          parisCalendarDate(item.value.advertisedStartTime),
      )
    : '',
)
const links = computed(() =>
  item.value ? inspectorLinks(item.value, route.path, todayInParis()) : null,
)
const {
  planned,
  visible: planningVisible,
  onPlanningPage,
  blocked: planningBlocked,
  atLimit: planningAtLimit,
  conflictLabels,
  planningLink,
  error: planningError,
  saving: planningSaving,
  canRetry: planningCanRetry,
  retry: retryPlanning,
  add: addToPlanning,
  remove: removeFromPlanning,
} = useShowtimePlanning(
  () => item.value,
  () => timingState.value === 'past',
)
const backdropStyle = computed(() => {
  const url = safeBackdropUrl(item.value?.backdropUrl)
  if (!url) return null
  return {
    backgroundImage: `url("${url}")`,
    backgroundPosition: 'center 35%',
    backgroundRepeat: 'no-repeat',
    backgroundSize: 'cover',
  }
})
</script>

<template>
  <p class="sr-only" aria-live="polite">
    {{ item ? `Détails de la séance ${item.movieTitle}` : '' }}
  </p>
  <ClientOnly>
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-300 ease-out motion-reduce:transition-none"
        enter-from-class="translate-x-full"
        enter-to-class="translate-x-0"
        leave-active-class="transition duration-200 ease-in motion-reduce:transition-none"
        leave-from-class="translate-x-0"
        leave-to-class="translate-x-full"
      >
        <aside
          v-if="item"
          :id="controller.panelId"
          :ref="controller.bindPanel"
          class="fixed inset-y-0 right-0 z-50 flex w-full max-w-[29rem] flex-col overflow-y-auto overscroll-contain border-l-2 border-ink bg-[#f8f7f2] text-ink shadow-[-8px_0_0_#27272a] [background-image:linear-gradient(rgba(39,39,42,0.055)_1px,transparent_1px),linear-gradient(90deg,rgba(39,39,42,0.055)_1px,transparent_1px)] [background-size:28px_28px]"
          :aria-labelledby="titleId"
        >
          <div class="relative h-48 shrink-0 overflow-hidden bg-ink sm:h-56">
            <div
              v-if="backdropStyle"
              class="absolute inset-0"
              :style="backdropStyle"
              aria-hidden="true"
            />
            <div
              v-else
              class="absolute inset-0 flex items-center justify-center bg-gradient-to-br from-ink to-black"
              aria-hidden="true"
            >
              <Film :size="42" class="text-white/40" />
            </div>
            <div
              class="absolute inset-0 bg-gradient-to-t from-black/80 via-black/20 to-black/40"
              aria-hidden="true"
            />
            <button
              :ref="controller.bindCloseButton"
              type="button"
              class="absolute top-4 right-4 inline-flex size-10 items-center justify-center border-2 border-white bg-ink text-white hover:bg-primary focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
              aria-label="Fermer les détails de la séance"
              @click="controller.close()"
            >
              <X :size="20" aria-hidden="true" />
            </button>
          </div>

          <div class="relative flex-1 px-5 pb-6 sm:px-6">
            <div
              class="relative -mt-16 mb-5 h-40 w-[108px] overflow-hidden border-2 border-ink bg-[#e8e6de] shadow-[5px_5px_0_#27272a]"
            >
              <PosterImage
                :src="item.posterUrl"
                :alt="`Affiche de ${item.movieTitle}`"
                sizes="108px"
                :reset-key="item.key"
                class="h-full w-full"
                image-class="h-full w-full object-cover"
                fallback-class="gap-2 px-2 text-center text-xs font-medium text-muted"
                :fallback-icon-size="28"
              />
              <WatchedBadge :slug="item.movieSlug" />
            </div>

            <p
              class="font-mono text-[10px] font-black uppercase tracking-[0.14em] text-primary"
            >
              Séance sélectionnée
            </p>
            <h2
              :id="titleId"
              class="mt-2 text-3xl font-black leading-[0.95] tracking-[-0.045em] text-ink"
            >
              {{ item.movieTitle }}
            </h2>
            <p v-if="notes.length > 0" class="mt-3 flex flex-wrap gap-2">
              <SessionNotes
                v-for="note in notes"
                :key="note"
                :names="[note]"
                class="px-2 py-1.5"
              />
            </p>
            <p
              v-if="item.movieRuntimeMinutes > 0"
              class="mt-3 font-mono text-[10px] font-black uppercase tracking-[0.1em] text-ink"
            >
              {{ formatRuntime(item.movieRuntimeMinutes) }}
            </p>

            <dl
              class="mt-6 grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-4 border-t-2 border-ink py-5 text-sm"
            >
              <dt class="font-medium text-ink">Date</dt>
              <dd class="text-right font-medium capitalize text-ink">
                {{ dateLabel }}
              </dd>
              <dt class="font-medium text-ink">Horaire</dt>
              <dd
                class="flex items-center justify-end gap-2 font-semibold text-ink"
              >
                <Clock3 :size="16" class="text-primary" aria-hidden="true" />
                {{ formatParisTime(item.advertisedStartTime) }}
                <template v-if="item.end"
                  >→
                  <ShowtimeEndTime
                    :end="item.end"
                    :advertised-start="item.advertisedStartTime"
                    :runtime-minutes="item.movieRuntimeMinutes"
                  /></template
                >
              </dd>
              <dt class="font-medium text-ink">Cinéma</dt>
              <dd class="flex justify-end text-right font-medium text-ink">
                <!-- Panel links stay plain, like the city below. -->
                <TheaterName
                  :name="item.theaterName"
                  :provider="item.theaterProvider"
                  :theater-id="item.theaterId"
                  :cinema-url="links?.cinema || undefined"
                  :movie-url="item.movieUrl"
                  :movie-title="item.movieTitle"
                  compact
                  class="[&_a]:no-underline"
                />
              </dd>
              <dt class="font-medium text-ink">Ville</dt>
              <dd class="text-right font-medium text-ink">
                <NuxtLink
                  v-if="links?.city"
                  :to="links.city"
                  class="hover:text-primary focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
                  >{{
                    item.city
                  }}</NuxtLink
                >
                <template v-else>{{ item.city }}</template>
              </dd>
              <template v-if="item.room">
                <dt class="font-medium text-ink">Salle</dt>
                <dd class="text-right font-medium text-ink">
                  {{ roomName(item.room, item.labels) }}
                </dd>
              </template>
              <dt class="font-medium text-ink">Version</dt>
              <dd class="text-right font-medium text-ink">
                <template v-if="item.language"
                  ><LanguageText
                    :text="languageLabel(item.language, item.movieOriginalLanguage)"
                  />
                  ·
                </template><ShowtimeFormat :format="item.format" />
              </dd>
            </dl>

            <p
              v-if="timingState === 'warning'"
              class="mt-4 inline-flex items-center gap-1.5 text-sm font-black text-amber-800"
            >
              <AlertTriangle :size="16" aria-hidden="true" />
              Séance commencée
            </p>
            <p
              v-else-if="timingState === 'past'"
              class="mt-4 text-sm font-black text-muted"
            >
              Séance passée, réservation indisponible
            </p>
          </div>

          <footer
            class="sticky bottom-0 z-10 mt-auto shrink-0 space-y-3 border-t-2 border-ink bg-[#f8f7f2] px-5 pt-4 pb-[max(1.25rem,env(safe-area-inset-bottom))] sm:px-6"
          >
            <p
              v-if="planningVisible && planned"
              class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm font-black text-ink"
            >
              <span class="inline-flex items-center gap-2">
                <CalendarCheck
                  :size="18"
                  class="text-accent"
                  aria-hidden="true"
                />
                Dans mon planning
              </span>
              <NuxtLink
                v-if="!onPlanningPage"
                :to="planningLink"
                class="font-bold underline decoration-2 underline-offset-4 hover:text-primary focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
                >Voir le planning</NuxtLink
              >
            </p>
            <p
              v-if="planningVisible && conflictLabels.length"
              class="flex gap-2 text-sm font-bold text-amber-800"
            >
              <AlertTriangle
                :size="16"
                class="mt-0.5 shrink-0"
                aria-hidden="true"
              />
              <span>Conflit avec {{ conflictLabels.join(', ') }}</span>
            </p>
            <p
              v-if="planned?.listed === false"
              class="flex gap-2 text-sm font-bold text-primary"
            >
              <AlertTriangle
                :size="16"
                class="mt-0.5 shrink-0"
                aria-hidden="true"
              />
              Le cinéma ne programme plus cette séance.
            </p>
            <p
              v-if="planningVisible && planningAtLimit"
              class="text-sm font-bold text-muted"
            >
              Planning complet : retirez une séance à venir pour en ajouter une
              autre.
            </p>
            <div
              v-if="planningVisible && planningError"
              role="alert"
              class="editorial-alert p-3 text-sm"
            >
              <p>{{ planningError }}</p>
              <button
                v-if="planningCanRetry"
                type="button"
                class="mt-2 font-bold underline"
                @click="retryPlanning"
              >
                Réessayer
              </button>
            </div>

            <div
              v-if="planningVisible || links?.film"
              class="grid grid-cols-2 gap-3"
            >
              <button
                v-if="planningVisible"
                type="button"
                class="inline-flex min-h-11 items-center justify-center gap-2 border-2 border-ink bg-surface px-3 py-1.5 text-center text-sm font-black leading-tight text-ink focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-60"
                :class="[
                  links?.film ? '' : 'col-span-2',
                  planned ? 'enabled:hover:bg-primary-soft enabled:hover:text-primary' : 'enabled:hover:bg-highlight',
                ]"
                :disabled="planningBlocked || (!planned && planningAtLimit)"
                :aria-busy="planningSaving"
                :aria-label="planned ? `Retirer ${item.movieTitle} de mon planning` : undefined"
                @click="planned ? removeFromPlanning() : addToPlanning()"
              >
                <CalendarX
                  v-if="planned"
                  :size="17"
                  class="shrink-0"
                  aria-hidden="true"
                />
                <CalendarPlus
                  v-else
                  :size="17"
                  class="shrink-0"
                  aria-hidden="true"
                />
                {{
                  planned
                    ? 'Retirer du planning'
                    : planningSaving
                      ? 'Ajout…'
                      : 'Ajouter au planning'
                }}
              </button>
              <NuxtLink
                v-if="links?.film"
                :to="links.film"
                class="inline-flex min-h-11 items-center justify-center border-2 border-ink bg-surface px-3 py-1.5 text-center text-sm font-black leading-tight text-ink hover:bg-[#e8e6de] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
                :class="planningVisible ? '' : 'col-span-2'"
              >
                Détails du film
              </NuxtLink>
            </div>
            <BookingLink
              class="w-full"
              unavailable-class="w-full justify-center"
              :url="timingState === 'past' ? null : item.bookingUrl"
              :provider="item.provider"
              :showtime-id="item.showtimeId"
              :theater-id="item.theaterId"
              :start-time="item.advertisedStartTime"
            />
          </footer>
        </aside>
      </Transition>
    </Teleport>
  </ClientOnly>
</template>
