<script setup lang="ts">
import type { CityProgrammeMovie, CityProgrammeTheater } from '~/types/api'
import {
  type CitySession,
  sessionBoxText,
  shortDay,
} from '~/utils/cityProgramme'
import { formatParisTime } from '~/utils/date'
import { isPremiumRoom, PREMIUM_LABEL } from '~/utils/premiumRooms'
import { safeBackdropUrl, safePosterUrl } from '~/utils/safeImageUrl'
import { sessionLabelNames, spokenNotes } from '~/utils/sessionLabels'
import { showtimeInspectorItem } from '~/utils/showtimeInspector'

const props = withDefaults(
  defineProps<{
    session: CitySession
    film: CityProgrammeMovie
    theater: CityProgrammeTheater
    citySlug: string
    /**
     * Every box of a list has one size: a full one, a narrow one, a column of
     * the week, or a narrow one opening with its day.
     */
    size?: 'day' | 'narrow' | 'column' | 'dated'
    /** Names the version on a dated box, when the film mixes several. */
    showVersion?: boolean
  }>(),
  { size: 'day' },
)

const controller = useShowtimeInspector()
const now = useShowtimeClock()
const started = computed(
  () =>
    now.value !== null &&
    Date.parse(props.session.showtime.start_time) <= now.value,
)
const showtime = computed(() => props.session.showtime)
const text = computed(() =>
  sessionBoxText(
    showtime.value,
    props.film.movie,
    props.film.advance_screening === true,
  ),
)
const time = computed(() => formatParisTime(showtime.value.start_time))
const day = computed(() => shortDay(showtime.value.date))
// In the narrower boxes « Premium » would cover the time: it is only told in
// the panel and the accessible name.
const premium = computed(
  () => props.size === 'day' && isPremiumRoom(showtime.value.labels),
)
const badge = computed(() =>
  props.size === 'dated' && props.showVersion
    ? text.value.version
    : text.value.badge || (premium.value ? PREMIUM_LABEL : ''),
)
const spoken = computed(
  () =>
    `${props.film.movie.title}${props.size === 'day' || props.size === 'narrow' ? '' : `, ${day.value}`} à ${time.value}, ${props.theater.name}${spokenNotes(sessionLabelNames(showtime.value.labels), showtime.value.labels)}`,
)
const inspector = computed(() =>
  showtimeInspectorItem(
    {
      ...showtime.value,
      movie: props.film.movie,
      movie_url: props.session.movieUrl,
    },
    {
      id: props.theater.id,
      provider: props.theater.provider,
      slug: props.theater.slug,
      name: props.theater.name,
      city: props.theater.city,
      citySlug: props.citySlug,
    },
    {
      serviceDate: showtime.value.date,
      posterUrl: safePosterUrl(props.film.poster_url),
      backdropUrl: safeBackdropUrl(props.film.backdrop_url),
    },
  ),
)
useShowtimeInspectorItems(controller, () => [inspector.value])
</script>

<template>
  <BookingLink
    :url="showtime.booking_url"
    :provider="showtime.provider"
    :showtime-id="showtime.id"
    :theater-id="theater.id"
    :start-time="showtime.start_time"
    :aria-label="`Réserver ${spoken}`"
    :details-label="spoken"
    :details-controls="controller?.panelId"
    :details-expanded="controller?.isOpen(inspector.key)"
    unstyled
    :class="['city-box', `city-box-${size}`, { 'city-box-started': started }]"
    available-class="city-box-available"
    @open-details="controller?.open(inspector, $event)"
  >
    <small v-if="size === 'dated'">{{ day }}</small>
    <b>{{ time }}</b>
    <small v-if="size !== 'dated' && text.version">{{ text.version }}</small>
    <em v-if="badge">{{ badge }}</em>
  </BookingLink>
</template>

<style scoped>
@reference "../assets/css/main.css";

/* One class per box: big cities render hundreds of sessions. */
.city-box {
  @apply relative flex flex-col justify-center overflow-hidden border-2 border-ink bg-[#f1efe8] text-left leading-tight no-underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-accent;
}

.city-box-available {
  @apply bg-surface hover:bg-highlight;
}

.city-box-day {
  @apply h-[50px] w-full pl-1.5;
}

.city-box-column {
  @apply h-[42px] w-full items-center;
}

.city-box-narrow,
.city-box-dated {
  @apply h-11 w-[78px] items-center;
}

.city-box-started {
  @apply border-line-hover text-muted;
}

.city-box b {
  @apply text-[15px] font-black whitespace-nowrap;
}

.city-box-column b {
  @apply text-sm;
}

.city-box-narrow b,
.city-box-dated b {
  @apply text-base leading-none;
}

.city-box small {
  @apply mt-0.5 text-[11px] font-bold whitespace-nowrap text-[#52525b];
}

.city-box-column small {
  @apply mt-0 text-[10px];
}

.city-box em {
  @apply absolute top-0 right-0 bg-ink px-[3px] py-[3px] text-[8.5px] leading-none font-extrabold text-white not-italic;
}
</style>
