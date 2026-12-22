<script setup lang="ts">
import { Film, MapPin } from '@lucide/vue'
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
import { posterImageSources, safeBackdropUrl } from '~/utils/safeImageUrl'
import { sessionLabel } from '~/utils/nonFilm'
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

// « Activité · Jeu », « Avant-première »… for anything but an ordinary session.
const kindLabel = computed(() =>
  sessionLabel(props.result.movieSessionType, props.result.advanceScreening),
)
// « Équipe du film », « Ciné-club »… belong to this session alone.
const labelNames = computed(() => sessionLabelNames(props.result.labels))

const emit = defineEmits<{
  toggleSelection: [key: string]
}>()

const advertisedStartTooltipId = useId()
const now = useShowtimeClock()
const timingState = computed(() =>
  showtimeTimingState(props.result.advertisedStartTime, now.value),
)
const timingClass = computed(() =>
  timingState.value === 'past'
    ? 'opacity-60'
    : timingState.value === 'warning'
      ? 'outline-[3px] outline-offset-2 outline-[#f59e0b]'
      : undefined,
)
const backdropFailed = ref(false)
const posterFailed = ref(false)
const mediaImage = ref<HTMLImageElement | null>(null)
const backdropUrl = computed(() => safeBackdropUrl(props.result.backdropUrl))
const posterSources = computed(() => posterImageSources(props.result.posterUrl))
const posterUrl = computed(() => posterSources.value.src)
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
const mediaKind = computed<'backdrop' | 'poster' | null>(() => {
  if (backdropUrl.value && !backdropFailed.value) return 'backdrop'
  if (posterUrl.value && !posterFailed.value) return 'poster'
  return null
})
const mediaUrl = computed(() =>
  mediaKind.value === 'backdrop'
    ? backdropUrl.value
    : mediaKind.value === 'poster'
      ? posterUrl.value
      : null,
)
const selectionLabel = computed(
  () =>
    `${props.selected ? 'Retirer' : 'Ajouter'} la séance de ${props.result.movieTitle} à ${formatParisTime(displayedStartTime.value)} au cinéma ${props.result.theaterName}`,
)

watch([() => props.result.backdropUrl, () => props.result.posterUrl], () => {
  backdropFailed.value = false
  posterFailed.value = false
})

onMounted(() =>
  nextTick(() => {
    if (mediaImage.value?.complete && mediaImage.value.naturalWidth === 0)
      handleMediaError()
  }),
)

function handleMediaError() {
  if (mediaKind.value === 'backdrop') backdropFailed.value = true
  else if (mediaKind.value === 'poster') posterFailed.value = true
}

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
  const timing = `${spokenNotes(labelNames.value)}${showtimeTimingSuffix(timingState.value)}`
  if (props.scope === 'single-theater')
    return `Séance de ${props.result.movieTitle} à ${formatParisTime(props.result.advertisedStartTime)} au ${props.result.theaterName}${timing}`
  return `${props.result.movieTitle}, séance annoncée à ${formatParisTime(props.result.advertisedStartTime)} au cinéma ${props.result.theaterName}${timing}`
}

function bookingLabel() {
  return props.scope === 'single-theater'
    ? `${showtimeLabel()}, réserver`
    : `Réserver ${showtimeLabel()}`
}

function formatRoom(room: string) {
  const roomName = room.trim().replace(/^salle\b\s*/i, '')
  return roomName ? `Salle ${roomName}` : 'Salle'
}
</script>

<template>
  <div v-if="scope === 'single-theater' && !showMovie" class="relative h-full">
    <BookingLink
      v-slot="{ available }"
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
      class="group relative flex h-full min-h-32 w-full flex-col items-start justify-between border-2 p-3 text-left"
      :class="timingClass"
      :available-class="timingState === 'past' ? 'border-ink bg-surface text-ink' : 'border-ink bg-surface text-ink shadow-[4px_4px_0_#27272a] hover:bg-[#f1efe8]'"
      :unavailable-class="detailsControls ? 'border-dashed border-muted bg-[#e8e6de] text-muted shadow-none' : 'cursor-not-allowed border-dashed border-muted bg-[#e8e6de] text-muted shadow-none'"
      @open-details="openDetails"
    >
      <div class="flex w-full items-baseline justify-between gap-2">
        <span class="text-2xl font-black tracking-[-0.045em]">{{
          formatParisTime(displayedStartTime)
        }}</span><span
          v-if="result.end && !result.end.estimated"
          class="font-mono text-[9px] font-bold uppercase text-muted"
          >fin
          <ShowtimeEndTime
            :end="result.end"
            :advertised-start="result.advertisedStartTime"
            :runtime-minutes="result.movieRuntimeMinutes"
          /></span
        ><span v-else-if="result.end" class="w-14" aria-hidden="true" />
      </div>
      <div
        class="flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[9px] font-bold uppercase tracking-[0.08em] text-muted"
        :class="labelNames.length > 0 ? 'mt-auto pt-5' : 'mt-5'"
      >
        <template v-if="result.language"
          ><LanguageText
            :text="languageLabel(result.language, result.movieOriginalLanguage)"
            :focusable="false"
          /><span aria-hidden="true">·</span></template
        ><ShowtimeFormat :format="result.format" />
        <template v-if="result.room"
          ><span aria-hidden="true">·</span
          ><span>{{ formatRoom(result.room) }}</span></template
        >
      </div>
      <ShowtimeTimingNotice :state="timingState" />
      <span v-if="!available" class="mt-2 text-xs font-black"
        >Réservation indisponible</span
      >
      <SessionNotes
        :names="labelNames"
        class="-mx-3 -mb-3 mt-3 self-stretch px-3 py-1.5"
      />
      <ShowtimePastStrike v-if="timingState === 'past'" class="text-muted" />
    </BookingLink>
    <span
      v-if="result.end?.estimated"
      class="absolute right-3.5 top-6 font-mono text-[9px] font-bold uppercase text-muted"
      >fin
      <ShowtimeEndTime
        :end="result.end"
        :advertised-start="result.advertisedStartTime"
        :runtime-minutes="result.movieRuntimeMinutes"
      /></span
    >
  </div>

  <article
    v-else-if="scope === 'single-theater'"
    class="relative flex h-full min-h-48 min-w-0 flex-col border-2 border-ink bg-surface p-3 text-left"
    :class="[timingClass, timingState === 'past' ? undefined : 'shadow-[4px_4px_0_#27272a]']"
  >
    <div
      class="relative -mx-3 -mt-3 mb-3 flex h-24 items-center justify-center overflow-hidden border-b-2 border-ink bg-[#e8e6de]"
    >
      <img
        v-if="mediaKind === 'backdrop' && mediaUrl"
        ref="mediaImage"
        :src="mediaUrl"
        alt=""
        width="320"
        height="96"
        loading="lazy"
        decoding="async"
        class="size-full object-cover"
        aria-hidden="true"
        :data-media-url="mediaUrl"
        :data-movie-slug="result.movieSlug"
        data-media-kind="backdrop"
        @error="handleMediaError"
      >
      <img
        v-else-if="mediaKind === 'poster' && mediaUrl"
        ref="mediaImage"
        :src="mediaUrl"
        :srcset="posterSources.srcset ?? undefined"
        sizes="auto, 100vw"
        alt=""
        width="320"
        height="96"
        loading="lazy"
        decoding="async"
        class="size-full object-contain"
        aria-hidden="true"
        :data-media-url="mediaUrl"
        :data-movie-slug="result.movieSlug"
        data-media-kind="poster"
        @error="handleMediaError"
      >
      <Film v-else :size="24" class="text-muted" aria-hidden="true" />
    </div>
    <h3
      class="mb-3 line-clamp-2 text-sm font-black leading-tight tracking-[-0.02em] text-ink"
    >
      <NuxtLink
        :to="filmUrl"
        class="hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
        >{{
          result.movieTitle
        }}</NuxtLink
      >
    </h3>
    <p
      v-if="kindLabel"
      class="-mt-2 mb-3 font-mono text-[10px] font-black uppercase tracking-[0.08em] text-muted"
    >
      {{ kindLabel }}
    </p>
    <p class="text-2xl font-black tabular-nums tracking-[-0.045em] text-ink">
      {{ formatParisTime(displayedStartTime) }}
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
      class="mt-4 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[9px] font-bold uppercase tracking-[0.08em] text-muted"
    >
      <template v-if="result.language"
        ><LanguageText
          :text="languageLabel(result.language, result.movieOriginalLanguage)"
        /><span aria-hidden="true">·</span></template
      ><ShowtimeFormat :format="result.format" />
      <template v-if="result.room"
        ><span aria-hidden="true">·</span
        ><span>{{ formatRoom(result.room) }}</span></template
      >
    </div>
    <ShowtimeTimingNotice :state="timingState" />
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
      class="mt-auto inline-flex min-h-11 items-end pt-3 font-mono text-[10px] font-black uppercase tracking-[0.1em]"
      available-class="text-ink underline decoration-2 underline-offset-4 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
      unavailable-class="text-muted"
      @open-details="openDetails"
    >
      <template #default="{ available, kind, label }">{{
        kind === 'website' ? label : available ? 'Réserver' : 'Réservation indisponible'
      }}</template>
    </BookingLink>
    <SessionNotes :names="labelNames" class="-mx-3 -mb-3 mt-3 px-3 py-1.5" />
    <ShowtimePastStrike v-if="timingState === 'past'" class="text-muted" />
  </article>

  <article
    v-else
    class="@container relative flex h-full min-h-32 min-w-0 flex-col border-2 p-3 text-left"
    :class="[
      timingClass,
      selected ? 'border-primary bg-[#fff0b3] shadow-[5px_5px_0_#991b1b]' : timingState === 'past' ? 'border-ink bg-surface' : 'border-ink bg-surface shadow-[4px_4px_0_#27272a]',
    ]"
  >
    <button
      type="button"
      class="absolute inset-0 z-10 cursor-pointer focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-inset focus-visible:ring-primary"
      :aria-label="selectionLabel"
      :aria-pressed="selected"
      @click="emit('toggleSelection', result.key)"
    />
    <div
      v-if="showMovie"
      class="pointer-events-none relative -mx-3 -mt-3 mb-3 flex h-24 items-center justify-center overflow-hidden border-b-2 border-ink bg-[#e8e6de]"
    >
      <img
        v-if="mediaKind === 'backdrop' && mediaUrl"
        ref="mediaImage"
        :src="mediaUrl"
        alt=""
        width="320"
        height="96"
        loading="lazy"
        decoding="async"
        class="size-full object-cover"
        aria-hidden="true"
        @error="handleMediaError"
      >
      <template v-else-if="mediaKind === 'poster' && mediaUrl">
        <img
          :src="mediaUrl"
          :srcset="posterSources.srcset ?? undefined"
          sizes="auto, 100vw"
          alt=""
          width="320"
          height="96"
          loading="lazy"
          decoding="async"
          class="absolute inset-0 size-full scale-110 object-cover blur-lg"
          aria-hidden="true"
        >
        <div class="absolute inset-0 bg-black/15" aria-hidden="true" />
        <img
          ref="mediaImage"
          :src="mediaUrl"
          :srcset="posterSources.srcset ?? undefined"
          sizes="auto, 100vw"
          alt=""
          width="320"
          height="96"
          loading="lazy"
          decoding="async"
          class="relative z-10 size-full object-contain"
          aria-hidden="true"
          @error="handleMediaError"
        >
      </template>
      <span
        v-else
        class="flex size-11 items-center justify-center border-2 border-muted text-muted"
        aria-hidden="true"
        ><Film :size="24" /></span
      >
    </div>
    <h3
      v-if="showMovie"
      class="mb-3 line-clamp-2 text-sm font-black leading-tight tracking-[-0.02em] text-ink"
    >
      <NuxtLink
        :to="filmUrl"
        class="relative z-20 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
        >{{
          result.movieTitle
        }}</NuxtLink
      >
    </h3>
    <p
      v-if="showMovie && kindLabel"
      class="-mt-2 mb-3 font-mono text-[10px] font-black uppercase tracking-[0.08em] text-muted"
    >
      {{ kindLabel }}
    </p>

    <p
      class="whitespace-nowrap text-[min(1.5rem,12cqi)] leading-tight font-black tabular-nums tracking-[-0.045em] text-ink"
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
      class="mt-4 flex min-w-0 items-start gap-1.5 text-xs font-bold text-ink"
    >
      <MapPin :size="13" class="mt-0.5 shrink-0" aria-hidden="true" />
      <!-- The card selects the showtime: only the small logo links out, to
           the film on the cinema's own source; the panel links the cinema. -->
      <TheaterName
        :name="result.theaterName"
        :provider="result.provider"
        :theater-id="result.theaterId"
        :movie-url="result.movieUrl"
        :movie-title="result.movieTitle"
        compact
        class="[&>a]:relative [&>a]:z-20"
      />
    </div>
    <div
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
        ><span>{{ formatRoom(result.room) }}</span></template
      >
    </div>
    <ShowtimeTimingNotice :state="timingState" />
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
      class="mt-auto inline-flex min-h-11 items-end pt-3 font-mono text-[10px] font-black uppercase tracking-[0.1em]"
      available-class="relative z-20 text-ink underline decoration-2 underline-offset-4 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ink focus-visible:ring-offset-2"
      :unavailable-class="detailsControls ? 'relative z-20 text-muted' : 'pointer-events-none text-muted'"
      @open-details="openDetails"
    >
      <template #default="{ available, kind, label }">{{
        kind === 'website' ? label : available ? 'Réserver' : 'Réservation indisponible'
      }}</template>
    </BookingLink>
    <SessionNotes :names="labelNames" class="-mx-3 -mb-3 mt-3 px-3 py-1.5" />
    <ShowtimePastStrike v-if="timingState === 'past'" class="text-muted" />
  </article>
</template>
