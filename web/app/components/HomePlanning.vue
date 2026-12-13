<script setup lang="ts">
import { AlertTriangle, ArrowRight } from '@lucide/vue'
import type { PlanningItem } from '~/types/planning'
import {
  formatDateLabel,
  formatParisTime,
  parisCalendarDate,
} from '~/utils/date'
import {
  planningInspectorItem,
  planningItemKey,
  planningTheaterName,
  upcomingPlanningItems,
} from '~/utils/personalPlanning'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { languageLabel } from '~/utils/showtimeFilters'

const MAX_ITEMS = 8

const planning = usePersonalPlanning()
const now = useShowtimeClock()
const inspector = provideShowtimeInspector('home-planning-inspector')
const upcoming = computed(() =>
  now.value === null
    ? []
    : upcomingPlanningItems(planning.items.value, now.value),
)
const shown = computed(() => upcoming.value.slice(0, MAX_ITEMS))
const hiddenCount = computed(() => upcoming.value.length - shown.value.length)
const today = computed(() =>
  now.value === null
    ? ''
    : parisCalendarDate(new Date(now.value).toISOString()),
)
const loading = computed(() => !planning.ready.value && !planning.error.value)

useShowtimeInspectorItems(inspector, () =>
  shown.value.map(planningInspectorItem),
)

function imageUrl(item: PlanningItem) {
  return safeBackdropUrl(item.backdrop_url) ?? safePosterUrl(item.poster_url)
}

function imageStyle(item: PlanningItem) {
  const url = imageUrl(item)
  if (!url) return {}
  return {
    backgroundImage: `linear-gradient(to top, rgba(0, 0, 0, 0.9) 0%, rgba(0, 0, 0, 0.62) 55%, rgba(0, 0, 0, 0.3) 100%), url("${url}")`,
    backgroundPosition: 'center, center 35%',
    backgroundRepeat: 'no-repeat',
    backgroundSize: 'cover',
    textShadow: '0 1px 2px rgba(0, 0, 0, 0.72)',
  }
}

function when(item: PlanningItem) {
  return `${formatDateLabel(parisCalendarDate(item.start_time), today.value)} · ${formatParisTime(item.start_time)}`
}

function cardLabel(item: PlanningItem) {
  const parts = [item.movie_title, when(item), planningTheaterName(item)]
  if (item.listed === false) parts.push('séance déprogrammée')
  return parts.join(', ')
}

onMounted(() => planning.ensure())
</script>

<template>
  <HomeMovieSection
    v-if="planning.owner.value"
    title="Mon planning"
    :loading="loading"
    :action="{ to: '/compte/planning', label: 'Voir mon planning' }"
    class="bg-[#f8f7f2]"
  >
    <div
      v-if="planning.error.value && !planning.ready.value"
      class="editorial-alert flex flex-wrap items-center justify-between gap-3 p-4"
    >
      <p role="alert">Impossible de charger votre planning.</p>
      <button
        type="button"
        class="editorial-button-outline"
        @click="planning.reload()"
      >
        Réessayer
      </button>
    </div>
    <div v-else-if="!shown.length" class="flex flex-wrap items-center gap-3">
      <p class="text-sm text-muted">
        Aucune séance prévue dans les 7 prochains jours.
      </p>
      <NuxtLink to="/planning" class="editorial-button-outline"
        >Trouver une séance</NuxtLink
      >
    </div>
    <template v-else>
      <ul
        class="-mx-4 flex snap-x snap-mandatory scroll-px-4 gap-3 overflow-x-auto px-4 pb-2 sm:mx-0 sm:grid sm:snap-none sm:grid-cols-2 sm:gap-4 sm:overflow-visible sm:px-0 sm:pb-0 lg:grid-cols-3 xl:grid-cols-4"
        aria-label="Prochaines séances de mon planning"
      >
        <li
          v-for="item in shown"
          :key="item.id"
          class="w-[82%] min-w-0 shrink-0 snap-start sm:w-auto"
        >
          <button
            type="button"
            class="flex h-40 w-full flex-col items-stretch justify-between overflow-hidden rounded-[0.4rem] border-2 p-3 text-left shadow-[4px_4px_0_var(--color-ink)] transition-shadow hover:shadow-[4px_4px_0_var(--color-highlight)] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-accent motion-reduce:transition-none"
            :class="[
              imageUrl(item) ? 'text-white' : 'bg-[#e8e6de] text-ink',
              item.listed === false ? 'border-dashed border-primary' : 'border-ink',
              inspector.isOpen(planningItemKey(item)) ? 'shadow-[4px_4px_0_var(--color-highlight)]' : '',
            ]"
            :style="imageStyle(item)"
            :aria-label="cardLabel(item)"
            :aria-expanded="inspector.isOpen(planningItemKey(item))"
            aria-controls="home-planning-inspector"
            @click="inspector.open(planningInspectorItem(item), $event)"
          >
            <span
              class="flex items-center gap-2 font-mono text-[11px] font-black uppercase tracking-[0.1em]"
            >
              {{ when(item) }}
              <AlertTriangle
                v-if="item.listed === false"
                :size="14"
                class="shrink-0 text-[#fca5a5]"
                aria-hidden="true"
              />
            </span>
            <span class="min-w-0">
              <span
                class="line-clamp-2 text-lg font-black leading-tight tracking-[-0.02em]"
              >
                <BrandedText
                  :text="item.movie_title"
                  :logo-class="imageUrl(item) ? 'brightness-0 invert' : ''"
                  decorative
                />
              </span>
              <span
                class="mt-1 block truncate text-sm"
                :class="imageUrl(item) ? 'opacity-90' : 'opacity-75'"
                >{{
                  planningTheaterName(item)
                }}</span
              >
              <span
                class="mt-0.5 block truncate text-xs"
                :class="imageUrl(item) ? 'opacity-85' : 'opacity-70'"
              >
                <template v-if="item.language"
                  ><LanguageText
                    :text="languageLabel(item.language, item.movie_original_language)"
                    :focusable="false"
                  />
                  ·
                </template><ShowtimeFormat
                  :format="item.format"
                  :logo-class="imageUrl(item) ? 'brightness-0 invert' : ''"
                  decorative
                />
              </span>
            </span>
          </button>
        </li>
      </ul>
      <NuxtLink
        v-if="hiddenCount"
        to="/compte/planning"
        class="mt-5 inline-flex min-h-11 items-center gap-2 font-mono text-xs font-bold uppercase tracking-wider hover:text-primary"
      >
        {{ hiddenCount }}
        autre{{ hiddenCount > 1 ? 's' : '' }}
        séance{{ hiddenCount > 1 ? 's' : '' }}
        cette semaine
        <ArrowRight :size="14" aria-hidden="true" />
      </NuxtLink>
    </template>
    <ShowtimeInspector :controller="inspector" />
  </HomeMovieSection>
</template>
