<script setup lang="ts">
import type {
  CityProgrammeMovie,
  CityProgrammeMovieTheater,
  CityProgrammeTheater,
} from '~/types/api'
import { arrondissement, type CitySession } from '~/utils/cityProgramme'
import { theaterDisplayName } from '~/utils/theaterDisplayName'

// The sessions of one film, one row per cinema.
const props = defineProps<{
  film: CityProgrammeMovie
  theaters: ReadonlyMap<string, CityProgrammeTheater>
  citySlug: string
  /** Sessions of several days: boxes then carry their day. */
  dated?: boolean
  /** Cinemas shown before « Voir les autres cinémas ». */
  limit?: number
  /** Leaves out the names, when the page is about one cinema. */
  hideNames?: boolean
  cinemaHref: (slug: string, date?: string) => string
}>()

const expanded = ref(false)
const rows = computed(() =>
  props.film.theaters.flatMap((entry) => {
    const theater = props.theaters.get(entry.id)
    return theater ? [{ entry, theater, sessions: sessionsOf(entry) }] : []
  }),
)
const shown = computed(() =>
  props.limit && !expanded.value && rows.value.length > props.limit + 1
    ? rows.value.slice(0, props.limit)
    : rows.value,
)
const rest = computed(() => rows.value.slice(shown.value.length))
const restShowtimes = computed(() =>
  rest.value.reduce((sum, { entry }) => sum + entry.showtime_count, 0),
)

function sessionsOf(entry: CityProgrammeMovieTheater): CitySession[] {
  return entry.showtimes.map((showtime) => ({
    showtime,
    theaterId: entry.id,
    movieUrl: entry.movie_url,
  }))
}
</script>

<template>
  <div>
    <div
      v-for="{ entry, theater, sessions } in shown"
      :key="entry.id"
      class="border-t border-[#d4d4d8] px-3.5 py-3 first:border-t-0 sm:px-[18px]"
      :class="hideNames ? undefined : 'sm:grid sm:grid-cols-[150px_minmax(0,1fr)] sm:gap-3 lg:grid-cols-[165px_minmax(0,1fr)]'"
    >
      <p
        v-if="!hideNames"
        class="mb-2 text-sm leading-tight font-extrabold sm:mb-0 sm:pt-1.5"
      >
        <NuxtLink
          :to="cinemaHref(theater.slug, dated ? undefined : film.days[0]?.date)"
          class="hover:text-primary"
          ><TheaterName
            name-class="underline decoration-1 underline-offset-4"
            :name="theaterDisplayName(theater)"
            :provider="theater.provider"
            :theater-id="theater.id"
          /></NuxtLink
        >
        <small
          v-if="arrondissement(theater.postal_code)"
          class="ml-1.5 text-xs font-bold text-muted sm:mt-1 sm:ml-0 sm:block"
          >{{
            arrondissement(theater.postal_code)
          }}</small
        >
      </p>
      <ul
        class="grid justify-start gap-2"
        :class="dated ? 'grid-cols-[repeat(auto-fill,78px)]' : 'grid-cols-[repeat(auto-fill,minmax(96px,102px))]'"
        :aria-label="`Séances de ${film.movie.title}, ${theater.name}`"
      >
        <li v-for="session in sessions" :key="session.showtime.id">
          <CityShowtimeBox
            :session="session"
            :film="film"
            :theater="theater"
            :city-slug="citySlug"
            :size="dated ? 'dated' : 'day'"
            :show-version="dated"
          />
        </li>
      </ul>
    </div>
    <div
      v-if="rest.length"
      class="flex flex-wrap items-center gap-3.5 border-t border-[#d4d4d8] bg-[#f1efe8] px-3.5 py-3 text-sm font-bold sm:px-[18px]"
    >
      <button
        type="button"
        class="min-h-11 border-2 border-ink bg-surface px-3 font-extrabold hover:bg-highlight focus-visible:outline-3 focus-visible:outline-accent"
        @click="expanded = true"
      >
        Voir {{ rest.length }} autres cinémas
      </button>
      <span
        >{{ restShowtimes }}
        séance{{ restShowtimes > 1 ? 's' : '' }}</span
      >
    </div>
  </div>
</template>
