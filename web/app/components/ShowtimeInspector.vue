<script setup lang="ts">
import { AlertTriangle, Clock3, Film, X } from '@lucide/vue'
import type { ShowtimeInspectorController } from '~/composables/useShowtimeInspector'
import {
  formatLongDate,
  formatParisTime,
  parisCalendarDate,
  todayInParis,
} from '~/utils/date'
import { languageLabel } from '~/utils/showtimeFilters'
import { safeBackdropUrl } from '~/utils/safeImageUrl'
import { inspectorLinks } from '~/utils/showtimeInspector'
import { showtimeTimingState } from '~/utils/showtimeTiming'

const props = defineProps<{
  controller: ShowtimeInspectorController
}>()

const route = useRoute()
const now = useShowtimeClock()
const item = computed(() => props.controller.selected.value)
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
            <p
              v-if="item.movieRuntimeMinutes > 0"
              class="mt-3 font-mono text-[10px] font-black uppercase tracking-[0.1em] text-ink"
            >
              {{ item.movieRuntimeMinutes }} min
            </p>

            <dl
              class="mt-6 grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-4 border-y-2 border-ink py-5 text-sm"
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
              <dd class="text-right font-medium text-ink">
                <NuxtLink
                  v-if="links?.cinema"
                  :to="links.cinema"
                  class="hover:text-primary focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
                  ><TheaterName
                    :name="item.theaterName"
                    :provider="item.theaterProvider"
                  /></NuxtLink
                >
                <TheaterName
                  v-else
                  :name="item.theaterName"
                  :provider="item.theaterProvider"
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
                  {{ item.room }}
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

            <div class="mt-6 flex flex-col gap-3 sm:flex-row">
              <BookingLink
                :url="timingState === 'past' ? null : item.bookingUrl"
                :provider="item.provider"
                :showtime-id="item.showtimeId"
                :theater-id="item.theaterId"
              />
              <NuxtLink
                v-if="links?.film"
                :to="links.film"
                class="inline-flex h-10 items-center justify-center border-2 border-ink bg-surface px-5 text-sm font-black text-ink hover:bg-[#e8e6de] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent"
              >
                Voir le film
              </NuxtLink>
            </div>
          </div>
        </aside>
      </Transition>
    </Teleport>
  </ClientOnly>
</template>
