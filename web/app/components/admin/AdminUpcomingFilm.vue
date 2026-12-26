<script setup lang="ts">
import { AlertTriangle, ExternalLink } from '@lucide/vue'
import type { UpcomingReviewEntry } from '~/composables/useAdminUpcomingMovies'
import { countLabel, reviewRuntime } from '~/utils/adminTmdbReview'
import {
  filmReleases,
  filmSignals,
  filmSiteEffects,
  screeningPeriod,
  shortDate,
} from '~/utils/adminUpcomingView'

// Everything known about the current film before deciding.
const props = defineProps<{
  entry: UpcomingReviewEntry
  today: string
  disabled: boolean
}>()
const emit = defineEmits<{ retry: []; discard: [] }>()

const movie = computed(() => props.entry.movie)
const facts = computed(() =>
  [
    movie.value.genres.join(', '),
    movie.value.original_language?.toUpperCase() ?? '',
  ].filter(Boolean),
)
const releases = computed(() => filmReleases(movie.value))
const signals = computed(() => filmSignals(movie.value))
const period = computed(() => screeningPeriod(movie.value, props.today))
const effects = computed(() => filmSiteEffects(movie.value, props.today))
const link =
  'inline-flex min-h-6 items-center gap-1 font-semibold text-accent hover:underline'
const heading = 'border-t-2 border-ink pt-2.5 font-mono text-xs font-bold'
</script>

<template>
  <article
    class="flex flex-col gap-3.5 px-4 py-3.5 min-[100rem]:px-5 min-[100rem]:py-[18px]"
    aria-labelledby="upcoming-film-title"
  >
    <div
      v-if="entry.state === 'failed'"
      class="editorial-alert flex flex-wrap items-center gap-3 p-3"
      role="alert"
    >
      <span class="min-w-0 flex-1 basis-full">{{ entry.error }}</span>
      <button
        type="button"
        class="editorial-button-outline lg:min-h-9 lg:py-1"
        :disabled="disabled"
        @click="emit('retry')"
      >
        Réessayer
      </button>
      <button
        type="button"
        class="min-h-11 cursor-pointer font-mono text-xs font-bold underline underline-offset-2 disabled:opacity-50 lg:min-h-9"
        :disabled="disabled"
        @click="emit('discard')"
      >
        Abandonner
      </button>
    </div>
    <p
      v-else-if="entry.state === 'conflict'"
      class="editorial-alert flex items-center gap-2 p-3 font-bold"
      role="alert"
    >
      <AlertTriangle :size="16" class="shrink-0" aria-hidden="true" />
      Modifié depuis l’affichage
    </p>
    <header class="flex items-start gap-5">
      <AdminTmdbPoster
        :src="movie.poster_url"
        sizes="(min-width: 100rem) 132px, 100px"
        :icon-size="24"
        class="w-[100px] border-2 shadow-[4px_4px_0_#27272a] min-[100rem]:w-[132px]"
      />
      <div class="min-w-0 flex-1 text-[13px] leading-[18px]">
        <h2
          id="upcoming-film-title"
          class="editorial-heading mb-1.5 text-[22px] tracking-[-0.05em] [overflow-wrap:anywhere]"
          tabindex="-1"
        >
          {{ movie.title }}
        </h2>
        <p v-if="movie.directors.length">{{ movie.directors.join(', ') }}</p>
        <p>
          <b>{{
            movie.runtime_minutes ? reviewRuntime(movie.runtime_minutes) : 'Durée inconnue'
          }}</b>{{ facts.map((fact) => ` · ${fact}`).join('') }}
        </p>
        <p class="mt-2.5 flex flex-wrap gap-x-4 gap-y-1">
          <a
            :href="`https://www.themoviedb.org/movie/${movie.tmdb_id}`"
            target="_blank"
            rel="noopener noreferrer"
            :class="link"
          >
            TMDB {{ movie.tmdb_id }}
            <ExternalLink :size="12" aria-hidden="true" />
            <span class="sr-only">(nouvel onglet)</span>
          </a>
          <NuxtLink :to="`/film/${movie.slug}`" :class="link"
            >Page du film</NuxtLink
          >
          <NuxtLink
            :to="{ path: '/admin/movies', query: { q: movie.title } }"
            :class="link"
            >Métadonnées</NuxtLink
          >
        </p>
      </div>
    </header>
    <p
      v-if="movie.overview"
      class="line-clamp-4 text-[13px] leading-[19px] min-[100rem]:line-clamp-9"
    >
      {{ movie.overview }}
    </p>

    <section aria-labelledby="upcoming-film-dates">
      <h3 id="upcoming-film-dates" :class="heading">Dates françaises</h3>
      <p
        v-if="movie.assessment_status === 'pending'"
        class="mt-2 text-[13px] text-zinc-600"
      >
        Évalué à la prochaine synchronisation.
      </p>
      <p v-else-if="!releases.length" class="mt-2 text-[13px] text-zinc-600">
        Aucune date conservée.
      </p>
      <ul v-else class="mt-1.5 text-[13px] leading-[18px]">
        <li
          v-for="(release, index) in releases"
          :key="index"
          class="grid grid-cols-[82px_78px_minmax(0,1fr)] gap-x-2 border-b border-zinc-300 py-1 last:border-b-0 min-[100rem]:grid-cols-[92px_88px_minmax(0,1fr)] min-[100rem]:gap-x-2.5"
        >
          <time :datetime="release.date">{{
            shortDate(release.date, today)
          }}</time>
          <b
            class="font-mono text-[11.5px]"
            :class="release.early ? 'text-primary' : ''"
            >{{
              release.label
            }}</b
          >
          <span class="whitespace-pre-wrap [overflow-wrap:anywhere]"
            ><template v-for="(part, place) in release.note" :key="place"
              ><mark
                v-if="part.signal"
                class="bg-primary-soft font-bold text-primary"
                >{{
                  part.text
                }}</mark
              ><template v-else>{{ part.text }}</template></template
            ><template v-if="!release.note.length">—</template></span
          >
          <span
            v-if="release.early"
            class="col-span-2 col-start-2 text-xs font-bold text-primary"
            >{{
              release.date === movie.french_release_date ? 'Hors cinéma le jour de la sortie' : 'Hors cinéma avant la sortie'
            }}</span
          >
        </li>
      </ul>
      <p v-if="signals.length" class="mt-1 text-xs font-bold text-primary">
        {{ signals.join(' · ') }}
      </p>
    </section>

    <section aria-labelledby="upcoming-film-screenings">
      <h3 id="upcoming-film-screenings" :class="heading">En salle</h3>
      <p class="mt-2 text-[13px]">
        <template v-if="movie.screenings.total">
          <b>{{ countLabel(movie.screenings.total, 'séance') }}</b>
          · {{ countLabel(movie.screenings.theaters, 'cinéma') }} · {{ period }}
          <template v-if="movie.screenings.upcoming">
            ·
            <b>{{ movie.screenings.upcoming }} à venir</b></template
          >
        </template>
        <span v-else class="text-zinc-600">Aucune séance</span>
      </p>
    </section>

    <AdminUpcomingEffects :effects="effects" kept="Gardé" excluded="Exclu" />
  </article>
</template>
