<script setup lang="ts">
import type { CityProgrammeMovie, CityProgrammeTheater } from '~/types/api'
import { compactRuntime } from '~/utils/cityProgramme'
import { sessionLabel } from '~/utils/nonFilm'

// A film of a small city on one day: the film on the left, every session on the right.
// Reader modes drop a <div> made mostly of links and any class holding « extra »:
// the blocks around the title are not <div>, and its weight is a number.
const props = defineProps<{
  film: CityProgrammeMovie
  theaters: ReadonlyMap<string, CityProgrammeTheater>
  citySlug: string
  /** The city has one cinema, already named by the page. */
  singleCinema: boolean
  filmHref: string
  cinemaHref: (slug: string, date?: string) => string
}>()

const facts = computed(() =>
  [
    compactRuntime(props.film.movie.runtime_minutes),
    `${props.film.showtime_count} séance${props.film.showtime_count > 1 ? 's' : ''}`,
  ]
    .filter(Boolean)
    .join(', '),
)
const kind = computed(() =>
  sessionLabel(props.film.movie, props.film.advance_screening),
)
</script>

<template>
  <li
    class="grid sm:grid-cols-[240px_minmax(0,1fr)] lg:grid-cols-[300px_minmax(0,1fr)]"
  >
    <section
      class="flex items-center gap-3.5 bg-ink shadow-[inset_0_-1px_0_rgba(255,255,255,0.25)] px-3.5 py-[11px] text-white sm:px-[18px] sm:py-3.5"
    >
      <div
        class="relative aspect-[2/3] w-[42px] shrink-0 border-2 border-white bg-[#e8e6de] sm:w-[54px]"
      >
        <PosterImage
          :src="film.poster_url"
          :alt="`Affiche de ${film.movie.title}`"
          sizes="54px"
          class="size-full"
          image-class="size-full object-cover"
          fallback-variant="icon-only"
          fallback-class="text-muted/60"
          :fallback-icon-size="20"
          :fallback-text="null"
        />
        <WatchedBadge :slug="film.movie.slug" />
        <PosterScore :slug="film.movie.slug" small />
      </div>
      <header class="min-w-0">
        <h2
          class="text-base leading-tight font-[800] break-words sm:text-[17px]"
        >
          <NuxtLink
            :to="filmHref"
            class="underline decoration-2 underline-offset-4 hover:text-highlight focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
            >{{
              film.movie.title
            }}</NuxtLink
          >
        </h2>
        <p
          v-if="kind"
          class="mt-1.5 inline-block border border-white px-1.5 py-0.5 text-[11px] font-extrabold"
        >
          {{ kind }}
        </p>
        <p class="mt-1.5 text-xs font-semibold text-white/85">{{ facts }}</p>
      </header>
    </section>
    <CityFilmTheaters
      class="self-center"
      :film="film"
      :theaters="theaters"
      :city-slug="citySlug"
      :hide-names="singleCinema"
      :cinema-href="cinemaHref"
    />
  </li>
</template>
