<script setup lang="ts">
import { MapPin } from '@lucide/vue'
import type {
  ShowtimeResultScope,
  ShowtimeResultViewModel,
} from '~/types/showtimeResults'
import { filmTarget } from '~/utils/cinemaMovieTarget'
import { formatParisTime, todayInParis } from '~/utils/date'
import { languageLabel } from '~/utils/showtimeFilters'
import { showtimeResultInspectorItem } from '~/utils/showtimeInspector'
import {
  showtimeTimingState,
  showtimeTimingSuffix,
} from '~/utils/showtimeTiming'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { sessionLabel } from '~/utils/nonFilm'
import { roomLabel, roomName } from '~/utils/premiumRooms'
import { sessionLabelNames, spokenNotes } from '~/utils/sessionLabels'

const props = withDefaults(
  defineProps<{
    result: ShowtimeResultViewModel
    scope: ShowtimeResultScope
    showMovie: boolean
    selected?: boolean
  }>(),
  {
    selected: false,
  },
)

const emit = defineEmits<{
  toggleSelection: [key: string]
}>()

const advertisedStartTooltipId = useId()
const now = useShowtimeClock()
const timingState = computed(() =>
  showtimeTimingState(props.result.advertisedStartTime, now.value),
)
const isSelected = computed(
  () => props.scope === 'multi-theater' && props.selected,
)
const rowClass = computed(() => [
  isSelected.value ? 'bg-[#fff0b3] shadow-[inset_5px_0_0_#991b1b]' : undefined,
  timingState.value === 'past' ? 'opacity-60' : undefined,
  timingState.value === 'warning' && !isSelected.value
    ? 'shadow-[inset_5px_0_0_#f59e0b]'
    : undefined,
])
const timeClass = computed(() =>
  timingState.value === 'past'
    ? 'line-through decoration-2 decoration-muted'
    : undefined,
)
const backdropFailed = ref(false)
const posterBackdropFailed = ref(false)
const backdropImage = ref<HTMLImageElement | null>(null)
const posterUrl = computed(() => safePosterUrl(props.result.posterUrl))
const backdropUrl = computed(() => safeBackdropUrl(props.result.backdropUrl))
const usePosterBackdrop = computed(
  () => !backdropUrl.value || backdropFailed.value,
)
const backgroundUrl = computed(() =>
  usePosterBackdrop.value
    ? posterBackdropFailed.value
      ? null
      : posterUrl.value
    : backdropUrl.value,
)

function handleBackdropError() {
  if (usePosterBackdrop.value) posterBackdropFailed.value = true
  else backdropFailed.value = true
}

const hasDelayedStart = computed(
  () =>
    Date.parse(props.result.effectiveStartTime) !==
    Date.parse(props.result.advertisedStartTime),
)
const displayedStartTime = computed(() =>
  hasDelayedStart.value
    ? props.result.effectiveStartTime
    : props.result.advertisedStartTime,
)
const isChronological = computed(() => props.showMovie)
// « Activité · Jeu », « Avant-première »… for anything but an ordinary session.
const kindLabel = computed(() =>
  sessionLabel(props.result.movieSessionType, props.result.advanceScreening),
)
// « Équipe du film », « Ciné-club »… belong to this session alone.
const labelNames = computed(() => sessionLabelNames(props.result.labels))
const selectionLabel = computed(
  () =>
    `${props.selected ? 'Retirer' : 'Ajouter'} la séance de ${props.result.movieTitle} à ${formatParisTime(displayedStartTime.value)} au cinéma ${props.result.theaterName}`,
)

watch([() => props.result.posterUrl, () => props.result.backdropUrl], () => {
  backdropFailed.value = false
  posterBackdropFailed.value = false
})

onMounted(() =>
  nextTick(() => {
    if (backdropImage.value?.complete && backdropImage.value.naturalWidth === 0)
      handleBackdropError()
  }),
)

const {
  controls: detailsControls,
  expanded: detailsExpanded,
  open: openDetails,
} = useShowtimeInspectorTrigger(() => showtimeResultInspectorItem(props.result))
const filmLink = useFilmLink()
// A showtime's film opens at its cinema on its day, like the details panel.
const filmUrl = computed(() =>
  filmLink(
    filmTarget(
      props.result.movieSlug,
      [props.result.theaterId],
      props.result.serviceDate,
      todayInParis(),
    ),
  ),
)

function showtimeLabel() {
  const timing = `${spokenNotes(labelNames.value, props.result.labels)}${showtimeTimingSuffix(timingState.value)}`
  if (props.scope === 'single-theater')
    return `Séance de ${props.result.movieTitle} à ${formatParisTime(props.result.advertisedStartTime)} au ${props.result.theaterName}${timing}`
  return `${props.result.movieTitle}, séance annoncée à ${formatParisTime(props.result.advertisedStartTime)} au cinéma ${props.result.theaterName}${timing}`
}

function bookingLabel() {
  return props.scope === 'single-theater'
    ? `${showtimeLabel()}, réserver`
    : `Réserver ${showtimeLabel()}`
}
</script>

<template>
  <article
    v-if="isChronological"
    class="relative p-4 hover:bg-[#f1efe8] sm:p-5"
    :class="rowClass"
  >
    <button
      v-if="scope === 'multi-theater'"
      type="button"
      class="absolute inset-0 z-10 cursor-pointer focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-inset focus-visible:ring-primary"
      :aria-label="selectionLabel"
      :aria-pressed="selected"
      @click="emit('toggleSelection', result.key)"
    />
    <div
      v-if="backgroundUrl"
      class="pointer-events-none absolute inset-y-0 right-0 w-1/2 overflow-hidden"
      aria-hidden="true"
    >
      <img
        ref="backdropImage"
        :key="backgroundUrl"
        :src="backgroundUrl"
        alt=""
        width="640"
        height="180"
        loading="lazy"
        decoding="async"
        class="h-full w-full object-cover opacity-[0.06]"
        :class="usePosterBackdrop ? 'scale-110 blur-xl' : undefined"
        aria-hidden="true"
        :data-media-url="scope === 'single-theater' ? backgroundUrl : undefined"
        :data-movie-slug="scope === 'single-theater' ? result.movieSlug : undefined"
        :data-media-kind="scope === 'single-theater' ? 'backdrop' : undefined"
        @error="handleBackdropError"
      >
    </div>
    <div
      class="pointer-events-none absolute inset-0"
      :class="scope === 'multi-theater' && selected ? 'bg-[#fff0b3]/90' : 'bg-surface/80'"
      aria-hidden="true"
    />

    <div
      class="relative grid grid-cols-[3rem_minmax(0,1fr)_auto] gap-x-3 gap-y-2 sm:grid-cols-[3.25rem_minmax(10rem,auto)_minmax(0,1fr)_auto] sm:items-center sm:gap-4"
    >
      <div
        class="relative row-span-2 flex aspect-[2/3] w-12 items-center justify-center overflow-hidden border-2 border-ink bg-[#e8e6de] sm:row-span-1 sm:w-[3.25rem]"
      >
        <PosterImage
          :src="posterUrl"
          :alt="`Affiche de ${result.movieTitle}`"
          sizes="(min-width: 640px) 52px, 48px"
          class="h-full w-full"
          image-class="h-full w-full object-cover"
          fallback-variant="icon-only"
          fallback-class="text-muted/60"
          :fallback-icon-size="18"
          :fallback-text="null"
          :data-media-url="scope === 'single-theater' ? posterUrl : undefined"
          :data-movie-slug="scope === 'single-theater' ? result.movieSlug : undefined"
          :data-media-kind="scope === 'single-theater' ? 'poster' : undefined"
        />
        <WatchedBadge :slug="result.movieSlug" />
      </div>
      <div
        class="col-start-2 self-center border-l-2 border-ink pl-3 sm:col-start-auto"
      >
        <p
          class="text-xl font-black tabular-nums tracking-[-0.035em] text-ink"
          :class="timeClass"
        >
          {{ formatParisTime(displayedStartTime) }}
          <span
            v-if="hasDelayedStart"
            class="group relative inline-block text-sm font-normal tracking-normal"
          >
            <span
              :aria-describedby="advertisedStartTooltipId"
              class="relative z-20 inline-block focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-1"
              tabindex="0"
              >({{ formatParisTime(result.advertisedStartTime) }})</span
            >
            <span
              :id="advertisedStartTooltipId"
              class="invisible absolute left-1/2 top-full z-20 mt-2 w-max max-w-48 -translate-x-1/2 border border-ink bg-ink px-2 py-1 text-center font-sans text-xs font-normal tracking-normal text-white opacity-0 shadow-sm transition-opacity group-hover:visible group-hover:opacity-100 group-focus-within:visible group-focus-within:opacity-100"
              role="tooltip"
              >Heure de début annoncée, publicités incluses</span
            >
          </span>
          <template v-if="result.end"
            >→
            <ShowtimeEndTime
              :end="result.end"
              :advertised-start="result.advertisedStartTime"
              :runtime-minutes="result.movieRuntimeMinutes"
            /></template
          >
        </p>
      </div>
      <div
        class="col-start-2 min-w-0 sm:col-span-1 sm:col-start-auto"
        :class="scope === 'multi-theater' ? 'col-span-2' : 'col-span-1'"
      >
        <h3 class="truncate text-base font-black tracking-[-0.02em] text-ink">
          <NuxtLink
            :to="filmUrl"
            class="relative z-20 underline-offset-4 hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
            >{{
              result.movieTitle
            }}</NuxtLink
          >
        </h3>
        <p
          v-if="kindLabel"
          class="mt-0.5 font-mono text-[10px] font-black uppercase tracking-[0.08em] text-muted"
        >
          {{ kindLabel }}
        </p>
        <div
          v-if="scope === 'multi-theater'"
          class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted"
        >
          <!-- The row selects the showtime: only the small logo links out, to
               the film on the cinema's own source; the panel links the cinema. -->
          <span class="flex items-center gap-1.5"
            ><MapPin :size="14" aria-hidden="true" />
            <TheaterName
              :name="result.theaterName"
              :provider="result.provider"
              :theater-id="result.theaterId"
              :movie-url="result.movieUrl"
              :movie-title="result.movieTitle"
              compact
              class="[&>a]:relative [&>a]:z-20"
            /></span
          >
          <span v-if="result.room">{{
            roomName(result.room, result.labels)
          }}</span>
          <span v-if="result.language" class="font-medium text-muted"
            ><LanguageText
              class="relative z-20"
              :text="languageLabel(result.language, result.movieOriginalLanguage)"
            /></span
          >
          <ShowtimeFormat
            :format="result.format"
            class="font-medium text-muted"
          />
        </div>
        <div
          v-else
          class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[9px] font-bold uppercase tracking-[0.08em] text-muted"
        >
          <template v-if="result.language"
            ><LanguageText
              class="relative z-20"
              :text="languageLabel(result.language, result.movieOriginalLanguage)"
            /><span aria-hidden="true">·</span></template
          ><ShowtimeFormat :format="result.format" />
          <template v-if="result.room"
            ><span aria-hidden="true">·</span
            ><span>{{ roomLabel(result.room, result.labels) }}</span></template
          >
        </div>
        <SessionNotes :names="labelNames" class="mt-2 inline-block px-2 py-1" />
        <ShowtimeTimingNotice :state="timingState" />
      </div>
      <BookingLink
        :url="result.bookingUrl"
        :provider="result.provider"
        :showtime-id="result.showtimeId"
        :theater-id="result.theaterId"
        :start-time="result.advertisedStartTime"
        :aria-label="bookingLabel()"
        :details-label="showtimeLabel()"
        :details-controls="detailsControls"
        :details-expanded="detailsExpanded"
        :data-showtime-id="result.showtimeId"
        unstyled
        class="inline-flex items-center justify-end border-b-2 border-transparent font-mono text-[10px] font-black uppercase tracking-[0.1em]"
        :class="scope === 'single-theater' ? 'col-start-3 row-start-1 row-span-2 min-h-11 max-w-28 self-center text-right sm:col-start-auto sm:row-start-auto sm:row-span-1 sm:max-w-none' : 'col-start-3 row-start-1 min-h-10 self-center sm:col-start-auto sm:row-start-auto'"
        :available-class="scope === 'multi-theater' ? 'relative z-20 text-ink hover:border-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2' : 'text-ink hover:border-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2'"
        :unavailable-class="scope === 'multi-theater' ? (detailsControls ? 'relative z-20 text-muted' : 'pointer-events-none text-muted') : 'text-muted'"
        @open-details="openDetails"
      >
        <template #default="{ available, kind, label }">{{
          kind === 'website' ? label : available ? 'Réserver' : scope === 'single-theater' ? 'Réservation indisponible' : 'Indisponible'
        }}</template>
      </BookingLink>
    </div>
  </article>

  <li
    v-else
    class="relative grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 p-4 hover:bg-[#f1efe8] sm:px-5"
    :class="rowClass"
  >
    <button
      v-if="scope === 'multi-theater'"
      type="button"
      class="absolute inset-0 z-10 cursor-pointer focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-inset focus-visible:ring-primary"
      :aria-label="selectionLabel"
      :aria-pressed="selected"
      @click="emit('toggleSelection', result.key)"
    />
    <div class="min-w-0">
      <p
        class="text-xl font-black tabular-nums tracking-[-0.035em] text-ink"
        :class="timeClass"
      >
        {{ formatParisTime(displayedStartTime) }}
        <span
          v-if="hasDelayedStart"
          class="group relative inline-block text-sm font-normal tracking-normal"
        >
          <span
            :aria-describedby="advertisedStartTooltipId"
            class="relative z-20 inline-block focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-1"
            tabindex="0"
            >({{ formatParisTime(result.advertisedStartTime) }})</span
          >
          <span
            :id="advertisedStartTooltipId"
            class="invisible absolute left-1/2 top-full z-20 mt-2 w-max max-w-48 -translate-x-1/2 border border-ink bg-ink px-2 py-1 text-center font-sans text-xs font-normal tracking-normal text-white opacity-0 shadow-sm transition-opacity group-hover:visible group-hover:opacity-100 group-focus-within:visible group-focus-within:opacity-100"
            role="tooltip"
            >Heure de début annoncée, publicités incluses</span
          >
        </span>
        <template v-if="result.end"
          >→
          <ShowtimeEndTime
            :end="result.end"
            :advertised-start="result.advertisedStartTime"
            :runtime-minutes="result.movieRuntimeMinutes"
          /></template
        >
      </p>
      <div
        v-if="scope === 'multi-theater'"
        class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted"
      >
        <!-- Same logo-only link as the chronological row above. -->
        <span class="flex min-w-0 items-center gap-1.5"
          ><MapPin :size="14" class="shrink-0" aria-hidden="true" />
          <TheaterName
            :name="result.theaterName"
            :provider="result.provider"
            :theater-id="result.theaterId"
            :movie-url="result.movieUrl"
            :movie-title="result.movieTitle"
            compact
            class="[&>a]:relative [&>a]:z-20"
          /></span
        >
        <span v-if="result.room">{{
          roomName(result.room, result.labels)
        }}</span>
        <span v-if="result.language" class="font-medium text-muted"
          ><LanguageText
            class="relative z-20"
            :text="languageLabel(result.language, result.movieOriginalLanguage)"
          /></span
        >
        <ShowtimeFormat
          :format="result.format"
          class="font-medium text-muted"
        />
      </div>
      <div
        v-else
        class="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[9px] font-bold uppercase tracking-[0.08em] text-muted"
      >
        <template v-if="result.language"
          ><LanguageText
            class="relative z-20"
            :text="languageLabel(result.language, result.movieOriginalLanguage)"
          /><span aria-hidden="true">·</span></template
        ><ShowtimeFormat :format="result.format" />
        <template v-if="result.room"
          ><span aria-hidden="true">·</span
          ><span>{{ roomLabel(result.room, result.labels) }}</span></template
        >
      </div>
      <SessionNotes :names="labelNames" class="mt-2 inline-block px-2 py-1" />
      <ShowtimeTimingNotice :state="timingState" />
    </div>
    <BookingLink
      :url="result.bookingUrl"
      :provider="result.provider"
      :showtime-id="result.showtimeId"
      :theater-id="result.theaterId"
      :start-time="result.advertisedStartTime"
      :aria-label="bookingLabel()"
      :details-label="showtimeLabel()"
      :details-controls="detailsControls"
      :details-expanded="detailsExpanded"
      :data-showtime-id="result.showtimeId"
      unstyled
      class="inline-flex items-center justify-end border-b-2 border-transparent font-mono text-[10px] font-black uppercase tracking-[0.1em]"
      :class="scope === 'single-theater' ? 'min-h-11 max-w-28 text-right sm:max-w-none' : 'min-h-10'"
      :available-class="scope === 'multi-theater' ? 'relative z-20 text-ink hover:border-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2' : 'text-ink hover:border-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2'"
      :unavailable-class="scope === 'multi-theater' ? (detailsControls ? 'relative z-20 text-muted' : 'pointer-events-none text-muted') : 'text-muted'"
      @open-details="openDetails"
    >
      <template #default="{ available, kind, label }">{{
        kind === 'website' ? label : available ? 'Réserver' : scope === 'single-theater' ? 'Réservation indisponible' : 'Indisponible'
      }}</template>
    </BookingLink>
  </li>
</template>
